package resticx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mike503/resticle/internal/config"
)

// EnvForRepo builds a child environment with RESTIC_REPOSITORY and password
// vars set. Password never goes on argv.
func EnvForRepo(repo config.Repository) ([]string, error) {
	env := filterEnv(os.Environ(),
		"RESTIC_REPOSITORY",
		"RESTIC_PASSWORD",
		"RESTIC_PASSWORD_FILE",
		"RESTIC_PASSWORD_COMMAND",
	)
	env = append(env, "RESTIC_REPOSITORY="+repo.Location)

	switch {
	case repo.PasswordFile != "":
		env = append(env, "RESTIC_PASSWORD_FILE="+repo.PasswordFile)
	case repo.Password != "":
		env = append(env, "RESTIC_PASSWORD="+repo.Password)
	default:
		return nil, fmt.Errorf("repository has no password or password_file")
	}
	return env, nil
}

// Run executes restic with args; stdout/stderr inherit. Returns exit code.
func Run(binary string, env []string, args ...string) (int, error) {
	cmd := exec.Command(binary, args...)
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), nil
	}
	return 1, err
}

// Lookup resolves binary on PATH when name has no slash.
func Lookup(binary string) (string, error) {
	if binary == "" {
		binary = "restic"
	}
	if filepath.Base(binary) != binary {
		return binary, nil
	}
	return exec.LookPath(binary)
}

const autoUpdateInterval = 7 * 24 * time.Hour

// MaybeSelfUpdate runs `restic self-update` if enabled and the stamp is stale.
// If the binary (or its directory) is not writable, prints a warning and skips.
func MaybeSelfUpdate(cfg *config.Config) error {
	if !cfg.Restic.AutoUpdateEnabled() {
		return nil
	}
	stamp := filepath.Join(cfg.Dir, ".restic-self-update")
	if fresh, err := stampFresh(stamp, autoUpdateInterval); err == nil && fresh {
		return nil
	}
	bin, err := Lookup(cfg.ResticBinary())
	if err != nil {
		return err
	}
	if !writableForReplace(bin) {
		fmt.Fprintf(os.Stderr, "resticle: cannot self-update %s (not writable); skipping (set restic.auto_update: false to disable this warning)\n", bin)
		return nil
	}
	fmt.Fprintf(os.Stderr, "resticle: restic self-update (%s)\n", bin)
	code, err := Run(bin, os.Environ(), "self-update")
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("restic self-update exited %d", code)
	}
	return os.WriteFile(stamp, []byte(time.Now().Format(time.RFC3339)+"\n"), 0o600)
}

// writableForReplace reports whether we can replace the binary in place
// (write the file and its parent directory — self-update typically renames).
func writableForReplace(bin string) bool {
	f, err := os.OpenFile(bin, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	dir := filepath.Dir(bin)
	tf, err := os.CreateTemp(dir, ".resticle-write-test-*")
	if err != nil {
		return false
	}
	name := tf.Name()
	_ = tf.Close()
	_ = os.Remove(name)
	return true
}

func stampFresh(path string, maxAge time.Duration) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return time.Since(st.ModTime()) < maxAge, nil
}

func filterEnv(env []string, drop ...string) []string {
	skip := map[string]struct{}{}
	for _, k := range drop {
		skip[k] = struct{}{}
	}
	out := make([]string, 0, len(env))
	for _, e := range env {
		key, _, _ := strings.Cut(e, "=")
		if _, bad := skip[key]; bad {
			continue
		}
		out = append(out, e)
	}
	return out
}
