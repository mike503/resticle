// Package selfupdate replaces the running binary with the latest GitHub release.
package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Releases is the project's GitHub releases page.
const Releases = "https://github.com/mike503/resticle/releases"

const maxAsset = 100 << 20

var versionRE = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

// Updater fetches releases from Base (Releases outside tests).
type Updater struct {
	Base   string
	Client *http.Client
	GOOS   string
	GOARCH string
}

// New returns an Updater for this platform.
func New() *Updater {
	return &Updater{
		Base:   Releases,
		Client: &http.Client{Timeout: 5 * time.Minute},
		GOOS:   runtime.GOOS,
		GOARCH: runtime.GOARCH,
	}
}

// Parse reads an X.Y.Z version; ok is false for snapshot and dev builds.
func Parse(v string) (n [3]int, ok bool) {
	m := versionRE.FindStringSubmatch(v)
	if m == nil {
		return n, false
	}
	for i := range n {
		x, err := strconv.Atoi(m[i+1])
		if err != nil {
			return n, false
		}
		n[i] = x
	}
	return n, true
}

// Newer reports whether release version a is newer than b.
func Newer(a, b string) bool {
	x, _ := Parse(a)
	y, _ := Parse(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// Latest returns the newest release version, without the v. It follows the
// /latest redirect, which unlike the API has no low anonymous rate limit.
func (u *Updater) Latest() (string, error) {
	c := *u.Client
	c.Timeout = 15 * time.Second // a backup waits on this
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := c.Get(u.Base + "/latest")
	if err != nil {
		return "", err
	}
	res.Body.Close()
	tag := path.Base(res.Header.Get("Location"))
	if _, ok := Parse(tag); !ok {
		return "", fmt.Errorf("no release found at %s/latest (%s)", u.Base, res.Status)
	}
	return strings.TrimPrefix(tag, "v"), nil
}

func (u *Updater) get(url string) ([]byte, error) {
	res, err := u.Client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAsset+1))
	if err == nil && len(b) > maxAsset {
		err = fmt.Errorf("%s: larger than %d bytes", url, maxAsset)
	}
	return b, err
}

// Install downloads version, checks its sha256 and that it runs, then puts it
// at exe. exe is left untouched on any failure.
func (u *Updater) Install(version, exe string) error {
	name := fmt.Sprintf("resticle-%s-%s-%s", version, u.GOOS, u.GOARCH)
	if u.GOOS == "windows" {
		name += ".exe"
	}
	url := u.Base + "/download/v" + version + "/" + name

	// Created first, so an unwritable directory fails before the download.
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".resticle-update-*.exe")
	if err != nil {
		return fmt.Errorf("cannot replace %s: %w", exe, err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	sums, err := u.get(url + ".sha256")
	if err != nil {
		return err
	}
	want := strings.Fields(string(sums))
	if len(want) == 0 {
		return fmt.Errorf("%s.sha256 is empty", url)
	}
	bin, err := u.get(url)
	if err != nil {
		return err
	}
	got := sha256.Sum256(bin)
	if hex.EncodeToString(got[:]) != strings.ToLower(want[0]) {
		return fmt.Errorf("%s: checksum mismatch", name)
	}

	mode := os.FileMode(0o755)
	if st, err := os.Stat(exe); err == nil {
		mode = st.Mode().Perm()
	}
	if _, err := tmp.Write(bin); err != nil {
		return err
	}
	if err := tmp.Chmod(mode); err != nil && u.GOOS != "windows" {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, tmp.Name(), "--version").CombinedOutput(); err != nil {
		return fmt.Errorf("downloaded %s does not run: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return replace(tmp.Name(), exe, u.GOOS)
}

// replace renames src over dst. Windows cannot overwrite a running program but
// can rename it, so there the old one is moved to dst.old first.
func replace(src, dst, goos string) error {
	if goos != "windows" {
		return os.Rename(src, dst)
	}
	old := dst + ".old"
	_ = os.Remove(old)
	if err := os.Rename(dst, old); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		_ = os.Rename(old, dst)
		return err
	}
	return nil
}
