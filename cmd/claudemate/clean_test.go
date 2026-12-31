package main

import (
	"crypto/sha256"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

const oldSession = "5583d24f-ef72-4135-a0d8-18e2202f2c61"

// claudeFixture has one 20 day old session of 1 KB, project memory and settings.
func claudeFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	line := `{"type":"user","cwd":"/work","message":{"content":"hi"}}` + "\n"
	files := map[string]string{
		"projects/-p/" + oldSession + ".jsonl": line + strings.Repeat("\n", 1024-len(line)),
		"projects/-p/memory/MEMORY.md":         "memory",
		"settings.json":                        "{}",
	}
	old := time.Now().Add(-20 * 24 * time.Hour)
	for rel, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func hashTree(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	sums := map[string][32]byte{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root {
				sums[path] = [32]byte{}
			}
			return nil
		}
		data, err := os.ReadFile(path)
		sums[path] = sha256.Sum256(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return sums
}

func TestCleanDryRunChangesNothing(t *testing.T) {
	claude, home := claudeFixture(t), t.TempDir()
	before := hashTree(t, claude)
	code, out, errOut := runCLI(t, "", "clean", "--dry-run", "--claude-dir", claude, "--home", home)
	if code != 0 {
		t.Fatalf("got code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{oldSession, "older than 14 days", "1 item, 1.0 KB"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if after := hashTree(t, claude); !reflect.DeepEqual(before, after) {
		t.Error("the Claude directory changed")
	}
	if left := hashTree(t, home); len(left) != 0 {
		t.Errorf("the ClaudeMate directory changed: %v", left)
	}
}

func TestCleanMovesOnlyTheOldSession(t *testing.T) {
	claude, home := claudeFixture(t), t.TempDir()
	want := hashTree(t, claude)
	delete(want, filepath.Join(claude, "projects", "-p", oldSession+".jsonl"))
	code, out, errOut := runCLI(t, "", "clean", "--claude-dir", claude, "--home", home)
	if code != 0 || !strings.Contains(out, "Moved 1 item, 1.0 KB") {
		t.Fatalf("got code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if after := hashTree(t, claude); !reflect.DeepEqual(want, after) {
		t.Error("something other than the old session changed")
	}
}

func TestCleanDryRunReportsExpiredTrash(t *testing.T) {
	claude, home := claudeFixture(t), t.TempDir()
	dirs := []string{"--claude-dir", claude, "--home", home}
	if code, _, errOut := runCLI(t, "", append([]string{"clean"}, dirs...)...); code != 0 {
		t.Fatal(errOut)
	}
	entries, _ := trash.Open(home).List()
	manifest := filepath.Join(home, "trash", entries[0].ID, "manifest.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	stamp := func(at time.Time) string { return at.Format("2006-01-02") }
	old := strings.Replace(string(data), stamp(entries[0].TrashedAt), stamp(entries[0].TrashedAt.AddDate(0, 0, -9)), 1)
	if err := os.WriteFile(manifest, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := runCLI(t, "", append([]string{"clean", "--dry-run"}, dirs...)...)
	if !strings.Contains(out, "Would delete 1 expired item from the trash") {
		t.Errorf("got %q", out)
	}
	if left, _ := trash.Open(home).List(); len(left) != 1 {
		t.Error("the dry run deleted the entry")
	}
}

func TestCleanBrokenState(t *testing.T) {
	claude, home := claudeFixture(t), t.TempDir()
	if err := os.MkdirAll(filepath.Join(claude, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claude, "sessions", "1.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, "", "clean", "--claude-dir", claude, "--home", home)
	if code != 1 || out != "" || !strings.Contains(errOut, "1.json") {
		t.Fatalf("got code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestCleanBrokenConfig(t *testing.T) {
	claude, home := claudeFixture(t), t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := hashTree(t, claude)
	code, _, errOut := runCLI(t, "", "clean", "--claude-dir", claude, "--home", home)
	if code != 1 || !strings.Contains(errOut, "config.json") {
		t.Fatalf("got code %d, stderr %q", code, errOut)
	}
	if after := hashTree(t, claude); !reflect.DeepEqual(before, after) {
		t.Error("the Claude directory changed")
	}
}

func TestCleanUnknownFlag(t *testing.T) {
	for _, arg := range []string{"--nope", "extra"} {
		if code, _, _ := runCLI(t, "", "clean", arg); code != 2 {
			t.Errorf("%s: got code %d, want 2", arg, code)
		}
	}
}
