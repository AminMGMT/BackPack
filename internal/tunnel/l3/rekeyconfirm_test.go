package l3

import (
	"testing"
	"time"
)

// The listening end sends under its old keys until it has seen the new ones
// used, and the dialling end stops accepting those soon after. A quiet tunnel
// sends nothing by itself, so without the dialling end saying something after a
// handshake, an idle tunnel whose users are on the listening side went dead.
func TestAQuietTunnelTakesItsNewKeysOnBothEnds(t *testing.T) {
	// Restored after the pair is torn down: cleanups run last first.
	oldCheck := rekeyCheck
	rekeyCheck = 50 * time.Millisecond
	t.Cleanup(func() { rekeyCheck = oldCheck })
	p := established(t, "ipip", 0)
	current := func(tun *Tunnel) uint32 {
		tun.mu.RLock()
		defer tun.mu.RUnlock()
		if tun.current == nil {
			return 0
		}
		return tun.current.id
	}
	agreed := func(dialer uint32) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if current(p.listener) == dialer {
				return
			}
		}
		t.Fatalf("the listening end is on session %08x, the dialling end on %08x", current(p.listener), dialer)
	}
	first := current(p.dialer)
	agreed(first)

	p.dialer.silentRekey.Store(true) // the next handshake, without the two-minute wait
	next := first
	for deadline := time.Now().Add(5 * time.Second); next == first && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		next = current(p.dialer)
	}
	if next == first {
		t.Fatal("no new session was negotiated")
	}
	agreed(next)
}
