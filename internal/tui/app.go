// Package tui is the interactive interface of ClaudeMate.
package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
)

// Deps is what the screens work with. Scheduler is nil when the system has none.
type Deps struct {
	Version   string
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

// constructors has one entry for each of places.
var constructors = []func(Deps) screen{newOverview, newCleanup, newTrash, newStatusline}

// app owns the window. Keys move between the places until one is open; then
// they belong to its screen.
type app struct {
	deps          Deps
	screen        screen
	at            int
	open          bool
	width, height int
	help          bool
}

func newApp(d Deps) *app { return &app{deps: d, screen: newOverview(d)} }

func (a *app) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, a.screen.Init()) }

// visit shows a place with fresh data.
func (a *app) visit(at int) tea.Cmd {
	a.at, a.open = at, false
	a.screen = constructors[at](a.deps)
	return a.screen.Init()
}

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		setBackground(msg.IsDark())
	case closeMsg:
		return a, a.visit(a.at)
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
		case !a.open:
			return a, a.navigate(msg.String())
		}
	}
	return a, a.screen.Update(msg)
}

func (a *app) navigate(key string) tea.Cmd {
	to := a.at
	switch key {
	case "up", "k":
		to = move(a.at, -1, len(places))
	case "down", "j":
		to = move(a.at, 1, len(places))
	case "enter", "right", "l":
		a.open = a.at > 0 // the overview has nothing to change
	case "q":
		return tea.Quit
	}
	if to == a.at {
		return nil
	}
	return a.visit(to)
}

func (a *app) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.WindowTitle = "ClaudeMate"
	if a.width == 0 { // the size is not known yet
		return v
	}
	help := "↑/↓ move   enter open   ? help   q quit"
	if a.open {
		help = a.screen.Keys()
	}
	if a.help {
		help = "any key close"
	}
	l := newLayout(a.width, a.height, help)
	var c content
	if a.help {
		c.body = "\n" + heading("HELP") + "\n" + lipgloss.Wrap(a.screen.Help(), max(1, l.width), "")
	} else {
		c = a.screen.View(l.width, l.height, a.open)
	}
	c.help = help
	v.SetContent(shell(l, c, a.at, a.open, a.deps.Version))
	return v
}
