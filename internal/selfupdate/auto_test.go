package selfupdate

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestAuto(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the binary")
	}
	t.Setenv("RESTICLE_CONTAINER", "")
	body := "#!/bin/sh\nexit 0\n"
	u := serve(t, body, fmt.Sprintf("%x", sha256.Sum256([]byte(body))))
	dir := t.TempDir()
	exe, stamp := filepath.Join(dir, "resticle"), filepath.Join(dir, "stamp")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(version string, age time.Duration) string {
		t.Helper()
		if age > 0 {
			then := time.Now().Add(-age)
			if err := os.Chtimes(stamp, then, then); err != nil {
				t.Fatal(err)
			}
		}
		got, err := u.Auto(version, exe, stamp, 24*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := run("0.5.0-dev", 0); got != "" {
		t.Fatalf("dev build updated to %s", got)
	}
	if got := run("9.0.0", 0); got != "" {
		t.Fatalf("current build updated to %s", got)
	}
	if got := run("1.0.0", time.Hour); got != "" {
		t.Fatal("checked again within the interval")
	}
	if got := run("1.0.0", 24*time.Hour-time.Minute); got != "9.0.0" {
		t.Fatalf("daily run: got %q", got)
	}
}
