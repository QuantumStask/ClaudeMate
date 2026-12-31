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

func (s *trashScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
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
		return s, s.Init()
	case tea.KeyPressMsg:
		if cmd, done := s.blocked(msg.String()); done {
			return s, cmd
		}
		return s, s.key(msg.String())
	}
	return s, nil
}

func (s *trashScreen) key(key string) tea.Cmd {
	switch key {
	case "up", "k":
		s.cursor = move(s.cursor, -1, len(s.entries))
	case "down", "j":
		s.cursor = move(s.cursor, 1, len(s.entries))
	case "esc":
		return show(newHome(s.deps, 1))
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

func (s *trashScreen) row(e trash.Entry) string {
	name := "Claude Code files"
	if e.SessionID != "" {
		name = e.SessionID
		if e.CWD != "" {
			name = filepath.Base(e.CWD)
		}
	}
	left := e.TrashedAt.Add(s.keep).Sub(s.deps.Now())
	expiry := "deleted next cleanup"
	if left > 0 {
		expiry = "deleted in " + text.Count(int(math.Ceil(left.Hours()/24)), "day")
	}
	return column(text.Clean(name), 20) + "  " + fmt.Sprintf("%7s", text.Size(e.Size)) + "  " +
		column(text.Clean(e.Reason), 20) + "  " + expiry
}

func (s *trashScreen) View(width, height int) string {
	var rows []string
	switch {
	case !s.loaded:
		rows = []string{"Loading..."}
	case len(s.entries) == 0:
		rows = []string{"Trash is empty"}
	}
	// Keep the selected row visible.
	visible := max(1, height-9)
	first := max(0, min(s.cursor-visible/2, len(s.entries)-visible))
	rowWidth := max(1, min(width, maxWidth)-5)
	for i := first; i < min(first+visible, len(s.entries)); i++ {
		rows = append(rows, fit(pointer(i == s.cursor)+s.row(s.entries[i]), rowWidth))
	}
	body := strings.Join(rows, "\n")
	if len(s.broken) > 0 {
		body += "\n\n" + errorText(firstProblem(s.broken))
	}
	title := "Trash"
	if total := trashSummary(s.entries); total != "" {
		title += ": " + total
	}
	return frame(title, body+s.status(), "↑/↓ move   enter restore   d delete   D delete all   esc back", width)
}

func (s *trashScreen) Help() string {
	return "up, down  move\nenter     put the session back where it was\n" +
		"d         delete the entry for good\nD         delete everything for good\n" +
		"esc       back\nq         quit\n\n" +
		"A restored session is left alone for 24 hours, and its age counts from the restore. " +
		"After that, the rules for empty sessions and missing projects can match it again."
}
