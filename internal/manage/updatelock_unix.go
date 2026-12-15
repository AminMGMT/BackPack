//go:build unix

package manage

import (
	"errors"
	"os"
	"syscall"
)

// lockUpdates takes the lock without waiting. The kernel drops it when the
// process ends, so a killed update leaves nothing behind.
func lockUpdates(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrUpdateRunning
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
