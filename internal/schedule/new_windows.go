package schedule

import "os/user"

// New returns the scheduler of this system.
func New() (Scheduler, error) {
	u, err := user.Current()
	if err != nil {
		return nil, err
	}
	t, err := newTaskScheduler(taskName + u.Uid) // Uid is the SID
	if err != nil {
		return nil, err
	}
	return t, nil
}

func newTaskScheduler(name string) (taskScheduler, error) {
	u, err := user.Current()
	if err != nil {
		return taskScheduler{}, err
	}
	return taskScheduler{run: runCommand, name: name, user: u.Username}, nil
}
