package config

import "fmt"

// SpeedConfig is how a stream tunnel speeds itself up past what an Iran route
// allows one TCP flow (Backpack). Embedded in both ends' tables, so the keys
// sit at the top level, and both ends must agree on Speed.
//
// Off by default. "stripe" changes the wire, so a tunnel that sets it no
// longer speaks to an end without it.
type SpeedConfig struct {
	// Speed is "none" (or empty) or "stripe": every tunnel connection is
	// carried over several TCP sockets at once, its bytes cut into numbered
	// pieces each socket takes as it has room for them, and put back in order
	// at the other end. It helps where a route throttles each flow on its own
	// or loses packets; on a clean path it changes little. tcp and tcpmux
	// only, with any encryption but tide.
	Speed string `toml:"speed"`
	// StripeConns is how many sockets the kharej opens for each tunnel
	// connection under stripe: 2 to 32, 0 for 8. Iran takes what comes.
	StripeConns int `toml:"stripe_conns"`
}

// The speed modes.
const (
	SpeedNone   = "none"
	SpeedStripe = "stripe"
)

// SpeedModes is every speed mode, none first.
var SpeedModes = []string{SpeedNone, SpeedStripe}

// SpeedMode is Speed with empty read as none.
func (s SpeedConfig) SpeedMode() string {
	if s.Speed == "" {
		return SpeedNone
	}
	return s.Speed
}

// Stripes is how many sockets a tunnel connection has under stripe, or 0
// when stripe is off.
func (s SpeedConfig) Stripes() int {
	if s.SpeedMode() != SpeedStripe {
		return 0
	}
	if s.StripeConns == 0 {
		return StripeDefaultConns
	}
	return s.StripeConns
}

// StripeDefaultConns and StripeMaxConns are stripe_conns' default and most.
const (
	StripeDefaultConns = 8
	StripeMaxConns     = 32
)

// StripeAllowed reports whether a tunnel on tr with encryption mode, and a
// managed HTTPS helper or not, can run stripe: the plain engine's tcp and
// tcpmux carry it, under any encryption but Tide, whose sockets are its own.
func StripeAllowed(tr TransportType, mode string, managed bool) bool {
	return (tr == TCP || tr == TCPMUX) && !managed && mode != EncTide
}

// CheckSpeed refuses a speed setting that is not one, or that the tunnel
// cannot carry.
func CheckSpeed(s SpeedConfig, tr TransportType, mode string, managed bool) error {
	switch s.SpeedMode() {
	case SpeedNone:
		return nil
	case SpeedStripe:
	default:
		return fmt.Errorf("speed = %q: use %q", s.Speed, SpeedModes)
	}
	if s.StripeConns != 0 && (s.StripeConns < 2 || s.StripeConns > StripeMaxConns) {
		return fmt.Errorf("stripe_conns = %d: use 2 to %d, or leave it out for %d", s.StripeConns, StripeMaxConns, StripeDefaultConns)
	}
	if !StripeAllowed(tr, mode, managed) {
		if mode == EncTide {
			return fmt.Errorf("speed = \"stripe\": tide spreads its own sockets — leave stripe out")
		}
		return fmt.Errorf("speed = \"stripe\": only tcp and tcpmux carry it")
	}
	return nil
}
