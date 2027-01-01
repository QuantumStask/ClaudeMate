package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
	"github.com/QuantumStask/ClaudeMate/internal/text"
)

// openPlace goes from the overview to the n-th place and opens it.
func (d *driver) openPlace(n int) {
	for range n {
		d.press("down")
	}
	d.press("enter")
}

func TestOverviewContent(t *testing.T) {
	d, f := newDeps(t)
	dr := start(t, d)
	dr.want("▀█▄▄ ██▄▄", "Version    1.2.3", "License    MIT", "Author     QuantumStask",
		"Source     github.com/QuantumStask/ClaudeMate", "│ Schedule off", "│ 0 ready", "│ Empty", "│ Not applied")

	size := int64(0)
	for i, project := range []string{"a", "b"} {
		info, err := os.Stat(addSession(t, d, i, project, 20*day))
		if err != nil {
			t.Fatal(err)
		}
		size += info.Size()
	}
	start(t, d).want("2 ready")
	dr.openPlace(1)
	dr.press("r", "y", "esc", "up")
	dr.want("2 items", text.Size(size), "0 ready", "Last cleanup ")

	d.Now = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local) }
	f.status = schedule.Status{Installed: true, Exe: d.Exe}
	dr = start(t, d)
	dr.want("Today 12:00")

	dr.openPlace(3)
	dr.press("s", "esc", "up", "up", "up")
	dr.want("Developer", "applied")
	saveConfig(t, d, func(c *config.Config) { c.Statusline.Preset = config.PresetCustom })
	start(t, d).want("Custom")

	d.Scheduler = nil
	dr = start(t, d)
	dr.want("No scheduler")
	dr.openPlace(1)
	dr.want("no supported scheduler")
}

func TestOverviewOnSmallTerminals(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	dr.want("›Overview", " Status line", "▀█▄▄ ██▄▄", "Version    1.2.3", "🎨 Status line  Not applied")
	dr.send(tea.WindowSizeMsg{Width: 50, Height: 20})
	dr.want("ClaudeMate", "Version    1.2.3")
	dr.wantNot("▀█▄▄")
}

func TestLogoSize(t *testing.T) {
	if got := lipgloss.Width(logo); got != logoWidth {
		t.Errorf("the logo is %d cells wide, want %d", got, logoWidth)
	}
	if got := lipgloss.Width(mascot()); got != mascotWidth {
		t.Errorf("the robot is %d cells wide, want %d", got, mascotWidth)
	}
}

func TestOverviewWithBrokenConfig(t *testing.T) {
	d, f := newDeps(t)
	f.status = schedule.Status{Installed: true, Exe: d.Exe}
	dr := start(t, d)
	dr.openPlace(3)
	dr.press("s")
	if err := os.WriteFile(config.Path(d.Home), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	dr = start(t, d)
	dr.want("🧹 Cleanup      Unknown", "🎨 Status line  Unknown")
	dr.wantWrapped("config.json")
}

func TestOverviewShortensTrashProblems(t *testing.T) {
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
		"Today 15:30":    time.Date(2026, 12, 29, 15, 30, 0, 0, time.Local),
		"Tomorrow 12:00": time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local),
		"Sat 12:00":      time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local),
	} {
		if got := dayName(at, now); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
