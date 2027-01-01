package cleanup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/config"
)

const (
	// minAge protects work that was touched recently, whatever the rules say.
	minAge = 24 * time.Hour
	// startMargin covers files written just before a session registers itself.
	startMargin = time.Hour
)

// Candidate is data the rules select. SessionID is empty for auxiliary files.
type Candidate struct {
	SessionID string
	Reason    string
	CWD       string
	Paths     []string
	Size      int64
	Modified  time.Time
}

// Plan lists what a cleanup would move, oldest first, without changing
// anything. It fails when it cannot tell which sessions are open.
func Plan(d claudedir.Dir, c config.Cleanup, now time.Time) ([]Candidate, error) {
	plan, _, err := Scan(d, c, now)
	return plan, err
}

// Scan is Plan with the size of the plan and every session it leaves alone.
func Scan(d claudedir.Dir, c config.Cleanup, now time.Time) (plan []Candidate, total int64, err error) {
	live, err := d.Live()
	if err != nil {
		return nil, 0, fmt.Errorf("cannot tell which sessions are open: %w", err)
	}
	sessions, err := scanSessions(d)
	if err != nil {
		return nil, 0, err
	}
	for _, s := range sessions {
		total += s.Size
		if live.IDs[s.ID] || now.Sub(s.Modified) < minAge {
			continue
		}
		if reason := matchRule(s, c, now); reason != "" {
			plan = append(plan, Candidate{
				SessionID: s.ID, Reason: reason, CWD: s.CWD,
				Paths: s.paths(), Size: s.Size, Modified: s.Modified,
			})
		}
	}
	if c.AuxFiles {
		cutoff := now.Add(-days(c.OldDays))
		if start := live.OldestStart; !start.IsZero() && start.Add(-startMargin).Before(cutoff) {
			cutoff = start.Add(-startMargin) // an open session may still use its snapshot
		}
		aux, err := planAux(d, cutoff)
		if err != nil {
			return nil, 0, err
		}
		plan = append(plan, aux...)
		for _, a := range aux {
			total += a.Size
		}
	}
	slices.SortStableFunc(plan, func(a, b Candidate) int { return a.Modified.Compare(b.Modified) })
	return plan, total, nil
}

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func matchRule(s session, c config.Cleanup, now time.Time) string {
	switch {
	case c.OldSessions && now.Sub(s.Modified) > days(c.OldDays):
		return fmt.Sprintf("older than %d days", c.OldDays)
	case c.EmptySessions && s.Empty:
		return "empty session"
	case c.MissingProjects && isMissing(s.CWD):
		return "missing project"
	}
	return ""
}

func isMissing(cwd string) bool {
	if !filepath.IsAbs(cwd) {
		return false
	}
	_, err := os.Stat(cwd)
	return errors.Is(err, fs.ErrNotExist)
}

// planAux makes one candidate per auxiliary directory, holding its regular
// files last changed before cutoff.
func planAux(d claudedir.Dir, cutoff time.Time) ([]Candidate, error) {
	var plan []Candidate
	for _, name := range claudedir.AuxDirs {
		dir := filepath.Join(d.Root, name)
		entries, err := os.ReadDir(dir)
		if info, statErr := os.Lstat(dir); statErr != nil || !info.IsDir() {
			continue
		}
		if err != nil {
			return nil, err
		}
		c := Candidate{Reason: "old " + name + " files"}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) || !d.Cleanable(path) {
				continue
			}
			c.Paths = append(c.Paths, path)
			c.Size += info.Size()
			if info.ModTime().After(c.Modified) {
				c.Modified = info.ModTime()
			}
		}
		if len(c.Paths) > 0 {
			plan = append(plan, c)
		}
	}
	return plan, nil
}
