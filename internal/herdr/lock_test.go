package herdr

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func openLockFile(t *testing.T, path string) *os.File {
	t.Helper()

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { file.Close() })

	return file
}

func TestLockFileHasOneHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.lock")
	first := openLockFile(t, path)
	second := openLockFile(t, path)

	if err := lockFile(first); err != nil {
		t.Fatalf("first lock: %v", err)
	}

	if err := lockFile(second); !errors.Is(err, errLocked) {
		t.Fatalf("second lock = %v, want errLocked", err)
	}

	if err := unlockFile(first); err != nil {
		t.Fatalf("unlock: %v", err)
	}

	if err := lockFile(second); err != nil {
		t.Fatalf("lock after unlock: %v", err)
	}
}
