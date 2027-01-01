package tui

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/cleanup"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
)

func TestToggleUpdatesMatches(t *testing.T) {
	d, _ := newDeps(t)
	addSession(t, d, 1, "a", 20*day)
	addSession(t, d, 2, "b", 10*day)
	dr := start(t, d)
	dr.press("down", "enter")
	dr.want("1 session · ", " of ")
	dr.press("space")
	dr.want("Nothing matches", "Unsaved changes")
	dr.press("space", "left", "left", "left", "left", "left")
	dr.want("9 days", "2 sessions · ")

	// A slow scan of older settings must not replace the current result.
	c := dr.app.screen.(*cleanupScreen)
	dr.send(scanDoneMsg{seq: c.seq - 1})
	dr.want("2 sessions · ")
}

func TestScanningBlocksRun(t *testing.T) {
	d, _ := newDeps(t)
	path := addSession(t, d, 1, "a", 20*day)
	dr := start(t, d)
	dr.press("down", "enter")
	dr.app.Update(keyMsg("right")) // leaves the scan pending
	dr.want("Scanning...")
	dr.press("r", "y")
	if !exists(path) {
		t.Fatal("cleaned with a plan the user has not seen")
	}
}

func TestRunNeedsConfirm(t *testing.T) {
	d, _ := newDeps(t)
	path := addSession(t, d, 1, "a", 20*day)
	dr := start(t, d)
	dr.press("down", "enter", "r")
	dr.want("Move 1 session (", ") to trash? y/n")
	dr.press("x", "enter", "n")
	dr.wantNot("y/n")
	if !exists(path) {
		t.Fatal("cleaned without a yes")
	}
	dr.press("r", "y")
	dr.want("Moved 1 item", "Nothing matches")
	if exists(path) {
		t.Fatal("the session is still there")
	}
}

func TestRunAnnouncesPermanentDeletion(t *testing.T) {
	d, _ := newDeps(t)
	addSession(t, d, 1, "a", 20*day)
	dr := start(t, d)
	dr.press("down", "enter", "r", "y")
	later := time.Now().Add(8 * day)
	d.Now = func() time.Time { return later }
	addSession(t, d, 2, "b", 20*day)
	dr = start(t, d)
	dr.press("down", "enter", "r")
	dr.want("Move 1 session (", ") to trash and permanently delete 1")
	dr.want("expired item? y/n")
	dr.press("y")
	dr.want("Moved 1 item", "Deleted 1 expired item")
}

func TestBrokenConfigBlocksRun(t *testing.T) {
	d, _ := newDeps(t)
	path := addSession(t, d, 1, "a", 20*day)
	if err := os.WriteFile(config.Path(d.Home), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	dr := start(t, d)
	dr.press("down", "enter", "r")
	dr.wantNot("y/n")
	dr.press("y")
	if !exists(path) {
		t.Fatal("cleaned with rules that are not the user's")
	}
}

func TestFailedSaveKeepsChanges(t *testing.T) {
	d, f := newDeps(t)
	dr := start(t, d)
	dr.press("down", "enter", "space")
	if err := os.WriteFile(config.Path(d.Home), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	dr.press("s")
	dr.wantWrapped("config.json")
	dr.want("Unsaved changes")
	dr.wantNot("Saved")
	dr.press("esc")
	dr.want("Discard changes? y/n")
	if f.installs+f.removals != 0 {
		t.Fatal("the schedule changed without its settings")
	}
}

func TestPartialRunShowsBoth(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.press("down", "enter")
	dr.send(ranMsg{cleanup.Result{Moved: make([]cleanup.Candidate, 3)}, errors.New("one is locked")})
	dr.want("Moved 3 items", "one is locked")
}

func TestManyErrorsAreShortened(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.press("down", "enter")
	dr.send(ranMsg{err: errors.New(strings.Repeat("locked\n", 60))})
	dr.want("and 56 more lines")
}

func TestSaveInstallsSchedule(t *testing.T) {
	d, f := newDeps(t)
	dr := start(t, d)
	dr.press("down", "enter")
	for range rowSchedule {
		dr.press("down")
	}
	dr.press("space", "right", "w", "w", "s")
	dr.want("Saved", "━● on", "Every Mon at 12:30")
	want := config.Schedule{Enabled: true, Hour: 12, Minute: 30, Weekly: true, Weekday: 1}
	if f.installs != 1 || f.removals != 0 || f.job.When != want || f.job.Home != d.Home ||
		f.job.ClaudeDir != d.Dir.Root || f.job.Exe != d.Exe || loadConfig(t, d).Schedule != want {
		t.Fatalf("got %+v", f)
	}
	dr.press("space", "s")
	if f.installs != 1 || f.removals != 1 || loadConfig(t, d).Schedule.Enabled {
		t.Fatalf("got %+v", f)
	}
	f.err = errors.New("access denied")
	dr.press("space", "s")
	dr.want("access denied", "Clean automatically      ○━ off")
	if loadConfig(t, d).Schedule.Enabled {
		t.Fatal("a schedule that failed is saved as enabled")
	}
}

func TestStaleExecutable(t *testing.T) {
	d, f := newDeps(t)
	saveConfig(t, d, func(c *config.Config) { c.Schedule.Enabled = true })
	dr := start(t, d)
	dr.press("down", "enter")
	dr.want("The schedule is not registered, press s to update")
	f.status = schedule.Status{Installed: true, Exe: "/another/claudemate"}
	dr = start(t, d)
	dr.press("down", "enter")
	dr.want("Schedule points to another copy, press s to update")
	dr.press("s")
	dr.wantNot("another copy")
}

func TestCleanupPreview(t *testing.T) {
	d, _ := newDeps(t)
	for i := range 60 {
		addSession(t, d, i, "p", 20*day)
	}
	dr := start(t, d)
	dr.press("down", "enter", "p")
	dr.want("PREVIEW  60 sessions", "20d", "older than 14 days", "/work/p")
	if lines := strings.Count(dr.view(), "\n"); lines >= 24 {
		t.Fatalf("the preview takes %d lines", lines)
	}
	dr.press("down", "esc")
	dr.want("› Older than")
}

func TestCleanupDiscardQuestion(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.press("down", "enter", "space", "esc")
	dr.want("Discard changes? y/n")
	dr.press("n")
	dr.want("› Older than", "Unsaved changes")
	dr.press("esc", "y")
	dr.want("enter open")
	dr.wantNot("Unsaved changes")
	if !loadConfig(t, d).Cleanup.OldSessions {
		t.Fatal("a discarded change was saved")
	}
}
