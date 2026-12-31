package claudedir

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Live describes the sessions Claude Code has open. OldestStart is zero when
// there are none.
type Live struct {
	IDs         map[string]bool
	OldestStart time.Time
}

// Live reads sessions/<pid>.json. A session counts as open while its file
// exists, even if the process looks gone, so a doubt always keeps data. Any
// file that cannot be understood is an error: the caller must not clean then.
func (d Dir) Live() (Live, error) {
	live := Live{IDs: map[string]bool{}}
	dir := filepath.Join(d.Root, "sessions")
	entries, err := os.ReadDir(dir)
	if isGone(dir, err) {
		return live, nil
	}
	if err != nil {
		return Live{}, err
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue // the directory also holds .key files, which are private
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if isGone(path, err) {
			continue // the session ended after the directory was listed
		}
		if err != nil {
			return Live{}, err
		}
		var s struct {
			SessionID string `json:"sessionId"`
			StartedAt int64  `json:"startedAt"` // Unix milliseconds
		}
		if err := json.Unmarshal(data, &s); err != nil {
			return Live{}, fmt.Errorf("%s: %w", path, err)
		}
		if s.SessionID == "" || s.StartedAt <= 0 {
			return Live{}, fmt.Errorf("%s: missing sessionId or startedAt", path)
		}
		live.IDs[s.SessionID] = true
		if start := time.UnixMilli(s.StartedAt); live.OldestStart.IsZero() || start.Before(live.OldestStart) {
			live.OldestStart = start
		}
	}
	return live, nil
}

// isGone reports whether err means path itself does not exist. A symlink to a
// missing target, such as an unmounted disk, is not gone.
func isGone(path string, err error) bool {
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err = os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}
