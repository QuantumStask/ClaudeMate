package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	// A test that forgets the directory flags must not reach the user's data.
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CLAUDEMATE_HOME", t.TempDir())
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestRunVersion(t *testing.T) {
	code, out, _ := runCLI(t, "", "--version")
	if code != 0 || out != "claudemate dev\n" {
		t.Fatalf("got code %d, stdout %q", code, out)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	code, _, errOut := runCLI(t, "", "nope")
	if code != 2 || !strings.Contains(errOut, `unknown command "nope"`) {
		t.Fatalf("got code %d, stderr %q", code, errOut)
	}
}

func TestRunWithoutTerminal(t *testing.T) {
	code, _, errOut := runCLI(t, "")
	if code != 2 || errOut != usage {
		t.Fatalf("got code %d, stderr %q", code, errOut)
	}
}

func TestInterfaceRefusesBrokenConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CLAUDEMATE_HOME", home)
	path := filepath.Join(home, "config.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := openInterface(); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("got %v", err)
	}
}
