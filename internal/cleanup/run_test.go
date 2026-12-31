package cleanup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

func TestRunMovesAndPurges(t *testing.T) {
	d, home, now := newDir(t), t.TempDir(), time.Now()
	rules := config.Default().Cleanup
	first := add(t, d, transcript(1), talk, now, 20*day)
	if _, err := Run(d, home, rules, now.Add(-8*day)); err != nil || !exists(t, first) {
		t.Fatalf("12 day old session was moved, or error: %v", err)
	}
	if err := os.Chtimes(first, now.Add(-40*day), now.Add(-40*day)); err != nil {
		t.Fatal(err)
	}
	if r, err := Run(d, home, rules, now.Add(-8*day)); err != nil || len(r.Moved) != 1 {
		t.Fatalf("got %+v, %v", r, err)
	}

	second := add(t, d, transcript(2), talk, now, 20*day)
	keep := add(t, d, transcript(3), talk, now, 2*day)
	r, err := Run(d, home, rules, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Moved) != 1 || r.Purged != 1 || r.Bytes != int64(len(talk)) {
		t.Fatalf("got %+v", r)
	}
	if exists(t, second) || !exists(t, keep) {
		t.Fatal("wrong session was moved")
	}
	last, ok := ReadLastRun(home)
	if !ok || last.Count != 1 || last.Bytes != r.Bytes || last.Error != "" || !last.At.Equal(now) {
		t.Fatalf("last run: got %+v", last)
	}
	entries, _ := trash.Open(home).List()
	if len(entries) != 1 || entries[0].SessionID != sessionN(2) || entries[0].CWD != "/work" {
		t.Fatalf("trash: got %+v", entries)
	}
}

func TestRunRechecksBeforeMove(t *testing.T) {
	d, home, now := newDir(t), t.TempDir(), time.Now()
	opened := add(t, d, transcript(1), talk, now, 20*day)
	touched := add(t, d, transcript(2), talk, now, 20*day)
	moved := add(t, d, transcript(3), talk, now, 20*day)
	beforeMove = func() {
		openSession(t, d, sessionN(1), now, 0)
		if err := os.Chtimes(touched, now, now); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { beforeMove = func() {} }()

	r, err := Run(d, home, config.Default().Cleanup, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Skipped) != 2 || len(r.Moved) != 1 {
		t.Fatalf("got %+v", r)
	}
	if !exists(t, opened) || !exists(t, touched) || exists(t, moved) {
		t.Fatal("wrong sessions were moved")
	}
}

func TestRunStopsWhenStateBreaks(t *testing.T) {
	d, home, now := newDir(t), t.TempDir(), time.Now()
	for n := range 3 {
		add(t, d, transcript(n), talk, now, 20*day)
	}
	beforeMove = func() { add(t, d, "sessions/1.json", "{", now, 0) }
	defer func() { beforeMove = func() {} }()
	r, err := Run(d, home, config.Default().Cleanup, now)
	if err == nil || len(r.Moved) != 0 {
		t.Fatalf("got %+v, %v", r, err)
	}
	if last, _ := ReadLastRun(home); strings.Count(last.Error, "1.json") != 1 {
		t.Errorf("error is repeated: %q", last.Error)
	}
}

func TestRunSkipsVanishedFiles(t *testing.T) {
	d, home, now := newDir(t), t.TempDir(), time.Now()
	path := add(t, d, transcript(1), talk, now, 20*day)
	beforeMove = func() { os.Remove(path) }
	defer func() { beforeMove = func() {} }()
	if r, err := Run(d, home, config.Default().Cleanup, now); err != nil || len(r.Skipped) != 1 {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestRunLocked(t *testing.T) {
	d, home, now := newDir(t), t.TempDir(), time.Now()
	path := add(t, d, transcript(1), talk, now, 20*day)
	err := WithLock(home, func() error {
		_, err := Run(d, home, config.Default().Cleanup, now)
		return err
	})
	if !errors.Is(err, ErrLocked) || !exists(t, path) {
		t.Fatalf("got %v", err)
	}
}

func TestRunContinuesAfterItemError(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory the current user cannot write")
	}
	d, home, now := newDir(t), t.TempDir(), time.Now()
	stuck := add(t, d, "projects/-locked/"+sessionN(1)+".jsonl", talk, now, 30*day)
	free := add(t, d, transcript(2), talk, now, 20*day)
	locked := filepath.Dir(stuck)
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o700)

	r, err := Run(d, home, config.Default().Cleanup, now)
	if err == nil || len(r.Moved) != 1 {
		t.Fatalf("got %+v, %v", r, err)
	}
	if !exists(t, stuck) || exists(t, free) {
		t.Fatal("wrong sessions were moved")
	}
	if last, _ := ReadLastRun(home); last.Error == "" || last.Count != 1 {
		t.Fatalf("last run: got %+v", last)
	}
}
