package pattern

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMarkersExcludeIfPresent(t *testing.T) {
	dir := t.TempDir()
	tagged := filepath.Join(dir, "skip")
	_ = os.MkdirAll(filepath.Join(tagged, "deep"), 0o755)
	_ = os.WriteFile(filepath.Join(tagged, ".nobackup"), []byte(""), 0o644)
	_ = os.WriteFile(filepath.Join(tagged, "secret"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "keep"), []byte("k"), 0o644)

	m := NewMarkers([]string{".nobackup"}, false)

	if m.Detect(tagged) != ".nobackup" {
		t.Fatal("Detect tagged")
	}
	if m.Detect(dir) != "" {
		t.Fatal("Detect parent")
	}
	if m.Excludes(tagged) {
		t.Fatal("tagged dir itself should not be excluded")
	}
	if m.Excludes(filepath.Join(tagged, ".nobackup")) {
		t.Fatal("tag file kept")
	}
	if !m.Excludes(filepath.Join(tagged, "secret")) {
		t.Fatal("content excluded")
	}
	if !m.Excludes(filepath.Join(tagged, "deep")) {
		t.Fatal("nested excluded")
	}
	if m.Excludes(filepath.Join(dir, "keep")) {
		t.Fatal("sibling kept")
	}
}

func TestMarkersCacheDirTag(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	_ = os.MkdirAll(cache, 0o755)
	_ = os.WriteFile(filepath.Join(cache, "CACHEDIR.TAG"), []byte(CACHEDIRSignature+"\n# cache\n"), 0o644)
	_ = os.WriteFile(filepath.Join(cache, "blob"), []byte("x"), 0o644)

	bad := filepath.Join(dir, "fake")
	_ = os.MkdirAll(bad, 0o755)
	_ = os.WriteFile(filepath.Join(bad, "CACHEDIR.TAG"), []byte("not a valid tag\n"), 0o644)
	_ = os.WriteFile(filepath.Join(bad, "blob"), []byte("x"), 0o644)

	m := NewMarkers(nil, true)
	if m.Detect(cache) != "CACHEDIR.TAG" {
		t.Fatal("valid tag")
	}
	if m.Detect(bad) != "" {
		t.Fatal("invalid signature must not match")
	}
	if !m.Excludes(filepath.Join(cache, "blob")) {
		t.Fatal("cache content excluded")
	}
	if m.Excludes(filepath.Join(bad, "blob")) {
		t.Fatal("fake tag content kept")
	}
}
