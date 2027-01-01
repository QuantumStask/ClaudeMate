package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QuantumStask/ClaudeMate/internal/config"
)

func startStatusline(t *testing.T, d Deps) *driver {
	t.Helper()
	dr := start(t, d)
	dr.press("down", "down", "down", "enter")
	return dr
}

func TestPresetSelection(t *testing.T) {
	d, _ := newDeps(t)
	dr := startStatusline(t, d)
	dr.want("[Developer]", "◆ Opus │ ▸ ClaudeMate │ ⎇ main │ ◔ ctx ████░░░░░░ 42%")
	dr.press("right")
	dr.want("[Usage]", "◷ 5h ██████░░░░ 62% 2h10m │ ▦ 7d ██░░░░░░░░ 18% 4d")
	dr.press("left", "left")
	dr.want("[Minimal]", "◆ Opus │ ▸ ClaudeMate │ ⎇ main")
	dr.press("space")
	dr.want("[Custom]", "▸ ClaudeMate │ ⎇ main", "press s to apply")
	dr.wantNot("Opus")
	dr.press("left")
	dr.want("[Full]")
	dr.wantNot("Custom")
}

func TestReorderAndColor(t *testing.T) {
	d, _ := newDeps(t)
	dr := startStatusline(t, d)
	s := dr.app.screen.(*statuslineScreen)
	color := s.line.Components[0].Color
	dr.press("J")
	dr.want("ClaudeMate │ ◆ Opus")
	dr.press("K", "K") // the second one has no room to move
	dr.want("Opus │ ▸ ClaudeMate")
	dr.press("c")
	if s.line.Components[0].Color == color {
		t.Error("the color did not change")
	}
	dr.press("l")
	if s.line.Components[0].Line != 2 {
		t.Error("the line did not change")
	}
	dr.press("l")
	for _, separator := range []string{" | ", " · ", "  ", " │ "} {
		dr.press("|")
		dr.want("Opus" + separator + "▸ ClaudeMate")
	}
	if s.saved.Components[0].Color != color {
		t.Error("the saved design changed too")
	}
}

func TestApplyAndUndo(t *testing.T) {
	d, _ := newDeps(t)
	const before = `{"statusLine": {"type": "command", "command": "mine"}, "a": 1}`
	if err := os.WriteFile(d.Dir.Settings(), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	dr := startStatusline(t, d)
	dr.press("right", "s")
	dr.want("Applied.", "(applied)")
	data, _ := os.ReadFile(d.Dir.Settings())
	if !strings.Contains(string(data), "claudemate statusline") && !strings.Contains(string(data), "' statusline") {
		t.Fatalf("got %s", data)
	}
	if !strings.Contains(string(data), "--home") {
		t.Fatalf("the command does not name the data directory: %s", data)
	}
	if got := loadConfig(t, d).Statusline.Preset; got != "usage" {
		t.Fatalf("saved preset %q", got)
	}
	dr.press("u")
	dr.want("Your earlier setting is back", "(not applied)")
	if data, _ := os.ReadFile(d.Dir.Settings()); string(data) != before {
		t.Fatalf("got %s", data)
	}
	dr.press("u")
	dr.want("not set by ClaudeMate")
}

func TestHomeArgument(t *testing.T) {
	standard, err := config.DefaultHome()
	if err != nil {
		t.Fatal(err)
	}
	if got := homeArgument(standard); got != "" {
		t.Errorf("got %q for the default directory", got)
	}
}

func TestLongPreviewIsShownInFull(t *testing.T) {
	d, _ := newDeps(t)
	saveConfig(t, d, func(c *config.Config) {
		for i := range c.Statusline.Components {
			c.Statusline.Components[i].Enabled, c.Statusline.Components[i].Line = true, 1
		}
	})
	dr := startStatusline(t, d)
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 60, Height: 20}} {
		dr.send(size)
		dr.want("› ━● on   Model", "◆ Opus", "⇄ PR #7", "$1.25", "▦ 7d ██░░░░░░░░ 18% 4d")
	}
	dr.press("space", "esc")
	dr.want("▸ ClaudeMate", "y/n")
	dr.send(tea.WindowSizeMsg{Width: 80, Height: 12})
	dr.want("y/n")
}

func TestApplyFromTempBinary(t *testing.T) {
	d, _ := newDeps(t)
	d.Exe = filepath.Join(t.TempDir(), "claudemate")
	dr := startStatusline(t, d)
	dr.press("s")
	dr.wantNot("Applied.")
	if dr.app.screen.(*statuslineScreen).err == nil || exists(d.Dir.Settings()) {
		t.Fatal("a temporary program was applied")
	}
}

func TestEveryComponentHasTitleAndColor(t *testing.T) {
	for _, id := range config.ComponentIDs {
		if componentTitles[id] == "" {
			t.Errorf("no title for %q", id)
		}
	}
	for _, color := range config.Colors {
		if _, ok := componentColors[color]; !ok {
			t.Errorf("no style for %q", color)
		}
	}
}

func TestBarAndIconKeys(t *testing.T) {
	d, _ := newDeps(t)
	dr := startStatusline(t, d)
	dr.press("right")
	for range 7 { // to the 5-hour limit
		dr.press("down")
	}
	dr.want("› ━● on   5-hour limit")
	dr.press("b")
	dr.want("◷ 5h 62% 2h10m │ ▦ 7d ██", "icons: symbols", "[Custom]")
	dr.press("i")
	dr.want("\uf017 5h 62%", "icons: Nerd Font")
	dr.press("i")
	dr.want("5h 62% 2h10m │ 7d ██", "icons: off")
	dr.press("s")
	if got := loadConfig(t, d).Statusline; got.Icons || got.Components[7].Bar || !got.Components[8].Bar {
		t.Fatalf("got %+v", got)
	}
	s := dr.app.screen.(*statuslineScreen)
	for s.cursor > 0 {
		dr.press("up")
	}
	dr.press("b") // the model is not a percentage
	if s.line.Components[0].Bar {
		t.Error("the model got a bar")
	}
	for range config.Colors {
		dr.press("c")
		if s.line.Components[0].Color == config.ColorAuto {
			t.Error("the model got a color for percentages")
		}
	}
}
