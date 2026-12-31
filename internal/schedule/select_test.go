package schedule

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// fakeLinux answers for systemctl and crontab. Cron starts with a leftover job.
func fakeLinux(t *testing.T, systemdUp bool, cronReply string) (systemd, cron, *fakeRunner) {
	t.Helper()
	f := &fakeRunner{}
	table := cron{marker: cronMarker}.line(testJob()) + "\n"
	f.reply = func(command string) (string, string, error) {
		switch {
		case strings.HasPrefix(command, "systemctl") && !systemdUp:
			return "", "Failed to connect to bus", exitCode(1)
		case command == "crontab -l" && cronReply != "":
			return "", cronReply, exitCode(1)
		case command == "crontab -l" && table == "":
			return "", "no crontab for user", exitCode(1)
		case command == "crontab -l":
			return table, "", nil
		case command == "crontab -r":
			table = ""
		}
		return "", "", nil
	}
	return systemd{run: f.run, unit: "test", dir: t.TempDir()}, cron{run: f.run, marker: cronMarker}, f
}

func TestLinuxMovesFromCronToSystemd(t *testing.T) {
	timer, table, f := fakeLinux(t, true, "")
	s, err := chooseLinux(timer, table, true)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := s.Status(); err != nil || !status.Installed {
		t.Fatalf("leftover cron job is not reported: %+v, %v", status, err)
	}
	if err := s.Install(testJob()); err != nil {
		t.Fatal(err)
	}
	if !timer.installed() || f.count("crontab -r") != 1 {
		t.Fatalf("got %q", f.calls)
	}
	if err := s.Remove(); err != nil || timer.installed() {
		t.Fatalf("got %v", err)
	}
}

func TestLinuxWithoutCronPermission(t *testing.T) {
	for _, reply := range []string{
		"You (bob) are not allowed to use this program (crontab)",
		"You (bob) are not allowed to access to (crontab) because of pam configuration.",
	} {
		timer, table, _ := fakeLinux(t, true, reply)
		s, err := chooseLinux(timer, table, true)
		if err != nil {
			t.Fatal(err)
		}
		checkInstallTwice(t, s, testJob())
	}
}

func TestLinuxCronErrorStopsInstall(t *testing.T) {
	timer, table, _ := fakeLinux(t, true, "disk failure")
	s, err := chooseLinux(timer, table, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Install(testJob()); err == nil || timer.installed() {
		t.Fatalf("got %v", err)
	}
}

func TestLinuxStrandedTimer(t *testing.T) {
	timer, table, f := fakeLinux(t, false, "")
	if err := os.WriteFile(timer.path(".timer"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := chooseLinux(timer, table, true)
	if err != nil {
		t.Fatal(err)
	}
	_, statusErr := s.Status()
	for _, err := range []error{s.Install(testJob()), s.Remove(), statusErr} {
		if !errors.Is(err, errStranded) {
			t.Errorf("got %v", err)
		}
	}
	if f.count("crontab") != 0 {
		t.Errorf("cron was used: %q", f.calls)
	}
}

func TestLinuxFallback(t *testing.T) {
	timer, table, _ := fakeLinux(t, false, "")
	if s, err := chooseLinux(timer, table, true); err != nil {
		t.Fatal(err)
	} else if _, ok := s.(cron); !ok {
		t.Errorf("got %T, want cron", s)
	}
	if _, err := chooseLinux(timer, table, false); !errors.Is(err, ErrUnsupported) {
		t.Errorf("got %v", err)
	}
}
