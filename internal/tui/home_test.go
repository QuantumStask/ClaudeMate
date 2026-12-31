package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
	"github.com/QuantumStask/ClaudeMate/internal/text"
)

func TestHomeContent(t *testing.T) {
	d, f := newDeps(t)
	dr := start(t, d)
	dr.want("Cleanup       Schedule off", "Trash         Empty", "Statusline    Not applied")

	size := int64(0)
	for i, project := range []string{"a", "b"} {
		info, err := os.Stat(addSession(t, d, i, project, 20*day))
		if err != nil {
			t.Fatal(err)
		}
		size += info.Size()
	}
	dr.press("enter", "r", "y", "esc")
	dr.want("Trash         2 sessions · "+text.Size(size)+" ", "Last cleanup ")

	d.Now = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local) }
	f.status = schedule.Status{Installed: true, Exe: d.Exe}
	dr = start(t, d)
	dr.want("Next run: today 12:00")

	dr.press("down", "down", "enter", "s", "esc")
	dr.want("Statusline    Developer")
	saveConfig(t, d, func(c *config.Config) { c.Statusline.Preset = config.PresetCustom })
	start(t, d).want("Statusline    Custom")

	d.Scheduler = nil
	dr = start(t, d)
	dr.want("Schedule unavailable")
	dr.press("enter")
	dr.want("no supported scheduler")
}

func TestHomeWithBrokenConfig(t *testing.T) {
	d, f := newDeps(t)
	f.status = schedule.Status{Installed: true, Exe: d.Exe}
	start(t, d).press("down", "down", "enter", "s")
	if err := os.WriteFile(config.Path(d.Home), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	dr := start(t, d)
	dr.want("Schedule unknown", "Statusline    Unknown")
	dr.wantWrapped("config.json")
}

func TestHomeShortensTrashProblems(t *testing.T) {
	d, _ := newDeps(t)
	for i := range 12 {
		if err := os.MkdirAll(filepath.Join(d.Home, "trash", fmt.Sprintf("20261201T000000-%08x", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	start(t, d).want("and 11 more problems")
}

func TestDayName(t *testing.T) {
	now := time.Date(2026, 12, 29, 13, 0, 0, 0, time.Local)
	for want, at := range map[string]time.Time{
		"today 15:30":    time.Date(2026, 12, 29, 15, 30, 0, 0, time.Local),
		"tomorrow 12:00": time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local),
		"Sat 12:00":      time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local),
	} {
		if got := dayName(at, now); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
