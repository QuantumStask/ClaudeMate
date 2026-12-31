package schedule

import "testing"

func TestLinuxIntegration(t *testing.T) {
	j := integrationJob(t)
	s, err := newLinux(systemdUnit+"-test", cronMarker+"-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Remove() })
	both, ok := s.(linuxScheduler)
	if !ok {
		t.Fatalf("this test needs both systemd and cron, got %T", s)
	}
	checkInstallTwice(t, both.timer, j)
	checkInstallTwice(t, both.table, j)
	checkInstallTwice(t, both, j)
}
