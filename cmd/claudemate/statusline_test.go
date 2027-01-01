package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestStatuslineAlwaysExitsZero(t *testing.T) {
	t.Setenv("COLUMNS", "nonsense")
	for _, stdin := range []string{"", "{}", "{", "null", `{"model":7}`} {
		if code, out, _ := runCLI(t, stdin, "statusline"); code != 0 || out != "" {
			t.Errorf("%q: got code %d, stdout %q", stdin, code, out)
		}
	}
	if code, _, _ := runCLI(t, "", "statusline", "--nope"); code != 0 {
		t.Errorf("unknown flag: got code %d", code)
	}
}

func TestStatuslineBrokenConfig(t *testing.T) {
	t.Setenv("COLUMNS", "")
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	input := `{"model":{"display_name":"Opus"},"context_window":{"used_percentage":5},"pr":{"number":7}}`
	code, out, errOut := runCLI(t, input, "statusline", "--home", home)
	if code != 0 || ansi.Strip(out) != "◆ Opus │ ◔ ctx █░░░░░░░░░ 5% │ ⇄ PR #7\n" || !strings.Contains(errOut, "config.json") {
		t.Fatalf("got code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestStatuslineEnvironment(t *testing.T) {
	t.Setenv("COLUMNS", "9")
	t.Setenv("NO_COLOR", "1")
	if _, out, _ := runCLI(t, `{"model":{"display_name":"Long name"}}`, "statusline"); out != "◆ Lo…\n" {
		t.Errorf("got %q", out)
	}
}
