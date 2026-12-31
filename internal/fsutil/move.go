package fsutil

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
)

// Move renames src to dst and refuses to replace an existing dst. Callers must
// keep other writers away from dst, since the check and the rename are two steps.
//
// Between volumes it copies, verifies the copy, and only then removes src. On an
// error src is complete and dst does not exist.
func Move(src, dst string) error {
	if err := mustNotExist(dst); err != nil {
		return err
	}
	err := os.Rename(src, dst)
	if err == nil || !isCrossDevice(err) {
		return err
	}
	return moveByCopy(src, dst)
}

func mustNotExist(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s: %w", path, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func moveByCopy(src, dst string) error {
	before, err := describe(src)
	if err != nil {
		return err
	}
	// Copying next to dst first means dst only ever appears complete.
	tmp, err := os.MkdirTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".partial-*")
	if err != nil {
		return err
	}
	fail := func(err error) error { return errors.Join(err, RemoveTree(tmp)) }
	copied := filepath.Join(tmp, "data")
	if err := copyTree(src, copied); err != nil {
		return fail(err)
	}
	afterCopy()
	after, err := describe(src)
	if err != nil {
		return fail(err)
	}
	if !maps.Equal(before, after) {
		return fail(fmt.Errorf("%s changed while it was copied", src))
	}
	if err := mustNotExist(dst); err != nil {
		return fail(err)
	}
	if err := os.Rename(copied, dst); err != nil {
		return fail(err)
	}
	os.Remove(tmp) // empty now; a leftover empty directory is harmless

	// Deleting a tree can stop halfway. Renaming it first is one step, so src is
	// either still complete, and dst goes away again, or it is gone for good.
	aside := filepath.Join(filepath.Dir(src), filepath.Base(tmp)+".moved")
	if err := os.Rename(src, aside); err != nil {
		return errors.Join(err, RemoveTree(dst))
	}
	// Whatever cannot be deleted now is a duplicate under a name nobody uses.
	RemoveTree(aside)
	return nil
}

// afterCopy lets tests change the source while it is being moved.
var afterCopy = func() {}

type fileState struct {
	size     int64
	mode     fs.FileMode
	modified int64
}

// describe records every file below root, to notice changes during a copy.
func describe(root string) (map[string]fileState, error) {
	states := map[string]fileState{}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		states[path] = fileState{info.Size(), info.Mode(), info.ModTime().UnixNano()}
		return nil
	})
	return states, err
}

// RemoveTree is os.RemoveAll that also works below read-only directories.
func RemoveTree(root string) error {
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() {
			// WalkDir calls this before it reads the directory.
			return os.Chmod(path, 0o700)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.RemoveAll(root)
}

func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode().IsRegular():
		if err := copyFile(src, dst, info.Mode().Perm()); err != nil {
			return err
		}
	case info.IsDir():
		// Owner access is needed to fill the directory; the real mode follows.
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		if err := os.Chmod(dst, info.Mode().Perm()); err != nil {
			return err
		}
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	default:
		return fmt.Errorf("%s: unsupported file type %s", src, info.Mode().Type())
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	want := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, want), in)
	if err == nil {
		err = out.Sync()
	}
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	got, err := hashFile(dst)
	if err != nil {
		return err
	}
	if got != [sha256.Size]byte(want.Sum(nil)) {
		return fmt.Errorf("%s: copy does not match the source", dst)
	}
	return os.Chmod(dst, perm)
}

func hashFile(path string) (sum [sha256.Size]byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	return [sha256.Size]byte(h.Sum(nil)), nil
}
