package selfupdate

import (
	"os"
	"path/filepath"
	"time"
)

// Supported reports why this build cannot update itself, or "".
func Supported(version string) string {
	if os.Getenv("RESTICLE_CONTAINER") != "" {
		return "this is the container image; pull a newer image and recreate the container"
	}
	if _, ok := Parse(version); !ok {
		return version + " is not a release build; download one from " + Releases
	}
	return ""
}

// Executable is the running binary with symlinks resolved.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// Auto installs a newer release over exe, looking at most once per interval as
// recorded by stamp. It returns the version installed, or "" if none was.
func (u *Updater) Auto(version, exe, stamp string, interval time.Duration) (string, error) {
	if Supported(version) != "" {
		return "", nil
	}
	// A little early counts, so a run on a fixed daily schedule is not skipped
	// because the last check finished seconds into that minute.
	if st, err := os.Stat(stamp); err == nil && time.Since(st.ModTime()) < interval-interval/24 {
		return "", nil
	}
	// Stamped before trying, so a failure is retried next interval, not every run.
	// An unwritable stamp only means checking more often.
	_ = os.WriteFile(stamp, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o600)
	latest, err := u.Latest()
	if err != nil || !Newer(latest, version) {
		return "", err
	}
	if err := u.Install(latest, exe); err != nil {
		return "", err
	}
	return latest, nil
}
