package fsutil

import (
	"errors"
	"syscall"
)

// errorNotSameDevice is ERROR_NOT_SAME_DEVICE from winerror.h.
const errorNotSameDevice = syscall.Errno(17)

func isCrossDevice(err error) bool { return errors.Is(err, errorNotSameDevice) }
