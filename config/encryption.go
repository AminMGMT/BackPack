package config

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// EncryptionConfig is what wraps every connection of a stream tunnel (tcp,
// tcpmux, ws, wsmux, wss, wssmux): the control channel and every pooled
// connection alike. Embedded in both ends' tables, so the keys sit at the top
// level, and both ends must agree on them.
//
// Off by default. Any mode but "none" changes the wire, so a tunnel that sets
// one no longer speaks to an end without the same setting.
type EncryptionConfig struct {
	// Encryption is "none" (or empty), "stealth", "stealth+", "shadow",
	// "scrap", "sudoku", "ledger", "tide" or "chameleon". See EncryptionModes
	// for which transport carries which.
	Encryption string `toml:"encryption"`
	// Splash pads the first records of every connection to random sizes, so
	// the handshake of whatever runs inside the tunnel cannot be read off the
	// record lengths. Needs encrypted traffic: wss, wssmux, or an encryption.
	Splash bool `toml:"splash"`
	// ShadowSNI is the real site whose TLS handshake "shadow" borrows: the
	// kharej names it in its ClientHello, the Iran server relays the handshake
	// to it, so a probe sees that site's own certificate.
	ShadowSNI string `toml:"shadow_sni"`
	// Chameleon is the covers "chameleon" picks among, each a cover alone
	// (on the tunnel port) or cover:port (on a port of its own): see
	// ChameleonCovers. Empty is every cover on the tunnel port.
	Chameleon []string `toml:"chameleon"`
}

// The encryption modes.
const (
	EncNone        = "none"
	EncStealth     = "stealth"
	EncStealthPlus = "stealth+"
	EncShadow      = "shadow"
	EncScrap       = "scrap"
	// EncSudoku is Stealth with the whole stream written as printable ASCII
	// (internal/plain/core/sudoku.go): experimental.
	EncSudoku = "sudoku"
	// EncLedger is Stealth inside the NDJSON of a log shipper's HTTP POSTs
	// (internal/plain/core/ledger.go): experimental.
	EncLedger = "ledger"
	// EncTide is Ledger over several connections: the heavy direction spread
	// over log batches, the light one in a configuration watch
	// (internal/plain/core/tide.go): experimental.
	EncTide = "tide"
	// EncChameleon picks a cover per connection among Sudoku, its entropy
	// layout, Ledger and Stealth+, each on a port of its own or all on one
	// (internal/plain/core/chameleon.go): experimental.
	EncChameleon = "chameleon"
)

// EncryptionMode is the mode in effect; empty reads as none.
func (e EncryptionConfig) EncryptionMode() string {
	if e.Encryption == "" {
		return EncNone
	}
	return e.Encryption
}

// Encrypted reports whether a mode other than none is set.
func (e EncryptionConfig) Encrypted() bool { return e.EncryptionMode() != EncNone }

// ValidEncryption reports whether v names a mode at all, whatever the
// transport.
func ValidEncryption(v string) bool {
	switch v {
	case "", EncNone, EncStealth, EncStealthPlus, EncShadow, EncScrap, EncSudoku, EncLedger, EncTide, EncChameleon:
		return true
	}
	return false
}

// EncryptionModes is what a transport can carry, none first. The websocket
// family is already shaped like HTTP, so the modes that dress the stream as
// TLS or HTTP are offered on tcp and tcpmux only. A transport outside the
// stream six has no choice to make: nil.
func EncryptionModes(tr TransportType) []string {
	switch tr {
	case TCP:
		return []string{EncNone, EncStealth, EncStealthPlus, EncScrap}
	case TCPMUX:
		// Sudoku, Ledger, Tide and Chameleon are the Experimental family's
		// transports, which run on tcpmux.
		return []string{EncNone, EncStealth, EncStealthPlus, EncScrap, EncSudoku, EncLedger, EncTide, EncChameleon}
	case WS, WSS, WSMUX, WSSMUX:
		return []string{EncNone, EncStealth, EncStealthPlus}
	}
	return nil
}

// ManagedEncryptionModes is what a tunnel under a managed HTTPS helper
// (Vision, XHTTP or Naive) can carry inside it, none first. The helper
// already looks like TLS, so only the modes that encrypt end to end are
// offered: what the helpers relay is then ciphertext, and stealth+ also hides
// the record sizes and timing a TLS-in-TLS check reads.
var ManagedEncryptionModes = []string{EncNone, EncStealth, EncStealthPlus}

