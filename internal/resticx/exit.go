package resticx

// CombineExit folds per-repo restic exit codes into one process status.
// 0 = all ok. 3 = at least one incomplete backup and no harder failure.
// Any other non-zero (1, 10, 11, 12, …) wins over 3.
func CombineExit(codes ...int) int {
	incomplete := false
	for _, c := range codes {
		if c == 0 {
			continue
		}
		if c == 3 {
			incomplete = true
			continue
		}
		return c
	}
	if incomplete {
		return 3
	}
	return 0
}
