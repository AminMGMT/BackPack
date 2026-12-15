//go:build !linux

package kernel

import "fmt"

func lock(string) (func(), error) {
	return nil, fmt.Errorf("kernel tunnels require Linux and CAP_NET_ADMIN")
}
