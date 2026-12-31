package schedule

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/config"
)

// fakeRunner records commands. reply decides the result of each one.
type fakeRunner struct {
	calls []string
	stdin []string
	reply func(command string) (stdout, stderr string, err error)
}

func (f *fakeRunner) run(stdin, name string, args ...string) (string, string, error) {
	command := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, command)
	f.stdin = append(f.stdin, stdin)
	if f.reply == nil {
		return "", "", nil
	}
	return f.reply(command)
}

func (f *fakeRunner) count(prefix string) (n int) {
	for _, call := range f.calls {
		if strings.HasPrefix(call, prefix) {
			n++
		}
	}
	return n
}

// exitCode is the error of a program that ended with this code.
type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }
func (c exitCode) ExitCode() int { return int(c) }

// errKilled is what a command that hit the timeout returns.
var errKilled = errors.New("signal: killed")

// testJob has awkward characters in every path.
func testJob() Job {
	root := "/opt"
	if runtime.GOOS == "windows" {
		root = `C:\opt`
	}
	return Job{
		Exe:       filepath.Join(root, "my app", "R&D 100%", "claudemate"),
		ClaudeDir: filepath.Join(root, "it's", "$HOME", ".claude"),
		Home:      filepath.Join(root, "home", ".claudemate"),
		When:      config.Schedule{Enabled: true, Hour: 12, Minute: 5},
	}
}

func TestNext(t *testing.T) {
	loc := time.FixedZone("test", 7*3600)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, loc) }
	daily := config.Schedule{Hour: 12}
	sunday := config.Schedule{Weekly: true, Weekday: 0, Hour: 12} // 27 December 2026 is a Sunday
	tests := []struct {
		when      config.Schedule
		now, want time.Time
	}{
		{daily, at(29, 11, 59), at(29, 12, 0)},
		{daily, at(29, 12, 0), at(30, 12, 0)},
		{daily, at(31, 13, 0), time.Date(2027, 1, 1, 12, 0, 0, 0, loc)},
		{sunday, at(27, 11, 0), at(27, 12, 0)},
		{sunday, at(27, 13, 0), time.Date(2027, 1, 3, 12, 0, 0, 0, loc)},
		{sunday, at(22, 13, 0), at(27, 12, 0)},
	}
	for _, tt := range tests {
		if got := Next(tt.when, tt.now); !got.Equal(tt.want) {
			t.Errorf("Next(%+v, %v) = %v, want %v", tt.when, tt.now, got, tt.want)
		}
	}
}

func TestNextSkipsMissingTime(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip(err)
	}
	// Clocks jump from 24:00 to 01:00 here, so 00:30 does not exist.
	now := time.Date(2026, 9, 5, 23, 45, 0, 0, loc)
	if got := Next(config.Schedule{Minute: 30}, now); !got.After(now) {
		t.Errorf("got %v, not after %v", got, now)
	}
}

func TestValidateExe(t *testing.T) {
	err := ValidateExe(filepath.Join(os.TempDir(), "go-build1", "claudemate"))
	if err == nil || !strings.Contains(err.Error(), "install claudemate to a permanent location first") {
		t.Fatalf("got %v", err)
	}
	if err := ValidateExe(testJob().Exe); err != nil {
		t.Fatalf("got %v for a permanent path", err)
	}
}

func TestJobRejectsBadPaths(t *testing.T) {
	for _, bad := range []string{"relative/claudemate", testJob().Exe + "\n* * * * * evil"} {
		j := testJob()
		j.Exe = bad
		if err := j.validate(); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// checkInstallTwice runs the life cycle every backend must support.
func checkInstallTwice(t *testing.T, s Scheduler, j Job) {
	t.Helper()
	want := func(installed bool) {
		t.Helper()
		status, err := s.Status()
		if err != nil || status.Installed != installed {
			t.Fatalf("got %+v, %v; want installed %v", status, err, installed)
		}
		if installed && status.Exe != j.Exe {
			t.Fatalf("got program %q, want %q", status.Exe, j.Exe)
		}
	}
	want(false)
	for range 2 {
		if err := s.Install(j); err != nil {
			t.Fatal(err)
		}
		want(true)
	}
	for range 2 {
		if err := s.Remove(); err != nil {
			t.Fatal(err)
		}
		want(false)
	}
}

// integrationJob needs CLAUDEMATE_SCHEDULE_TEST=1, because the test registers a
// real job for the current user. The job is due an hour ago, so it does not run
// during the test.
func integrationJob(t *testing.T) Job {
	t.Helper()
	if os.Getenv("CLAUDEMATE_SCHEDULE_TEST") != "1" {
		t.Skip("set CLAUDEMATE_SCHEDULE_TEST=1 to register a real job")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	return Job{
		// This program does not exist, so even an unexpected run does nothing.
		Exe:       filepath.Join(home, "claudemate schedule test", "claudemate"),
		ClaudeDir: filepath.Join(home, "claudemate schedule test", "claude"),
		Home:      filepath.Join(home, "claudemate schedule test", "home"),
		When:      config.Schedule{Enabled: true, Hour: time.Now().Add(-time.Hour).Hour()},
	}
}
