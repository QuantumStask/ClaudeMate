package tui

import (
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"

	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
	"github.com/QuantumStask/ClaudeMate/internal/settings"
	"github.com/QuantumStask/ClaudeMate/internal/statusline"
)

var separators = []string{" │ ", " | ", " · ", "  "}

var componentTitles = map[string]string{
	"model":      "Model",
	"directory":  "Directory",
	"git_branch": "Git branch",
	"context":    "Context",
	"lines":      "Lines changed",
	"pr":         "Pull request",
	"cost":       "Session cost",
	"limit_5h":   "5-hour limit",
	"limit_7d":   "7-day limit",
}

var componentColors = map[string]lipgloss.Style{
	"auto":    lipgloss.NewStyle(),
	"default": lipgloss.NewStyle(),
	"red":     lipgloss.NewStyle().Foreground(lipgloss.Red),
	"green":   lipgloss.NewStyle().Foreground(lipgloss.Green),
	"yellow":  lipgloss.NewStyle().Foreground(lipgloss.Yellow),
	"blue":    lipgloss.NewStyle().Foreground(lipgloss.Blue),
	"magenta": lipgloss.NewStyle().Foreground(lipgloss.Magenta),
	"cyan":    lipgloss.NewStyle().Foreground(lipgloss.Cyan),
	"gray":    lipgloss.NewStyle().Foreground(lipgloss.BrightBlack),
}

func presetTitle(name string) string {
	return strings.ToUpper(name[:1]) + name[1:]
}

type statuslineScreen struct {
	base
	line, saved config.Statusline
	applied     bool
	cursor      int
}

type statuslineStateMsg struct {
	applied bool
	err     error
}

type statuslineChangedMsg struct {
	note  string
	saved *config.Statusline // set when the design was stored
	err   error
}

func newStatusline(d Deps) screen {
	s := &statuslineScreen{base: base{deps: d}}
	cfg, err := config.Load(d.Home)
	if err != nil {
		cfg = config.Default()
		s.err = err
	}
	s.line = cfg.Statusline
	s.saved = s.line
	// Edits change elements in place, so the two must not share them.
	s.line.Components = slices.Clone(s.line.Components)
	return s
}

func (s *statuslineScreen) Init() tea.Cmd {
	d := s.deps
	return func() tea.Msg {
		applied, err := settings.StatuslineApplied(d.Dir.Settings(), d.Home)
		return statuslineStateMsg{applied, err}
	}
}

func (s *statuslineScreen) dirty() bool { return !reflect.DeepEqual(s.line, s.saved) }

func (s *statuslineScreen) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case statuslineStateMsg:
		s.applied = msg.applied
		if msg.err != nil {
			s.err = msg.err
		}
	case statuslineChangedMsg:
		s.finish(msg.note, msg.err)
		if msg.saved != nil {
			s.saved = *msg.saved
		}
		return s.Init()
	}
	return nil
}

func (s *statuslineScreen) Press(key string) tea.Cmd {
	if cmd, done := s.blocked(key); done {
		return cmd
	}
	return s.key(key)
}

func (s *statuslineScreen) Leave(then tea.Cmd) tea.Cmd { return s.leave(s.dirty(), then) }

func (s *statuslineScreen) key(key string) tea.Cmd {
	count := len(s.line.Components)
	switch {
	case key == "up" || key == "k":
		s.cursor = move(s.cursor, -1, count)
	case key == "down" || key == "j":
		s.cursor = move(s.cursor, 1, count)
	case key == "left" || key == "h":
		s.selectPreset(cycle(config.PresetNames, s.line.Preset, -1))
	case key == "right":
		s.selectPreset(cycle(config.PresetNames, s.line.Preset, 1))
	case key == "|":
		s.line.Separator = cycle(separators, s.line.Separator, 1)
	case key == "i":
		s.nextIcons()
	case key == "s":
		return s.apply()
	case key == "u":
		return s.undo()
	case key == "esc":
		return s.Leave(closeScreen)
	case key == "q":
		return s.Leave(tea.Quit)
	case count > 0:
		s.edit(key)
	}
	return nil
}

func (s *statuslineScreen) selectPreset(name string) {
	s.line.Preset = name
	s.line.Components, _ = config.Preset(name)
}

// nextIcons goes from symbols to Nerd Font icons, to none, and back.
func (s *statuslineScreen) nextIcons() {
	switch {
	case !s.line.Icons:
		s.line.Icons, s.line.NerdFont = true, false
	case !s.line.NerdFont:
		s.line.NerdFont = true
	default:
		s.line.Icons, s.line.NerdFont = false, false
	}
}

func iconsTitle(c config.Statusline) string {
	switch {
	case !c.Icons:
		return "icons: off"
	case c.NerdFont:
		return "icons: Nerd Font"
	}
	return "icons: symbols"
}

func (s *statuslineScreen) edit(key string) {
	selected := &s.line.Components[s.cursor]
	switch {
	case isSpace(key):
		selected.Enabled = !selected.Enabled
	case !selected.Enabled && (key == "c" || key == "l" || key == "b"):
		return // the change would not be visible
	case key == "c":
		selected.Color = cycle(config.Colors, selected.Color, 1)
		if selected.Color == config.ColorAuto && !config.HasBar(selected.ID) {
			selected.Color = cycle(config.Colors, selected.Color, 1)
		}
	case key == "b":
		if !config.HasBar(selected.ID) {
			return
		}
		selected.Bar = !selected.Bar
	case key == "l":
		selected.Line = 3 - selected.Line
	case key == "J" || key == "K":
		step := 1
		if key == "K" {
			step = -1
		}
		to := move(s.cursor, step, len(s.line.Components))
		if to == s.cursor {
			return
		}
		other := &s.line.Components[to]
		*selected, *other = *other, *selected
		s.cursor = to
	default:
		return
	}
	s.line.Preset = config.PresetCustom
}

