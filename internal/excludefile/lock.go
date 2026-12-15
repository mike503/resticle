package excludefile

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Lock holds an exclusive edit lock on an exclude file.
type Lock struct {
	File string // exclude file path
	Path string // lock file path
}

// LockInfo describes an existing lock file.
type LockInfo struct {
	Path    string
	PID     int
	Host    string
	User    string
	Started time.Time
	Raw     string
	Stale   bool // process not running (best-effort, same host)
}

// TryAcquire creates the lock file exclusively. If one exists, returns
// ErrLocked with info.
func TryAcquire(file string) (*Lock, *LockInfo, error) {
	lp := LockPath(file)
	f, err := os.OpenFile(lp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			info := readLockInfo(lp)
			return nil, info, ErrLocked
		}
		return nil, nil, err
	}
	host, _ := os.Hostname()
	body := fmt.Sprintf("pid=%d\nhost=%s\nuser=%s\ntime=%s\nfile=%s\n",
		os.Getpid(), host, os.Getenv("USER"), time.Now().Format(time.RFC3339), file)
	if _, err := f.WriteString(body); err != nil {
		_ = f.Close()
		_ = os.Remove(lp)
		return nil, nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(lp)
		return nil, nil, err
	}
	return &Lock{File: file, Path: lp}, nil, nil
}

// Break removes an existing lock (nano-style) and acquires a new one.
func Break(file string) (*Lock, error) {
	_ = os.Remove(LockPath(file))
	l, info, err := TryAcquire(file)
	if err == ErrLocked {
		return nil, fmt.Errorf("lock still present at %s (%v)", LockPath(file), info)
	}
	return l, err
}

// Release removes the lock file. Safe to call on nil.
func (l *Lock) Release() {
	if l == nil || l.Path == "" {
		return
	}
	_ = os.Remove(l.Path)
	l.Path = ""
}

// ErrLocked means another resticle (or a crashed one) holds the lock.
var ErrLocked = fmt.Errorf("exclude file is locked")

func readLockInfo(lp string) *LockInfo {
	info := &LockInfo{Path: lp}
	b, err := os.ReadFile(lp)
	if err != nil {
		return info
	}
	info.Raw = string(b)
	for _, line := range strings.Split(info.Raw, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "pid":
			info.PID, _ = strconv.Atoi(v)
		case "host":
			info.Host = v
		case "user":
			info.User = v
		case "time":
			info.Started, _ = time.Parse(time.RFC3339, v)
		}
	}
	if info.PID > 0 {
		host, _ := os.Hostname()
		if info.Host == "" || info.Host == host {
			if !pidAlive(info.PID) {
				info.Stale = true
			}
		}
	}
	return info
}

func pidAlive(pid int) bool {
	return pidAliveUnix(pid)
}
