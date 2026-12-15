//go:build unix

package excludefile

import "syscall"

func pidAliveUnix(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil
}
