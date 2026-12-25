//go:build !unix

package manage

import "io"

func ctTermSize(io.Writer) (width, height int) { return 0, 0 }
