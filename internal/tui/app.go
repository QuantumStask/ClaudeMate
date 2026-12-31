// Package tui is the interactive interface of ClaudeMate.
package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
)

// Deps is what the screens work with. Scheduler is nil when the system has none.
type Deps struct {
	Home      string // absolute ClaudeMate data directory
	Exe       string // absolute path of this program
	Dir       claudedir.Dir
	Scheduler schedule.Scheduler
	Now       func() time.Time
}

// Run shows the interface until the user quits.
func Run(d Deps) error {
	_, err := tea.NewProgram(newApp(d)).Run()
	return err
}

// app owns the window and shows one screen at a time.
type app struct {
	deps          Deps
	screen        screen
	width, height int
	help          bool
}

func newApp(d Deps) *app { return &app{deps: d, screen: newHome(d, 0)} }

func (a *app) Init() tea.Cmd { return a.screen.Init() }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
	case showMsg:
		a.screen = msg.screen
		return a, a.screen.Init()
	case tea.KeyPressMsg:
		switch {
		case msg.String() == "ctrl+c":
			return a, tea.Quit
		case a.help:
			a.help = false
			return a, nil
		case msg.String() == "?":
			a.help = true
			return a, nil
		}
	}
	var cmd tea.Cmd
	a.screen, cmd = a.screen.Update(msg)
	return a, cmd
}

func (a *app) View() tea.View {
	content := ""
	switch {
	case a.width == 0: // the size is not known yet
	case a.help:
		content = frame("Help", a.screen.Help(), "any key close", a.width)
	default:
		content = a.screen.View(a.width, a.height)
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "ClaudeMate"
	return v
}
