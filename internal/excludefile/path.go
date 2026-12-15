package excludefile

import (
	"os"
	"path/filepath"
)

const (
	envExcludesFile = "RESTICLE_EXCLUDES_FILE"
	appDirName      = "resticle"
	defaultName     = "excludes.txt"
)

// DefaultPath returns $RESTICLE_EXCLUDES_FILE, or ~/.config/resticle/excludes.txt
// (UserConfigDir/resticle/excludes.txt).
func DefaultPath() (string, error) {
	if v := os.Getenv(envExcludesFile); v != "" {
		return filepath.Abs(v)
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, appDirName, defaultName), nil
}

// LockPath is the nano-style sibling lock: .<basename>.tmp
// e.g. excludes.txt → .excludes.txt.tmp
func LockPath(file string) string {
	dir := filepath.Dir(file)
	base := filepath.Base(file)
	return filepath.Join(dir, "."+base+".tmp")
}
