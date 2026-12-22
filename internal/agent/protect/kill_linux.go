package protect

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"
)

// killHeld stops the process with this number if still says it is the one meant once its number is held.
func killHeld(pid int, still func() bool) error {
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.EINVAL) { // before Linux 5.3
		if !still() {
			return syscall.ESRCH
		}
		return syscall.Kill(pid, syscall.SIGKILL)
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if !still() {
		return syscall.ESRCH
	}
	return unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0)
}
