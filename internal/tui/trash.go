package tui

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QuantumStask/ClaudeMate/internal/cleanup"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/text"
	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

// trashSummary counts sessions and other files.
func trashSummary(entries []trash.Entry) string {
	sessions, others, bytes := 0, 0, int64(0)
	for _, e := range entries {
		if e.SessionID != "" {
			sessions++
		} else {
			others++
		}
		bytes += e.Size
	}
	return summary(sessions, others, bytes)
}

type trashScreen struct {
	base
	seq     int64
	entries []trash.Entry
	broken  []error
	keep    time.Duration
	cursor  int
	loaded  bool
}

type trashLoadedMsg struct {
	seq     int64
	entries []trash.Entry
	broken  []error
	keep    time.Duration
}

type trashChangedMsg struct {
	note string
	err  error
}

func newTrash(d Deps) screen { return &trashScreen{base: base{deps: d}} }

func (s *trashScreen) Init() tea.Cmd {
	s.seq = nextSeq()
	seq, home := s.seq, s.deps.Home
	return func() tea.Msg {
		msg := trashLoadedMsg{seq: seq}
		msg.entries, msg.broken = trash.Open(home).List()
		cfg, err := config.Load(home)
		if err != nil {
			msg.broken = append(msg.broken, err)
			cfg = config.Default()
		}
		msg.keep = cfg.Cleanup.TrashAge()
		return msg
	}
}

// change runs fn while no cleanup can touch the trash.
func (s *trashScreen) change(busy, note string, fn func(trash.Store) error) tea.Cmd {
	s.start(busy)
	home := s.deps.Home
	return func() tea.Msg {
		err := cleanup.WithLock(home, func() error { return fn(trash.Open(home)) })
		return trashChangedMsg{note, err}
	}
}

func (s *trashScreen) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case trashLoadedMsg:
		if msg.seq == s.seq {
			s.entries, s.broken, s.keep, s.loaded = msg.entries, msg.broken, msg.keep, true
			s.cursor = move(s.cursor, 0, len(s.entries))
			s.busy = ""
		}
	case trashChangedMsg:
		s.finish(msg.note, msg.err)
		s.busy = "Loading..." // the list still shows entries that are gone
		return s.Init()
	}
	return nil
}

func (s *trashScreen) Press(key string) tea.Cmd {
	if cmd, done := s.blocked(key); done {
		return cmd
	}
	return s.key(key)
}

func (s *trashScreen) key(key string) tea.Cmd {
	switch key {
	case "up", "k":
		s.cursor = move(s.cursor, -1, len(s.entries))
	case "down", "j":
		s.cursor = move(s.cursor, 1, len(s.entries))
	case "esc":
		return closeScreen
	case "q":
		return tea.Quit
	}
	if len(s.entries) == 0 {
		return nil
	}
	selected := s.entries[s.cursor]
	switch key {
	case "enter":
		return s.change("Restoring...", "Restored", func(store trash.Store) error { return store.Restore(selected.ID) })
	case "d":
		s.ask = &question{"Delete this entry? This cannot be undone. y/n", func() tea.Cmd {
			return s.change("Deleting...", "Deleted", func(store trash.Store) error { return store.Delete(selected.ID) })
		}}
	case "D":
		all := s.entries
		s.ask = &question{
			fmt.Sprintf("Delete all %s? This cannot be undone. y/n", text.Count(len(all), "item")),
			func() tea.Cmd {
				return s.change("Deleting...", "Deleted", func(store trash.Store) error {
					var errs []error
					for _, e := range all {
						errs = append(errs, store.Delete(e.ID))
					}
					return errors.Join(errs...)
				})
			},
		}
	}
	return nil
}

// trashColumns is the width of a row without the name.
const trashColumns = 2 + 1 + 7 + 2 + 18 + 2 + 8

func (s *trashScreen) row(e trash.Entry, nameWidth int) string {
	name := "Claude Code files"
	if e.SessionID != "" {
		name = e.SessionID
		if e.CWD != "" {
			name = filepath.Base(e.CWD)
		}
	}
	left := e.TrashedAt.Add(s.keep).Sub(s.deps.Now())
	expiry := styleError.Render("next run")
	if left > 0 {
		expiry = styleGood.Render(text.Count(int(math.Ceil(left.Hours()/24)), "day"))
	}
	return column(text.Clean(name), nameWidth) + " " + styleInfo.Render(fmt.Sprintf("%7s", text.Size(e.Size))) + "  " +
		styleFaint.Render(column(text.Clean(e.Reason), 18)) + "  " + expiry
}

func (s *trashScreen) View(width, _ int, active bool) content {
	lines := []string{""}
	nameWidth := max(8, width-trashColumns)
	switch {
	case !s.loaded:
		lines = append(lines, "Loading...")
	case len(s.entries) == 0:
		lines = append(lines, heading("TRASH"), "  Trash is empty")
	default:
		lines = append(lines, heading("TRASH")+"  "+trashSummary(s.entries), "",
			styleFaint.Render("  "+column("PROJECT", nameWidth)+"    SIZE  "+column("REASON", 18)+"  EXPIRES"))
	}
	focus := len(lines) + s.cursor
	var hits []hit
	for i, e := range s.entries {
		hits = append(hits, hit{len(lines), 0, width, func() tea.Cmd {
			s.cursor = i
			return nil
		}})
		lines = append(lines, row(s.row(e, nameWidth), active && i == s.cursor, width))
	}
	feedback := s.status()
	if len(s.broken) > 0 && s.ask == nil {
		feedback = "\n" + errorText(firstProblem(s.broken)) + feedback
	}
	return content{body: strings.Join(lines, "\n"), hits: hits, focus: focus, feedback: feedback}
}

func (s *trashScreen) Keys() string {
	return "↑/↓ move   enter restore   d delete   D delete all   esc back"
}

func (s *trashScreen) Help() string {
	return "up, down  move\nenter     put the session back where it was\n" +
		"d         delete the entry for good\nD         delete everything for good\n" +
		"esc       back\nq         quit\n\n" +
		"A restored session is left alone for 24 hours, and its age counts from the restore. " +
		"After that, the rules for empty sessions and missing projects can match it again."
}
