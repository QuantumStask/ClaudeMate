package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QuantumStask/ClaudeMate/internal/cleanup"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
	"github.com/QuantumStask/ClaudeMate/internal/settings"
	"github.com/QuantumStask/ClaudeMate/internal/text"
	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

type home struct {
	base
	cursor  int
	seq     int64
	details [3]string
	lastRun string
}

type homeLoadedMsg struct {
	seq     int64
	details [3]string
	lastRun string
	err     error
}

func newHome(d Deps, cursor int) *home {
	return &home{base: base{deps: d}, cursor: cursor, details: [3]string{"...", "...", "..."}}
}

func (h *home) Init() tea.Cmd {
	h.seq = nextSeq()
	seq, d := h.seq, h.deps
	return func() tea.Msg {
		msg := homeLoadedMsg{seq: seq}
		cfg, err := config.Load(d.Home)
		errs := []error{err}

		configBroken := err != nil

		msg.details[0], err = scheduleDetail(d, cfg.Schedule)
		errs = append(errs, err)
		if configBroken {
			msg.details[0] = "Schedule unknown"
		}

		entries, broken := trash.Open(d.Home).List()
		errs = append(errs, firstProblem(broken))
		if msg.details[1] = trashSummary(entries); msg.details[1] == "" {
			msg.details[1] = "Empty"
		}

		applied, err := settings.StatuslineApplied(d.Dir.Settings(), d.Home)
		errs = append(errs, err)
		switch {
		case !applied:
			msg.details[2] = "Not applied"
		case configBroken:
			msg.details[2] = "Unknown"
		default:
			msg.details[2] = presetTitle(cfg.Statusline.Preset)
		}

		if last, ok := cleanup.ReadLastRun(d.Home); ok {
			msg.lastRun = fmt.Sprintf("Last cleanup %s: %s, %s", last.At.Local().Format("Jan 2 15:04"),
				text.Count(last.Count, "item"), text.Size(last.Bytes))
			if last.Error != "" {
				errs = append(errs, fmt.Errorf("the last cleanup had a problem: %s", last.Error))
			}
		}
		msg.err = errors.Join(errs...)
		return msg
	}
}

func scheduleDetail(d Deps, when config.Schedule) (string, error) {
	if d.Scheduler == nil {
		return "Schedule unavailable", nil
	}
	status, err := d.Scheduler.Status()
	switch {
	case err != nil:
		return "Schedule unknown", err
	case !status.Installed:
		return "Schedule off", nil
	}
	return "Next run: " + dayName(schedule.Next(when, d.Now()), d.Now()), nil
}

func dayName(at, now time.Time) string {
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch date(at) {
	case date(now):
		return at.Format("today 15:04")
	case date(now.AddDate(0, 0, 1)):
		return "tomorrow " + at.Format("15:04")
	}
	return at.Format("Mon 15:04")
}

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

func (h *home) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case homeLoadedMsg:
		if msg.seq == h.seq {
			h.details, h.lastRun, h.err = msg.details, msg.lastRun, msg.err
		}
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k":
			h.cursor = move(h.cursor, -1, 3)
		case "down", "j":
			h.cursor = move(h.cursor, 1, 3)
		case "enter":
			return h, show([]screen{newCleanup(h.deps), newTrash(h.deps), newStatusline(h.deps)}[h.cursor])
		case "q":
			return h, tea.Quit
		}
	}
	return h, nil
}

func (h *home) View(width, _ int) string {
	var rows []string
	for i, name := range []string{"Cleanup", "Trash", "Statusline"} {
		rows = append(rows, pointer(i == h.cursor)+column(name, 14)+h.details[i])
	}
	body := strings.Join(rows, "\n")
	if h.lastRun != "" {
		body += "\n\n" + styleFaint.Render(h.lastRun)
	}
	return frame("ClaudeMate", body+h.status(), "↑/↓ move   enter open   ? help   q quit", width)
}

func (h *home) Help() string {
	return "Cleanup     choose what is cleaned and when\n" +
		"Trash       restore or delete cleaned sessions\n" +
		"Statusline  design the status line of Claude Code\n\n" +
		"up, down    move\nenter       open\nq           quit"
}
