// Package cleanup finds disposable Claude Code data and moves it to the trash.
package cleanup

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
)

type session struct {
	ID         string
	Transcript string
	Related    []string // companion directory and file history, when present
	CWD        string   // empty when the transcript does not say
	Empty      bool
	Modified   time.Time // newest change in the transcript or related files
	Size       int64
}

func (s session) paths() []string { return append([]string{s.Transcript}, s.Related...) }

// scanSessions lists every session transcript. Things that cannot be read or
// are symlinks are left out, which keeps them.
func scanSessions(d claudedir.Dir) ([]session, error) {
	projects := filepath.Join(d.Root, "projects")
	dirs, err := os.ReadDir(projects)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sessions []session
	copies := map[string]int{}
	allRead := true
	for _, dir := range dirs {
		if !dir.IsDir() {
			if !dir.Type().IsRegular() {
				allRead = false // a linked project can hold copies too
			}
			continue
		}
		files, err := os.ReadDir(filepath.Join(projects, dir.Name()))
		if err != nil {
			allRead = false
			continue
		}
		for _, f := range files {
			id, isTranscript := strings.CutSuffix(f.Name(), ".jsonl")
			if !isTranscript || !claudedir.IsSessionID(id) {
				continue
			}
			copies[id]++
			path := filepath.Join(projects, dir.Name(), f.Name())
			if d.Cleanable(path) {
				sessions = append(sessions, session{ID: id, Transcript: path})
			}
		}
	}

	kept := sessions[:0]
	for _, s := range sessions {
		related := []string{strings.TrimSuffix(s.Transcript, ".jsonl")}
		// File history is shared when two projects hold the same session id;
		// taking it would break the other copy.
		if copies[s.ID] == 1 && allRead {
			related = append(related, filepath.Join(d.Root, "file-history", s.ID))
		}
		for _, path := range related {
			if _, err := os.Lstat(path); err == nil && d.Cleanable(path) {
				s.Related = append(s.Related, path)
			}
		}
		if s.Size, s.Modified, err = measure(s.paths()); err != nil {
			continue
		}
		if s.CWD, s.Empty, err = inspect(s.Transcript); err != nil {
			continue
		}
		kept = append(kept, s)
	}
	return kept, nil
}

// measure returns the total size of paths and their newest modification time.
func measure(paths []string) (size int64, newest time.Time, err error) {
	for _, root := range paths {
		err := filepath.WalkDir(root, func(_ string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				size += info.Size()
			}
			if info.ModTime().After(newest) {
				newest = info.ModTime()
			}
			return nil
		})
		if err != nil {
			return 0, time.Time{}, err
		}
	}
	return size, newest, nil
}

// inspect reads the working directory of a session and whether nobody ever
// talked in it. Anything it cannot understand makes the session not empty. It
// stops as soon as both answers are known, since transcripts can be very large.
func inspect(path string) (cwd string, empty bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64<<10)
	empty = true
	for cwd == "" || empty {
		line, err := r.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			lineCWD, talk := inspectLine(line)
			if cwd == "" {
				cwd = lineCWD
			}
			if talk {
				empty = false
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", false, err
		}
	}
	return cwd, empty, nil
}

func inspectLine(line []byte) (cwd string, talk bool) {
	var record struct {
		Type    string `json:"type"`
		CWD     string `json:"cwd"`
		IsMeta  bool   `json:"isMeta"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		return "", true
	}
	switch record.Type {
	case "assistant":
		return record.CWD, true
	case "user":
		return record.CWD, !record.IsMeta && hasText(record.Message.Content)
	}
	return record.CWD, false
}

func hasText(content json.RawMessage) bool {
	var s *string
	if json.Unmarshal(content, &s) == nil {
		return s == nil || *s != "" // null is an unknown shape
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return true // unknown shape
	}
	for _, b := range blocks {
		if b.Type != "tool_result" {
			return true
		}
	}
	return false
}
