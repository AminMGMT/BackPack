package manage

import (
	"strings"
	"testing"

	"github.com/backpack/backpack/config"
)

// The two servers' addresses: what the Iran side is told, what the link carries,
// and what the kharej does with it.

func TestCleanAddressTakesAnIPOrADomainAndNoPort(t *testing.T) {
	for in, want := range map[string]string{
		"":              "",
		"  ":            "",
		"203.0.113.9":   "203.0.113.9",
		" iran.example": "iran.example",
		"[2001:db8::9]": "2001:db8::9",
		"2001:db8::9":   "2001:db8::9",
	} {
		got, err := cleanAddress("x", in)
		if err != nil || got != want {
			t.Errorf("cleanAddress(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"203.0.113.9:443", "a b", "http://x/y", "host:80"} {
		if _, err := cleanAddress("x", bad); err == nil {
			t.Errorf("cleanAddress(%q) was accepted", bad)
		}
	}
}

func TestTheLinkCarriesTheKharejAddressAndTheKharejLeavesByIt(t *testing.T) {
	l := ShareLink{V: 2, Kind: "reverse", From: "iran", Tr: "tcp", Tok: "t", Port: "443", Host: "203.0.113.5",
		KharejAddr: "127.0.0.1"}
	raw, err := l.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeShareLink(raw)
	if err != nil || back.KharejAddr != "127.0.0.1" {
		t.Fatalf("the kharej address did not survive the link: %+v, %v", back, err)
	}
	// 127.0.0.1 is this machine's own address, so the kharej binds to it.
	if s := reverseClientFromLink(back, "203.0.113.5"); s.LocalAddr != "127.0.0.1" {
		t.Errorf("LocalAddr = %q, want the address the link names", s.LocalAddr)
	}
	// An address that is not on this machine is left alone: binding to it
	// would stop the tunnel from connecting at all.
	back.KharejAddr = "203.0.113.77"
	if s := reverseClientFromLink(back, "203.0.113.5"); s.LocalAddr != "" {
		t.Errorf("LocalAddr = %q for an address this machine does not have", s.LocalAddr)
	}
	// A source address the operator already chose is not replaced.
	s := TunnelSpec{LocalAddr: "10.0.0.9"}
	useKharejAddr(&s, "127.0.0.1")
	if s.LocalAddr != "10.0.0.9" {
		t.Errorf("a chosen source address was replaced by %q", s.LocalAddr)
	}
}

func TestAnIranEditTakesTheTwoAddressesAndRefusesAPort(t *testing.T) {
	a, b := "203.0.113.5", ""
	iran, kharej, err := TunnelEdit{IranAddr: &a, KharejAddr: &b}.linkAddresses()
	if err != nil || iran == nil || *iran != a || kharej == nil || *kharej != "" {
		t.Fatalf("got %v %v %v", iran, kharej, err)
	}
	bad := "203.0.113.5:443"
	if _, _, err := (TunnelEdit{IranAddr: &bad}).linkAddresses(); err == nil {
		t.Error("an address with a port was accepted")
	}
	if i, k, err := (TunnelEdit{}).linkAddresses(); err != nil || i != nil || k != nil {
		t.Error("an edit that sent neither changed something")
	}
}

func TestMovingTheKharejOfADirectTunnel(t *testing.T) {
	l := config.L3Config{Mode: "dial", Carrier: "xdi", Addr: "203.0.113.9:9000"}
	if err := applyPeerAddrEdit(&l, "198.51.100.4"); err != nil || l.Addr != "198.51.100.4:9000" {
		t.Errorf("a host alone keeps the port: %q, %v", l.Addr, err)
	}
	if err := applyPeerAddrEdit(&l, "198.51.100.8:9100"); err != nil || l.Addr != "198.51.100.8:9100" {
		t.Errorf("host:port moves both: %q, %v", l.Addr, err)
	}
	if err := applyPeerAddrEdit(&l, "198.51.100.8"); err != nil || l.Addr != "198.51.100.8:9100" {
		t.Errorf("the same address changed something: %q, %v", l.Addr, err)
	}
	// The listening end has no kharej address to move.
	k := config.L3Config{Mode: "listen", Carrier: "xdi", Addr: "0.0.0.0:9000"}
	if err := applyPeerAddrEdit(&k, "198.51.100.4"); err == nil || !strings.Contains(err.Error(), "Iran side") {
		t.Errorf("the listening end took a kharej address: %v", err)
	}
}