func (s *statuslineScreen) apply() tea.Cmd {
	s.start("Applying...")
	d, line := s.deps, s.line
	line.Components = slices.Clone(line.Components)
	return func() tea.Msg {
		if err := schedule.ValidateExe(d.Exe); err != nil {
			return statuslineChangedMsg{err: err}
		}
		command, err := settings.Command(d.Exe, homeArgument(d.Home), runtime.GOOS)
		if err != nil {
			return statuslineChangedMsg{err: err}
		}
		if err := updateConfig(d.Home, func(c *config.Config) { c.Statusline = line }); err != nil {
			return statuslineChangedMsg{err: err}
		}
		err = settings.ApplyStatusline(d.Dir.Settings(), d.Home, command)
		return statuslineChangedMsg{"Applied. Claude Code shows it after the next message.", &line, err}
	}
}

// homeArgument returns home when it is not the default. Claude Code may run
// without the CLAUDEMATE_HOME that is set here.
func homeArgument(home string) string {
	if standard, err := config.DefaultHome(); err == nil && standard == home {
		return ""
	}
	return home
}

func (s *statuslineScreen) undo() tea.Cmd {
	s.start("Restoring...")
	d := s.deps
	return func() tea.Msg {
		err := settings.RemoveStatusline(d.Dir.Settings(), d.Home)
		return statuslineChangedMsg{note: "Removed. Your earlier setting is back.", err: err}
	}
}

func (s *statuslineScreen) View(width, height int, active bool) content {
	var hits []hit
	click := func(line, from, to int, do func() tea.Cmd) { hits = append(hits, hit{line, from, to, do}) }
	presets := " "
	names := config.PresetNames
	if !slices.Contains(names, s.line.Preset) {
		names = append(slices.Clone(names), s.line.Preset)
	}
	for _, name := range names {
		if from := ansi.StringWidth(presets) + 1; name != config.PresetCustom {
			click(2, from, from+len(name)+2, func() tea.Cmd {
				s.selectPreset(name)
				return nil
			})
		}
		if name == s.line.Preset {
			presets += " " + pill("["+presetTitle(name)+"]")
		} else {
			presets += " " + styleFaint.Render(" "+presetTitle(name)+" ")
		}
	}
	icons := iconsTitle(s.line)
	click(4, 7, 7+len(icons), func() tea.Cmd { return s.Press("i") })
	lines := []string{"", heading("PRESET"), presets, "", heading("PARTS") + styleFaint.Render("  "+icons)}
	focus := len(lines) + s.cursor
	for i, c := range s.line.Components {
		part := toggle(c.Enabled) + "  " + column(componentTitles[c.ID], 15)
		for _, zone := range []struct {
			from, to int
			key      string
		}{{0, 25, "space"}, {25, 34, "l"}, {34, 45, "c"}, {45, 50, "b"}} {
			if c.Enabled || zone.key == "space" {
				click(len(lines), zone.from, zone.to, func() tea.Cmd {
					s.cursor = i
					return s.Press(zone.key)
				})
			}
		}
		if c.Enabled {
			part += styleFaint.Render("line "+strconv.Itoa(c.Line)) + "   " + componentColors[c.Color].Render(column("■ "+c.Color, 11))
			if config.HasBar(c.ID) {
				part += styleInfo.Render(map[bool]string{true: "bar", false: "text"}[c.Bar])
			}
		}
		lines = append(lines, row(part, active && i == s.cursor, width))
	}
	state := "not applied"
	switch {
	case s.dirty():
		state = "press s to apply"
	case s.applied:
		state = "applied"
	}
	preview := statusline.Render(statusline.Sample(), s.line, 0, statusline.SampleTime)
	if preview == "" {
		preview = styleFaint.Render("nothing is turned on")
	}
	preview = "\n" + heading("PREVIEW") + styleFaint.Render("  ("+state+")") + "\n" + wrapParts(preview, s.line.Separator, max(1, width))
	c := content{body: strings.Join(lines, "\n"), hits: hits, focus: focus, feedback: s.status()}
	// The preview stays in sight while the parts scroll, unless it would leave
	// no room for them or for a question.
	if height >= 12 {
		c.feedback = preview + c.feedback
	} else {
		c.body += "\n" + preview
	}
	return c
}

// wrapParts breaks lines only at separators, so that a part stays in one piece
// when it fits.
func wrapParts(line, separator string, width int) string {
	const hard = "\u00a0" // a space where lines do not break
	line = strings.ReplaceAll(line, " ", hard)
	line = strings.ReplaceAll(line, strings.ReplaceAll(separator, " ", hard), separator)
	return strings.ReplaceAll(lipgloss.Wrap(line, width, ""), hard, " ")
}

func (s *statuslineScreen) Keys() string {
	return "←/→ preset   space toggle   b bar   i icons   c color   l line   J/K reorder   | separator   s apply   u undo   esc back"
}

func (s *statuslineScreen) Help() string {
	return "left, right  choose a preset\nup, down     move\nspace        turn a part on or off\n" +
		"b            show a percentage as a bar or as text\ni            switch the icons: symbols, Nerd Font, or off\n" +
		"c            change the color; auto is green, yellow from 50%, red from 80%\n" +
		"l            switch between line 1 and 2\nJ, K         move a part down or up\n" +
		"|            change the separator\ns            save and use in Claude Code\n" +
		"u            bring back the previous status line\nesc          back\nq            quit\n\n" +
		"Nerd Font icons need such a font in the terminal. Claude Code reports limits only for paid plans, after the first answer of a session."
}
