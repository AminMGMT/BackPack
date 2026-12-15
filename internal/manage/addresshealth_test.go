package manage

import "testing"

func TestAddressFailoverNeedsATCPPortInTheChain(t *testing.T) {
	for _, c := range []struct {
		name      string
		transport string
		fallbacks []string
		want      bool
	}{
		{"tcp", "tcp", nil, true},
		{"tcpmux", "tcpmux", nil, true},
		{"raw udp has a TCP control channel", "udp", nil, true},
		{"kcp", "kcp", nil, false},
		{"quic", "quic", nil, false},
		{"xdi", "xdi", nil, false},
		{"spoof", "spoof", nil, false},
		{"datagram only chain", "kcp", []string{"quic"}, false},
		{"a TCP carrier to fall back to", "kcp", []string{"quic", "wssmux"}, true},
	} {
		s := &TunnelSpec{Transport: c.transport, FallbackTransports: c.fallbacks}
		if got := supportsAddressHealth(s); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
