package cleanup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

// ErrLocked means another process is changing the trash.
var ErrLocked = errors.New("another cleanup is running")

// Result says what a cleanup did. Skipped holds one line per candidate that was
// left alone because it changed after planning.
type Result struct {
	Moved   []Candidate
	Skipped []string
	Bytes   int64
	Purged  int
}

// beforeMove lets tests change the world between planning and moving.
var beforeMove = func() {}

// WithLock runs fn while holding the ClaudeMate lock, or returns ErrLocked. The
// system releases the lock if the process dies.
func WithLock(home string, fn func() error) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(home, "lock"))
	ok, err := lock.TryLock()
	if err != nil {
		return err
	}
	if !ok {
		return ErrLocked
	}
	return errors.Join(fn(), lock.Unlock())
}

// Run moves everything Plan selects to the trash and purges expired entries.
// One failing item does not stop the others.
func Run(d claudedir.Dir, home string, c config.Cleanup, now time.Time) (Result, error) {
	var result Result
	err := WithLock(home, func() error {
		var err error
		result, err = run(d, trash.Open(home), c, now)
		last := LastRun{At: now, Count: len(result.Moved), Bytes: result.Bytes}
		if err != nil {
			last.Error = err.Error()
		}
		return errors.Join(err, writeLastRun(home, last))
	})
	return result, err
}

func run(d claudedir.Dir, store trash.Store, c config.Cleanup, now time.Time) (Result, error) {
	var result Result
	plan, err := Plan(d, c, now)
	if err != nil {
		return result, err
	}
	beforeMove()
	var errs []error
	for _, candidate := range plan {
		changed, err := changedSince(d, candidate)
		if err != nil {
			errs = append(errs, err)
			break
		}
		if changed != "" {
			result.Skipped = append(result.Skipped, changed)
			continue
		}
		_, err = store.Put(trash.Entry{
			SessionID: candidate.SessionID,
			Reason:    candidate.Reason,
			CWD:       candidate.CWD,
			ClaudeDir: d.Root,
			TrashedAt: now,
			Size:      candidate.Size,
		}, candidate.Paths)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		result.Moved = append(result.Moved, candidate)
		result.Bytes += candidate.Size
	}
	result.Purged, err = store.PurgeOlder(c.TrashAge(), now)
	return result, errors.Join(append(errs, err)...)
}

// changedSince explains why a candidate must be left alone after all, or
// returns "". A big cleanup takes a while, and a session can be resumed
// meanwhile. An error means the whole cleanup has to stop.
func changedSince(d claudedir.Dir, c Candidate) (string, error) {
	name := c.SessionID
	if name == "" {
		name = c.Reason
	}
	live, err := d.Live()
	if err != nil {
		return "", fmt.Errorf("cannot tell which sessions are open: %w", err)
	}
	if live.IDs[c.SessionID] {
		return name + ": session was opened", nil
	}
	size, modified, err := measure(c.Paths)
	if err != nil || size != c.Size || !modified.Equal(c.Modified) {
		return name + ": files changed", nil
	}
	return "", nil
}
