package cmd

import (
	"context"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/metrics"
	"github.com/backpack/backpack/internal/tunnel/kernel"
	"github.com/backpack/backpack/internal/tunnel/l3"
)

var (
	runManagedKernel = kernel.RunManaged
	probeKernelLink  = l3.ProbeLink
)

func runKernelTunnel(cfg *config.Config, ctx context.Context, path string) {
	c, err := kernel.Resolve(cfg.Kernel)
	if err != nil {
		logger.Errorf("kernel tunnel: %v", err)
		return
	}
	// A kernel link has no handshake and no socket, so without a ping across
	// it nothing can tell a working tunnel from one that never came up — and
	// every screen called both of them connected.
	metrics.ClearPeer()
	defer metrics.ClearPeer()
	in, out := metrics.LinkCounters(c.Interface)
	stop := startMetricsWithTraffic(context.WithoutCancel(ctx), path, "kernel-"+c.Method, c.Role, in, out)
	defer stop()
	watch := linkWatcher(ctx, c)
	defer watch(false)
	for ctx.Err() == nil {
		err = runManagedKernel(ctx, c, watch)
		if ctx.Err() != nil {
			return
		}
		logger.Errorf("kernel tunnel stopped: %v; retrying in %s", err, l3RestartDelay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(l3RestartDelay):
		}
	}
}

// linkWatcher returns what the engine calls as its link comes and goes: it
// pings the other end while the link exists.
func linkWatcher(ctx context.Context, c config.KernelConfig) func(ready bool) {
	stop := func() {}
	return func(ready bool) {
		stop()
		stop = func() {}
		if !ready {
			metrics.ClearPeer()
			return
		}
		probing, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			if err := probeKernelLink(probing, c.LocalIP, c.PeerIP, func(up bool) {
				if up {
					metrics.ReportPeer(c.RemoteAddr)
				} else {
					metrics.ClearPeer()
				}
			}); err != nil {
				logger.Warnf("kernel tunnel: cannot ping the other end (%v) — the tunnel carries traffic, "+
					"but nothing can tell whether the other end is there", err)
			}
		}()
		stop = func() { cancel(); <-done }
	}
}
