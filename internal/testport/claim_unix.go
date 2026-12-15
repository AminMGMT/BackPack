//go:build unix

package testport

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// claims holds the lock files of the ports this process has been given. They
// are never closed: the kernel drops the locks when the process ends.
var claims []*os.File

// claim takes port for this process across every test binary on the machine.
// The walks of two binaries start apart but run into each other, and IsFree
// says yes to both until one has bound. Seen on CI: an end-to-end tunnel could
// not bind "its" port, and the test talked to whoever had.
func claim(port int) bool {
	dir := filepath.Join(os.TempDir(), "backpack-testport")
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return true // nowhere to keep claims: as before them
	}
	f, err := os.OpenFile(filepath.Join(dir, fmt.Sprint(port)), os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		// Made by a test run of another user (tests run as root too): leave
		// the port to them.
		return false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return false
	}
	claims = append(claims, f)
	return true
}
