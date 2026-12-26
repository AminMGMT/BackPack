//go:build !linux

package l3

import (
	"context"
	"fmt"
	"runtime"
)

// ProbeLink needs the Linux links it is there to watch.
func ProbeLink(context.Context, string, string, func(up bool)) error {
	return fmt.Errorf("l3: probing a link is not supported on %s", runtime.GOOS)
}
