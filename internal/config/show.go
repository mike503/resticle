package config

import (
	"fmt"
	"strings"
)

// Redacted returns a display copy of the config with passwords masked.
func (c *Config) Redacted() map[string]any {
	if c == nil {
		return nil
	}
	repos := map[string]any{}
	for _, name := range c.RepoNames() {
		r := c.Repositories[name]
		entry := map[string]any{
			"location": r.Location,
		}
		if r.PasswordFile != "" {
			entry["password_file"] = r.PasswordFile
		}
		if r.Password != "" {
			entry["password"] = "***"
		}
		repos[name] = entry
	}
	out := map[string]any{
		"path":     c.Path,
		"hostname": c.Hostname,
		"output":   c.Output,
		"exclude": map[string]any{
			"file":    c.Exclude.File,
			"caches":  c.ExcludeCachesEnabled(),
			"present": c.Exclude.Present,
		},
		"restic": map[string]any{
			"path":        c.ResticBinary(),
			"auto_update": c.Restic.AutoUpdateEnabled(),
		},
		"resticle": map[string]any{
			"auto_update":    c.Resticle.AutoUpdateEnabled(),
			"check_interval": c.Resticle.Interval().String(),
		},
		"repositories": repos,
		"sources":      c.Sources,
		"mode":         c.Mode,
	}
	if c.IncludeMode() {
		out["include"] = map[string]any{"file": c.Include.File}
	}
	if len(c.Backup.ExtraArgs) > 0 {
		out["backup"] = map[string]any{"extra_args": c.Backup.ExtraArgs}
	}
	if c.Output == "" {
		out["output"] = "plain"
	}
	return out
}

// FormatPlain renders a human-readable redacted config.
func (c *Config) FormatPlain() string {
	var b strings.Builder
	fmt.Fprintf(&b, "config: %s\n", c.Path)
	fmt.Fprintf(&b, "hostname: %s\n", c.Hostname)
	out := c.Output
	if out == "" {
		out = "plain"
	}
	fmt.Fprintf(&b, "output: %s\n", out)
	fmt.Fprintf(&b, "mode: %s\n", c.Mode)
	if c.IncludeMode() {
		fmt.Fprintf(&b, "include.file: %s\n", c.Include.File)
	}
	fmt.Fprintf(&b, "exclude.file: %s\n", c.Exclude.File)
	fmt.Fprintf(&b, "exclude.caches: %v\n", c.ExcludeCachesEnabled())
	fmt.Fprintf(&b, "exclude.present: %s\n", strings.Join(c.Exclude.Present, ", "))
	fmt.Fprintf(&b, "restic.path: %s\n", c.ResticBinary())
	fmt.Fprintf(&b, "restic.auto_update: %v\n", c.Restic.AutoUpdateEnabled())
	fmt.Fprintf(&b, "resticle.auto_update: %v\n", c.Resticle.AutoUpdateEnabled())
	fmt.Fprintf(&b, "resticle.check_interval: %s\n", c.Resticle.Interval())
	fmt.Fprintf(&b, "sources:\n")
	for _, s := range c.Sources {
		fmt.Fprintf(&b, "  - %s\n", s)
	}
	fmt.Fprintf(&b, "repositories:\n")
	for _, name := range c.RepoNames() {
		r := c.Repositories[name]
		fmt.Fprintf(&b, "  %s:\n", name)
		fmt.Fprintf(&b, "    location: %s\n", r.Location)
		if r.PasswordFile != "" {
			fmt.Fprintf(&b, "    password_file: %s\n", r.PasswordFile)
		}
		if r.Password != "" {
			fmt.Fprintf(&b, "    password: ***\n")
		}
	}
	if len(c.Backup.ExtraArgs) > 0 {
		fmt.Fprintf(&b, "backup.extra_args: %s\n", strings.Join(c.Backup.ExtraArgs, " "))
	}
	return b.String()
}
