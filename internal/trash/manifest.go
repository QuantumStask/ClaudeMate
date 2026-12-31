// Package trash keeps cleaned files until they are restored or expire.
package trash

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/fsutil"
)

const (
	manifestName = "manifest.json"
	filesDir     = "files"
)

var entryID = regexp.MustCompile(`^\d{8}T\d{6}-[0-9a-f]{8}$`)

// Item is one moved file or directory. Stored is its name in the entry's files
// directory.
type Item struct {
	Original string `json:"original"`
	Stored   string `json:"stored"`
}

// Entry is a group of items that were cleaned and are restored together.
type Entry struct {
	ID        string    `json:"id"`
	SessionID string    `json:"session_id,omitempty"`
	Reason    string    `json:"reason"`
	CWD       string    `json:"cwd,omitempty"`
	ClaudeDir string    `json:"claude_dir"`
	TrashedAt time.Time `json:"trashed_at"`
	Size      int64     `json:"size"`
	Items     []Item    `json:"items"`
}

func (s Store) readManifest(id string) (Entry, error) {
	if !entryID.MatchString(id) {
		return Entry{}, fmt.Errorf("invalid trash entry id %q", id)
	}
	path := filepath.Join(s.Root, id, manifestName)
	data, err := os.ReadFile(path)
	if err != nil {
		return Entry{}, err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return Entry{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := e.validate(id); err != nil {
		return Entry{}, fmt.Errorf("%s: %w", path, err)
	}
	return e, nil
}

func (e Entry) validate(id string) error {
	if e.ID != id || e.TrashedAt.IsZero() || len(e.Items) == 0 {
		return errors.New("incomplete manifest")
	}
	dir := claudedir.Dir{Root: e.ClaudeDir}
	for i, item := range e.Items {
		if item.Stored != strconv.Itoa(i) {
			return fmt.Errorf("unexpected stored name %q", item.Stored)
		}
		if !dir.Cleanable(item.Original) {
			return fmt.Errorf("refusing path %s", item.Original)
		}
	}
	return nil
}

func (s Store) writeManifest(e Entry) error {
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(filepath.Join(s.Root, e.ID, manifestName), append(data, '\n'), 0o600)
}

func (s Store) stored(id string, item Item) string {
	return filepath.Join(s.Root, id, filesDir, item.Stored)
}
