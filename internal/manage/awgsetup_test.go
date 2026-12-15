package manage

import (
	"net"
	"testing"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/amneziawg"
)

// The Iran end keeps the peer's setup identity and hands over only that; the
// listening machine's own private key never travels in the link.
func TestAWGSetupLinkHandsOverOnlyThePeersIdentity(t *testing.T) {
	a, b, err := amneziawg.NewPair("192.0.2.1:25999", "10.254.248.1/32", "10.254.248.2/32")
	if err != nil {
		t.Fatal(err)
	}
	c := config.AWGConfig(a)
	c.PeerSetupKey = b.PrivateKey
	c.Interface = "bpawgtest"
	c.Ports = []string{"8080=8081"}

	raw, err := awgLink("awg-test", "192.0.2.1", c)
	if err != nil {
		t.Fatal(err)
	}
	l, err := DecodeShareLink(raw)
	if err != nil {
		t.Fatal(err)
	}
	if l.Kind != "awg" || l.PeerSide() != "kharej" || !l.PeerNeedsAddress() {
		t.Fatalf("link = %+v", l)
	}
	peer, err := awgFromLink(l)
	if err != nil {
		t.Fatal(err)
	}
	if peer.PrivateKey == c.PrivateKey || peer.PrivateKey != c.PeerSetupKey {
		t.Fatal("the link carried the listener's own key, or not the peer's")
	}
	if peer.Endpoint != net.JoinHostPort("192.0.2.1", "25999") || len(peer.Ports) != 0 || peer.PeerSetupKey != "" {
		t.Fatalf("peer = %+v", peer)
	}
	if InstallCommand(raw) != "" {
		t.Fatal("offered an older release for a link format it cannot read")
	}
	l.Host = "192.0.2.9"
	if _, err := awgFromLink(l); err == nil {
		t.Fatal("inconsistent link metadata was accepted")
	}
}

func TestAWGEditRefusesPairedSettings(t *testing.T) {
	c := config.AWGConfig{}
	mtu := 1300
	if _, err := applyAWGEdit(c, DirectEdit{MTU: &mtu}); err == nil {
		t.Fatal("a paired setting was edited on one end")
	}
}
