package settings

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCommandUnix(t *testing.T) {
	for exe, want := range map[string]string{
		"/usr/local/bin/claudemate":    "/usr/local/bin/claudemate statusline",
		"/opt/my app/it's/claudemate":  `'/opt/my app/it'\''s/claudemate' statusline`,
		"/home/Nguyễn/claudemate":      "/home/Nguyễn/claudemate statusline",
		"/opt/$(touch x)/`claudemate`": "'/opt/$(touch x)/`claudemate`' statusline",
	} {
		if got, err := Command(exe, "", "linux"); err != nil || got != want {
			t.Errorf("%s: got %s, %v; want %s", exe, got, err, want)
		}
	}
	if _, err := Command("/a\nb", "", "linux"); err == nil {
		t.Error("a newline was accepted")
	}
}

func TestCommandUnixRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	exe := filepath.Join(t.TempDir(), "it's $HOME & co", "claudemate")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho \"got $*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	command, err := Command(exe, "/my data/home", runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("sh", "-c", command).CombinedOutput(); err != nil || string(out) != "got statusline --home /my data/home\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestCommandWindows(t *testing.T) {
	for exe, want := range map[string]string{
		`C:\Tools\claudemate.exe`:         "C:/Tools/claudemate.exe statusline",
		`C:\Users\Nguyễn\claudemate.exe`:  "C:/Users/Nguyễn/claudemate.exe statusline",
		`C:\My Tools\claudemate.exe`:      `powershell -NoProfile -Command "& 'C:/My Tools/claudemate.exe' statusline"`,
		`C:\It's (x86)&co\claudemate.exe`: `powershell -NoProfile -Command "& 'C:/It''s (x86)&co/claudemate.exe' statusline"`,
	} {
		if got, err := Command(exe, "", "windows"); err != nil || got != want {
			t.Errorf("%s: got %s, %v; want %s", exe, got, err, want)
		}
	}
	for _, exe := range []string{`C:\$x\claudemate.exe`, "C:\\a`b\\claudemate.exe", `C:\a"b\claudemate.exe`,
		`C:\a’; calc; ’\claudemate.exe`, `C:\‘\claudemate.exe`, `C:\‚\claudemate.exe`, `C:\‛\claudemate.exe`,
		`C:\“\claudemate.exe`, `C:\”\claudemate.exe`, `C:\„\claudemate.exe`,
	} {
		if got, err := Command(exe, "", "windows"); err == nil {
			t.Errorf("%s was accepted: %s", exe, got)
		}
	}
}

func TestCommandHome(t *testing.T) {
	for _, tt := range []struct{ exe, home, goos, want string }{
		{"/bin/claudemate", "/data", "linux", "/bin/claudemate statusline --home /data"},
		{"/bin/claudemate", "/my data", "linux", "'/bin/claudemate' statusline --home '/my data'"},
		{`C:\claudemate.exe`, `D:\data`, "windows", "C:/claudemate.exe statusline --home D:/data"},
		{
			`C:\claudemate.exe`, `D:\my data`, "windows",
			`powershell -NoProfile -Command "& 'C:/claudemate.exe' statusline --home 'D:/my data'"`,
		},
	} {
		if got, err := Command(tt.exe, tt.home, tt.goos); err != nil || got != tt.want {
			t.Errorf("got %s, %v; want %s", got, err, tt.want)
		}
	}
	if _, err := Command(`C:\claudemate.exe`, `D:\’; calc; ’`, "windows"); err == nil {
		t.Error("a quote in the home directory was accepted")
	}
}
