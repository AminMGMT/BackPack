package manage

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A failed row says what the Iran engine last complained of and, for a
// carrier that is not plain TCP, that this server's firewall drops it; a
// passing row and a TCP row are left as they are.
func TestAFailedRowSaysWhy(t *testing.T) {
	dir := t.TempDir()
	logOf := func(name, body string) string {
		p := filepath.Join(dir, name+".log")
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	prev := ctFirewallNote
	defer func() { ctFirewallNote = prev }()
	ctFirewallNote = func() string { return "the firewall drops it" }

	s := &ConnTestIran{
		coord: &ctCoordinator{kharejFirewall: "ufw is active"},
		cases: []*connTestCase{
			{kind: "direct", tr: "xdi", name: "ct-xdi"},
			{kind: "reverse", tr: "xhttp", name: "ct-xhttp"},
			{kind: "reverse", tr: "tcp", name: "ct-tcp"},
		},
		engines: []*ctEngine{
			{name: "ct-xdi", log: logOf("ct-xdi", "28-Nov 12:00:00 [\x1b[31mINFO\x1b[0m] up\n28-Nov 12:00:01 [ERROR] xdi: no echo replies arrived\n")},
			{name: "ct-xhttp", log: logOf("ct-xhttp", "28-Nov 12:00:00 [WARN] managed transport helper could not start: reset\n")},
			{name: "ct-tcp", log: logOf("ct-tcp", "28-Nov 12:00:00 [ERROR] should not be read\n")},
		},
	}
	results := []ConnTestResult{
		{Status: ctDown, Detail: "never carried traffic in 1m30s"},
		{Status: ctUnstable, Detail: "speed test failed (download: EOF)"},
		{Status: ctOK},
	}
	s.ctExplain(results)
	if d := results[0].Detail; !strings.Contains(d, "Iran engine: xdi: no echo replies arrived") || !strings.Contains(d, "the firewall drops it") ||
		!strings.Contains(d, "on the kharej, ufw is active") {
		t.Errorf("xdi: %q", d)
	}
	if d := results[1].Detail; !strings.Contains(d, "Iran engine: managed transport helper could not start: reset") || strings.Contains(d, "firewall") {
		t.Errorf("xhttp: %q", d)
	}
	if results[2].Detail != "" {
		t.Errorf("a passing row was changed: %q", results[2].Detail)
	}
}

// Warnings about the test's own settings are not a reason; an error is
// chosen over any warning; and a kharej that kept reclaiming the control
// channel is told as what it means.
func TestAnEngineComplaintIsTheRelevantLine(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ log, want string }{
		{"[WARN] no certificate configured: serving a generated one\n", ""},
		{"[WARN] mux_streambuffer has no effect while mux_version is pinned to 1\n", ""},
		{"[ERROR] l3: handshake did not complete\n[WARN] xdi is experimental: it carries the tunnel inside ICMP\n", "l3: handshake did not complete"},
		{"[WARN] a new control channel claim arrived; adopting the new client in place\n" +
			"[WARN] a new control channel claim arrived; adopting the new client in place\n", "kept reconnecting"},
		{"[WARN] a new control channel claim arrived\n[WARN] helper could not start: reset\n", "helper could not start: reset"},
	} {
		p := filepath.Join(dir, "e.log")
		if err := os.WriteFile(p, []byte(tc.log), 0600); err != nil {
			t.Fatal(err)
		}
		got := ctEngineComplaint(p)
		if tc.want == "" && got != "" || tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.log, got, tc.want)
		}
	}
}

// The address this server answers from is named when it is not the one the
// kharej dials: on a server with several addresses, and behind NAT.
func TestTheAnswerAddressIsNamedWhenItDiffers(t *testing.T) {
	prevSrc, prevLocal := ctSourceFor, ctLocalAddress
	defer func() { ctSourceFor, ctLocalAddress = prevSrc, prevLocal }()
	ctSourceFor = func(string) (net.IP, error) { return net.ParseIP("198.51.100.10"), nil }

	ctLocalAddress = func(net.IP) bool { return true }
	if note := ctSourceNote("198.51.100.10", "203.0.113.7"); note != "" {
		t.Fatalf("the same address was flagged: %q", note)
	}
	note := ctSourceNote("198.51.100.20", "203.0.113.7")
	if !strings.Contains(note, "answers UDP, ICMP and GRE from 198.51.100.10") || !strings.Contains(note, "dials 198.51.100.20") {
		t.Fatalf("a second address: %q", note)
	}
	ctLocalAddress = func(net.IP) bool { return false }
	if note := ctSourceNote("198.51.100.20", "203.0.113.7"); !strings.Contains(note, "through NAT") {
		t.Fatalf("NAT: %q", note)
	}
	if ctSourceNote("198.51.100.20", "") != "" {
		t.Fatal("a note without a kharej")
	}
}
