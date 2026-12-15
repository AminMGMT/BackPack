package config

import "testing"

func TestWhichTransportsHaveATCPPort(t *testing.T) {
	for tr, want := range map[TransportType]bool{TCP: true, TCPMUX: true, WS: true, WSS: true, WSMUX: true, WSSMUX: true, STEALTH: true, UDP: true, KCP: false, QUIC: false, XDI: false, SPOOF: false} {
		if HasTCPControl(tr) != want {
			t.Errorf("%s: want %v", tr, want)
		}
	}
	if ChainHasTCPControl(KCP, []TransportType{QUIC}) || !ChainHasTCPControl(KCP, []TransportType{QUIC, WSSMUX}) {
		t.Error("a chain has a TCP port when any carrier in it does")
	}
}
