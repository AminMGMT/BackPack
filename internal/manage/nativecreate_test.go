package manage

import (
	"github.com/backpack/backpack/config"
	"strings"
	"testing"
)

func TestNativeMethodsListAWGFirstThenEveryKernelMethodUnencrypted(t *testing.T) {
	ms := NativeMethods()
	if len(ms) < 6 || ms[0]["value"] != NativeAWG {
		t.Fatalf("methods = %v", ms)
	}
	seen := map[string]bool{}
	for _, m := range ms[1:] {
		seen[m["value"]] = true
		if m["kernel"] != "1" || !strings.Contains(m["desc"], "unencrypted") {
			t.Errorf("%s does not say it is not encrypted: %v", m["value"], m)
		}
	}
	for _, want := range []string{"fou-gre", "gue-ipip", "ipip", "sit", "xgre"} {
		if !seen[want] {
			t.Errorf("%s is missing", want)
		}
	}
}

func TestAnAWGFormBecomesAConfigWithItsOwnKeysAndTheFormsPorts(t *testing.T) {
	n := NewNativeTunnel{Kind: NativeAWG, Name: "awg-t", LocalHost: "192.0.2.10", Port: 26000,
		Ports: "8443", AcceptUDP: true}
	host, c, err := n.awgConfigOf()
	if err != nil {
		t.Fatal(err)
	}
	if host != "192.0.2.10" || c.ListenPort != 26000 || c.PrivateKey == "" || c.PeerSetupKey == "" {
		t.Errorf("config = %+v", c)
	}
	if len(c.Ports) != 1 || !c.AcceptUDP {
		t.Errorf("ports = %v udp = %v", c.Ports, c.AcceptUDP)
	}
	if !strings.HasPrefix(c.Interface, "bpawg") {
		t.Errorf("interface = %q", c.Interface)
	}
	if _, err := awgLink("awg-t", host, c); err != nil {
		t.Errorf("no setup link could be made: %v", err)
	}
	// A name is not an address the other end can dial literally.
	if _, _, err := (NewNativeTunnel{Kind: NativeAWG, Name: "x", LocalHost: "iran.example.com"}).awgConfigOf(); err == nil {
		t.Error("a hostname was accepted for AmneziaWG")
	}
	if _, _, err := (NewNativeTunnel{Kind: NativeAWG, Name: "x", LocalHost: "192.0.2.10", Port: 70000}).awgConfigOf(); err == nil {
		t.Error("an out-of-range port was accepted")
	}
}

func TestAKernelFormNeedsTheKharejAddressAndTakesTheMethodsDefaults(t *testing.T) {
	base := NewNativeTunnel{Kind: "fou-gre", Name: "k1", LocalHost: "192.0.2.10"}
	if _, err := base.kernelConfigOf(); err == nil {
		t.Error("a kernel tunnel with no kharej address was accepted")
	}
	base.RemoteHost = "198.51.100.7"
	c, err := base.kernelConfigOf()
	if err != nil {
		t.Fatal(err)
	}
	if c.Method != "fou-gre" || c.Role != "iran" || c.MTU != 1380 || c.Token == "" || c.RemoteAddr != "198.51.100.7" {
		t.Errorf("config = %+v", c)
	}
	if _, err := kernelLink("k1", c); err != nil {
		t.Errorf("no setup link: %v", err)
	}
	if _, err := (NewNativeTunnel{Kind: "nope", RemoteHost: "198.51.100.7"}).kernelConfigOf(); err == nil {
		t.Error("an unknown method was accepted")
	}
	x := NewNativeTunnel{Kind: "xgre", Name: "x1", LocalHost: "192.0.2.10", RemoteHost: "198.51.100.7", GREKey: 77}
	cx, err := x.kernelConfigOf()
	if err != nil || cx.ID != 77 || cx.MTU != 1472 {
		t.Errorf("xgre = %+v %v", cx, err)
	}
	// sit carries IPv6 inside, so it has no forwarded ports to take.
	s := NewNativeTunnel{Kind: "sit", Name: "s1", LocalHost: "192.0.2.10", RemoteHost: "198.51.100.7", Ports: "8443"}
	if cs, err := s.kernelConfigOf(); err != nil || len(cs.Ports) != 0 {
		t.Errorf("sit took ports: %+v %v", cs.Ports, err)
	}
}

func TestTheNativeFormIsCheckedBeforeAnythingIsWritten(t *testing.T) {
	for _, name := range []string{"", "bad name", "a/b", strings.Repeat("x", 60)} {
		if err := (NewNativeTunnel{Name: name}).check(); err == nil {
			t.Errorf("name %q was accepted", name)
		}
	}
	if err := (NewNativeTunnel{Name: "fine", LocalIP: "not-an-ip"}).check(); err == nil {
		t.Error("a bad tunnel address was accepted")
	}
	if err := (NewNativeTunnel{Name: "fine", LocalIP: "10.9.0.1/30", PeerIP: "10.9.0.2"}).check(); err != nil {
		t.Errorf("a good form was refused: %v", err)
	}
}

func TestSuggestNativeGivesAFormEveryFieldItNeeds(t *testing.T) {
	a := SuggestNative(NativeAWG, "203.0.113.5")
	if a["port"] != 25999 || a["localIp"] == "" || a["name"] == "" {
		t.Errorf("awg = %v", a)
	}
	k := SuggestNative("xgre", "203.0.113.5")
	if k["mtu"] != 1472 || k["localIp"] == "" || k["peerIp"] == "" {
		t.Errorf("xgre = %v", k)
	}
	if got := SuggestNative("nope", ""); got["localIp"] != nil {
		t.Errorf("an unknown method got a pair: %v", got)
	}
}

// A second AmneziaWG tunnel offered the first one's addresses never started:
// its peer route was already taken.
func TestASecondAWGTunnelIsOfferedItsOwnPortAndAddresses(t *testing.T) {
	port, local, peer := suggestAWG(nil)
	if port != 25999 || local != "10.254.248.1/32" || peer != "10.254.248.2/32" {
		t.Fatalf("first tunnel: %d %s %s", port, local, peer)
	}
	first := config.AWGConfig{ListenPort: port, Address: local, PeerAddress: peer}
	port, local, peer = suggestAWG([]config.AWGConfig{first})
	if port != 26000 || local != "10.254.249.1/32" || peer != "10.254.249.2/32" {
		t.Fatalf("second tunnel: %d %s %s", port, local, peer)
	}
}

// A second fou-gre tunnel offered port 5555 again was refused after every
// question had been answered.
func TestASecondKernelTunnelIsOfferedAnotherPort(t *testing.T) {
	first := freeKernelPort(nil)
	if second := freeKernelPort(map[int]bool{first: true}); second == first {
		t.Fatalf("offered %d twice", first)
	}
}
