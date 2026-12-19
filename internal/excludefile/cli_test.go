package excludefile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPatternFromCLIGlobAndPath(t *testing.T) {
	got, err := PatternFromCLI("*.log", false)
	if err != nil {
		t.Fatal(err)
	}
	if got != "*.log" {
		t.Fatalf("glob=%q", got)
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "drop")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = PatternFromCLI(p, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != p {
		t.Fatalf("path=%q want %q", got, p)
	}
	got, err = PatternFromCLI(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if got != "!"+p {
		t.Fatalf("include=%q", got)
	}
}

func TestAddRemoveOrdersFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "excludes.txt")
	if err := os.WriteFile(path, []byte("*.log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	added, err := doc.AddPattern("/tmp/z")
	if err != nil || !added {
		t.Fatalf("add z: added=%v err=%v", added, err)
	}
	added, err = doc.AddPattern("!keep.log")
	if err != nil || !added {
		t.Fatalf("add keep: added=%v err=%v", added, err)
	}
	added, err = doc.AddPattern("/tmp/a")
	if err != nil || !added {
		t.Fatalf("add a: added=%v err=%v", added, err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	idxLog := strings.Index(s, "*.log")
	idxBang := strings.Index(s, "!keep.log")
	idxA := strings.Index(s, "/tmp/a")
	idxZ := strings.Index(s, "/tmp/z")
	// Sorted by pattern text ignoring '!': *.log, /tmp/a, /tmp/z, keep.log
	if idxLog < 0 || idxBang < 0 || idxA < 0 || idxZ < 0 || !(idxLog < idxA && idxA < idxZ && idxZ < idxBang) {
		t.Fatalf("order broken:\n%s", s)
	}

	removed, err := doc.RemovePattern("/tmp/z")
	if err != nil || !removed {
		t.Fatalf("remove: %v %v", removed, err)
	}
	body, _ = os.ReadFile(path)
	if strings.Contains(string(body), "/tmp/z") {
		t.Fatalf("still present:\n%s", body)
	}
}
