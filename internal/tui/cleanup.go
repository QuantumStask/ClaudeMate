package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/QuantumStask/ClaudeMate/internal/cleanup"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
	"github.com/QuantumStask/ClaudeMate/internal/text"
	"github.com/QuantumStask/ClaudeMate/internal/trash"
)

const (
	rowOld = iota
	rowEmpty
	rowMissing
	rowAux
	rowSchedule
	rowTrashDays
	cleanupRows
)

const (
	// scanDelay avoids a scan for every step while a key is held down.
	scanDelay = 150 * time.Millisecond
	timeStep  = 30 // minutes
)

type cleanupScreen struct {
	base
	rules, savedRules config.Cleanup
	when, savedWhen   config.Schedule
	cursor            int
	seq               int64
	plan              []cleanup.Candidate
	total             int64 // size of everything that was scanned
	expired           int   // trash entries a run deletes for good
	planErr           error
	loadErr           error // the rules on screen are not the user's
	scanning          bool
	warning           string
	preview           *viewport.Model
}

type (
	scanDueMsg  struct{ seq int64 }
	scanDoneMsg struct {
		seq     int64
		plan    []cleanup.Candidate
		total   int64
		expired int
		err     error
	}
	jobStatusMsg struct{ warning string }
	ranMsg       struct {
		result cleanup.Result
		err    error
	}
	savedMsg struct {
		rules config.Cleanup
		// when is shown; stored is what config.json holds now.
		when, stored config.Schedule
		err          error
	}
	saveFailedMsg struct{ err error }
)

func newCleanup(d Deps) screen {
	c := &cleanupScreen{base: base{deps: d}}
	cfg, err := config.Load(d.Home)
	if err != nil {
		cfg = config.Default()
		c.loadErr, c.err = err, err
	}
	c.rules, c.savedRules = cfg.Cleanup, cfg.Cleanup
	c.when, c.savedWhen = cfg.Schedule, cfg.Schedule
	return c
}

func (c *cleanupScreen) Init() tea.Cmd {
	return tea.Batch(c.scan(), c.checkJob())
}

func (c *cleanupScreen) scan() tea.Cmd {
	c.seq, c.scanning = nextSeq(), true
	return c.scanNow()
}

func (c *cleanupScreen) scanNow() tea.Cmd {
	seq, d, rules := c.seq, c.deps, c.rules
	return func() tea.Msg {
		plan, total, err := cleanup.Scan(d.Dir, rules, d.Now())
		expired := trash.Open(d.Home).Expired(rules.TrashAge(), d.Now())
		return scanDoneMsg{seq, plan, total, len(expired), err}
	}
}

func (c *cleanupScreen) scanSoon() tea.Cmd {
	c.seq, c.scanning = nextSeq(), true
	seq := c.seq
	return tea.Tick(scanDelay, func(time.Time) tea.Msg { return scanDueMsg{seq} })
}

// checkJob compares the registered job with the settings and this program.
func (c *cleanupScreen) checkJob() tea.Cmd {
	d, enabled := c.deps, c.savedWhen.Enabled
	return func() tea.Msg {
		if d.Scheduler == nil {
			return jobStatusMsg{"This system has no supported scheduler"}
		}
		status, err := d.Scheduler.Status()
		switch {
		case err != nil:
			return jobStatusMsg{"Schedule unknown: " + err.Error()}
		case status.Installed != enabled && enabled:
			return jobStatusMsg{"The schedule is not registered, press s to update"}
		case status.Installed != enabled:
			return jobStatusMsg{"A schedule is still registered, press s to update"}
		case status.Installed && status.Exe != "" && !samePath(status.Exe, d.Exe):
			return jobStatusMsg{"Schedule points to another copy, press s to update"}
		}
		return jobStatusMsg{}
	}
}

func samePath(a, b string) bool {
	real := func(path string) string {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return resolved
		}
		return filepath.Clean(path)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(real(a), real(b))
	}
	return real(a) == real(b)
}

func (c *cleanupScreen) dirty() bool { return c.rules != c.savedRules || c.when != c.savedWhen }

