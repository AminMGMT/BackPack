package config

import (
	"fmt"
	"slices"
	"testing"
)

func TestEncryptionModesPerTransport(t *testing.T) {
	for _, tr := range []TransportType{TCP, TCPMUX, WS, WSS, WSMUX, WSSMUX} {
		modes := EncryptionModes(tr)
		if len(modes) < 2 || modes[0] != EncNone || !slices.Contains(modes, EncStealth) {
			t.Errorf("%s carries %v, want none first and stealth", tr, modes)
		}
	}
	for _, tr := range []TransportType{UDP, KCP, QUIC, STEALTH, PCK} {
		if modes := EncryptionModes(tr); modes != nil {
			t.Errorf("%s is not a stream transport of the plain engine, yet carries %v", tr, modes)
		}
		if EncryptionAllowed(tr, EncStealth) {
			t.Errorf("%s allowed stealth", tr)
		}
		if !EncryptionAllowed(tr, "") || !EncryptionAllowed(tr, EncNone) {
			t.Errorf("%s refused none", tr)
		}
	}
}

func TestEncryptionModeReadsEmptyAsNone(t *testing.T) {
	var e EncryptionConfig
	if e.EncryptionMode() != EncNone || e.Encrypted() {
		t.Fatalf("an empty encryption reads as %q", e.EncryptionMode())
	}
	e.Encryption = EncStealth
	if !e.Encrypted() {
		t.Fatal("stealth reads as not encrypted")
	}
	for _, v := range []string{"", "none", "stealth", "stealth+", "scrap"} {
		if !ValidEncryption(v) {
			t.Errorf("%q refused", v)
		}
	}
	if ValidEncryption("aes") || ValidEncryption("shadow") {
		t.Error("an unknown mode was accepted")
	}
}

// "reality", Vision's name before the rename, still reads as Vision, and every
// managed HTTPS helper — Vision, XHTTP, Naive — hands the engine an
// encryption to run inside it.
func TestEveryHTTPSHelperCarriesAnEncryption(t *testing.T) {
	if XrayMode("reality") != XrayModeVision || XrayMode("xhttp") != XrayModeXHTTP {
		t.Fatal("XrayMode does not map the old name")
	}
	var s ServerConfig
	s.Encryption = EncStealthPlus
	if got := s.ManagedEncryption(); got != "" {
		t.Errorf("no helper: %q, want none", got)
	}
	for _, mode := range []string{"vision", "reality"} {
		s.Xray.Mode = mode
		if got := s.ManagedEncryption(); got != EncStealthPlus {
			t.Errorf("%s: %q, want stealth+", mode, got)
		}
	}
	s.Xray.Mode = XrayModeXHTTP
	if got := s.ManagedEncryption(); got != EncStealthPlus {
		t.Errorf("xhttp: %q, want stealth+", got)
	}
	var n ServerConfig
	n.Naive.Listen, n.Encryption = "0.0.0.0:443", EncStealth
	if got := n.ManagedEncryption(); got != EncStealth {
		t.Errorf("naive: %q, want stealth", got)
	}
	var c ClientConfig
	c.Xray.Mode, c.Encryption = XrayModeVision, EncScrap
	if got := c.ManagedEncryption(); got != "" {
		t.Errorf("scrap under Vision: %q, want none", got)
	}
}

// Chameleon's list: every cover on the tunnel port when empty; a cover
// alone or with its port, the tunnel port itself read as the tunnel port;
// and refused when a cover is unknown or twice, a port is not one, or
// nothing is left on the tunnel port for the control channel.
func TestChameleonCovers(t *testing.T) {
	all, err := ChameleonCovers(nil, 8080)
	if err != nil || len(all) != len(ChameleonCoverNames) {
		t.Fatalf("empty list: %v, %v", all, err)
	}
	for _, c := range all {
		if c.Port != 0 {
			t.Fatalf("empty list put %v off the tunnel port", c)
		}
	}
	got, err := ChameleonCovers([]string{"ledger:8080", " Sudoku : 2083", "stealth+:8443"}, 8080)
	if err != nil {
		t.Fatal(err)
	}
	want := []ChameleonCover{{"ledger", 0}, {"sudoku", 2083}, {"stealth+", 8443}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, bad := range [][]string{
		{"ledger", "tls"},
		{"ledger", "ledger:2083"},
		{"ledger", "sudoku:0"},
		{"ledger", "sudoku:x"},
		{"sudoku:2083", "ledger:2084"},
	} {
		if _, err := ChameleonCovers(bad, 8080); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestCheckSpeed(t *testing.T) {
	stripe := SpeedConfig{Speed: SpeedStripe}
	for _, tc := range []struct {
		s       SpeedConfig
		tr      TransportType
		mode    string
		managed bool
		ok      bool
	}{
		{SpeedConfig{}, WS, EncNone, false, true},
		{stripe, TCP, EncNone, false, true},
		{stripe, TCPMUX, EncChameleon, false, true},
		{stripe, TCPMUX, EncTide, false, false},
		{stripe, WSMUX, EncNone, false, false},
		{stripe, KCP, EncNone, false, false},
		{stripe, TCP, EncStealth, true, false},
		{SpeedConfig{Speed: "fast"}, TCP, EncNone, false, false},
		{SpeedConfig{Speed: SpeedStripe, StripeConns: 1}, TCP, EncNone, false, false},
		{SpeedConfig{Speed: SpeedStripe, StripeConns: 33}, TCP, EncNone, false, false},
		{SpeedConfig{Speed: SpeedStripe, StripeConns: 32}, TCP, EncNone, false, true},
	} {
		if err := CheckSpeed(tc.s, tc.tr, tc.mode, tc.managed); (err == nil) != tc.ok {
			t.Errorf("%+v on %s/%s managed=%v: %v", tc.s, tc.tr, tc.mode, tc.managed, err)
		}
	}
	if (SpeedConfig{Speed: SpeedStripe}).Stripes() != StripeDefaultConns || (SpeedConfig{StripeConns: 5}).Stripes() != 0 {
		t.Fatal("Stripes")
	}
}
