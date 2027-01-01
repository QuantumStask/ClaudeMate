package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// click handles a left click at a cell of the terminal. Everything else that
// the mouse can reach has a key, and a click does what that key does.
func (a *app) click(x, y int) tea.Cmd {
	if a.help {
		a.help = false
		return nil
	}
	l, c := a.compose()
	if l.width < 1 {
		return nil
	}
	if at, ok := l.placeAt(x, y); ok {
		return a.jump(at)
	}
	top, left := 1, panelSides/2
	if l.wide {
		left += sidebarWidth
	} else {
		top++ // the tabs
	}
	if below := y - (top + l.height + 1); below >= 0 {
		if key := helpKey(c.help, l.total, x, below); key != "" {
			return a.press(key)
		}
		return nil
	}
	if a.screen.Blocked() || y < top || y >= top+l.height {
		return nil
	}
	first, room := window(c, strings.Count(c.body, "\n")+1, l.height-len(feedbackLines(c, l.width, l.height)))
	line, column := y-top, x-left
	if line >= room || column < 0 || column >= l.width {
		return nil
	}
	for _, h := range c.hits {
		if h.line == first+line && column >= h.from && column < h.to {
			a.open = a.at > 0
			return h.do()
		}
	}
	return nil
}

// jump opens a place. An open screen may ask about unsaved changes first.
func (a *app) jump(at int) tea.Cmd {
	if !a.open {
		return jumpTo(at)
	}
	if at == a.at || a.screen.Blocked() {
		return nil
	}
	return a.screen.Leave(jumpTo(at))
}

// jumpMsg shows a place and opens it.
type jumpMsg struct{ at int }

func jumpTo(at int) tea.Cmd { return func() tea.Msg { return jumpMsg{at} } }

// placeAt finds the entry of the sidebar or of the tabs at a cell.
func (l layout) placeAt(x, y int) (int, bool) {
	if !l.wide {
		from := 0
		for i, name := range places {
			to := from + len(name) + 2
			if y == 0 && x >= from && x < to {
				return i, true
			}
			from = to
		}
		return 0, false
	}
	if x < 1 || x >= sidebarWidth-1 || y > l.height {
		return 0, false
	}
	for i := range places {
		row := 1 + i
		if hasRobot(l.height) {
			row = 2 + len(mascotPixels)/2 + 2*i
		}
		if y == row {
			return i, true
		}
	}
	return 0, false
}

// helpKey returns the key of the help entry at a cell of the wrapped help. In
// an entry for two keys, such as "J/K", the second one starts after the slash.
func helpKey(help string, width, x, y int) string {
	lines := strings.Split(ansi.Strip(wrapHelp(help, width)), "\n")
	if y >= len(lines) {
		return ""
	}
	from := 1
	for _, entry := range strings.Split(lines[y][1:], "   ") {
		to := from + ansi.StringWidth(entry)
		if x >= from && x < to {
			key, _, _ := strings.Cut(entry, " ")
			if one, two, ok := strings.Cut(key, "/"); ok {
				key = one
				if x > from+ansi.StringWidth(one) {
					key = two
				}
			}
			if name, ok := arrowKeys[key]; ok {
				return name
			}
			return key
		}
		from = to + 3
	}
	return ""
}

var arrowKeys = map[string]string{"↑": "up", "↓": "down", "←": "left", "→": "right"}
