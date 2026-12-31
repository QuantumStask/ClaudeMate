package settings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const command = "'/opt/my app/claudemate' statusline"

// original has unusual key order, spacing, and characters that must survive.
const original = "{\n    \"zeta\": 1,\n\t\"statusLine\" : { \"command\":\"old & <b>\",  \"type\":\"command\" },\n" +
	"  \"env\": {\"statusLine\": \"nested\", \"A\": \"\\u00e9\"},\n  \"alpha\": [1,  2]\n}\n"

const oldValue = `{ "command":"old & <b>",  "type":"command" }`

func setup(t *testing.T, data string) (path, home string) {
	t.Helper()
	dir := t.TempDir()
	path, home = filepath.Join(dir, "settings.json"), filepath.Join(dir, "home")
	if data != "" {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path, home
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func apply(t *testing.T, path, home, command string) {
	t.Helper()
	if err := ApplyStatusline(path, home, command); err != nil {
		t.Fatal(err)
	}
	if ok, err := StatuslineApplied(path, home); !ok || err != nil {
		t.Fatalf("not reported as applied: %v", err)
	}
}

func TestApplyChangesOnlyStatusline(t *testing.T) {
	path, home := setup(t, original)
	apply(t, path, home, command)
	before, after, _ := strings.Cut(original, oldValue)
	got := read(t, path)
	if !strings.HasPrefix(got, before) || !strings.HasSuffix(got, after) {
		t.Fatalf("other settings changed:\n%s", got)
	}
	value := strings.TrimSuffix(strings.TrimPrefix(got, before), after)
	want := "{\n    \"type\": \"command\",\n    \"command\": \"'/opt/my app/claudemate' statusline\",\n    \"padding\": 0\n  }"
	if value != want {
		t.Fatalf("got %s\nwant %s", value, want)
	}
}

func TestApplyTwiceThenRemove(t *testing.T) {
	path, home := setup(t, original)
	apply(t, path, home, command)
	apply(t, path, home, "/new/claudemate statusline")
	if err := RemoveStatusline(path, home); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); got != original {
		t.Fatalf("got:\n%s\nwant:\n%s", got, original)
	}
	if err := RemoveStatusline(path, home); !errors.Is(err, ErrNotApplied) {
		t.Fatalf("second remove: got %v", err)
	}
}

func TestApplyWithoutPreviousValue(t *testing.T) {
	for data, applied := range map[string]string{
		"{\n  \"a\": 1\n}\n": "{\n  \"a\": 1,\n  \"statusLine\": {",
		"{}":                 "{\n  \"statusLine\": {",
	} {
		path, home := setup(t, data)
		apply(t, path, home, command)
		if got := read(t, path); !strings.HasPrefix(got, applied) {
			t.Errorf("got:\n%s\nwant prefix:\n%s", got, applied)
		}
		if err := RemoveStatusline(path, home); err != nil {
			t.Fatal(err)
		}
		got := read(t, path)
		if strings.Contains(got, key) || strings.Contains(data, `"a": 1`) != strings.Contains(got, `"a": 1`) {
			t.Errorf("after remove:\n%s", got)
		}
	}
}

func TestApplyInvalidJSON(t *testing.T) {
	for _, data := range []string{"{", "[]", "null", "{} // note", `{"statusLine":{},"statusLine":{}}`} {
		path, home := setup(t, data)
		if err := ApplyStatusline(path, home, command); err == nil {
			t.Errorf("%s was accepted", data)
		}
		if got := read(t, path); got != data {
			t.Errorf("%s became %s", data, got)
		}
	}
}

func TestApplyMissingFile(t *testing.T) {
	path, home := setup(t, "")
	if ok, err := StatuslineApplied(path, home); ok || err != nil {
		t.Fatalf("got %v, %v", ok, err)
	}
	apply(t, path, home, command)
	if got := read(t, path); !strings.HasPrefix(got, "{\n  \"statusLine\": {") {
		t.Fatalf("got %s", got)
	}
}

func TestRemoveAfterExternalChange(t *testing.T) {
	path, home := setup(t, original)
	apply(t, path, home, command)
	changed := strings.Replace(read(t, path), "claudemate' statusline", "other", 1)
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveStatusline(path, home); !errors.Is(err, ErrNotApplied) {
		t.Fatalf("got %v", err)
	}
	if got := read(t, path); got != changed {
		t.Fatalf("file was changed:\n%s", got)
	}
	// Applying again keeps the user's newer value as the one to restore.
	apply(t, path, home, command)
	if err := RemoveStatusline(path, home); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); got != changed {
		t.Fatalf("got:\n%s\nwant:\n%s", got, changed)
	}
}

func TestRemoveAfterLostBackup(t *testing.T) {
	path, home := setup(t, "{\n  \"a\": 1\n}\n")
	apply(t, path, home, command)
	if err := os.Remove(recordsPath(home)); err != nil {
		t.Fatal(err)
	}
	apply(t, path, home, command)
	if err := RemoveStatusline(path, home); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Contains(got, key) {
		t.Fatalf("got:\n%s", got)
	}
}

func TestBrokenBackupStopsApply(t *testing.T) {
	path, home := setup(t, original)
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordsPath(home), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ApplyStatusline(path, home, command); err == nil || read(t, path) != original {
		t.Fatalf("got %v", err)
	}
}
