package core

import (
	"net"
	"time"

	"golang.org/x/sys/unix"
)

// sampleRTT is the smallest smoothed round trip of the bundle's sockets.
func (b *stripeConn) sampleRTT() {
	b.mu.Lock()
	socks := make([]net.Conn, 0, len(b.socks))
	for _, s := range b.socks {
		socks = append(socks, s.c)
	}
	b.mu.Unlock()
	best := time.Duration(0)
	for _, c := range socks {
		raw, ok := rawOf(c)
		if !ok {
			continue
		}
		_ = raw.Control(func(fd uintptr) {
			info, err := unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
			if err == nil && info.Rtt > 0 {
				if d := time.Duration(info.Rtt) * time.Microsecond; best == 0 || d < best {
					best = d
				}
			}
		})
	}
	if best > 0 {
		b.rtt.Store(int64(best))
	}
}
