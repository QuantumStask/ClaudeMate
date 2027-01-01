package tui

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/QuantumStask/ClaudeMate/internal/cleanup"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
	"github.com/QuantumStask/ClaudeMate/internal/settings"
	"github.com/QuantumStask/ClaudeMate/internal/text"
	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

const (
	tagline   = "Keeps Claude Code tidy, and its status line pretty."
	license   = "MIT"
	author    = "QuantumStask"
	sourceURL = "github.com/QuantumStask/ClaudeMate"
)

// card is the state of one place, in two short texts.
type card struct{ state, detail string }

type overview struct {
	base
	seq     int64
	cards   [3]card // the places after the overview
	ready   string
	lastRun string
}

type (
	overviewLoadedMsg struct {
		seq     int64
		cards   [3]card
		lastRun string
		err     error
	}
	overviewScannedMsg struct {
		seq   int64
		ready string
	}
)

func newOverview(d Deps) screen {
	loading := card{state: "..."}
	return &overview{base: base{deps: d}, cards: [3]card{loading, loading, loading}}
}

func (o *overview) Init() tea.Cmd {
	o.seq = nextSeq()
	return tea.Batch(o.load(), o.scan())
}

// scan is apart from load, because it reads every session.
func (o *overview) scan() tea.Cmd {
	seq, d := o.seq, o.deps
	return func() tea.Msg {
		cfg, err := config.Load(d.Home)
		if err != nil {
			return overviewScannedMsg{seq, ""}
		}
		plan, err := cleanup.Plan(d.Dir, cfg.Cleanup, d.Now())
		if err != nil {
			return overviewScannedMsg{seq, "scan failed"}
		}
		return overviewScannedMsg{seq, fmt.Sprintf("%d ready", len(plan))}
	}
}

func (o *overview) load() tea.Cmd {
	seq, d := o.seq, o.deps
	return func() tea.Msg {
		msg := overviewLoadedMsg{seq: seq}
		cfg, err := config.Load(d.Home)
		configBroken := err != nil
		errs := []error{err}

		msg.cards[0].state, err = scheduleState(d, cfg.Schedule)
		errs = append(errs, err)
		if configBroken {
			msg.cards[0].state = "Unknown"
		}

		entries, broken := trash.Open(d.Home).List()
		errs = append(errs, firstProblem(broken))
		msg.cards[1].state = "Empty"
		if len(entries) > 0 {
			bytes := int64(0)
			for _, e := range entries {
				bytes += e.Size
			}
			msg.cards[1] = card{text.Count(len(entries), "item"), text.Size(bytes)}
		}

		applied, err := settings.StatuslineApplied(d.Dir.Settings(), d.Home)
		errs = append(errs, err)
		switch {
		case configBroken:
			msg.cards[2].state = "Unknown"
		case applied:
			msg.cards[2] = card{presetTitle(cfg.Statusline.Preset), "applied"}
		default:
			msg.cards[2].state = "Not applied"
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

func scheduleState(d Deps, when config.Schedule) (string, error) {
	if d.Scheduler == nil {
		return "No scheduler", nil
	}
	status, err := d.Scheduler.Status()
	switch {
	case err != nil:
		return "Unknown", err
	case !status.Installed:
		return "Schedule off", nil
	}
	return dayName(schedule.Next(when, d.Now()), d.Now()), nil
}

func dayName(at, now time.Time) string {
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch date(at) {
	case date(now):
		return "Today " + at.Format("15:04")
	case date(now.AddDate(0, 0, 1)):
		return "Tomorrow " + at.Format("15:04")
	}
	return at.Format("Mon 15:04")
}

func (o *overview) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case overviewLoadedMsg:
		if msg.seq == o.seq {
			o.cards, o.lastRun, o.err = msg.cards, msg.lastRun, msg.err
		}
	case overviewScannedMsg:
		if msg.seq == o.seq {
			o.ready = msg.ready
		}
	}
	return nil
}

func (o *overview) View(width, height int, _ bool) content {
	cards := o.cards
	cards[0].detail = o.ready
	title := gradientText("ClaudeMate")
	if width >= logoWidth {
		title = gradientText(logo)
	}
	info := strings.Join([]string{
		styleFaint.Render("Version    ") + styleGood.Render(o.deps.Version),
		styleFaint.Render("License    ") + license,
		styleFaint.Render("Author     ") + author,
		styleFaint.Render("Source     ") + styleInfo.Underline(true).Render(sourceURL),
	}, "\n")
	above := []string{title, styleFaint.Render(tagline), info}
	boxes, hits := drawCards(cards, width)
	if height < 19 || o.err != nil {
		above = []string{title, info}
		boxes, hits = listCards(cards, width)
	}
	body := "\n" + strings.Join(above, "\n\n") + "\n\n"
	for i := range hits {
		hits[i].line += strings.Count(body, "\n")
	}
	body += boxes
	if o.lastRun != "" {
		body += "\n\n" + styleFaint.Render(o.lastRun)
	}
	return content{body: body, hits: hits, feedback: strings.TrimPrefix(o.status(), "\n")}
}

func cardColors() []color.Color { return []color.Color{theme.good, theme.warn, theme.info} }

// drawCards returns the cards and the cells of each one that can be clicked.
func drawCards(cards [3]card, width int) (string, []hit) {
	const smallest = 18 // "Tomorrow 12:00" and the border
	if width < 3*smallest {
		return listCards(cards, width)
	}
	gap := min(1, (width-3*smallest)/2)
	size := min((width-2*gap)/3, 24)
	var boxes []string
	var hits []hit
	for i, c := range cards {
		from := i * (size + gap)
		for line := range 5 {
			hits = append(hits, hit{line, from, from + size, func() tea.Cmd { return jumpTo(i + 1) }})
		}
		if i > 0 {
			boxes = append(boxes, strings.Repeat(" ", gap))
		}
		tint := cardColors()[i]
		inner := size - 4
		boxes = append(boxes, lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(tint).
			Width(size).Padding(0, 1).Render(
			lipgloss.NewStyle().Foreground(tint).Bold(true).Render(places[i+1])+"\n"+
				styleBold.Render(column(c.state, inner))+"\n"+styleFaint.Render(column(c.detail, inner))))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, boxes...), hits
}

func listCards(cards [3]card, width int) (string, []hit) {
	var lines []string
	var hits []hit
	for i, c := range cards {
		line := lipgloss.NewStyle().Foreground(cardColors()[i]).Bold(true).Render(column(places[i+1], 13)) + c.state
		if c.detail != "" {
			line += styleFaint.Render(" · " + c.detail)
		}
		lines = append(lines, line)
		hits = append(hits, hit{i, 0, width, func() tea.Cmd { return jumpTo(i + 1) }})
	}
	return strings.Join(lines, "\n"), hits
}

func (o *overview) Keys() string { return "" }

func (o *overview) Help() string {
	return "Cleanup      choose what is cleaned and when\n" +
		"Trash        restore or delete cleaned sessions\n" +
		"Status line  design the status line of Claude Code\n\n" +
		"up, down     move\nenter        open\nmouse        click a screen, a card, or a key\nq            quit"
}
