package trash

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/fsutil"
)

// Store is a trash directory. Each entry lives in its own subdirectory.
type Store struct{ Root string }

// Open returns the trash inside the ClaudeMate data directory.
func Open(home string) Store { return Store{Root: filepath.Join(home, "trash")} }

// Put moves paths into a new entry. e supplies the description, including
// ClaudeDir and TrashedAt. Either every path moves or, on error, the ones
// already moved go back.
func (s Store) Put(e Entry, paths []string) (Entry, error) {
	random := make([]byte, 4)
	if _, err := rand.Read(random); err != nil {
		return Entry{}, err
	}
	e.ID = e.TrashedAt.UTC().Format("20060102T150405") + "-" + hex.EncodeToString(random)
	e.Items = nil
	for i, path := range paths {
		e.Items = append(e.Items, Item{Original: path, Stored: strconv.Itoa(i)})
	}
	if err := e.validate(e.ID); err != nil {
		return Entry{}, err
	}

	if err := os.MkdirAll(s.Root, 0o700); err != nil {
		return Entry{}, err
	}
	dir := filepath.Join(s.Root, e.ID)
	// Mkdir, unlike MkdirAll, fails if the id is already taken.
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Entry{}, err
	}
	if err := os.Mkdir(filepath.Join(dir, filesDir), 0o700); err != nil {
		return Entry{}, errors.Join(err, os.RemoveAll(dir))
	}
	// The manifest comes first: a crash while moving must not leave files whose
	// original place is unknown.
	if err := s.writeManifest(e); err != nil {
		return Entry{}, errors.Join(err, os.RemoveAll(dir))
	}
	for i, item := range e.Items {
		if err := fsutil.Move(item.Original, s.stored(e.ID, item)); err != nil {
			return Entry{}, errors.Join(err, s.undoPut(e, e.Items[:i]))
		}
	}
	return e, nil
}

// undoPut moves items back and removes the entry only when nothing is left in
// it, so a failed undo never destroys the last copy.
func (s Store) undoPut(e Entry, moved []Item) error {
	var errs []error
	for _, item := range moved {
		errs = append(errs, fsutil.Move(s.stored(e.ID, item), item.Original))
	}
	files := filepath.Join(s.Root, e.ID, filesDir)
	if left, err := os.ReadDir(files); err != nil || len(left) > 0 {
		return errors.Join(append(errs, err, fmt.Errorf("some files stay in %s", files))...)
	}
	return errors.Join(append(errs, os.RemoveAll(filepath.Join(s.Root, e.ID)))...)
}

// List returns the entries, newest first, and one error for each entry whose
// manifest cannot be used.
func (s Store) List() ([]Entry, []error) {
	dirs, err := os.ReadDir(s.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{err}
	}
	var entries []Entry
	var errs []error
	for _, d := range dirs {
		if !d.IsDir() || !entryID.MatchString(d.Name()) {
			continue
		}
		e, err := s.readManifest(d.Name())
		if err != nil {
			errs = append(errs, err)
			continue
		}
		entries = append(entries, e)
	}
	slices.SortStableFunc(entries, func(a, b Entry) int { return b.TrashedAt.Compare(a.TrashedAt) })
	return entries, errs
}

// Restore moves an entry's files back and removes the entry. It never replaces
// a file that exists at the original place. Restored files get the current time
// as their modification time, otherwise the next cleanup would take them again.
func (s Store) Restore(id string) error {
	e, err := s.readManifest(id)
	if err != nil {
		return err
	}
	// Items can be missing here when a Put or Restore was interrupted.
	var present []Item
	var lost []string
	for _, item := range e.Items {
		if _, err := os.Lstat(s.stored(id, item)); errors.Is(err, fs.ErrNotExist) {
			if _, err := os.Lstat(item.Original); err != nil {
				lost = append(lost, item.Original)
			}
			continue
		} else if err != nil {
			return err
		}
		if _, err := os.Lstat(item.Original); err == nil {
			return fmt.Errorf("%s: %w", item.Original, fs.ErrExist)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		present = append(present, item)
	}
	now := time.Now()
	for _, item := range present {
		if err := os.MkdirAll(filepath.Dir(item.Original), 0o700); err != nil {
			return err
		}
		if err := fsutil.Move(s.stored(id, item), item.Original); err != nil {
			return err
		}
		if err := os.Chtimes(item.Original, now, now); err != nil {
			return err
		}
	}
	if err := s.Delete(id); err != nil {
		return err
	}
	if len(lost) > 0 {
		return fmt.Errorf("restored, except for files that were already deleted: %s", strings.Join(lost, ", "))
	}
	return nil
}

// Delete removes an entry for good.
func (s Store) Delete(id string) error {
	if !entryID.MatchString(id) {
		return fmt.Errorf("invalid trash entry id %q", id)
	}
	// The manifest goes last, so an entry that could not be deleted is still
	// listed and the next cleanup tries again.
	if err := fsutil.RemoveTree(filepath.Join(s.Root, id, filesDir)); err != nil {
		return err
	}
	return fsutil.RemoveTree(filepath.Join(s.Root, id))
}

// Expired lists the entries PurgeOlder would delete.
func (s Store) Expired(age time.Duration, now time.Time) []Entry {
	entries, _ := s.List()
	return slices.DeleteFunc(entries, func(e Entry) bool { return now.Sub(e.TrashedAt) <= age })
}

// PurgeOlder deletes entries trashed more than age ago. Entries with a broken
// manifest have no trustworthy date and stay; List reports them.
func (s Store) PurgeOlder(age time.Duration, now time.Time) (int, error) {
	purged := 0
	var errs []error
	for _, e := range s.Expired(age, now) {
		if err := s.Delete(e.ID); err != nil {
			errs = append(errs, err)
			continue
		}
		purged++
	}
	return purged, errors.Join(errs...)
}
