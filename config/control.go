package config

// HasTCPControl reports whether address health can check the tunnel's actual
// TCP port. Raw UDP forwarding has a TCP control channel too; KCP, QUIC and the
// raw-packet carriers do not, and ping alone cannot say whether their service
// answers.
func HasTCPControl(tr TransportType) bool {
	switch tr {
	case TCP, TCPMUX, WS, WSS, WSMUX, WSSMUX, STEALTH, UDP:
		return true
	}
	return false
}

// ChainHasTCPControl reports whether any carrier of a chain — the main one or
// one it falls back to — has a TCP control port.
func ChainHasTCPControl(tr TransportType, fallbacks []TransportType) bool {
	if HasTCPControl(tr) {
		return true
	}
	for _, f := range fallbacks {
		if HasTCPControl(f) {
			return true
		}
	}
	return false
}
