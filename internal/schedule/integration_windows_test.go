package schedule

import "testing"

func TestTaskIntegration(t *testing.T) {
	j := integrationJob(t)
	s, err := newTaskScheduler(taskName + "Test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Remove() })
	checkInstallTwice(t, s, j)
}
