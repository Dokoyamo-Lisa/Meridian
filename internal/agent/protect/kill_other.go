//go:build !linux

package protect

import "syscall"

func killHeld(pid int, still func() bool) error {
	if !still() {
		return syscall.ESRCH
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}
