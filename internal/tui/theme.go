package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const maxWidth = 80

// Only the 16 basic colors are used, so the interface follows the terminal theme.
var (
	styleAccent = lipgloss.NewStyle().Foreground(lipgloss.Cyan).Bold(true)
	styleFaint  = lipgloss.NewStyle().Faint(true)
	styleGood   = lipgloss.NewStyle().Foreground(lipgloss.Green)
	styleAsk    = lipgloss.NewStyle().Foreground(lipgloss.Yellow).Bold(true)
	styleError  = lipgloss.NewStyle().Foreground(lipgloss.Red)
)

// frame draws body in a titled box with the key help below. Entries in help are
// separated by three spaces. No line is wider than width.
func frame(title, body, help string, width int) string {
	width = min(width, maxWidth)
	inner := width - 5
	if inner < 8 {
		return fit(body, max(width, 1))
	}
	title = ansi.Truncate(title, inner-1, "…")
	var b strings.Builder
	b.WriteString("╭─ " + styleAccent.Render(title) + " " +
		strings.Repeat("─", width-5-ansi.StringWidth(title)) + "╮\n")
	for _, line := range strings.Split(lipgloss.Wrap(body, inner, ""), "\n") {
		pad := strings.Repeat(" ", max(0, inner-ansi.StringWidth(line)))
		b.WriteString("│  " + line + pad + " │\n")
	}
	b.WriteString("╰" + strings.Repeat("─", width-2) + "╯\n")
	b.WriteString(styleFaint.Render(fit(wrapHelp(help, width-2), width)))
	return b.String()
}

func fit(s string, width int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}

func wrapHelp(help string, width int) string {
	var lines []string
	line := ""
	for _, entry := range strings.Split(help, "   ") {
		if line != "" && ansi.StringWidth(line+"   "+entry) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += "   "
		}
		line += entry
	}
	lines = append(lines, line)
	return "  " + strings.Join(lines, "\n  ")
}

// column pads or cuts s to exactly width cells.
func column(s string, width int) string {
	s = ansi.Truncate(s, width, "…")
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}
