package manage

import "testing"

var plainMuxTransports = []string{"tcpmux", "wsmux", "wssmux"}

// A new tunnel on the plain engine runs mux version 2, with a session buffer
// that holds a window for every stream the session takes.
func TestANewPlainMuxTunnelGivesEveryStreamItsOwnWindow(t *testing.T) {
	for _, tr := range plainMuxTransports {
		for _, preset := range []string{PresetBalance, PresetTurbo, PresetAggressive} {
			s := TunnelSpec{Role: "server", Transport: tr}
			ApplyPreset(&s, preset)
			if s.MuxVersion != 2 || s.MuxRecvBuffer < s.MuxCon*s.MuxStreamBuffer {
				t.Errorf("%s %s: version %d, session buffer %d for %d streams of %d",
					tr, preset, s.MuxVersion, s.MuxRecvBuffer, s.MuxCon, s.MuxStreamBuffer)
			}
		}
	}
}

// The plain engine does not negotiate the version: a preset put on a tunnel
// that already runs must leave it, or one server moves and the tunnel is down.
func TestANewPresetKeepsTheMuxVersionOfARunningTunnel(t *testing.T) {
	for _, tr := range plainMuxTransports {
		for have, want := range map[int]int{0: 1, 1: 1, 2: 2} {
			s := TunnelSpec{Role: "server", Transport: tr, MuxVersion: have}
			ReapplyPreset(&s, PresetAggressive)
			if s.MuxVersion != want {
				t.Errorf("%s: a tunnel on version %d moved to %d", tr, have, s.MuxVersion)
			}
		}
	}
}

// A kharej made from a setup link runs what the Iran server runs, including
// the version 1 that a config naming none stands for.
func TestAKharejFromALinkRunsTheIranServersMuxVersion(t *testing.T) {
	for _, tr := range plainMuxTransports {
		for have, want := range map[int]int{0: 1, 1: 1, 2: 2} {
			link := ShareLink{Kind: "reverse", From: "iran", Tr: tr, Host: "192.0.2.1", Port: "8443",
				Tok: "0123456789abcdef0123456789abcdef", MuxVer: have}
			if s := reverseClientFromLink(link, link.Host); s.MuxVersion != want {
				t.Errorf("%s: an Iran server on version %d gave a kharej on %d", tr, have, s.MuxVersion)
			}
		}
	}
}
