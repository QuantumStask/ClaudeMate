//go:build !darwin && !linux && !windows

package schedule

// New returns the scheduler of this system.
func New() (Scheduler, error) { return nil, ErrUnsupported }
