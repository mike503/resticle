package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	envConfig   = "RESTICLE_CONFIG"
	appDirName  = "resticle"
	defaultName = "config.yml"
	defaultExcl = "excludes.txt"
	defaultIncl = "includes.txt"

	// ModeExclude backs up sources minus the exclude file (default).
	ModeExclude = "exclude"
	// ModeInclude backs up what the include file lists, minus the exclude file.
	ModeInclude = "include"
)

// Config is the on-disk resticle config.yml.
type Config struct {
	Mode         string                `yaml:"mode"` // "exclude" (default) or "include"
	Include      Include               `yaml:"include"`
	Exclude      Exclude               `yaml:"exclude"`
	Hostname     string                `yaml:"hostname"`
	Output       string                `yaml:"output"` // "plain" (default) or "json"
	Restic       Restic                `yaml:"restic"`
	Resticle     Resticle              `yaml:"resticle"`
	Repositories map[string]Repository `yaml:"repositories"`
	Sources      []string              `yaml:"sources"`
	Backup       Backup                `yaml:"backup"`

	// Resolved after load (not from yaml).
	Path string `yaml:"-"` // absolute path to config.yml
	Dir  string `yaml:"-"` // directory containing config.yml
}

// Include configures include mode.
type Include struct {
	// File is the restic --files-from path (default: includes.txt next to config).
	File string `yaml:"file"`
}

// IncludeMode reports whether the include file drives the backup.
func (c *Config) IncludeMode() bool {
	return c != nil && c.Mode == ModeInclude
}

// Exclude holds shared exclude-file + marker settings for backup / excludes / check.
// All fields are optional; omit the whole block to use defaults.
type Exclude struct {
	// File is the restic exclude-file path (default: excludes.txt next to config).
	File string `yaml:"file"`
	// Caches maps to restic --exclude-caches. nil => true.
	Caches *bool `yaml:"caches"`
	// Present maps to restic --exclude-if-present.
	// nil => [".nobackup"]; empty list disables.
	Present []string `yaml:"present"`
}

type Restic struct {
	Path       string `yaml:"path"`
	AutoUpdate *bool  `yaml:"auto_update"` // nil => true
}

// Resticle configures resticle's own updates.
type Resticle struct {
	AutoUpdate *bool `yaml:"auto_update"` // nil => true
	// CheckInterval is how often to look for a release (Go duration, default 24h).
	CheckInterval string `yaml:"check_interval"`
}

// AutoUpdateEnabled defaults to true when unset.
func (r Resticle) AutoUpdateEnabled() bool {
	return r.AutoUpdate == nil || *r.AutoUpdate
}

// Interval is the parsed check_interval; Load has validated it.
func (r Resticle) Interval() time.Duration {
	if d, err := time.ParseDuration(r.CheckInterval); err == nil {
		return d
	}
	return 24 * time.Hour
}

type Repository struct {
	Location     string `yaml:"location"`
	Password     string `yaml:"password"`
	PasswordFile string `yaml:"password_file"`
}

type Backup struct {
	ExtraArgs []string `yaml:"extra_args"`
}

// DefaultPath returns $RESTICLE_CONFIG or ~/.config/resticle/config.yml.
func DefaultPath() (string, error) {
	if v := os.Getenv(envConfig); v != "" {
		return filepath.Abs(v)
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, appDirName, defaultName), nil
}

// Load reads and validates config from path (or DefaultPath if empty).
func Load(path string) (*Config, error) {
	var err error
	if path == "" {
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	c := &Config{}
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	c.Path = path
	c.Dir = filepath.Dir(path)

	if err := c.resolve(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) resolve() error {
	switch c.Mode {
	case "":
		c.Mode = ModeExclude
	case ModeExclude, ModeInclude:
	default:
		return fmt.Errorf("mode: want %q or %q, got %q", ModeInclude, ModeExclude, c.Mode)
	}
	if c.Mode == ModeInclude && len(c.Sources) > 0 {
		return fmt.Errorf("sources cannot be set with mode: include (list them in the include file)")
	}
	if c.Mode == ModeExclude && c.Include.File != "" {
		return fmt.Errorf("include is set but mode is not %q", ModeInclude)
	}
	if v := c.Resticle.CheckInterval; v != "" {
		if d, err := time.ParseDuration(v); err != nil || d <= 0 {
			return fmt.Errorf("resticle.check_interval: want a duration such as 24h, got %q", v)
		}
	}
	if c.Include.File == "" {
		c.Include.File = defaultIncl
	}
	if !filepath.IsAbs(c.Include.File) {
		c.Include.File = filepath.Join(c.Dir, c.Include.File)
	}
	c.Include.File = filepath.Clean(c.Include.File)

	if c.Exclude.File == "" {
		c.Exclude.File = defaultExcl
	}
	if !filepath.IsAbs(c.Exclude.File) {
		c.Exclude.File = filepath.Join(c.Dir, c.Exclude.File)
	}
	c.Exclude.File = filepath.Clean(c.Exclude.File)

	// Omitted key → nil → default .nobackup. Explicit [] disables.
	if c.Exclude.Present == nil {
		c.Exclude.Present = []string{".nobackup"}
	}

	if c.Hostname == "" {
		h, err := os.Hostname()
		if err != nil {
			return fmt.Errorf("hostname: %w", err)
		}
		c.Hostname = h
	}

	for name, r := range c.Repositories {
		if strings.TrimSpace(r.Location) == "" {
			return fmt.Errorf("repositories.%s: location is required", name)
		}
		if r.Password == "" && r.PasswordFile == "" {
			return fmt.Errorf("repositories.%s: password or password_file is required", name)
		}
		if r.PasswordFile != "" && !filepath.IsAbs(r.PasswordFile) {
			r.PasswordFile = filepath.Join(c.Dir, r.PasswordFile)
			c.Repositories[name] = r
		}
	}

	for i, s := range c.Sources {
		if !filepath.IsAbs(s) {
			return fmt.Errorf("sources[%d]: must be absolute path (%q)", i, s)
		}
		c.Sources[i] = filepath.Clean(s)
	}
	return nil
}

// AutoUpdateEnabled defaults to true when unset.
func (r Restic) AutoUpdateEnabled() bool {
	if r.AutoUpdate == nil {
		return true
	}
	return *r.AutoUpdate
}

// ExcludeFile returns the resolved exclude-file path.
func (c *Config) ExcludeFile() string {
	if c == nil {
		return ""
	}
	return c.Exclude.File
}

// ExcludeCachesEnabled defaults to true when unset.
func (c *Config) ExcludeCachesEnabled() bool {
	if c == nil || c.Exclude.Caches == nil {
		return true
	}
	return *c.Exclude.Caches
}

// MarkersNames returns configured --exclude-if-present names (may be empty).
func (c *Config) MarkersNames() []string {
	if c == nil {
		return []string{".nobackup"}
	}
	return c.Exclude.Present
}

// ResticBinary returns the configured restic path or "restic".
func (c *Config) ResticBinary() string {
	if c.Restic.Path != "" {
		return c.Restic.Path
	}
	return "restic"
}

// RepoNames returns sorted repository keys for stable loops.
func (c *Config) RepoNames() []string {
	names := make([]string, 0, len(c.Repositories))
	for n := range c.Repositories {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Repo returns a named repository or an error.
func (c *Config) Repo(name string) (Repository, error) {
	r, ok := c.Repositories[name]
	if !ok {
		return Repository{}, fmt.Errorf("unknown repository %q (have: %s)", name, strings.Join(c.RepoNames(), ", "))
	}
	return r, nil
}
