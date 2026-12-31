package settings

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestCommandWindowsShells runs the generated command the two ways Claude Code
// can, with the JSON on standard input.
func TestCommandWindowsShells(t *testing.T) {
	bash := filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
	if _, err := os.Stat(bash); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip("Git Bash is not installed")
	}
	for _, dir := range []string{"plain", "Nguyễn", "with space & it's"} {
		exe := filepath.Join(t.TempDir(), dir, "claudemate.exe")
		out, err := exec.Command("go", "build", "-o", exe, "github.com/QuantumStask/ClaudeMate/cmd/claudemate").CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		command, err := Command(exe, filepath.Dir(exe), "windows")
		if err != nil {
			t.Fatal(err)
		}
		powershell := exec.Command("powershell")
		// PowerShell reads its raw command line, so skip Go's quoting.
		powershell.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `powershell -NoProfile -Command "` + strings.ReplaceAll(command, `"`, `\"`) + `"`,
		}
		for name, cmd := range map[string]*exec.Cmd{
			"bash":       exec.Command(bash, "-c", command),
			"powershell": powershell,
		} {
			t.Run(dir+"/"+name, func(t *testing.T) {
				cmd.Stdin = strings.NewReader(`{"model":{"display_name":"Opus"}}`)
				out, err := cmd.CombinedOutput()
				if err != nil || !strings.Contains(string(out), "Opus") {
					t.Errorf("%s\ngot %q, %v", command, out, err)
				}
			})
		}
	}
}
