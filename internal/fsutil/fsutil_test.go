package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("%s: got %q, want %q", path, got, want)
	}
}

func TestWriteAtomicKeepsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra rights on Windows")
	}
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.json"), filepath.Join(dir, "link.json")
	write(t, real, "old")
	if err := os.Chmod(real, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(link, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantContent(t, real, "new")
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("symlink was replaced: %v, %v", info, err)
	}
	if info, _ := os.Stat(real); info.Mode().Perm() != 0o640 {
		t.Fatalf("mode changed to %v", info.Mode())
	}
}

func TestWriteAtomicLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	if err := WriteAtomic(filepath.Join(dir, "a.json"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("got %d files, want 1", len(entries))
	}
}

func TestMoveRefusesExistingDestination(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, src, "source")
	write(t, dst, "destination")
	if err := Move(src, dst); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v, want ErrExist", err)
	}
	wantContent(t, src, "source")
	wantContent(t, dst, "destination")
}

func TestCopyTreeVerified(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	write(t, filepath.Join(src, "sub", "file.txt"), "hello")
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	want := map[string]fs.FileInfo{}
	// Read-only directories must not stop the copy or the removal of src.
	for rel, mode := range map[string]os.FileMode{"sub/file.txt": 0o640, "sub": 0o555, "": 0o750} {
		path := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		want[rel], _ = os.Stat(path)
	}
	if err := moveByCopy(src, dst); err != nil {
		t.Fatal(err)
	}
	defer RemoveTree(dst)
	wantContent(t, filepath.Join(dst, "sub", "file.txt"), "hello")
	for rel, w := range want {
		got, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if got.Mode() != w.Mode() || !got.ModTime().Equal(w.ModTime()) {
			t.Errorf("%q: got %v %v, want %v %v", rel, got.Mode(), got.ModTime(), w.Mode(), w.ModTime())
		}
	}
	wantOnly(t, dir, "dst")
}

// wantOnly checks that nothing else, such as a partial copy, is left in dir.
func wantOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, names) {
		t.Fatalf("got %v in the directory, want %v", got, names)
	}
}

func TestCopyKeepsExistingDestination(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	write(t, filepath.Join(src, "a"), "a")
	write(t, filepath.Join(dst, "keep"), "keep")
	if err := moveByCopy(src, dst); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v, want ErrExist", err)
	}
	wantContent(t, filepath.Join(dst, "keep"), "keep")
	wantContent(t, filepath.Join(src, "a"), "a")
	wantOnly(t, dir, "dst", "src")
}

func TestCopyNoticesChangedSource(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	write(t, src, "one")
	afterCopy = func() { write(t, src, "one two") }
	defer func() { afterCopy = func() {} }()
	if err := moveByCopy(src, dst); err == nil {
		t.Fatal("expected an error")
	}
	wantContent(t, src, "one two")
	wantOnly(t, dir, "src")
}

func TestCopyKeepsSourceThatCannotBeRemoved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory the current user cannot write")
	}
	parent, dir := t.TempDir(), t.TempDir()
	src, dst := filepath.Join(parent, "src"), filepath.Join(dir, "dst")
	write(t, filepath.Join(src, "a"), "a")
	write(t, filepath.Join(src, "sub", "b"), "b")
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(parent, 0o700)
	if err := moveByCopy(src, dst); err == nil {
		t.Fatal("expected an error")
	}
	wantContent(t, filepath.Join(src, "a"), "a")
	wantContent(t, filepath.Join(src, "sub", "b"), "b")
	wantOnly(t, dir)
}

func TestCopyFailureKeepsSource(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a file the current user cannot read")
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	write(t, filepath.Join(src, "a.txt"), "a")
	write(t, filepath.Join(src, "b.txt"), "b")
	if err := os.Chmod(filepath.Join(src, "b.txt"), 0); err != nil {
		t.Fatal(err)
	}
	if err := moveByCopy(src, dst); err == nil {
		t.Fatal("expected an error")
	}
	wantContent(t, filepath.Join(src, "a.txt"), "a")
	if _, err := os.Lstat(filepath.Join(src, "b.txt")); err != nil {
		t.Fatal(err)
	}
	wantOnly(t, dir, "src")
}