func (c *cleanupScreen) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case scanDueMsg:
		if msg.seq == c.seq {
			return c.scanNow()
		}
	case scanDoneMsg:
		if msg.seq == c.seq {
			c.plan, c.total, c.expired = msg.plan, msg.total, msg.expired
			c.planErr, c.scanning = msg.err, false
		}
	case jobStatusMsg:
		c.warning = msg.warning
	case ranMsg:
		c.finish("", msg.err)
		if msg.err == nil || len(msg.result.Moved) > 0 || msg.result.Purged > 0 {
			c.note = runNote(msg.result)
		}
		return c.scan()
	case savedMsg:
		c.rules, c.savedRules = msg.rules, msg.rules
		c.when, c.savedWhen = msg.when, msg.stored
		c.finish("Saved", msg.err)
		return c.checkJob()
	case saveFailedMsg:
		c.finish("", msg.err)
	}
	return nil
}

func (c *cleanupScreen) Press(key string) tea.Cmd {
	if c.preview != nil {
		return c.previewKey(key)
	}
	if cmd, done := c.blocked(key); done {
		return cmd
	}
	return c.key(key)
}

func (c *cleanupScreen) Leave(then tea.Cmd) tea.Cmd {
	c.preview = nil // it would hide the question
	return c.leave(c.dirty(), then)
}

func runNote(r cleanup.Result) string {
	note := fmt.Sprintf("Moved %s, %s", text.Count(len(r.Moved), "item"), text.Size(r.Bytes))
	if len(r.Skipped) > 0 {
		note += fmt.Sprintf(". Skipped %d changed or in use", len(r.Skipped))
	}
	if r.Purged > 0 {
		note += ". Deleted " + text.Count(r.Purged, "expired item")
	}
	return note
}

func (c *cleanupScreen) key(key string) tea.Cmd {
	rules := c.rules
	switch {
	case key == "up" || key == "k":
		c.cursor = move(c.cursor, -1, cleanupRows)
	case key == "down" || key == "j":
		c.cursor = move(c.cursor, 1, cleanupRows)
	case isSpace(key):
		c.toggle()
	case key == "left" || key == "h":
		c.adjust(-1)
	case key == "right" || key == "l":
		c.adjust(1)
	case key == "w" && c.cursor == rowSchedule:
		c.nextDay()
	case key == "p" && !c.scanning && len(c.plan) > 0:
		c.openPreview()
	case key == "r" && !c.scanning && len(c.plan) > 0:
		c.askRun()
	case key == "s":
		return c.save()
	case key == "esc":
		return c.Leave(closeScreen)
	case key == "q":
		return c.Leave(tea.Quit)
	}
	if c.rules != rules {
		return c.scanSoon()
	}
	return nil
}

func (c *cleanupScreen) askRun() {
	if c.loadErr != nil {
		c.err = c.loadErr
		return
	}
	action := "Move " + c.matches(" (", ")") + " to trash"
	if c.expired > 0 {
		action += " and permanently delete " + text.Count(c.expired, "expired item")
	}
	c.ask = &question{action + "? y/n", c.run}
}

func (c *cleanupScreen) toggle() {
	switch c.cursor {
	case rowOld:
		c.rules.OldSessions = !c.rules.OldSessions
	case rowEmpty:
		c.rules.EmptySessions = !c.rules.EmptySessions
	case rowMissing:
		c.rules.MissingProjects = !c.rules.MissingProjects
	case rowAux:
		c.rules.AuxFiles = !c.rules.AuxFiles
	case rowSchedule:
		if c.deps.Scheduler != nil {
			c.when.Enabled = !c.when.Enabled
		}
	}
}

func (c *cleanupScreen) adjust(step int) {
	const minutesPerDay = 24 * 60
	switch c.cursor {
	case rowOld:
		c.rules.OldDays = max(1, min(c.rules.OldDays+step, config.MaxDays))
	case rowTrashDays:
		c.rules.TrashDays = max(1, min(c.rules.TrashDays+step, config.MaxDays))
	case rowSchedule:
		at := (c.when.Hour*60 + c.when.Minute + step*timeStep + minutesPerDay) % minutesPerDay
		c.when.Hour, c.when.Minute = at/60, at%60
	}
}

// nextDay goes from daily through the days of the week and back to daily.
func (c *cleanupScreen) nextDay() {
	switch {
	case !c.when.Weekly:
		c.when.Weekly, c.when.Weekday = true, 0
	case c.when.Weekday < 6:
		c.when.Weekday++
	default:
		c.when.Weekly, c.when.Weekday = false, 0
	}
}

