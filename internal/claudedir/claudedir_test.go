package claudedir

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

const id = "5583d24f-ef72-4135-a0d8-18e2202f2c61"

func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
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

func TestResolveOrder(t *testing.T) {
	override, env, home := realTemp(t), realTemp(t), realTemp(t)
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	check := func(arg, want string) {
		t.Helper()
		d, err := Resolve(arg)
		if err != nil || d.Root != want {
			t.Fatalf("got %q, %v; want %q", d.Root, err, want)
		}
	}
	t.Setenv("CLAUDE_CONFIG_DIR", env)
	check(override, override)
	check("", env)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	check("", filepath.Join(home, ".claude"))
	if _, err := Resolve(filepath.Join(home, "missing")); err == nil {
		t.Fatal("missing directory was accepted")
	}
}

func TestCleanable(t *testing.T) {
	d := Dir{Root: realTemp(t)}
	tests := []struct {
		path string
		want bool
	}{
		{"projects/-p/" + id + ".jsonl", true},
		{"projects/-p/" + id, true},
		{"file-history/" + id, true},
		{"debug/a.txt", true},
		{"shell-snapshots/a.sh", true},
		{"paste-cache/a", true},
		{"projects/-p/memory", false},
		{"projects/-p/notes.jsonl", false},
		{"projects/-p", false},
		{"projects/-p/" + id + "/subagents", false},
		{"projects", false},
		{"debug", false},
		{"debug/a/b", false},
		{"file-history/notes", false},
		{"settings.json", false},
		{"sessions/1.json", false},
		{"plugins/x", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := d.Cleanable(filepath.Join(d.Root, filepath.FromSlash(tt.path))); got != tt.want {
			t.Errorf("%q: got %v, want %v", tt.path, got, tt.want)
		}
	}
	sep := string(filepath.Separator)
	for _, path := range []string{
		d.Root + sep + "projects" + sep + ".." + sep + "settings.json",
		filepath.Join(filepath.Dir(d.Root), "debug", "a"),
		filepath.Join("debug", "a"),
	} {
		if d.Cleanable(path) {
			t.Errorf("%q was accepted", path)
		}
	}
}

func TestCleanableRefusesDirectoryInPlaceOfFile(t *testing.T) {
	d := Dir{Root: realTemp(t)}
	for _, rel := range []string{"debug/sub", "projects/-p/" + id + ".jsonl"} {
		path := filepath.Join(d.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if d.Cleanable(path) {
			t.Errorf("directory %q was accepted", rel)
		}
	}
}

func TestResolveFollowsSymlinkAndRelativePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra rights on Windows")
	}
	base := realTemp(t)
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(base)
	for _, arg := range []string{"real", "link", filepath.Join(base, "link")} {
		if d, err := Resolve(arg); err != nil || d.Root != real {
			t.Errorf("%s: got %q, %v", arg, d.Root, err)
		}
	}
}

func TestLiveRefusesDanglingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra rights on Windows")
	}
	for _, rel := range []string{"sessions", "sessions/1.json"} {
		d := Dir{Root: realTemp(t)}
		link := filepath.Join(d.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(d.Root, "missing"), link); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Live(); err == nil {
			t.Errorf("dangling %s was treated as no session", rel)
		}
	}
}

func TestCleanableRefusesSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra rights on Windows")
	}
	d, outside := Dir{Root: realTemp(t)}, realTemp(t)
	if err := os.Symlink(outside, filepath.Join(d.Root, "debug")); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(d.Root, "projects", "-p")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(project, id+".jsonl")
	if err := os.Symlink(filepath.Join(outside, "x"), link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(d.Root, "debug", "a"), link} {
		if d.Cleanable(path) {
			t.Errorf("%q was accepted", path)
		}
	}
}

func TestLive(t *testing.T) {
	d := Dir{Root: realTemp(t)}
	live, err := d.Live()
	if err != nil || len(live.IDs) != 0 || !live.OldestStart.IsZero() {
		t.Fatalf("no sessions directory: got %+v, %v", live, err)
	}

	sessions := filepath.Join(d.Root, "sessions")
	write(t, filepath.Join(sessions, "1.json"), `{"sessionId":"a","startedAt":2000}`)
	write(t, filepath.Join(sessions, "2.json"), `{"sessionId":"b","startedAt":1000}`)
	write(t, filepath.Join(sessions, "2.secret.key"), `not json`)
	live, err = d.Live()
	if err != nil {
		t.Fatal(err)
	}
	if len(live.IDs) != 2 || !live.IDs["a"] || !live.IDs["b"] || !live.OldestStart.Equal(time.UnixMilli(1000)) {
		t.Fatalf("got %+v", live)
	}

	for _, broken := range []string{`{`, `{"startedAt":1}`, `{"sessionId":"c"}`} {
		write(t, filepath.Join(sessions, "3.json"), broken)
		if _, err := d.Live(); err == nil {
			t.Errorf("%s was accepted", broken)
		}
	}
}
