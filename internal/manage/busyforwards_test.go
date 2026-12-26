package manage

import (
	"net"
	"testing"

	"github.com/backpack/backpack/config"
)

func TestOnlyAnAddedPortSomethingElseHoldsIsBusy(t *testing.T) {
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, held, _ := net.SplitHostPort(ln.Addr().String())
	spec := held + "=2096"

	if got := addedBusyPorts(nil, []string{spec}); len(got) != 1 || got[0] != held {
		t.Errorf("a held port added: busy = %v", got)
	}
	// The tunnel's own listener, under another spelling of the same port.
	if got := addedBusyPorts([]string{"127.0.0.1:" + held}, []string{spec}); len(got) != 0 {
		t.Errorf("a port the tunnel already has: busy = %v", got)
	}
	if got := forwardedPorts("[server]\nports = [\"443\"]\n[kernel]\nports = [\"80\"]\n"); len(got) != 2 {
		t.Errorf("forwarded ports = %v", got)
	}
}

func TestAPortIsNotAnAddress(t *testing.T) {
	if _, err := withPeerHost("203.0.113.1:9000", "8080"); err == nil {
		t.Error("a bare number was taken for an address")
	}
	if got, err := withPeerHost("203.0.113.1:9000", "203.0.113.2"); err != nil || got != "203.0.113.2:9000" {
		t.Errorf("an address was refused: %q %v", got, err)
	}
}

func TestTheNextPckPortIsOffered(t *testing.T) {
	none := func(string) bool { return false }
	if got := freePckPort(map[string]bool{}, none); got != "9000" {
		t.Errorf("first tunnel offered %s", got)
	}
	if got := freePckPort(map[string]bool{"9000": true}, func(p string) bool { return p == "9001" }); got != "9002" {
		t.Errorf("offered %s past a used and a held port", got)
	}
}

func TestASecondIranServersAddressesAreSeen(t *testing.T) {
	first := config.Config{AWG: config.AWGConfig{Interface: "bpawg1", Address: "10.254.248.2/32", PeerAddress: "10.254.248.1/32"}}
	same := config.AWGConfig{Address: "10.254.248.2/32", PeerAddress: "10.254.248.1/32"}
	free := config.AWGConfig{Address: "10.254.249.2/32", PeerAddress: "10.254.249.1/32"}
	if !sharesTunnelAddress(same, first) {
		t.Error("the same pair was not seen")
	}
	if sharesTunnelAddress(free, first) {
		t.Error("a free pair was refused")
	}
}

func TestATakenInterfaceNameGetsANumber(t *testing.T) {
	used := []config.AWGConfig{{Interface: "bpawg0123456789"}, {Interface: "bpawg1"}}
	if got := freeAWGIface("bpawg9", used); got != "bpawg9" {
		t.Errorf("a free name was changed to %s", got)
	}
	if got := freeAWGIface("bpawg1", used); got != "bpawg12" {
		t.Errorf("taken name became %s", got)
	}
	if got := freeAWGIface("bpawg0123456789", used); got != "bpawg0123456782" {
		t.Errorf("a full-length name became %s", got)
	}
}

func TestOneIPIPLinkBetweenTwoServers(t *testing.T) {
	a := config.KernelConfig{Method: "gue-ipip", LocalAddr: "192.0.2.1", RemoteAddr: "192.0.2.2"}
	b := a
	b.Method = "ipip"
	if !sameKernelLink(a, b) {
		t.Error("ipip beside gue-ipip to the same server was allowed")
	}
	b.RemoteAddr = "192.0.2.3"
	if sameKernelLink(a, b) {
		t.Error("another server was taken for the same link")
	}
	b = a
	b.Method, a.Method = "fou-gre", "fou-gre"
	if sameKernelLink(a, b) {
		t.Error("GRE links are told apart by their key")
	}
}