func (c *cleanupScreen) run() tea.Cmd {
	c.start("Cleaning...")
	d, rules := c.deps, c.rules
	return func() tea.Msg {
		result, err := cleanup.Run(d.Dir, d.Home, rules, d.Now())
		return ranMsg{result, err}
	}
}

func (c *cleanupScreen) save() tea.Cmd {
	if c.loadErr != nil {
		c.err = c.loadErr
		return nil
	}
	c.start("Saving...")
	d, rules, when := c.deps, c.rules, c.when
	return func() tea.Msg {
		store := func() error {
			return updateConfig(d.Home, func(cfg *config.Config) { cfg.Cleanup, cfg.Schedule = rules, when })
		}
		// The rules come first, so a new job never starts with the old ones.
		if err := store(); err != nil {
			return saveFailedMsg{err}
		}
		stored := when
		err := applySchedule(d, when)
		if err != nil && when.Enabled {
			when.Enabled = false
			storeErr := store()
			if storeErr == nil {
				stored = when
			}
			err = errors.Join(fmt.Errorf("the schedule could not be turned on: %w", err), storeErr)
		}
		return savedMsg{rules, when, stored, err}
	}
}

func applySchedule(d Deps, when config.Schedule) error {
	if d.Scheduler == nil {
		if when.Enabled {
			return schedule.ErrUnsupported
		}
		return nil
	}
	if !when.Enabled {
		return d.Scheduler.Remove()
	}
	return d.Scheduler.Install(schedule.Job{Exe: d.Exe, ClaudeDir: d.Dir.Root, Home: d.Home, When: when})
}

func (c *cleanupScreen) openPreview() {
	var lines []string
	for _, item := range c.plan {
		name := text.Clean(item.CWD)
		if item.SessionID == "" {
			name = text.Count(len(item.Paths), "file")
		} else if name == "" {
			name = item.SessionID
		}
		age := int(c.deps.Now().Sub(item.Modified).Hours() / 24)
		lines = append(lines, fmt.Sprintf("%4dd  %7s  %s  %s",
			age, text.Size(item.Size), column(item.Reason, 25), name))
	}
	v := viewport.New()
	v.SetContent(strings.Join(lines, "\n"))
	c.preview = &v
}

func (c *cleanupScreen) previewKey(key string) tea.Cmd {
	switch key {
	case "esc", "p":
		c.preview = nil
	case "q":
		return c.Leave(tea.Quit)
	case "up", "k":
		c.preview.ScrollUp(1)
	case "down", "j":
		c.preview.ScrollDown(1)
	case "pgup", "b":
		c.preview.PageUp()
	case "pgdown", "f", "space":
		c.preview.PageDown()
	case "u", "ctrl+u":
		c.preview.HalfPageUp()
	case "d", "ctrl+d":
		c.preview.HalfPageDown()
	}
	return nil
}

// matches describes the plan; before and after go around the size.
func (c *cleanupScreen) matches(before, after string) string {
	sessions, others, bytes := 0, 0, int64(0)
	for _, item := range c.plan {
		if item.SessionID != "" {
			sessions++
		} else {
			others++
		}
		bytes += item.Size
	}
	name, size, _ := strings.Cut(summary(sessions, others, bytes), " · ")
	return name + before + size + after
}

func whenText(s config.Schedule) string {
	day := "Daily"
	if s.Weekly {
		day = "Every " + time.Weekday(s.Weekday).String()[:3]
	}
	return fmt.Sprintf("%s at %02d:%02d", day, s.Hour, s.Minute)
}

// valueColumn is where the value of a row starts: after the mark, the name, the
// switch, and a space.
const valueColumn = 2 + 25 + 6 + 1

// line is where View draws a row.
func (c *cleanupScreen) line(row int) int {
	if row >= rowSchedule {
		return row + 4 // below the second heading
	}
	return row + 2
}

