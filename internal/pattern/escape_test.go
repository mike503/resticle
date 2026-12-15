package pattern

import "testing"

func TestEscapePath(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"/home/mike/file.txt", "/home/mike/file.txt"},
		{"/tmp/file*.txt", `/tmp/file\*.txt`},
		{"/tmp/file?.txt", `/tmp/file\?.txt`},
		{`/tmp/a\b`, `/tmp/a\\b`},
		{"/tmp/[x]", `/tmp/\[x\]`},
		{"/tmp/has space", "/tmp/has space"},
	}
	for _, tc := range tests {
		got := EscapePath(tc.in)
		if got != tc.want {
			t.Errorf("EscapePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
