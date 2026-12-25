//go:build unix

package manage

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// ctTermSize is the width and height of the terminal w writes to, or zeros
// when that cannot be told.
func ctTermSize(w io.Writer) (width, height int) {
	f, ok := w.(*os.File)
	if !ok {
		return 0, 0
	}
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0
	}
	return int(ws.Col), int(ws.Row)
}
