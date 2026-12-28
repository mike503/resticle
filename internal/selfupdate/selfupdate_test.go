package selfupdate

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.10.0", "0.9.0", true},
		{"v1.0.0", "0.9.9", true},
		{"0.5.0", "0.5.0", false},
		{"0.4.0", "0.5.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
	for _, v := range []string{"0.5.0-dev", "a1b2c3d", "docker", "0.5.0-3-gabc-dirty"} {
		if _, ok := Parse(v); ok {
			t.Errorf("Parse(%q) accepted a non-release", v)
		}
	}
}

func serve(t *testing.T, body, sum string) *Updater {
	t.Helper()
	asset := "/download/v9.0.0/resticle-9.0.0-" + runtime.GOOS + "-" + runtime.GOARCH
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Redirect(w, r, "/tag/v9.0.0", http.StatusFound)
		case asset:
			fmt.Fprint(w, body)
		case asset + ".sha256":
			fmt.Fprintf(w, "%s  resticle\n", sum)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	u := New()
	u.Base = s.URL
	return u
}

func TestInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the binary")
	}
	good := "#!/bin/sh\nexit 0\n"
	sum := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	for _, c := range []struct {
		name, body, sum string
		ok              bool
	}{
		{"good", good, sum(good), true},
		{"bad checksum", good, sum("other"), false},
		{"does not run", "#!/bin/sh\nexit 1\n", sum("#!/bin/sh\nexit 1\n"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := serve(t, c.body, c.sum)
			if v, err := u.Latest(); err != nil || v != "9.0.0" {
				t.Fatalf("Latest = %q, %v", v, err)
			}
			dir := t.TempDir()
			exe := filepath.Join(dir, "resticle")
			if err := os.WriteFile(exe, []byte("old"), 0o700); err != nil {
				t.Fatal(err)
			}
			err := u.Install("9.0.0", exe)
			if (err == nil) != c.ok {
				t.Fatalf("Install: %v", err)
			}
			want := "old"
			if c.ok {
				want = c.body
			}
			if got, _ := os.ReadFile(exe); string(got) != want {
				t.Fatalf("exe = %q", got)
			}
			if st, _ := os.Stat(exe); st.Mode().Perm() != 0o700 {
				t.Fatalf("mode = %v", st.Mode())
			}
			if left, _ := os.ReadDir(dir); len(left) != 1 {
				t.Fatalf("temp file left: %v", left)
			}
		})
	}
}
