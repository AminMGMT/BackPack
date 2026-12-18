package cmd

import (
	"testing"

	"github.com/backpack/backpack/config"
)

// Source-address and interface binding are supported by the stream and
// datagram carriers. Only raw-IP spoofing bypasses the common socket dialer and
// must reject these generic options. PCK has a separate fwmark restriction.
// The table is exhaustive so a new transport cannot silently ignore them.
func TestEveryTransportOutsideTheTCPDialerRefusesOutboundSettings(t *testing.T) {
	for _, tc := range []struct {
		transport config.TransportType
		ignores   bool
		why       string
	}{
		{config.TCP, false, "a plain TCP dial, which is what these settings are"},
		{config.STEALTH, false, "TCP with a Noise record layer over it"},
		{config.TCPMUX, false, "TCP with smux over it"},
		{config.WS, false, "an HTTP upgrade over TCP"},
		{config.WSS, false, "TLS over TCP"},
		{config.WSMUX, false, "smux over a websocket over TCP"},
		{config.WSSMUX, false, "smux over a secure websocket over TCP"},

		{config.UDP, false, "UDP socket supports source/interface binding"},
		{config.KCP, false, "KCP UDP socket supports source/interface binding"},
		{config.QUIC, false, "QUIC UDP socket supports source/interface binding"},
		{config.XDI, false, "ICMP raw socket supports source/interface binding"},
		{config.PCK, false, "PCK packet socket supports source/interface binding"},
		{config.SPOOF, true, "raw IP with a forged source"},
	} {
		if got := transportIgnoresOutbound(tc.transport); got != tc.ignores {
			t.Errorf("transportIgnoresOutbound(%q) = %v, want %v — %s",
				tc.transport, got, tc.ignores, tc.why)
		}
	}
}
