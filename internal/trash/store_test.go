package trash

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const session = "5583d24f-ef72-4135-a0d8-18e2202f2c61"

type fixture struct {
	store                         Store
	claude, transcript, companion string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(root, "claude")
	f := fixture{
		store:      Open(filepath.Join(root, "home")),
		claude:     claude,
		transcript: filepath.Join(claude, "projects", "-p", session+".jsonl"),
		companion:  filepath.Join(claude, "projects", "-p", session),
	}
	write(t, f.transcript, "transcript")
	write(t, filepath.Join(f.companion, "subagents", "a.jsonl"), "subagent")
	old := time.Now().Add(-20 * 24 * time.Hour)
	if err := os.Chtimes(f.transcript, old, old); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) put(t *testing.T, at time.Time) Entry {
	t.Helper()
	e, err := f.store.Put(Entry{SessionID: session, Reason: "test", ClaudeDir: f.claude, TrashedAt: at},
		[]string{f.transcript, f.companion})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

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
	if err != nil || string(got) != want {
		t.Fatalf("%s: got %q, %v; want %q", path, got, err, want)
	}
}

func wantMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s still exists (%v)", path, err)
	}
}

func TestPutRestoreRoundTrip(t *testing.T) {
	f := newFixture(t)
	e := f.put(t, time.Now())
	wantMissing(t, f.transcript)
	wantMissing(t, f.companion)
	entries, errs := f.store.List()
	if len(entries) != 1 || len(errs) != 0 || entries[0].ID != e.ID {
		t.Fatalf("got %+v, %v", entries, errs)
	}

	if err := f.store.Restore(e.ID); err != nil {
		t.Fatal(err)
	}
	wantContent(t, f.transcript, "transcript")
	wantContent(t, filepath.Join(f.companion, "subagents", "a.jsonl"), "subagent")
	info, err := os.Stat(f.transcript)
	if err != nil || time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("mtime was not refreshed: %v, %v", info.ModTime(), err)
	}
	if entries, _ := f.store.List(); len(entries) != 0 {
		t.Fatalf("entry is still listed: %+v", entries)
	}
}

func TestPutUndoesOnError(t *testing.T) {
	f := newFixture(t)
	missing := filepath.Join(f.claude, "file-history", session)
	_, err := f.store.Put(Entry{ClaudeDir: f.claude, TrashedAt: time.Now()}, []string{f.transcript, missing})
	if err == nil {
		t.Fatal("expected an error")
	}
	wantContent(t, f.transcript, "transcript")
	if left, _ := os.ReadDir(f.store.Root); len(left) != 0 {
		t.Fatalf("entry left behind: %v", left)
	}
}

func TestPutRejectsProtectedPath(t *testing.T) {
	f := newFixture(t)
	settings := filepath.Join(f.claude, "settings.json")
	write(t, settings, "{}")
	if _, err := f.store.Put(Entry{ClaudeDir: f.claude, TrashedAt: time.Now()}, []string{settings}); err == nil {
		t.Fatal("settings.json was accepted")
	}
	wantContent(t, settings, "{}")
}

func TestRestoreRefusesOverwrite(t *testing.T) {
	f := newFixture(t)
	e := f.put(t, time.Now())
	write(t, f.transcript, "newer")
	if err := f.store.Restore(e.ID); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v, want ErrExist", err)
	}
	wantContent(t, f.transcript, "newer")
	wantMissing(t, f.companion)
	wantContent(t, f.store.stored(e.ID, e.Items[0]), "transcript")
}

func TestRestoreAfterInterruptedPut(t *testing.T) {
	f := newFixture(t)
	e := f.put(t, time.Now())
	// Put the state back to where only the first item had moved.
	if err := os.Rename(f.store.stored(e.ID, e.Items[1]), f.companion); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Restore(e.ID); err != nil {
		t.Fatal(err)
	}
	wantContent(t, f.transcript, "transcript")
	wantContent(t, filepath.Join(f.companion, "subagents", "a.jsonl"), "subagent")
}

func TestRestoreRejectsForeignPath(t *testing.T) {
	for _, target := range []string{"settings.json", "../outside.jsonl"} {
		f := newFixture(t)
		e := f.put(t, time.Now())
		e.Items[0].Original = filepath.Join(f.claude, filepath.FromSlash(target))
		if err := f.store.writeManifest(e); err != nil {
			t.Fatal(err)
		}
		if err := f.store.Restore(e.ID); err == nil {
			t.Errorf("%s was accepted", target)
		}
		wantMissing(t, e.Items[0].Original)
		wantContent(t, f.store.stored(e.ID, e.Items[0]), "transcript")
	}
}

func TestPurgeOlder(t *testing.T) {
	now := time.Now()
	day := 24 * time.Hour
	f := newFixture(t)
	put := func(at time.Time) string {
		write(t, f.transcript, "transcript")
		write(t, filepath.Join(f.companion, "a"), "a")
		return f.put(t, at).ID
	}
	expired, recent, future, broken := put(now.Add(-8*day)), put(now.Add(-6*day)), put(now.Add(day)), put(now.Add(-9*day))
	write(t, filepath.Join(f.store.Root, broken, manifestName), "{")

	purged, err := f.store.PurgeOlder(7*day, now)
	if err != nil || purged != 1 {
		t.Fatalf("got %d, %v", purged, err)
	}
	wantMissing(t, filepath.Join(f.store.Root, expired))
	for _, id := range []string{recent, future, broken} {
		if _, err := os.Stat(filepath.Join(f.store.Root, id, filesDir, "0")); err != nil {
			t.Errorf("%s was damaged: %v", id, err)
		}
	}
	entries, errs := f.store.List()
	if len(entries) != 2 || len(errs) != 1 || !strings.Contains(errs[0].Error(), broken) {
		t.Fatalf("got %d entries, errors %v", len(entries), errs)
	}
}

func TestPurgeReadOnlyDirectory(t *testing.T) {
	f := newFixture(t)
	if err := os.Chmod(filepath.Join(f.companion, "subagents"), 0o500); err != nil {
		t.Fatal(err)
	}
	e := f.put(t, time.Now().Add(-8*24*time.Hour))
	if n, err := f.store.PurgeOlder(7*24*time.Hour, time.Now()); err != nil || n != 1 {
		t.Fatalf("got %d, %v", n, err)
	}
	wantMissing(t, filepath.Join(f.store.Root, e.ID))
}

func TestRestoreReportsLostFiles(t *testing.T) {
	f := newFixture(t)
	e := f.put(t, time.Now())
	if err := os.Remove(f.store.stored(e.ID, e.Items[0])); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Restore(e.ID); err == nil || !strings.Contains(err.Error(), f.transcript) {
		t.Fatalf("got %v", err)
	}
	wantContent(t, filepath.Join(f.companion, "subagents", "a.jsonl"), "subagent")
}

func TestDeleteRejectsTraversal(t *testing.T) {
	f := newFixture(t)
	e := f.put(t, time.Now())
	for _, id := range []string{"../x", "", "a/b", ".", e.ID + "/files"} {
		if err := f.store.Delete(id); err == nil {
			t.Errorf("%q was accepted", id)
		}
	}
	if err := f.store.Delete(e.ID); err != nil {
		t.Fatal(err)
	}
	wantMissing(t, filepath.Join(f.store.Root, e.ID))
}
