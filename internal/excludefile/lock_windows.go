//go:build windows

package excludefile

func pidAliveUnix(pid int) bool {
	// Best-effort: assume alive; user can break the lock.
	return true
}
