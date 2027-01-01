package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// palette holds the colors of the interface. Terminals with fewer colors get
// the nearest ones.
type palette struct {
	gradient                                      []color.Color
	accent, good, warn, bad, info, dim, line, ink color.Color
}

var (
	darkPalette = palette{
		gradient: colors("#FFB45E", "#FF6F61", "#E0569B", "#9B6BFF"),
		accent:   lipgloss.Color("#FF8A65"), good: lipgloss.Color("#7BD88F"), warn: lipgloss.Color("#FFCB6B"),
		bad: lipgloss.Color("#FF6B6B"), info: lipgloss.Color("#8AB4FF"), dim: lipgloss.Color("#9A94A8"),
		line: lipgloss.Color("#4A4458"), ink: lipgloss.Color("#1B1724"),
	}
	lightPalette = palette{
		gradient: colors("#C2560C", "#C93A32", "#A8266F", "#5B33C4"),
		accent:   lipgloss.Color("#B8431F"), good: lipgloss.Color("#1B7A3A"), warn: lipgloss.Color("#8A5A00"),
		bad: lipgloss.Color("#B3261E"), info: lipgloss.Color("#2457C5"), dim: lipgloss.Color("#625C70"),
		line: lipgloss.Color("#BDB7C9"), ink: lipgloss.Color("#FFFFFF"),
	}
)

func colors(hex ...string) []color.Color {
	var list []color.Color
	for _, h := range hex {
		list = append(list, lipgloss.Color(h))
	}
	return list
}

// The styles follow the background of the terminal; see setBackground.
var (
	theme                                                               palette
	styleAccent, styleFaint, styleGood, styleAsk, styleError, styleInfo lipgloss.Style
	styleBold                                                           = lipgloss.NewStyle().Bold(true)
)

func init() { setBackground(true) }

// setBackground picks the colors that are readable on a dark or light terminal.
func setBackground(dark bool) {
	theme = lightPalette
	if dark {
		theme = darkPalette
	}
	style := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	styleAccent = style(theme.accent).Bold(true)
	styleFaint = style(theme.dim)
	styleGood = style(theme.good).Bold(true)
	styleAsk = style(theme.warn).Bold(true)
	styleError = style(theme.bad)
	styleInfo = style(theme.info)
}

// overGradient styles every character of each line with the color at its column.
func overGradient(s string, style func(color.Color) lipgloss.Style) string {
	width := lipgloss.Width(s)
	if width == 0 {
		return s
	}
	shades := shades(width)
	var b strings.Builder
	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			b.WriteByte('\n')
		}
		at, state := 0, byte(0)
		for len(line) > 0 {
			char, cells, n, next := ansi.DecodeSequence(line, state, nil)
			b.WriteString(style(shades[min(at, width-1)]).Render(char))
			at, state, line = at+cells, next, line[n:]
		}
	}
	return b.String()
}

func shades(n int) []color.Color {
	if n < 2 {
		return theme.gradient[:1]
	}
	return lipgloss.Blend1D(n, theme.gradient...)
}

func gradientText(s string) string {
	return overGradient(s, func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) })
}

// pill is the background of what is selected.
func pill(s string) string {
	return overGradient(ansi.Strip(s), func(c color.Color) lipgloss.Style {
		return lipgloss.NewStyle().Background(c).Foreground(theme.ink).Bold(true)
	})
}

// row is one line of a list, exactly width cells wide. The mark shows the
// selection on terminals without colors.
func row(s string, selected bool, width int) string {
	if !selected {
		return column("  "+s, width)
	}
	return pill(column("› "+ansi.Strip(s), width))
}

func heading(s string) string { return styleAccent.Render(s) }

func toggle(on bool) string {
	if on {
		return styleGood.Render("━● on ")
	}
	return styleFaint.Render("○━ off")
}

// bar fills part of width, with the whole gradient in the filled part.
func bar(part float64, width int) string {
	full := int(part*float64(width) + 0.5)
	if part > 0 {
		full = max(1, full) // a small part is still visible
	}
	full = min(full, width)
	return gradientText(strings.Repeat("█", full)) +
		lipgloss.NewStyle().Foreground(theme.line).Render(strings.Repeat("░", width-full))
}

func fit(s string, width int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}

// column pads or cuts s to exactly width cells.
func column(s string, width int) string {
	s = ansi.Truncate(s, width, "…")
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}
