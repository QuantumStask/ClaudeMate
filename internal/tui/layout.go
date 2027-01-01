package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	sidebarWidth = 19
	minWide      = 80 // below this the sidebar becomes a row of tabs
	maxWidth     = 100
	maxHeight    = 28
	// A panel has a border and two cells of space on the left and right.
	panelSides = 6
)

// content is what a screen shows in the panel.
type content struct {
	body     string
	focus    int    // the line of body that has to stay visible
	feedback string // always visible, at the bottom
	help     string // entries are separated by three spaces
}

type place struct{ icon, name string }

// places are the screens in the order of the sidebar.
var places = []place{{"🏠", "Overview"}, {"🧹", "Cleanup"}, {"📦", "Trash"}, {"🎨", "Status line"}}

func (p place) title() string { return p.icon + " " + p.name }

// layout is the size of the parts for one terminal size.
type layout struct {
	wide          bool
	total         int // width of everything
	width, height int // room for content inside the panel
}

func newLayout(width, height int, help string) layout {
	l := layout{wide: width >= minWide, total: min(width, maxWidth)}
	used := strings.Count(wrapHelp(help, l.total), "\n") + 1 + 2 // the border
	l.width = l.total - panelSides
	if l.wide {
		l.width -= sidebarWidth
	} else {
		used++ // the tabs
	}
	l.height = max(1, min(height, maxHeight)-used)
	return l
}

// shell draws the navigation around the content. at is the current place, and
// open tells whether keys go to the screen or to the navigation.
func shell(l layout, c content, at int, open bool, version string) string {
	help := fit(wrapHelp(c.help, l.total), l.total)
	if l.width < 1 {
		return fit(c.body+"\n"+c.feedback, max(1, l.total))
	}
	panel := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForegroundBlend(append(shades(4), theme.gradient[0])...).
		Padding(0, 2).Width(l.width + panelSides).
		Render(fill(c, l.width, l.height))
	if l.wide {
		return lipgloss.JoinHorizontal(lipgloss.Top, sidebar(at, open, l.height, version), panel) + "\n" + help
	}
	return tabs(at, open, l.total) + "\n" + panel + "\n" + help
}

// fill returns exactly height lines: the part of the body around the focus,
// then the feedback.
func fill(c content, width, height int) string {
	var feedback []string
	if c.feedback != "" {
		feedback = strings.Split(lipgloss.Wrap(c.feedback, width, ""), "\n")
		if room := max(1, height-1); len(feedback) > room {
			feedback = feedback[:room]
		}
	}
	body := strings.Split(fit(c.body, width), "\n")
	room := height - len(feedback)
	if len(body) > room {
		first := max(0, min(c.focus-room/2, len(body)-room))
		body = body[first : first+room]
	}
	for len(body) < room {
		body = append(body, "")
	}
	return strings.Join(append(body, feedback...), "\n")
}

func sidebar(at int, open bool, height int, version string) string {
	const inner = sidebarWidth - 2
	var lines []string
	gap := height >= len(places)*2+6
	if gap {
		for line := range strings.Lines(mascot()) {
			lines = append(lines, " "+strings.TrimSuffix(line, "\n"))
		}
	}
	for i, p := range places {
		if gap {
			lines = append(lines, "")
		}
		lines = append(lines, navigation(p, i == at, open, inner))
	}
	for len(lines) < height-1 {
		lines = append(lines, "")
	}
	if len(lines) < height {
		lines = append(lines, styleFaint.Render(column("  "+version, inner)))
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(theme.line).
		Width(sidebarWidth).Render(strings.Join(lines[:height], "\n"))
}

// navigation draws one place. Once a screen is open, the bright selection is in
// the screen and the place is only marked.
func navigation(p place, current, open bool, width int) string {
	switch {
	case current && open:
		return styleAccent.Render(column("› "+p.title(), width))
	case current:
		return row(p.title(), true, width)
	}
	return styleFaint.Render(column("  "+p.title(), width))
}

func tabs(at int, open bool, width int) string {
	var line string
	for i, p := range places {
		label := " " + p.name + " "
		switch {
		case i == at && open:
			line += styleAccent.Render("›" + p.name + " ")
		case i == at:
			line += pill("›" + p.name + " ")
		default:
			line += styleFaint.Render(label)
		}
	}
	return fit(line, width)
}

func wrapHelp(help string, width int) string {
	var lines []string
	line := ""
	for _, entry := range strings.Split(help, "   ") {
		if line != "" && ansi.StringWidth(line+"   "+entry) > width-1 {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += "   "
		}
		line += entry
	}
	lines = append(lines, line)
	for i, line := range lines {
		entries := strings.Split(line, "   ")
		for j, entry := range entries {
			key, action, _ := strings.Cut(entry, " ")
			entries[j] = styleAccent.Render(key) + styleFaint.Render(" "+action)
		}
		lines[i] = " " + strings.Join(entries, "   ")
	}
	return strings.Join(lines, "\n")
}
