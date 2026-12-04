package e2e

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

// Stripe (speed = "stripe"): each tunnel connection over several sockets.
// Checked the way an operator meets it: the tunnel carries traffic, under
// load and in one long transfer, with both ends set alike and every
// encryption that takes it; with one end left out it never comes up; and
// each tunnel connection is really several sockets on the tunnel port.

var stripeCases = []struct{ transport, mode string }{
	{"tcp", "none"},
	{"tcp", "stealth"},
	{"tcpmux", "none"},
	{"tcpmux", "stealth+"},
	{"tcpmux", "ledger"},
	{"tcpmux", "chameleon"},
}

const stripeLines = "speed = \"stripe\"\nstripe_conns = 4\n"

func TestStripedTunnelsCarryTraffic(t *testing.T) {
	bin := currentBinary(t)
	for _, tc := range stripeCases {
		t.Run(tc.transport+"/"+tc.mode, func(t *testing.T) {
			t.Parallel()
			extra := encLines(tc.mode) + stripeLines
			entry, tunnel := startEncryptedPair(t, bin, tc.transport, extra, extra)
			if err := awaitEcho(entry, 25*time.Second); err != nil {
				t.Fatalf("a striped tunnel never carried traffic: %v", err)
			}
			// The control channel, and four sockets for the connection
			// that carried the echo at least.
			_, port, _ := net.SplitHostPort(tunnel)
			var p int
			_, _ = fmt.Sscan(port, &p)
			if n, err := establishedTo(p); err == nil && n < 5 {
				t.Fatalf("the kharej holds %d sockets to the tunnel port", n)
			}
			if err := concurrentEchoes(entry, 32, 64<<10); err != nil {
				t.Fatalf("a striped tunnel failed under load: %v", err)
			}
			if err := longEcho(entry, 16<<20); err != nil {
				t.Fatalf("a striped tunnel failed one long transfer: %v", err)
			}
		})
	}
}

// One end without stripe is a tunnel that never comes up.
func TestStripeMustAgree(t *testing.T) {
	bin := currentBinary(t)
	for _, tr := range []string{"tcp", "tcpmux"} {
		t.Run(tr, func(t *testing.T) {
			t.Parallel()
			entry, _ := startEncryptedPair(t, bin, tr, stripeLines, "")
			if err := awaitEcho(entry, 6*time.Second); err == nil {
				t.Fatal("a striped server carried traffic for a client without stripe")
			}
		})
	}
}

// longEcho sends n bytes through entry in one connection and reads them
// back, whole and in order.
func longEcho(entry string, n int) error {
	c, err := net.DialTimeout("tcp", entry, 5*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(60 * time.Second))
	data := make([]byte, n)
	_, _ = rand.Read(data)
	go func() { _, _ = c.Write(data) }()
	got := make([]byte, n)
	if _, err := io.ReadFull(c, got); err != nil {
		return err
	}
	if !bytes.Equal(got, data) {
		return io.ErrUnexpectedEOF
	}
	return nil
}
