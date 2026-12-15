package output

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const envOutput = "RESTICLE_OUTPUT"

// Mode is the user-facing output format.
type Mode string

const (
	Plain Mode = "plain"
	JSON  Mode = "json"
)

// Resolve picks output mode. Precedence: cli (--output) > RESTICLE_OUTPUT > config > plain.
// cliForce is "" | "json" | "plain" (from --output).
func Resolve(cliForce string, configOutput string) Mode {
	if m, ok := parse(cliForce); ok {
		return m
	}
	if m, ok := parse(os.Getenv(envOutput)); ok {
		return m
	}
	if m, ok := parse(configOutput); ok {
		return m
	}
	return Plain
}

// Valid reports whether s is a recognized output mode name.
func Valid(s string) bool {
	_, ok := parse(s)
	return ok
}

func parse(s string) (Mode, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "json":
		return JSON, true
	case "plain", "text":
		return Plain, true
	case "":
		return "", false
	default:
		return "", false
	}
}

// Encode writes v as one JSON object to stdout.
func Encode(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Println prints a plain line to stderr (status), or no-ops in JSON mode
// when callers should use structured events instead.
func (m Mode) IsJSON() bool { return m == JSON }

// Warnf always goes to stderr (even in JSON mode).
func Warnf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format, args...)
}
