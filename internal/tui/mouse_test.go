package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/QuantumStask/ClaudeMate/internal/config"
)

// click clicks the first cell of a text on the screen.
func (d *driver) click(text string) {
	d.t.Helper()
	for y, line := range strings.Split(d.view(), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			d.send(tea.MouseClickMsg{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft})
			return
		}
	}
	d.t.Fatalf("no %q to click in:\n%s", text, d.view())
}

func TestClickPlaces(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 120, Height: 40}, {Width: 80, Height: 12}, {Width: 60, Height: 20}} {
		dr.send(size)
		dr.click("Trash")
		dr.want("Trash is empty", "esc back")
		dr.click("Status line")
		dr.want("PRESET", "s apply")
		dr.click("Cleanup")
		dr.want("› Older than")
		dr.click("Overview")
		dr.want("Version", "enter open")
	}
	dr.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	dr.click("Schedule off") // the card
	dr.want("› Older than")
}

func TestClickCleanup(t *testing.T) {
	d, _ := newDeps(t)
	addSession(t, d, 1, "a", 20*day)
	dr := start(t, d)
	dr.click("Cleanup")
	c := dr.app.screen.(*cleanupScreen)

	dr.click("Missing projects")
	if !c.rules.MissingProjects || c.cursor != rowMissing {
		t.Fatalf("got %+v, row %d", c.rules, c.cursor)
	}
	dr.click("14 days") // only selects
	if c.cursor != rowOld || c.rules.OldDays != 14 || !c.rules.OldSessions {
		t.Fatalf("got %+v, row %d", c.rules, c.cursor)
	}
	dr.click("‹ 14")
	dr.click("‹ 13")
	dr.want("‹ 12 days ›")
	dr.click("› ") // the mark of the row, which is part of its name
	if c.rules.OldDays != 12 {
		t.Fatalf("got %d days", c.rules.OldDays)
	}
	dr.click("7 days")
	dr.click("›  ") // the arrow after the value
	dr.want("‹ 8 days ›")
	dr.click("Clean automatically")
	if !c.when.Enabled {
		t.Error("the schedule is still off")
	}

	// A question takes over until it is answered.
	dr.click("Trash")
	dr.want("Discard changes?", "y yes   n no")
	dr.click("Empty sessions")
	dr.click("Overview")
	if !c.rules.EmptySessions {
		t.Error("a click went through the question")
	}
	dr.want("Discard changes?")
	dr.click("n no")
	dr.want("Unsaved changes", "s save")
	dr.click("s save")
	dr.want("Saved")
	dr.click("Trash")
	dr.want("Trash is empty")
	if cfg := loadConfig(t, d); cfg.Cleanup.OldDays != 12 || cfg.Cleanup.TrashDays != 8 || !cfg.Schedule.Enabled {
		t.Errorf("got %+v", cfg)
	}
}

func TestDiscardByClickOpensThePlace(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.click("Cleanup")
	dr.click("Empty sessions")
	dr.click("Status line")
	dr.click("y yes")
	dr.want("PRESET", "s apply")
	if cfg := loadConfig(t, d); !cfg.Cleanup.EmptySessions {
		t.Error("the discarded change was saved")
	}
}

func TestClickNeverMovesSessionsWithoutAnswer(t *testing.T) {
	d, _ := newDeps(t)
	path := addSession(t, d, 1, "a", 20*day)
	dr := start(t, d)
	dr.click("Cleanup")
	dr.click("r run now")
	dr.want("to trash? y/n")
	for y := range 21 { // everything above the answers
		for x := range 80 {
			dr.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		}
	}
	if !exists(path) {
		t.Fatal("the session was moved")
	}
	dr.want("to trash? y/n")
	dr.click("y yes")
	if exists(path) {
		t.Fatal("the session is still there")
	}
}

func TestClickTrashSelects(t *testing.T) {
	d, _ := newDeps(t)
	first, second := addSession(t, d, 1, "alpha", 20*day), addSession(t, d, 2, "beta", 30*day)
	dr := start(t, d)
	dr.click("Cleanup")
	dr.press("r", "y")
	dr.click("Trash")
	dr.click("alpha")
	dr.want("› alpha")
	dr.click("enter restore")
	if !exists(first) || exists(second) {
		t.Fatal("the wrong session was restored")
	}
	dr.click("d delete")
	dr.want("Delete this entry?")
}

func TestClickStatusline(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.click("Status line")
	dr.click("Usage")
	dr.want("[Usage]", "5h ██")
	dr.click("icons:")
	dr.want("icons: Nerd Font")
	s := dr.app.screen.(*statuslineScreen)

	dr.click("5-hour limit") // turns it off
	if s.line.Components[7].Enabled || s.cursor != 7 {
		t.Fatalf("got %+v, row %d", s.line.Components[7], s.cursor)
	}
	dr.click("bar") // the context is the first one
	dr.click("line 2")
	dr.click("■ green")
	if c := s.line.Components[3]; c.Bar {
		t.Errorf("context: %+v", c)
	}
	if c := s.line.Components[8]; c.Line != 1 {
		t.Errorf("7-day limit: %+v", c)
	}
	if c := s.line.Components[2]; c.Color != "yellow" {
		t.Errorf("git branch: %+v", c)
	}
	if s.line.Preset != config.PresetCustom {
		t.Errorf("preset %q", s.line.Preset)
	}
}

func TestHelpKeys(t *testing.T) {
	const help = "←/→ preset   J/K reorder   space toggle   esc back"
	for text, want := range map[string]string{
		"←/": "left", "→ p": "right", "J/": "J", "K r": "K", "space": "space", "toggle": "space", "back": "esc",
	} {
		for _, width := range []int{80, 20} {
			for y, line := range strings.Split(ansi.Strip(wrapHelp(help, width)), "\n") {
				if before, _, ok := strings.Cut(line, text); ok {
					if got := helpKey(help, width, ansi.StringWidth(before), y); got != want {
						t.Errorf("%q at width %d: got %q, want %q", text, width, got, want)
					}
				}
			}
		}
	}
}

func TestWheelAndOtherButtons(t *testing.T) {
	d, _ := newDeps(t)
	dr := start(t, d)
	dr.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	dr.want("RULES", "enter open")
	dr.press("enter")
	dr.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	dr.want("› Empty sessions")
	dr.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	dr.want("› Older than")
	dr.send(tea.MouseClickMsg{X: 25, Y: 4, Button: tea.MouseRight})
	dr.want("› Older than")
}

// A click anywhere, at any size, must not crash.
func TestClickEverywhere(t *testing.T) {
	d, _ := newDeps(t)
	for _, size := range []tea.WindowSizeMsg{{Width: 1, Height: 1}, {Width: 7, Height: 3}, {Width: 30, Height: 8}, {Width: 82, Height: 26}} {
		dr := start(t, d)
		dr.send(size)
		for place := range places {
			for y := range size.Height + 2 {
				for x := 0; x < size.Width+2; x += 3 {
					dr.app.visit(place)
					dr.app.open = place > 0
					dr.app.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
					dr.app.View()
				}
			}
		}
	}
}
