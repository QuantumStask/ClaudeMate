package config

import (
	"slices"
	"strings"
)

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

// ColorAuto follows the percentage: green, yellow from 50, red from 80.
const ColorAuto = "auto"

// HasBar reports whether the component is a percentage, which can be drawn as a
// bar and colored with ColorAuto.
func HasBar(id string) bool {
	return id == "context" || id == "limit_5h" || id == "limit_7d"
}

// Colors lists the color names a component can use.
var Colors = []string{ColorAuto, "default", "red", "green", "yellow", "blue", "magenta", "cyan", "gray"}

var defaultColors = map[string]string{
	"model":      "cyan",
	"directory":  "blue",
	"git_branch": "green",
	"context":    ColorAuto,
	"lines":      "default",
	"pr":         "magenta",
	"cost":       "yellow",
	"limit_5h":   ColorAuto,
	"limit_7d":   ColorAuto,
}

var presets = map[string][]string{
	PresetMinimal:   {"model", "directory", "git_branch"},
	PresetDeveloper: {"model", "directory", "git_branch", "context", "lines", "pr"},
	PresetUsage:     {"model", "git_branch", "context", "cost", "limit_5h", "limit_7d"},
	PresetFull:      ComponentIDs,
}

// Preset returns every component with the ones in the named preset enabled.
func Preset(name string) ([]Component, bool) {
	enabled, ok := presets[name]
	if !ok {
		return nil, false
	}
	components := make([]Component, 0, len(ComponentIDs))
	for _, id := range ComponentIDs {
		line := 1
		// With bars, the limits do not fit beside the rest on 80 columns.
		if strings.HasPrefix(id, "limit_") || name == PresetFull && id == "context" {
			line = 2
		}
		components = append(components, Component{
			ID:      id,
			Enabled: slices.Contains(enabled, id),
			Line:    line,
			Color:   defaultColors[id],
			Bar:     HasBar(id),
		})
	}
	return components, true
}
