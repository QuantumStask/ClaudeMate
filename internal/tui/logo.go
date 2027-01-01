package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	logoWidth   = 54
	mascotWidth = 13
)

const logo = `▄█▀▀ ██   ▄█▀█▄ ██ ██ ██▀█▄ ██▀▀ ██▄██ ▄█▀█▄ ▀██▀ ██▀▀
██   ██   ██▄██ ██ ██ ██ ██ ██▀  █▀█▀█ ██▄██  ██  ██▀ 
▀█▄▄ ██▄▄ ██ ██ ▀█▄█▀ ██▄█▀ ██▄▄ █   █ ██ ██  ██  ██▄▄`

// mascotPixels is a small robot: b is the body, e an eye, l a light. Each row
// of text shows two rows of pixels.
var mascotPixels = []string{
	"......l......",
	"......b......",
	"..bbbbbbbbb..",
	".bbbbbbbbbbb.",
	"bbbeebbbeebbb",
	"bbbeebbbeebbb",
	".bbbbbbbbbbb.",
	"..bbbbbbbbb..",
	"...b.....b...",
	"...l.....l...",
}

func mascot() string {
	shades := shades(mascotWidth)
	pixel := func(y, x int) color.Color {
		switch mascotPixels[y][x] {
		case 'b':
			return shades[x]
		case 'l':
			return theme.warn
		}
		return nil // eyes are holes, so they show the background
	}
	var rows []string
	for y := 0; y < len(mascotPixels); y += 2 {
		var b strings.Builder
		for x := range mascotWidth {
			top, bottom := pixel(y, x), pixel(y+1, x)
			switch {
			case top == nil && bottom == nil:
				b.WriteByte(' ')
			case bottom == nil:
				b.WriteString(lipgloss.NewStyle().Foreground(top).Render("▀"))
			case top == nil:
				b.WriteString(lipgloss.NewStyle().Foreground(bottom).Render("▄"))
			case top == bottom:
				b.WriteString(lipgloss.NewStyle().Foreground(top).Render("█"))
			default:
				b.WriteString(lipgloss.NewStyle().Foreground(top).Background(bottom).Render("▀"))
			}
		}
		rows = append(rows, b.String())
	}
	return strings.Join(rows, "\n")
}
