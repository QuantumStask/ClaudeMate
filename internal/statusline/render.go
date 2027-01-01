package statusline

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/text"
)

// margin is the room Claude Code asks scripts to leave free on the right.
const margin = 4

// The 16 basic colors follow the user's terminal theme.
var colorCodes = map[string]string{
	"red": "31", "green": "32", "yellow": "33", "blue": "34", "magenta": "35", "cyan": "36", "gray": "90",
}

// Each icon is one character that takes one cell. The cost has its dollar sign.
var (
	symbols = map[string]string{
		"model": "◆", "directory": "▸", "git_branch": "⎇", "context": "◔", "lines": "±",
		"pr": "⇄", "limit_5h": "◷", "limit_7d": "▦",
	}
	nerdFont = map[string]string{
		"model":      "\uf2db", // microchip
		"directory":  "\uf07b", // folder
		"git_branch": "\ue0a0", // branch
		"context":    "\uf0e4", // gauge
		"lines":      "\uf440", // diff
		"pr":         "\uf407", // pull request
		"limit_5h":   "\uf017", // clock
		"limit_7d":   "\uf073", // calendar
	}
)

const barCells = 10

// Render returns the status line, one or two rows without a final newline.
// Components without data disappear. width is the terminal width, or 0 when it
// is unknown.
func Render(in Input, c config.Statusline, width int, now time.Time) string {
	separator := paint(text.Clean(c.Separator), "gray")
	var rows []string
	for line := 1; line <= 2; line++ {
		var parts []string
		for _, component := range c.Components {
			if !component.Enabled || component.Line != line {
				continue
			}
			if value := render(component, in, icon(component.ID, c), now); value != "" {
				parts = append(parts, value)
			}
		}
		if len(parts) == 0 {
			continue
		}
		row := strings.Join(parts, separator)
		if width > 0 {
			row = ansi.Truncate(row, max(width-margin, 1), "…")
		}
		rows = append(rows, row)
	}
	return strings.Join(rows, "\n")
}

// icon returns the icon of a component with a space after it, or nothing.
func icon(id string, c config.Statusline) string {
	set := symbols
	if c.NerdFont {
		set = nerdFont
	}
	if !c.Icons || set[id] == "" {
		return ""
	}
	return set[id] + " "
}

func render(c config.Component, in Input, icon string, now time.Time) string {
	if config.HasBar(c.ID) {
		return usage(c, in, icon, now)
	}
	value := text.Clean(componentText(c.ID, in))
	if value == "" {
		return ""
	}
	return paint(icon+value, c.Color)
}

// usage shows a percentage, as a bar when asked, and when a limit resets.
func usage(c config.Component, in Input, icon string, now time.Time) string {
	label, value, reset := "ctx ", in.ContextPercent, (*float64)(nil)
	switch c.ID {
	case "limit_5h":
		label, value, reset = "5h ", in.Limit5h, in.Reset5h
	case "limit_7d":
		label, value, reset = "7d ", in.Limit7d, in.Reset7d
	}
	if value == nil {
		return ""
	}
	color := c.Color
	if color == config.ColorAuto {
		color = levelColor(*value)
	}
	left := ""
	if s := timeLeft(reset, now); s != "" {
		left = " " + s
	}
	percent := fmt.Sprintf("%.0f%%", *value)
	if !c.Bar {
		return paint(icon+label+percent+left, color)
	}
	full := int(math.Round(max(0, min(*value, 100)) * barCells / 100))
	return paint(icon, color) + paint(label, "gray") + paint(strings.Repeat("█", full), color) +
		paint(strings.Repeat("░", barCells-full), "gray") + paint(" "+percent, color) + paint(left, "gray")
}

func levelColor(percent float64) string {
	switch {
	case percent >= 80:
		return "red"
	case percent >= 50:
		return "yellow"
	}
	return "green"
}

// timeLeft is empty when the reset is unknown, over, or too far away to be true.
func timeLeft(reset *float64, now time.Time) string {
	if reset == nil {
		return ""
	}
	seconds := *reset - float64(now.Unix())
	if seconds <= 0 || seconds > 60*24*3600 {
		return ""
	}
	minutes := int(math.Ceil(seconds / 60))
	switch {
	case minutes >= 24*60:
		return fmt.Sprintf("%dd", minutes/(24*60))
	case minutes >= 60:
		return fmt.Sprintf("%dh%02dm", minutes/60, minutes%60)
	}
	return fmt.Sprintf("%dm", minutes)
}

func paint(s, color string) string {
	code, ok := colorCodes[color]
	if !ok || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func componentText(id string, in Input) string {
	switch id {
	case "model":
		if in.Model != nil {
			return *in.Model
		}
	case "directory":
		if in.Dir != nil && *in.Dir != "" {
			return filepath.Base(*in.Dir)
		}
	case "git_branch":
		if in.Branch != nil {
			return *in.Branch
		}
		if in.Dir != nil {
			return gitBranch(*in.Dir)
		}
	case "lines":
		if in.LinesAdded != nil && in.LinesRemoved != nil {
			return fmt.Sprintf("+%.0f -%.0f", *in.LinesAdded, *in.LinesRemoved)
		}
	case "pr":
		if in.PR != nil {
			return fmt.Sprintf("PR #%.0f", *in.PR)
		}
	case "cost":
		if in.CostUSD != nil {
			return fmt.Sprintf("$%.2f", *in.CostUSD)
		}
	}
	return ""
}
