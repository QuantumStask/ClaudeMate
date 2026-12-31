package config

import "slices"

// Preset names. PresetCustom marks a line the user changed by hand.
const (
	PresetMinimal   = "minimal"
	PresetDeveloper = "developer"
	PresetUsage     = "usage"
	PresetFull      = "full"
	PresetCustom    = "custom"
)

// PresetNames lists the presets in display order.
var PresetNames = []string{PresetMinimal, PresetDeveloper, PresetUsage, PresetFull}

// ComponentIDs lists every status line component in its default order.
var ComponentIDs = []string{
	"model", "directory", "git_branch", "context", "lines", "pr", "cost", "limit_5h", "limit_7d",
}

// Colors lists the color names a component can use.
var Colors = []string{"default", "red", "green", "yellow", "blue", "magenta", "cyan", "gray"}

var defaultColors = map[string]string{
	"model":      "cyan",
	"directory":  "blue",
	"git_branch": "green",
	"context":    "yellow",
	"lines":      "default",
	"pr":         "magenta",
	"cost":       "yellow",
	"limit_5h":   "gray",
	"limit_7d":   "gray",
}

var presets = map[string][]string{
	PresetMinimal:   {"model", "directory", "git_branch"},
	PresetDeveloper: {"model", "directory", "git_branch", "context", "lines", "pr"},
	PresetUsage:     {"model", "context", "cost", "limit_5h", "limit_7d"},
	PresetFull:      ComponentIDs,
}

// Preset returns every component with the ones in the named preset enabled.
func Preset(name string) ([]Component, bool) {
	enabled, ok := presets[name]
	if !ok {
		return nil, false
	}
	secondLine := []string{"context", "cost", "limit_5h", "limit_7d"}
	components := make([]Component, 0, len(ComponentIDs))
	for _, id := range ComponentIDs {
		line := 1
		if name == PresetFull && slices.Contains(secondLine, id) {
			line = 2
		}
		components = append(components, Component{
			ID:      id,
			Enabled: slices.Contains(enabled, id),
			Line:    line,
			Color:   defaultColors[id],
		})
	}
	return components, true
}
