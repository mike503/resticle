package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatPlainRedactsPassword(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yml")
	body := `
hostname: testhost
repositories:
  primary:
    location: /tmp/repo
    password: super-secret
sources:
  - /etc
`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	plain := c.FormatPlain()
	if strings.Contains(plain, "super-secret") {
		t.Fatalf("password leaked:\n%s", plain)
	}
	if !strings.Contains(plain, "password: ***") {
		t.Fatalf("missing redaction:\n%s", plain)
	}
	red := c.Redacted()
	repos := red["repositories"].(map[string]any)
	primary := repos["primary"].(map[string]any)
	if primary["password"] != "***" {
		t.Fatalf("json password=%v", primary["password"])
	}
}
