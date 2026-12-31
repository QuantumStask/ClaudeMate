package cleanup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
)

const day = 24 * time.Hour

const talk = `{"type":"user","cwd":"/work","message":{"content":"hi"}}` + "\n"

func sessionN(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func newDir(t *testing.T) claudedir.Dir {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return claudedir.Dir{Root: root}
}

// add writes a file below d with a modification time that is age ago, also for
// the directories above it, which count as changes too.
func add(t *testing.T, d claudedir.Dir, rel, data string, now time.Time, age time.Duration) string {
	t.Helper()
	path := filepath.Join(d.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	for p := path; p != d.Root; p = filepath.Dir(p) {
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func transcript(n int) string { return "projects/-p/" + sessionN(n) + ".jsonl" }

func TestScanSessionWithRelated(t *testing.T) {
	d, now := newDir(t), time.Now()
	id := sessionN(1)
	main := add(t, d, transcript(1), talk, now, 20*day)
	add(t, d, "projects/-p/"+id+"/subagents/a.jsonl", "12345", now, 3*day)
	add(t, d, "file-history/"+id+"/x", "123", now, 20*day)
	add(t, d, "projects/-p/memory/MEMORY.md", "m", now, 20*day)

	sessions, err := scanSessions(d)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("got %+v, %v", sessions, err)
	}
	s := sessions[0]
	want := []string{strings.TrimSuffix(main, ".jsonl"), filepath.Join(d.Root, "file-history", id)}
	if !reflect.DeepEqual(s.Related, want) {
		t.Errorf("related: got %v, want %v", s.Related, want)
	}
	if s.Size != int64(len(talk)+8) || s.CWD != "/work" || s.Empty {
		t.Errorf("got %+v", s)
	}
	if age := now.Sub(s.Modified); age < 3*day-time.Minute || age > 3*day+time.Minute {
		t.Errorf("age is %v, want 3 days", age)
	}
}

func TestSessionInTwoProjectsKeepsSharedHistory(t *testing.T) {
	d, now := newDir(t), time.Now()
	id := sessionN(1)
	add(t, d, "projects/-a/"+id+".jsonl", talk, now, day)
	add(t, d, "projects/-b/"+id+".jsonl", talk, now, day)
	add(t, d, "file-history/"+id+"/x", "123", now, day)
	sessions, err := scanSessions(d)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("got %+v, %v", sessions, err)
	}
	for _, s := range sessions {
		if len(s.Related) != 0 {
			t.Errorf("shared history was claimed: %v", s.Related)
		}
	}
}

func TestHistoryIsKeptWhenProjectsAreUnknown(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs symlinks and a directory the current user cannot read")
	}
	id, now := sessionN(1), time.Now()
	for name, hide := range map[string]func(other string) error{
		"linked project": func(other string) error {
			target := filepath.Join(t.TempDir(), "p")
			return errors.Join(os.Rename(other, target), os.Symlink(target, other))
		},
		"unreadable project": func(other string) error { return os.Chmod(other, 0) },
		"linked transcript": func(other string) error {
			target := filepath.Join(t.TempDir(), "t")
			path := filepath.Join(other, id+".jsonl")
			return errors.Join(os.Rename(path, target), os.Symlink(target, path))
		},
	} {
		d := newDir(t)
		add(t, d, "projects/-a/"+id+".jsonl", talk, now, day)
		other := filepath.Dir(add(t, d, "projects/-b/"+id+".jsonl", talk, now, day))
		add(t, d, "file-history/"+id+"/x", "123", now, day)
		if err := hide(other); err != nil {
			t.Fatal(err)
		}
		sessions, err := scanSessions(d)
		if err != nil || len(sessions) != 1 || len(sessions[0].Related) != 0 {
			t.Errorf("%s: got %+v, %v", name, sessions, err)
		}
		os.Chmod(other, 0o700)
	}
}

func TestEmptySession(t *testing.T) {
	tests := map[string]struct {
		data string
		want bool
	}{
		"no bytes":       {"", true},
		"only metadata":  {`{"type":"mode"}` + "\n" + `{"type":"user","isMeta":true,"message":{"content":"x"}}`, true},
		"tool result":    {`{"type":"user","message":{"content":[{"type":"tool_result"}]}}`, true},
		"assistant":      {`{"type":"assistant","message":{"content":[]}}`, false},
		"user string":    {talk, false},
		"user text":      {`{"type":"user","message":{"content":[{"type":"text"}]}}`, false},
		"user image":     {`{"type":"user","message":{"content":[{"type":"image"}]}}`, false},
		"unknown shape":  {`{"type":"user","message":{"content":{"a":1}}}`, false},
		"null content":   {`{"type":"user","message":{"content":null}}`, false},
		"malformed line": {`{"type":"mode"}` + "\n" + `{"type":`, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			d := newDir(t)
			path := add(t, d, transcript(1), tt.data, time.Now(), day)
			if _, empty, err := inspect(path); err != nil || empty != tt.want {
				t.Errorf("got empty %v, %v; want %v", empty, err, tt.want)
			}
		})
	}
}

func TestLongLine(t *testing.T) {
	d := newDir(t)
	long := `{"type":"mode","cwd":"/work","x":"` + strings.Repeat("a", 20<<20) + `"}` + "\n"
	later := `{"type":"assistant","cwd":"/later"}`
	path := add(t, d, transcript(1), long+later, time.Now(), day)
	if cwd, empty, err := inspect(path); cwd != "/work" || empty || err != nil {
		t.Errorf("got %q, %v, %v; want the first directory", cwd, empty, err)
	}
}

func TestScanSkipsUnreadableTranscript(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a file the current user cannot read")
	}
	d := newDir(t)
	path := add(t, d, transcript(1), talk, time.Now(), 20*day)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if sessions, err := scanSessions(d); err != nil || len(sessions) != 0 {
		t.Fatalf("got %+v, %v", sessions, err)
	}
}

func TestScanSkipsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra rights on Windows")
	}
	now := time.Now()
	link := func(target, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	d, outside := newDir(t), newDir(t)
	target := add(t, outside, transcript(1), talk, now, 20*day)
	add(t, d, transcript(2), talk, now, 20*day)
	projects := filepath.Join(d.Root, "projects")
	link(target, filepath.Join(projects, "-p", sessionN(1)+".jsonl"))
	link(filepath.Dir(target), filepath.Join(projects, "-linked"))
	link(filepath.Dir(target), filepath.Join(projects, "-p", sessionN(2)))
	link(filepath.Dir(target), filepath.Join(d.Root, "file-history", sessionN(2)))
	sessions, err := scanSessions(d)
	if err != nil || len(sessions) != 1 || sessions[0].ID != sessionN(2) || len(sessions[0].Related) != 0 {
		t.Fatalf("got %+v, %v; want only session 2 without related files", sessions, err)
	}

	d = newDir(t)
	link(filepath.Join(outside.Root, "projects"), filepath.Join(d.Root, "projects"))
	if sessions, err := scanSessions(d); err != nil || len(sessions) != 0 {
		t.Fatalf("through a linked projects directory: got %+v, %v", sessions, err)
	}
}
