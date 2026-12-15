package excludefile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsSyncPath(t *testing.T) {
	root := "/home/mike"
	cases := []struct {
		line string
		want bool
	}{
		{"/home/mike/Downloads", true},
		{"/home/mike", true},
		{"/var/log", false},
		{"nobackup", false},
		{"*.log", false},
		{"!/home/mike/x", false},
		{"/home/mike/file*.txt", false},
		{"# comment", false},
	}
	for _, tc := range cases {
		if got := IsSyncPath(tc.line, root); got != tc.want {
			t.Errorf("IsSyncPath(%q)=%v want %v", tc.line, got, tc.want)
		}
	}
}

func TestMergeSavePreservesGlobs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "excludes.txt")
	initial := "# keep me\nnobackup\n*.log\n/home/mike/old\n/home/mike/gone\n"
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.MergeSave("/home/mike", []string{"/home/mike/new", "/home/mike/old"}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	if !strings.Contains(s, "nobackup") || !strings.Contains(s, "*.log") || !strings.Contains(s, "# keep me") {
		t.Fatalf("lost preserved lines:\n%s", s)
	}
	if strings.Contains(s, "/home/mike/gone") {
		t.Fatalf("should have dropped gone:\n%s", s)
	}
	if !strings.Contains(s, "/home/mike/new") || !strings.Contains(s, "/home/mike/old") {
		t.Fatalf("missing generated paths:\n%s", s)
	}
}

func TestOpenCreates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "resticle", "excludes.txt")
	doc, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Created || !doc.Writable {
		t.Fatalf("want created+writable, got %+v", doc)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("want 0600-ish, got %v", st.Mode().Perm())
	}
}
