package statusline

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGitBranch(t *testing.T) {
	root := t.TempDir()
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	const commit = "0123456789abcdef0123456789abcdef01234567"
	write(t, at("repo", ".git", "HEAD"), "ref: refs/heads/feat/a\n")
	write(t, at("repo", "sub", "x"), "")
	write(t, at("repo", ".git", "worktrees", "w", "HEAD"), "ref: refs/heads/tree\n")
	write(t, at("absolute", ".git"), "gitdir: "+at("repo", ".git", "worktrees", "w")+"\n")
	write(t, at("relative", ".git"), "gitdir: ../repo/.git/worktrees/w\n")
	write(t, at("detached", ".git", "HEAD"), commit+"\n")
	write(t, at("reftable", ".git", "HEAD"), "ref: refs/heads/.invalid\n")
	write(t, at("broken", ".git", "HEAD"), "garbage\n")
	write(t, at("repo", "damaged", ".git"), "garbage\n")
	write(t, at("repo", "empty", ".git"), "")
	write(t, at("plain", "x"), "")

	for dir, want := range map[string]string{
		"repo": "feat/a", "repo/sub": "feat/a", "repo/deleted": "feat/a",
		"absolute": "tree", "relative": "tree",
		"detached": "0123456", "reftable": "", "broken": "",
		"repo/damaged": "", "repo/empty": "", "plain": "",
	} {
		if got := gitBranch(at(filepath.FromSlash(dir))); got != want {
			t.Errorf("%s: got %q, want %q", dir, got, want)
		}
	}
	if got := gitBranch("relative/path"); got != "" {
		t.Errorf("relative path: got %q", got)
	}
}
