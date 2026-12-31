package schedule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemdUnits(t *testing.T) {
	j := testJob()
	j.Exe = `/opt/my app/100%/$HOME/a"b\c/claudemate`
	j.ClaudeDir, j.Home = "/home/$USER/.claude", "/home/u"
	service, timer := systemdUnits(j)
	want := `ExecStart="/opt/my app/100%%/$HOME/a\"b\\c/claudemate" "clean" "--claude-dir" "/home/$$USER/.claude" "--home" "/home/u"` + "\n"
	if !strings.Contains(service, want) {
		t.Errorf("got:\n%s\nwant line %s", service, want)
	}
	for _, line := range []string{"OnCalendar=*-*-* 12:05:00\n", "Persistent=true\n"} {
		if !strings.Contains(timer, line) {
			t.Errorf("timer lacks %q:\n%s", line, timer)
		}
	}
	if got := systemdUnquoteFirst(strings.TrimPrefix(want, "ExecStart=")); got != j.Exe {
		t.Errorf("read back %q, want %q", got, j.Exe)
	}
	j.When.Weekly = true
	if _, timer := systemdUnits(j); !strings.Contains(timer, "OnCalendar=Sun *-*-* 12:05:00\n") {
		t.Errorf("weekly timer:\n%s", timer)
	}
}

func TestSystemdInstallTwice(t *testing.T) {
	f := &fakeRunner{}
	s := systemd{run: f.run, unit: "test", dir: filepath.Join(t.TempDir(), "systemd", "user")}
	checkInstallTwice(t, s, testJob())
	if entries, _ := os.ReadDir(s.dir); len(entries) != 0 {
		t.Errorf("files left behind: %v", entries)
	}
	if f.count("systemctl --user restart test.timer") != 2 || f.count("systemctl --user disable --now test.timer") != 1 {
		t.Errorf("got %q", f.calls)
	}
}
