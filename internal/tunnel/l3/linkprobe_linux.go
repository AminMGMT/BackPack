//go:build linux

package l3

import (
	"context"
	"net"
	"sync/atomic"
	"time"
)

// ProbeLink pings peer across a link somebody else made, from local, until ctx
// ends, and says whether the other end is answering: true on the first answer
// and on each one after a silence, false once it has been silent for the same
// time a GRE tunnel is given. Both addresses may carry a prefix length.
func ProbeLink(ctx context.Context, local, peer string, report func(up bool)) error {
	var last atomic.Int64
	pinger, err := openGREPinger(net.ParseIP(hostPart(local)), net.ParseIP(hostPart(peer)), func() {
		last.Store(time.Now().UnixNano())
		report(true)
	})
	if err != nil {
		return err
	}
	defer pinger.Close()
	tick := time.NewTicker(greKeepalive)
	defer tick.Stop()
	for {
		pinger.Ping(ctx, 0, grePingTimeout)
		if at := last.Load(); at == 0 || time.Since(time.Unix(0, at)) >= greSilentAfter {
			report(false)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
