package settings

import (
	"fmt"
	"regexp"
	"strings"
)

// plainPath matches paths no shell gives a special meaning.
var plainPath = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_./:~-]+$`)

// Command returns the status line command for the program at exe. home is the
// ClaudeMate directory, or empty for the default one. Claude Code runs the
// command with sh, or on Windows with Git Bash or PowerShell depending on what
// is installed, so there it has to work in both.
func Command(exe, home, goos string) (string, error) {
	paths := []string{exe}
	if home != "" {
		paths = append(paths, home)
	}
	plain := true
	for i, path := range paths {
		if strings.ContainsFunc(path, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return "", fmt.Errorf("the path %q contains a control character", path)
		}
		if goos == "windows" {
			paths[i] = strings.ReplaceAll(path, `\`, "/") // Git Bash drops backslashes
		}
		plain = plain && plainPath.MatchString(paths[i])
	}
	if plain {
		return join(paths), nil
	}
	if goos != "windows" {
		for i, path := range paths {
			paths[i] = "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
		}
		return join(paths), nil
	}
	for i, path := range paths {
		// PowerShell also treats typographic quotes as quotes.
		if strings.ContainsAny(path, "$`\"‘’‚‛“”„") {
			return "", fmt.Errorf("the path %q has a character that Git Bash and PowerShell read differently; use another directory", path)
		}
		paths[i] = "'" + strings.ReplaceAll(path, "'", "''") + "'"
	}
	// A quoted path alone is a string in PowerShell, and its call operator & is
	// an error in Git Bash. Starting PowerShell explicitly works in both.
	return `powershell -NoProfile -Command "& ` + join(paths) + `"`, nil
}

func join(paths []string) string {
	command := paths[0] + " statusline"
	if len(paths) > 1 {
		command += " --home " + paths[1]
	}
	return command
}
