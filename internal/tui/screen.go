package tui

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/text"
)

type screen interface {
	Init() tea.Cmd
	Update(tea.Msg) tea.Cmd
	// View draws the screen for a panel of this size. active is false while the
	// user is still choosing a place.
	View(width, height int, active bool) content
	// Press handles a key, or a click that stands for it.
	Press(key string) tea.Cmd
	// Leave runs then, after a question when there are unsaved changes.
	Leave(then tea.Cmd) tea.Cmd
	// Asking reports an open question, and Blocked also running work.
	Asking() bool
	Blocked() bool
	// Keys is the short help below the panel while the screen is open.
	Keys() string
	// Help describes the keys, one per line.
	Help() string
}

// closeMsg gives the keys back to the navigation.
type closeMsg struct{}

func closeScreen() tea.Msg { return closeMsg{} }

var lastSeq atomic.Int64

// nextSeq numbers background work. A result with an old number belongs to
// settings, or a screen, that is no longer shown.
func nextSeq() int64 { return lastSeq.Add(1) }

// base holds what every screen needs: feedback for the user and a yes/no
// question that blocks other keys while it is open.
type base struct {
	deps Deps
	busy string // what is running, or empty
	note string
	err  error
	ask  *question
}

type question struct {
	text string
	yes  func() tea.Cmd
}

func (b *base) start(busy string) { b.busy, b.note, b.err = busy, "", nil }

func (b *base) finish(note string, err error) {
	if err != nil {
		note = ""
	}
	b.busy, b.note, b.err = "", note, err
}

// errorText shows the first lines of an error in the error style. A cleanup can
// fail for every session, and that list would push the rest off the screen.
func errorText(err error) string {
	const limit = 4
	var lines []string
	for line := range strings.Lines(err.Error()) {
		lines = append(lines, styleError.Render(text.Clean(line)))
	}
	if more := len(lines) - limit; more > 0 {
		lines = append(lines[:limit], styleError.Render("and "+text.Count(more, "more line")))
	}
	return strings.Join(lines, "\n")
}

// firstProblem shortens a list of errors, so it cannot push the rest off the
// screen.
func firstProblem(errs []error) error {
	if len(errs) < 2 {
		return errors.Join(errs...)
	}
	return fmt.Errorf("%w\nand %s", errs[0], text.Count(len(errs)-1, "more problem"))
}

// blocked consumes a key while a question is open or work is running.
func (b *base) blocked(key string) (tea.Cmd, bool) {
	if b.ask != nil {
		switch key {
		case "y", "Y":
			yes := b.ask.yes
			b.ask = nil
			return yes(), true
		case "n", "N", "esc", "q":
			b.ask = nil
		}
		return nil, true
	}
	return nil, b.busy != ""
}

func (b *base) Asking() bool { return b.ask != nil }

func (b *base) Blocked() bool { return b.ask != nil || b.busy != "" }

// Press and Leave are for screens without keys and changes.
func (b *base) Press(string) tea.Cmd { return nil }

func (b *base) Leave(then tea.Cmd) tea.Cmd { return then }

// leave runs then, after asking when there are unsaved changes.
func (b *base) leave(dirty bool, then tea.Cmd) tea.Cmd {
	if !dirty {
		return then
	}
	b.ask = &question{"Discard changes? y/n", func() tea.Cmd { return then }}
	return nil
}

// status is the feedback at the bottom of a screen. It starts with a blank
// line, or is empty.
func (b *base) status() string {
	switch {
	case b.ask != nil:
		return "\n" + styleAsk.Render(b.ask.text)
	case b.busy != "":
		return "\n" + styleFaint.Render(b.busy)
	}
	result := ""
	if b.err != nil {
		result += "\n" + errorText(b.err)
	}
	if b.note != "" {
		result += "\n" + styleGood.Render("✔ "+b.note)
	}
	return result
}

// updateConfig changes one part of config.json and keeps the rest as it is now.
func updateConfig(home string, change func(*config.Config)) error {
	c, err := config.Load(home)
	if err != nil {
		return err
	}
	change(&c)
	return config.Save(home, c)
}

// summary describes a set of trash entries or candidates.
func summary(sessions, others int, bytes int64) string {
	var parts []string
	if sessions > 0 {
		parts = append(parts, text.Count(sessions, "session"))
	}
	if others > 0 {
		parts = append(parts, "old files")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " + ") + " · " + text.Size(bytes)
}

func move(cursor, delta, count int) int { return max(0, min(cursor+delta, count-1)) }

func isSpace(key string) bool { return key == "space" || key == " " }

func cycle[T comparable](values []T, current T, step int) T {
	at := -1
	for i, v := range values {
		if v == current {
			at = i
		}
	}
	if at < 0 && step < 0 {
		at = 0 // from an unknown value, back goes to the last one
	}
	return values[(at+step+len(values))%len(values)]
}
