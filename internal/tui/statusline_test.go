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
	dr.press("down", "down", "enter")
	return dr
}

func TestPresetSelection(t *testing.T) {
	d, _ := newDeps(t)
	dr := startStatusline(t, d)
	dr.want("[Developer]", "Opus │ ClaudeMate │ main │ ctx 42% │ +12 -3 │ PR #7")
	dr.press("right")
	dr.want("[Usage]", "Opus │ ctx 42% │ $1.25 │ 5h 30% │ 7d 12%")
	dr.press("left", "left")
	dr.want("[Minimal]", "Opus │ ClaudeMate │ main")
	dr.press("space")
	dr.want("[Custom]", "ClaudeMate │ main", "press s to apply")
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
	dr.want("ClaudeMate │ Opus")
	dr.press("K", "K") // the second one has no room to move
	dr.want("Opus │ ClaudeMate")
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
		dr.want("Opus" + separator + "ClaudeMate")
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

func TestLongPreviewStaysOnOneRow(t *testing.T) {
	d, _ := newDeps(t)
	dr := startStatusline(t, d)
	for i := range dr.app.screen.(*statuslineScreen).line.Components {
		c := &dr.app.screen.(*statuslineScreen).line.Components[i]
		c.Enabled, c.Line = true, 1
	}
	dr.send(tea.WindowSizeMsg{Width: 60, Height: 40})
	dr.want("Opus │ ClaudeMate", "…")
	dr.wantNot("7d 12%")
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
