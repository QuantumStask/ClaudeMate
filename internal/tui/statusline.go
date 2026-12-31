package tui

import (
	"reflect"
	"runtime"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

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
	"context":    "Context %",
	"lines":      "Lines changed",
	"pr":         "Pull request",
	"cost":       "Session cost",
	"limit_5h":   "5-hour limit",
	"limit_7d":   "7-day limit",
}

var componentColors = map[string]lipgloss.Style{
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

func (s *statuslineScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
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
		return s, s.Init()
	case tea.KeyPressMsg:
		if cmd, done := s.blocked(msg.String()); done {
			return s, cmd
		}
		return s, s.key(msg.String())
	}
	return s, nil
}

func (s *statuslineScreen) key(key string) tea.Cmd {
	count := len(s.line.Components)
	switch {
	case key == "up" || key == "k":
		s.cursor = move(s.cursor, -1, count)
	case key == "down" || key == "j":
		s.cursor = move(s.cursor, 1, count)
	case key == "left" || key == "h":
		s.selectPreset(-1)
	case key == "right":
		s.selectPreset(1)
	case key == "|":
		s.line.Separator = cycle(separators, s.line.Separator, 1)
	case key == "s":
		return s.apply()
	case key == "u":
		return s.undo()
	case key == "esc":
		return s.leave(s.dirty(), show(newHome(s.deps, 2)))
	case key == "q":
		return s.leave(s.dirty(), tea.Quit)
	case count > 0:
		s.edit(key)
	}
	return nil
}

func (s *statuslineScreen) selectPreset(step int) {
	s.line.Preset = cycle(config.PresetNames, s.line.Preset, step)
	s.line.Components, _ = config.Preset(s.line.Preset)
}

func (s *statuslineScreen) edit(key string) {
	selected := &s.line.Components[s.cursor]
	switch {
	case isSpace(key):
		selected.Enabled = !selected.Enabled
	case !selected.Enabled && (key == "c" || key == "l"):
		return // the change would not be visible
	case key == "c":
		selected.Color = cycle(config.Colors, selected.Color, 1)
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

func (s *statuslineScreen) View(width, _ int) string {
	var body strings.Builder
	body.WriteString("Preset:")
	names := config.PresetNames
	if !slices.Contains(names, s.line.Preset) {
		names = append(slices.Clone(names), s.line.Preset)
	}
	for _, name := range names {
		if name == s.line.Preset {
			body.WriteString("  " + styleAccent.Render("["+presetTitle(name)+"]"))
		} else {
			body.WriteString("  " + presetTitle(name))
		}
	}
	body.WriteString("\n\n")
	for i, c := range s.line.Components {
		body.WriteString(pointer(i == s.cursor) + checkbox(c.Enabled) + " " + column(componentTitles[c.ID], 15))
		if c.Enabled {
			body.WriteString("line " + string(rune('0'+c.Line)) + "   " + componentColors[c.Color].Render(c.Color))
		}
		body.WriteString("\n")
	}
	preview := statusline.Render(statusline.Sample(), s.line, 0)
	preview = fit(preview, max(1, min(width, maxWidth)-5))
	if preview == "" {
		preview = styleFaint.Render("nothing is turned on")
	}
	state := "not applied"
	switch {
	case s.dirty():
		state = "press s to apply"
	case s.applied:
		state = "applied"
	}
	body.WriteString("\nPreview " + styleFaint.Render("("+state+")") + "\n" + preview)
	return frame("Statusline", body.String()+s.status(),
		"←/→ preset   space toggle   J/K reorder   c color   l line   | separator   s apply   u undo   esc back", width)
}

func (s *statuslineScreen) Help() string {
	return "left, right  choose a preset\nup, down     move\nspace        turn a part on or off\n" +
		"J, K         move a part down or up\nc            change the color\nl            switch between line 1 and 2\n" +
		"|            change the separator\ns            save and use in Claude Code\n" +
		"u            bring back the previous status line\nesc          back\nq            quit"
}
