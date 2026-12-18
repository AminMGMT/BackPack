package manage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/backpack/backpack/config"
)

func masqueFiles(t *testing.T) (cert, key string) {
	t.Helper()
	d := t.TempDir()
	cert, key = filepath.Join(d, "fullchain.pem"), filepath.Join(d, "privkey.pem")
	for _, f := range []string{cert, key} {
		if err := os.WriteFile(f, []byte("pem"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return cert, key
}

func iranMasque(t *testing.T) NewDirectTunnel {
	cert, key := masqueFiles(t)
	return NewDirectTunnel{Side: "iran", Carrier: "masque", Name: "mq-test-iran", Token: "tok-123456",
		TunnelPort: "443", Ports: "8443", MasqueCert: cert, MasqueKey: key,
		MasqueServerName: "iran.example.com", MasqueTarget: "127.0.0.1:62105", Preset: "turbo"}
}

func decodeL3(t *testing.T, body string) config.L3Config {
	t.Helper()
	var c config.Config
	if _, err := toml.Decode(body, &c); err != nil {
		t.Fatalf("does not parse: %v\n%s", err, body)
	}
	return c.L3
}

// MASQUE is the one carrier whose Iran end listens, because that end holds the
// certificate. Everything that asks which server it is looking at asks OnIran.
func TestMasqueIranListensAndEveryOtherCarrierIranDials(t *testing.T) {
	for _, c := range []struct {
		carrier, mode string
		iran          bool
	}{
		{"masque", "listen", true}, {"masque", "dial", false},
		{"pck", "dial", true}, {"pck", "listen", false},
		{"xdi", "dial", true}, {"xdi", "listen", false},
	} {
		if got := (config.L3Config{Mode: c.mode, Carrier: c.carrier}).OnIran(); got != c.iran {
			t.Errorf("%s/%s OnIran = %v, want %v", c.carrier, c.mode, got, c.iran)
		}
	}
}

func TestAMasqueIranFormListensWithItsCertificateAndKeepsThePorts(t *testing.T) {
	spec, err := iranMasque(t).spec()
	if err != nil {
		t.Fatal(err)
	}
	l := decodeL3(t, spec.Render())
	if l.Mode != "listen" || l.Addr != "0.0.0.0:443" || l.Carrier != "masque" {
		t.Errorf("mode/addr/carrier = %q %q %q", l.Mode, l.Addr, l.Carrier)
	}
	if l.CertFile == "" || l.KeyFile == "" || l.Target != "127.0.0.1:62105" || len(l.Ports) != 1 {
		t.Errorf("table = %+v", l)
	}
	if !l.OnIran() {
		t.Errorf("not recognised as Iran, or invalid")
	}
	if got := directSpecFrom("x", l); got.Side != sideIran || got.Masque.CertFile != l.CertFile {
		t.Errorf("round trip lost the side or the certificate: %+v", got)
	}
}

func TestAMasqueKharejFormDialsTheIranDomainAndNeedsNoCertificate(t *testing.T) {
	n := NewDirectTunnel{Side: "kharej", Carrier: "masque", Name: "mq-test-kharej", Token: "tok-123456",
		TunnelPort: "443", PeerAddr: "iran.example.com", MasqueTarget: "127.0.0.1:62105"}
	spec, err := n.spec()
	if err != nil {
		t.Fatal(err)
	}
	l := decodeL3(t, spec.Render())
	if l.Mode != "dial" || l.Addr != "iran.example.com:443" || l.CertFile != "" || l.OnIran() {
		t.Errorf("kharej table = %+v", l)
	}
	n.PeerAddr = ""
	if _, err := n.spec(); err == nil || !strings.Contains(err.Error(), "domain") {
		t.Errorf("a kharej with no Iran domain: %v", err)
	}
}

func TestAMasqueIranFormIsRefusedWithoutItsCertificateFiles(t *testing.T) {
	n := iranMasque(t)
	n.MasqueCert = ""
	if _, err := n.spec(); err == nil {
		t.Error("no certificate was accepted")
	}
	n = iranMasque(t)
	n.MasqueKey = filepath.Join(t.TempDir(), "missing.pem")
	if _, err := n.spec(); err == nil || !strings.Contains(err.Error(), "this server") {
		t.Errorf("a missing key file: %v", err)
	}
	n = iranMasque(t)
	n.MasqueTarget = "8.8.8.8:53"
	if _, err := n.spec(); err == nil {
		t.Error("a target that is not loopback was accepted")
	}
}

// The setup link carries what both ends must agree on and the name to verify,
// and never the certificate or key; the kharej's form is the mirror of it.
func TestTheMasqueSetupLinkCarriesTheNameAndTheTargetButNoCertificate(t *testing.T) {
	spec, err := iranMasque(t).spec()
	if err != nil {
		t.Fatal(err)
	}
	var c config.Config
	if _, err := toml.Decode(spec.Render(), &c); err != nil {
		t.Fatal(err)
	}
	raw, err := shareLinkOf("mq-test-iran", "203.0.113.5", c)
	if err != nil {
		t.Fatal(err)
	}
	l, err := DecodeShareLink(raw)
	if err != nil {
		t.Fatal(err)
	}
	if l.From != "iran" || l.Tr != "masque" || l.Host != "iran.example.com" || l.MasqueTarget != "127.0.0.1:62105" {
		t.Errorf("link = %+v", l)
	}
	if strings.Contains(raw, "fullchain") || strings.Contains(raw, "privkey") {
		t.Error("a certificate path is in the link")
	}
	f := MirrorForPeer(l)
	if f.Side != "kharej" || f.ServerAddr != "iran.example.com" || f.MasqueTarget != "127.0.0.1:62105" || !f.NeedsServerAddr() {
		t.Errorf("kharej form = %+v", f)
	}
	for _, want := range []string{"masqueTarget", "serverAddr", "token"} {
		found := false
		for _, p := range f.Paired {
			found = found || p == want
		}
		if !found {
			t.Errorf("%s is not marked as paired: %v", want, f.Paired)
		}
	}
	kh, err := f.ToNewDirectTunnel().spec()
	if err != nil {
		t.Fatal(err)
	}
	if l := decodeL3(t, kh.Render()); l.Mode != "dial" || l.Addr != "iran.example.com:443" {
		t.Errorf("the kharej built from the link = %+v", l)
	}
	// Strictly the other way round from every other carrier's form.
	if (PeerForm{Kind: "direct", Side: "iran", Carrier: "masque"}).NeedsServerAddr() {
		t.Error("the Iran end of MASQUE was asked for an address to dial")
	}
}

func TestAMasqueTunnelIsListedOnTheSideItsGeographySays(t *testing.T) {
	spec, _ := iranMasque(t).spec()
	l := decodeL3(t, spec.Render())
	if got := l3SideOf(l); got != "iran" {
		t.Errorf("side = %s", got)
	}
	if got := l3SideOf(config.L3Config{Mode: "dial", Carrier: "masque"}); got != "kharej" {
		t.Errorf("a dialling MASQUE end is %s", got)
	}
	if got := l3SideOf(config.L3Config{Mode: "dial", Carrier: "pck"}); got != "iran" {
		t.Errorf("a dialling PCK end is %s", got)
	}
}

func TestMasqueTargetsAreHandedOutOnePerTunnel(t *testing.T) {
	if got := nextMasqueTarget(map[string]bool{}); got != "127.0.0.1:62101" {
		t.Errorf("first = %s", got)
	}
	if got := nextMasqueTarget(map[string]bool{"127.0.0.1:62101": true, "127.0.0.1:62102": true}); got != "127.0.0.1:62103" {
		t.Errorf("third = %s", got)
	}
}

func TestMasqueIsItsOwnFamilyAndIsOnTheCarrierList(t *testing.T) {
	if carrierFamily("masque") != "masque" || carrierFamily("xdi") != "tun" {
		t.Error("families wrong")
	}
	if !strings.Contains(familyChangeWhy("xdi", "masque"), "certificate") {
		t.Error("no reason given for refusing the move")
	}
	found := false
	for _, c := range PanelDirectCarriers() {
		found = found || c["value"] == "masque"
	}
	if !found {
		t.Error("the panel does not offer MASQUE")
	}
}

// An edit re-renders the file from a spec. A MASQUE tunnel's certificate, key,
// target, name and CA must come through it, or the first MTU change would turn
// a working tunnel into one that cannot start.
func TestEditingAMasqueTunnelKeepsItsCertificateSettings(t *testing.T) {
	n := iranMasque(t)
	n.MasqueCA = ""
	spec, err := n.spec()
	if err != nil {
		t.Fatal(err)
	}
	before := decodeL3(t, spec.Render())
	after := decodeL3(t, directSpecFrom("mq-test-iran", before).Render())
	if before.MasqueConfig != after.MasqueConfig || after.Mode != "listen" || !after.OnIran() {
		t.Errorf("before %+v\nafter  %+v", before.MasqueConfig, after.MasqueConfig)
	}
	// And a tunnel of another carrier never gets these keys written.
	other, _ := (NewDirectTunnel{Side: "kharej", Carrier: "xdi", Name: "x-test", Token: "t-123456", TunnelPort: "9000"}).spec()
	if strings.Contains(other.Render(), "masque") {
		t.Error("an xdi tunnel's file mentions masque")
	}
}

// AmneziaWG and the kernel methods are carriers of the Direct step, marked so
// the panel builds them with their own endpoint, and never in the list the
// layer-3 create path validates against.
func TestNativeCarriersJoinTheDirectList(t *testing.T) {
	got := map[string]map[string]string{}
	for _, c := range NativeCarriers() {
		if c["native"] != "1" {
			t.Errorf("%s is not marked native", c["value"])
		}
		got[c["value"]] = c
	}
	for _, want := range []string{"awg", "fou-gre", "gue-ipip", "ipip", "sit", "xgre"} {
		if got[want] == nil {
			t.Errorf("%s is not offered", want)
		}
	}
	if got["awg"]["needsRoot"] != "" || got["fou-gre"]["needsRoot"] == "" {
		t.Errorf("root flags are wrong: %v", got)
	}
	for _, c := range DirectCarriers() {
		if got[c["value"]] != nil {
			t.Errorf("%s is in both lists", c["value"])
		}
	}
}
