package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadResolvesRelativePaths(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yml")
	body := `
exclude_file: excludes.txt
hostname: testhost
restic:
  path: /usr/bin/restic
  auto_update: false
repositories:
  primary:
    location: /tmp/repo
    password: secret
  other:
    location: rest:https://example/repo
    password_file: other.pass
sources:
  - /etc
  - /home/mike
backup:
  extra_args:
    - --one-file-system
`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.pass"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	c, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if c.ExcludeFile != filepath.Join(dir, "excludes.txt") {
		t.Fatalf("exclude_file=%s", c.ExcludeFile)
	}
	if c.Hostname != "testhost" {
		t.Fatalf("hostname=%s", c.Hostname)
	}
	if c.Restic.AutoUpdateEnabled() {
		t.Fatal("auto_update should be false")
	}
	if c.ResticBinary() != "/usr/bin/restic" {
		t.Fatal(c.ResticBinary())
	}
	other := c.Repositories["other"]
	if other.PasswordFile != filepath.Join(dir, "other.pass") {
		t.Fatalf("password_file=%s", other.PasswordFile)
	}
	names := c.RepoNames()
	if len(names) != 2 || names[0] != "other" || names[1] != "primary" {
		t.Fatalf("RepoNames=%v", names)
	}
}

func TestLoadRequiresPassword(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yml")
	body := `
repositories:
  bad:
    location: /tmp/repo
sources:
  - /etc
`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(cfgPath); err == nil {
		t.Fatal("expected error")
	}
}

func TestAutoUpdateDefaultTrue(t *testing.T) {
	var r Restic
	if !r.AutoUpdateEnabled() {
		t.Fatal("default true")
	}
}

func TestMarkerDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yml")
	body := `
repositories:
  primary:
    location: /tmp/repo
    password: x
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
	if !c.ExcludeCachesEnabled() {
		t.Fatal("exclude_caches default true")
	}
	if len(c.ExcludeIfPresent) != 1 || c.ExcludeIfPresent[0] != ".nobackup" {
		t.Fatalf("exclude_if_present=%v", c.ExcludeIfPresent)
	}
}

func TestMarkerExplicitEmpty(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yml")
	body := `
exclude_caches: false
exclude_if_present: []
repositories:
  primary:
    location: /tmp/repo
    password: x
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
	if c.ExcludeCachesEnabled() {
		t.Fatal("exclude_caches false")
	}
	if len(c.ExcludeIfPresent) != 0 {
		t.Fatalf("want empty, got %v", c.ExcludeIfPresent)
	}
}
