package excludefile

import (
	"fmt"
	"strings"
)

// AddPattern appends pat if missing, then rewrites the file in OrderLines order.
func (d *Doc) AddPattern(pat string) (added bool, err error) {
	if d == nil {
		return false, fmt.Errorf("nil document")
	}
	if !d.Writable {
		return false, fmt.Errorf("%s: not writable", d.Path)
	}
	pat = strings.TrimSpace(pat)
	if pat == "" {
		return false, fmt.Errorf("empty pattern")
	}
	for _, p := range d.Patterns() {
		if p == pat {
			return false, nil
		}
	}
	d.RawLines = append(d.RawLines, pat)
	if err := d.rewriteOrdered(); err != nil {
		return false, err
	}
	return true, nil
}

// RemovePattern drops exact pattern matches (after trim) and rewrites.
func (d *Doc) RemovePattern(pat string) (removed bool, err error) {
	if d == nil {
		return false, fmt.Errorf("nil document")
	}
	if !d.Writable {
		return false, fmt.Errorf("%s: not writable", d.Path)
	}
	pat = strings.TrimSpace(pat)
	var kept []string
	for _, raw := range d.RawLines {
		if strings.TrimSpace(raw) == pat {
			removed = true
			continue
		}
		kept = append(kept, raw)
	}
	if !removed {
		return false, nil
	}
	d.RawLines = kept
	if err := d.rewriteOrdered(); err != nil {
		return false, err
	}
	return true, nil
}

func (d *Doc) rewriteOrdered() error {
	d.RawLines = OrderLines(d.RawLines)
	body := ""
	if len(d.RawLines) > 0 {
		body = strings.Join(d.RawLines, "\n") + "\n"
	}
	return writeAtomic(d.Path, body)
}
