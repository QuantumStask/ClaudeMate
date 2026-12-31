package tui

import (
	"os"
	"testing"
	"time"
)

// startTrash cleans two sessions and opens the trash.
func startTrash(t *testing.T) (dr *driver, d Deps, alpha, beta string) {
	t.Helper()
	d, _ = newDeps(t)
	alpha = addSession(t, d, 1, "alpha", 20*day)
	beta = addSession(t, d, 2, "beta", 30*day)
	dr = start(t, d)
	dr.press("enter", "r", "y", "esc", "down", "enter")
	if exists(alpha) || exists(beta) {
		t.Fatal("not cleaned")
	}
	return dr, d, alpha, beta
}

func (d *driver) entries() int { return len(d.app.screen.(*trashScreen).entries) }

func TestTrashList(t *testing.T) {
	dr, d, _, _ := startTrash(t)
	dr.want("Trash: 2 sessions · ", "alpha", "beta", "older than 14 days", "deleted in 7 days")
	for age, want := range map[time.Duration]string{2*day + time.Hour: "deleted in 5 days", 8 * day: "deleted next cleanup"} {
		d.Now = func() time.Time { return time.Now().Add(age) }
		later := start(t, d)
		later.press("down", "enter")
		later.want(want)
	}
}

func TestTrashRestore(t *testing.T) {
	dr, _, alpha, beta := startTrash(t)
	entries := dr.app.screen.(*trashScreen).entries
	restored, blocked := alpha, beta
	if entries[1].SessionID == sessionID(2) {
		restored, blocked = beta, alpha
	}
	dr.press("down", "enter")
	dr.want("Restored")
	if dr.entries() != 1 || !exists(restored) || exists(blocked) {
		t.Fatalf("the selected entry was not the one restored, %d left", dr.entries())
	}
	if err := os.WriteFile(blocked, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	dr.press("enter")
	dr.wantNot("Restored")
	if data, _ := os.ReadFile(blocked); dr.entries() != 1 || string(data) != "newer" || dr.app.screen.(*trashScreen).err == nil {
		t.Fatalf("%d entries left, file %q", dr.entries(), data)
	}
}

func TestTrashDeleteNeedsConfirm(t *testing.T) {
	for key, left := range map[string]int{"d": 1, "D": 0} {
		dr, _, _, _ := startTrash(t)
		first := dr.app.screen.(*trashScreen).entries[0].ID
		dr.press("down", key)
		dr.want("This cannot be undone. y/n")
		dr.press("n")
		if dr.entries() != 2 {
			t.Fatalf("%s: deleted without a yes", key)
		}
		dr.press(key, "y")
		dr.want("Deleted")
		if dr.entries() != left {
			t.Fatalf("%s: %d entries left, want %d", key, dr.entries(), left)
		}
		if left == 1 && dr.app.screen.(*trashScreen).entries[0].ID != first {
			t.Fatal("deleted an entry that was not selected")
		}
	}
}

func TestTrashWaitsForNewList(t *testing.T) {
	dr, _, _, _ := startTrash(t)
	dr.app.Update(trashChangedMsg{note: "Deleted"}) // the new list is still loading
	dr.press("d")
	dr.wantNot("y/n")
}

func TestTrashKeepsCursorVisible(t *testing.T) {
	d, _ := newDeps(t)
	for i := range 50 {
		addSession(t, d, i, "p", 20*day)
	}
	dr := start(t, d)
	dr.press("enter", "r", "y", "esc", "down", "enter")
	for range 60 {
		dr.press("down")
		dr.want("  > p")
	}
}
