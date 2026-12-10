//go:build windows

package herdr

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

const lockedBytes = 1

func lockFile(file *os.File) error {
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	err := windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, lockedBytes, 0, new(windows.Overlapped))

	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errLocked
	}

	return err
}

// Windows may release a closed handle's lock late, so the lock is dropped explicitly before the close.
func unlockFile(file *os.File) error {
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, lockedBytes, 0, new(windows.Overlapped))
}
