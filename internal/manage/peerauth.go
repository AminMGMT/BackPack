package manage

import (
	"fmt"

	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/utils/network"
)

// Strict peer authentication: peer_auth = "required" on an end refuses a peer
// that does not prove itself on the handshake, so the token never crosses the
// wire and a box on the path cannot pose as the other end. Setup links from
// v2.0.0 write it; this is the switch for a tunnel built another way, or one
// whose operator wants it off again.

// SupportsPeerAuth is whether the transport has the proof handshake.
func SupportsPeerAuth(transport string) bool {
	switch transport {
	case "tcp", "tcpmux", "ws", "wss", "wsmux", "wssmux", "udp":
		return true
	}
	return false
}

// SetPeerAuth turns strict peer authentication on or off for a tunnel, on
// either end.
func SetPeerAuth(name string, on bool) error {
	s, err := LoadSpec(name)
	if err != nil {
		return err
	}
	if !SupportsPeerAuth(s.Transport) {
		return fmt.Errorf("the %s transport has no peer-proof handshake", s.Transport)
	}
	if (s.PeerAuth == network.PeerAuthRequired) == on {
		return fmt.Errorf("it is already %s", map[bool]string{true: "on", false: "off"}[on])
	}
	s.PeerAuth = peerAuthValue(on)
	return applySpec(s)
}

// peerAuthValue is the config value for the switch.
func peerAuthValue(on bool) string {
	if on {
		return network.PeerAuthRequired
	}
	return ""
}

// peerAuthOn reads the switch from a spec.
func peerAuthOn(s TunnelSpec) bool { return s.PeerAuth == network.PeerAuthRequired }

// togglePeerAuth is the Edit menu's switch.
func togglePeerAuth(name string, spec TunnelSpec) {
	fmt.Println()
	tui.Title("Strict Peer Authentication")
	tui.Warn("On: this end refuses a peer that does not prove itself. The other end must be v2.0.0 or later,")
	tui.Warn("or it is locked out until it is updated. A setup link from v2.0.0 turns it on for both.")
	tui.Info("Now: " + onOff(peerAuthOn(spec)))
	fmt.Println()
	want := !peerAuthOn(spec)
	verb := "Turn On"
	if !want {
		verb = "Turn Off"
	}
	if !tui.Confirm(verb+" Strict Peer Authentication", false) {
		return
	}
	if err := SetPeerAuth(name, want); err != nil {
		tui.Error("Failed: " + err.Error())
		tui.PressEnter()
		return
	}
	tui.Success("Strict Peer Authentication: " + onOff(want) + " — Restarted.")
	tui.PressEnter()
}
