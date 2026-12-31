package schedule

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLaunchdPlist(t *testing.T) {
	j := testJob()
	plist := launchdPlist("label", j)
	var parsed struct {
		Args []string `xml:"dict>array>string"`
		Keys []string `xml:"dict>dict>key"`
		Ints []int    `xml:"dict>dict>integer"`
	}
	if err := xml.Unmarshal(plist, &parsed); err != nil {
		t.Fatal(err)
	}
	if want := append([]string{j.Exe}, j.args()...); !slices.Equal(parsed.Args, want) {
		t.Errorf("got %q, want %q", parsed.Args, want)
	}
	if !slices.Equal(parsed.Keys, []string{"Hour", "Minute"}) || !slices.Equal(parsed.Ints, []int{12, 5}) {
		t.Errorf("got %v %v", parsed.Keys, parsed.Ints)
	}
	j.When.Weekly, j.When.Weekday = true, 3
	if got := string(launchdPlist("label", j)); !strings.Contains(got, "<key>Weekday</key>\n\t\t<integer>3</integer>") {
		t.Errorf("weekly plist lacks the weekday:\n%s", got)
	}
}

func fakeLaunchd(t *testing.T) (launchd, *fakeRunner) {
	unloadPoll = 0
	loaded := false
	f := &fakeRunner{}
	f.reply = func(command string) (string, string, error) {
		switch strings.Fields(command)[1] {
		case "bootstrap":
			if loaded {
				return "", "already loaded", exitCode(5)
			}
			loaded = true
		case "bootout":
			loaded = false
		case "print":
			if !loaded {
				return "", "not found", exitCode(launchdNoService)
			}
		}
		return "", "", nil
	}
	return launchd{run: f.run, label: "test", agents: filepath.Join(t.TempDir(), "LaunchAgents"), uid: 501}, f
}

func TestLaunchdInstallTwice(t *testing.T) {
	l, f := fakeLaunchd(t)
	checkInstallTwice(t, l, testJob())
	if f.count("launchctl bootstrap gui/501 ") != 2 || f.count("launchctl bootout gui/501/test") != 2 {
		t.Errorf("got %q", f.calls)
	}
	if entries, _ := os.ReadDir(l.agents); len(entries) != 0 {
		t.Errorf("files left behind: %v", entries)
	}
}

func TestLaunchdFailedInstallLeavesNothing(t *testing.T) {
	l, f := fakeLaunchd(t)
	f.reply = func(command string) (string, string, error) {
		if strings.Contains(command, "bootstrap") {
			return "", "denied", exitCode(1)
		}
		return "", "", exitCode(launchdNoService)
	}
	if err := l.Install(testJob()); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(l.plistPath()); !os.IsNotExist(err) {
		t.Errorf("plist left behind: %v", err)
	}
}

func TestLaunchdUnknownStateIsAnError(t *testing.T) {
	l, f := fakeLaunchd(t)
	if err := l.Install(testJob()); err != nil {
		t.Fatal(err)
	}
	f.reply = func(string) (string, string, error) { return "", "", errKilled }
	_, statusErr := l.Status()
	for _, err := range []error{l.Remove(), l.Install(testJob()), statusErr} {
		if !errors.Is(err, errKilled) {
			t.Errorf("got %v", err)
		}
	}
	if _, err := os.Stat(l.plistPath()); err != nil {
		t.Errorf("the plist of a job that may still run was removed: %v", err)
	}
}
