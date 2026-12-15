package resticx

import (
	"os"
	"strings"
	"testing"

	"github.com/mike503/resticle/internal/config"
)

func TestEnvForRepoClearsStalePasswordFile(t *testing.T) {
	t.Setenv("RESTIC_PASSWORD_FILE", "/tmp/does-not-exist")
	t.Setenv("RESTIC_REPOSITORY", "old")
	t.Setenv("RESTIC_PASSWORD", "oldpass")

	env, err := EnvForRepo(config.Repository{
		Location: "/repo",
		Password: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	var sawRepo, sawPass, sawFile bool
	for _, e := range env {
		switch {
		case strings.HasPrefix(e, "RESTIC_REPOSITORY="):
			sawRepo = true
			if e != "RESTIC_REPOSITORY=/repo" {
				t.Fatalf("repo=%s", e)
			}
		case strings.HasPrefix(e, "RESTIC_PASSWORD="):
			sawPass = true
			if e != "RESTIC_PASSWORD=secret" {
				t.Fatalf("pass=%s", e)
			}
		case strings.HasPrefix(e, "RESTIC_PASSWORD_FILE="):
			sawFile = true
		case strings.HasPrefix(e, "RESTIC_PASSWORD_COMMAND="):
			t.Fatal("command should be cleared")
		}
	}
	if !sawRepo || !sawPass || sawFile {
		t.Fatalf("sawRepo=%v sawPass=%v sawFile=%v", sawRepo, sawPass, sawFile)
	}
	_ = os.Environ() // keep import used if trimmed
}
