package excludefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLockAcquireBreakRelease(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "excludes.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	l1, info, err := TryAcquire(file)
	if err != nil {
		t.Fatal(err)
	}
	if info != nil {
		t.Fatal("expected no prior lock")
	}

	_, info2, err := TryAcquire(file)
	if err != ErrLocked {
		t.Fatalf("want ErrLocked, got %v", err)
	}
	if info2 == nil || info2.PID != os.Getpid() {
		t.Fatalf("bad lock info: %+v", info2)
	}

	l1.Release()
	l2, _, err := TryAcquire(file)
	if err != nil {
		t.Fatal(err)
	}
	l2.Release()

	// Break path
	l3, _, err := TryAcquire(file)
	if err != nil {
		t.Fatal(err)
	}
	_ = l3 // hold
	l4, err := Break(file)
	if err != nil {
		t.Fatal(err)
	}
	l4.Release()
}
