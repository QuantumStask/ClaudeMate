package statusline

import (
	"fmt"
	"path/filepath"
	"strings"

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

// Render returns the status line, one or two rows without a final newline.
// Components without data disappear. width is the terminal width, or 0 when it
// is unknown.
func Render(in Input, c config.Statusline, width int) string {
	separator := paint(text.Clean(c.Separator), "gray")
	var rows []string
	for line := 1; line <= 2; line++ {
		var parts []string
		for _, component := range c.Components {
			if !component.Enabled || component.Line != line {
				continue
			}
			if value := text.Clean(componentText(component.ID, in)); value != "" {
				parts = append(parts, paint(value, component.Color))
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

func paint(s, color string) string {
	code, ok := colorCodes[color]
	if !ok {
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
	case "context":
		return percent("ctx", in.ContextPercent)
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
	case "limit_5h":
		return percent("5h", in.Limit5h)
	case "limit_7d":
		return percent("7d", in.Limit7d)
	}
	return ""
}

func percent(label string, value *float64) string {
	if value == nil {
		return ""
	}
	return fmt.Sprintf("%s %.0f%%", label, *value)
}
