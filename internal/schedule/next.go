package schedule

import (
	"time"

	"github.com/QuantumStask/ClaudeMate/internal/config"
)

// Next returns the first run after now, in the location of now.
func Next(s config.Schedule, now time.Time) time.Time {
	add := 0
	if s.Weekly {
		add = (s.Weekday - int(now.Weekday()) + 7) % 7
	}
	at := func(days int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+days, s.Hour, s.Minute, 0, 0, now.Location())
	}
	step := 1
	if s.Weekly {
		step = 7
	}
	// More than one step is needed when a clock change skips the time.
	for days := add; ; days += step {
		if next := at(days); next.After(now) {
			return next
		}
	}
}