// ManagedEncryption is the encryption the server runs inside its managed
// helper: stealth or stealth+, or "" for none or no helper.
func (c ServerConfig) ManagedEncryption() string {
	return managedEncryption(c.Naive.Enabled() || c.Xray.Enabled(), c.EncryptionConfig)
}

// ManagedEncryption is the client's; see ServerConfig.ManagedEncryption.
func (c ClientConfig) ManagedEncryption() string {
	return managedEncryption(c.Naive.Enabled() || c.Xray.Enabled(), c.EncryptionConfig)
}

func managedEncryption(managed bool, e EncryptionConfig) string {
	if mode := e.EncryptionMode(); managed && mode != EncNone && slices.Contains(ManagedEncryptionModes, mode) {
		return mode
	}
	return ""
}

// EncryptionAllowed reports whether tr can carry mode.
func EncryptionAllowed(tr TransportType, mode string) bool {
	if mode == "" || mode == EncNone {
		return true
	}
	return slices.Contains(EncryptionModes(tr), mode)
}

// SplashAllowed reports whether splash can be set on tr with mode: padding in
// the clear hides nothing, so it needs wss, wssmux or an encryption.
func SplashAllowed(tr TransportType, mode string) bool {
	switch tr {
	case WSS, WSSMUX:
		return true
	case TCP, TCPMUX, WS, WSMUX:
		return mode != "" && mode != EncNone && EncryptionAllowed(tr, mode)
	}
	return false
}

// The covers Chameleon picks among.
const (
	CoverSudoku  = "sudoku"   // Sudoku's printable text
	CoverEntropy = "entropy"  // Sudoku's low-entropy binary layout
	CoverLedger  = "ledger"   // a log shipper's HTTP POSTs
	CoverStealth = "stealth+" // Stealth+'s random-looking bytes
)

// ChameleonCoverNames is every cover, in the order a list without one names
// them.
var ChameleonCoverNames = []string{CoverLedger, CoverSudoku, CoverEntropy, CoverStealth}

// ChameleonCover is one cover and where it listens: Port 0 is the tunnel
// port.
type ChameleonCover struct {
	Name string
	Port int
}

// String is the cover as the config writes it.
func (c ChameleonCover) String() string {
	if c.Port == 0 {
		return c.Name
	}
	return c.Name + ":" + strconv.Itoa(c.Port)
}

// ChameleonCovers parses the chameleon list against the tunnel port: every
// cover on it when the list is empty, a port equal to the tunnel port read
// as the tunnel port. It refuses an unknown cover, one named twice, a bad
// port, and a list that leaves nothing on the tunnel port, which the control
// channel needs.
func ChameleonCovers(list []string, tunnelPort int) ([]ChameleonCover, error) {
	if len(list) == 0 {
		covers := make([]ChameleonCover, len(ChameleonCoverNames))
		for i, n := range ChameleonCoverNames {
			covers[i] = ChameleonCover{Name: n}
		}
		return covers, nil
	}
	var covers []ChameleonCover
	onTunnel := false
	for _, item := range list {
		name, port, hasPort := strings.Cut(strings.TrimSpace(item), ":")
		name = strings.ToLower(strings.TrimSpace(name))
		if !slices.Contains(ChameleonCoverNames, name) {
			return nil, fmt.Errorf("chameleon: %q is not a cover: use %q", name, ChameleonCoverNames)
		}
		if slices.ContainsFunc(covers, func(c ChameleonCover) bool { return c.Name == name }) {
			return nil, fmt.Errorf("chameleon: %q is named twice", name)
		}
		c := ChameleonCover{Name: name}
		if hasPort {
			n, err := strconv.Atoi(strings.TrimSpace(port))
			if err != nil || n < 1 || n > 65535 {
				return nil, fmt.Errorf("chameleon: %q: the port is not one", item)
			}
			if n != tunnelPort {
				c.Port = n
			}
		}
		onTunnel = onTunnel || c.Port == 0
		covers = append(covers, c)
	}
	if !onTunnel {
		return nil, errors.New("chameleon: leave at least one cover on the tunnel port (a name without a port), for the control channel")
	}
	return covers, nil
}
