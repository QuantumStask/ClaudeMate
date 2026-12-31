package schedule

import (
	"os"
	"testing"
)

func TestLaunchdIntegration(t *testing.T) {
	j := integrationJob(t)
	l, err := newLaunchd(launchdLabel + ".test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Remove() })
	checkInstallTwice(t, l, j)
	if _, err := os.Stat(l.plistPath()); !os.IsNotExist(err) {
		t.Errorf("plist left behind: %v", err)
	}
}
