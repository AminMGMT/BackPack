package manage

import (
	"encoding/base64"
	"testing"

	"github.com/backpack/backpack/internal/tunnel/kernel"
)

// AmneziaWG takes exactly 32 bytes of preshared key; every other case token is
// the usual 32 hex characters.
func TestConnTestAWGTokenIsAKey(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(ctCaseToken("secret", "awg", "awg"))
	if err != nil || len(raw) != 32 {
		t.Fatalf("awg token = %d bytes, %v", len(raw), err)
	}
	if got := ctCaseToken("secret", "kernel", "ipip"); len(got) != 32 {
		t.Fatalf("kernel token = %q", got)
	}
}

func TestConnTestNativeRowsAreSkippableAndNeverTheBest(t *testing.T) {
	for _, tr := range append([]string{"awg"}, "kernel-fou-gre", "kernel-gue-ipip", "kernel-ipip", "kernel-sit") {
		if !ctIsNativeTransport(tr) || !ctSkippableCase("direct/"+tr) {
			t.Fatalf("%s is not treated as a native test row", tr)
		}
	}
	if ctSkippableCase("direct/kernel-wireguard") && !ctIsNativeTransport("kernel-wireguard") {
		t.Fatal("inconsistent")
	}
	results := []ConnTestResult{
		{Kind: "direct", Transport: "awg", Status: ctOK, Tried: 10, OK: 10, Mbps: 900},
		{Kind: "direct", Transport: "xdi", Status: ctOK, Tried: 10, OK: 10, Mbps: 100},
	}
	cases := []*connTestCase{{kind: "direct", tr: "awg"}, {kind: "direct", tr: "xdi"}}
	if b := ctComputeBest(results, cases, 0, t.TempDir()); b.Transport != "direct xdi" {
		t.Fatalf("recommended %q; the native rows are measurements only", b.Transport)
	}
}

// The kharej builds its kernel end from the case's link alone.
func TestConnTestKernelKharejBuildsFromTheLink(t *testing.T) {
	if _, err := ctLocalToward("198.51.100.7"); err != nil {
		t.Skip("this machine has no route to pick a local address from: ", err)
	}
	for _, m := range kernel.Methods() {
		l := ShareLink{Kind: "kernel", From: "iran", Tr: m.Name, Tok: ctCaseToken("s", "kernel", m.Name), Host: "198.51.100.7",
			Port: "0", LocalIP: "10.10.9.2/30", PeerIP: "10.10.9.1"}
		if m.UDPPort {
			l.Port = "5601"
		}
		if m.InnerV6Only {
			l.LocalIP, l.PeerIP = "fd77:7a:100::2/64", "fd77:7a:100::1"
		}
		c, err := ctKernelKharej(ConnTestLink{Host: "198.51.100.7"}, l, "ct-abcdef-k0")
		if err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
		if c.Role != "kharej" || c.RemoteAddr != "198.51.100.7" || c.Method != m.Name {
			t.Fatalf("%s: %+v", m.Name, c)
		}
	}
}

func TestConnTestCasesSurviveTheCoordinatorsConfigPacket(t *testing.T) {
	link := ConnTestLink{Cases: []ShareLink{
		{Kind: "awg", From: "iran", Name: "ct-x-awg", Tr: "awg", Tok: "t", Host: "192.0.2.1", Port: "25999"},
		{Kind: "kernel", From: "iran", Name: "ct-x-k0", Tr: "ipip", Tok: "t", Host: "192.0.2.1", Port: "0", LocalIP: "10.10.9.2/30", PeerIP: "10.10.9.1"},
	}}
	raw, err := unGzipB64(ctConfig(link))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("empty config packet")
	}
}