func (c *cleanupScreen) View(width, height int, active bool) content {
	if c.preview != nil {
		c.preview.SetWidth(max(1, width))
		c.preview.SetHeight(max(1, min(height-3, c.preview.TotalLineCount())))
		return content{body: "\n" + heading("PREVIEW") + "  " + c.matches(" · ", "") + "\n" + c.preview.View()}
	}
	value := func(at int, s string) string {
		if active && at == c.cursor {
			return "‹ " + s + " ›"
		}
		return "  " + styleAsk.Render(s)
	}
	var hits []hit
	click := func(at, from, to int, key string) {
		hits = append(hits, hit{c.line(at), from, to, func() tea.Cmd {
			c.cursor = at
			return c.Press(key)
		}})
	}
	// The arrows around the selected value change it. Elsewhere on a value, a
	// click selects the row.
	clickValue := func(at int, s string) {
		if active && at == c.cursor {
			end := valueColumn + ansi.StringWidth(s) + 2
			click(at, valueColumn-1, valueColumn+2, "left")
			click(at, end, end+3, "right")
		}
		click(at, valueColumn-1, width, "")
	}
	rule := func(at int, name string, on bool, extra string) string {
		s := column(name, 25) + toggle(on)
		click(at, 0, valueColumn-1, "space")
		if extra != "" {
			s += " " + value(at, extra)
			clickValue(at, extra)
		}
		return row(s, active && at == c.cursor, width)
	}
	click(rowTrashDays, 0, valueColumn-1, "")
	clickValue(rowTrashDays, text.Count(c.rules.TrashDays, "day"))
	lines := []string{"", heading("RULES"),
		rule(rowOld, "Older than", c.rules.OldSessions, text.Count(c.rules.OldDays, "day")),
		rule(rowEmpty, "Empty sessions", c.rules.EmptySessions, ""),
		rule(rowMissing, "Missing projects", c.rules.MissingProjects, ""),
		rule(rowAux, "Debug and snapshot files", c.rules.AuxFiles, ""),
		"", heading("SCHEDULE"),
		rule(rowSchedule, "Clean automatically", c.when.Enabled, whenText(c.when)),
		row(column("Keep in trash", 32)+value(rowTrashDays, text.Count(c.rules.TrashDays, "day")), active && c.cursor == rowTrashDays, width),
		"", heading("READY TO CLEAN")}
	switch {
	case c.scanning:
		lines = append(lines, "  Scanning...")
	case c.planErr != nil:
		lines = append(lines, "  "+styleError.Render(text.Clean(c.planErr.Error())))
	case len(c.plan) == 0:
		lines = append(lines, "  Nothing matches"+styleFaint.Render(" in "+text.Size(c.total)))
	default:
		bytes := int64(0)
		for _, item := range c.plan {
			bytes += item.Size
		}
		part := 0.0
		if c.total > 0 {
			part = float64(bytes) / float64(c.total)
		}
		lines = append(lines, "  "+styleBold.Render(c.matches(" · ", ""))+styleFaint.Render(" of "+text.Size(c.total)),
			"  "+bar(part, max(0, width-8))+styleAccent.Render(fmt.Sprintf(" %3.0f%%", part*100)))
	}
	feedback := ""
	if c.warning != "" {
		feedback += "\n" + styleAsk.Render(text.Clean(c.warning))
	}
	if c.dirty() && c.ask == nil && c.busy == "" {
		feedback += "\n" + styleFaint.Render("Unsaved changes, press s to save")
	}
	if c.ask != nil {
		feedback = "" // the question needs the room
	}
	return content{body: strings.Join(lines, "\n"), hits: hits, focus: c.line(c.cursor), feedback: feedback + c.status()}
}

func (c *cleanupScreen) Keys() string {
	switch {
	case c.preview != nil:
		return "↑/↓ scroll   esc back"
	case c.cursor == rowSchedule:
		return "space toggle   ←/→ time   w day   p preview   r run now   s save   esc back"
	}
	return "space toggle   ←/→ change   p preview   r run now   s save   esc back"
}

func (c *cleanupScreen) Help() string {
	return "up, down     move\nspace        turn a rule or the schedule on or off\n" +
		"left, right  change the days, or the time of the schedule\n" +
		"w            change the day of the schedule\n" +
		"p            list what matches\nr            clean now with the rules on screen, and empty expired trash\n" +
		"s            save and register the schedule\nesc          back\nq            quit\n\n" +
		"Open sessions, sessions changed in the last 24 hours, memory and settings are never cleaned."
}
