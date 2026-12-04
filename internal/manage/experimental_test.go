package manage

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tui"
)

// Sudoku is a transport of its own in the menus, the panel and the cards,
// and tcpmux with encryption = "sudoku" underneath: picking it sets both,
// leaving it takes the encryption with it, and a link for it reads as it.
func TestSudokuIsATransportOverTcpmux(t *testing.T) {
	var s TunnelSpec
	s.Role = "server"
	if err := switchTransport(&s, "sudoku"); err != nil {
		t.Fatal(err)
	}
	if s.Transport != "tcpmux" || s.Encryption.EncryptionMode() != config.EncSudoku || s.MuxCon <= 0 {
		t.Fatalf("sudoku became %q with %q (mux %d)", s.Transport, s.Encryption.EncryptionMode(), s.MuxCon)
	}
	if selectedTransport(s) != "sudoku" || transportLabel("sudoku") != "Sudoku" {
		t.Fatalf("listed as %q / %q", selectedTransport(s), transportLabel("sudoku"))
	}
	if err := switchTransport(&s, "tcpmux"); err != nil || s.Encryption.Encrypted() || selectedTransport(s) != "tcpmux" {
		t.Fatalf("leaving sudoku kept %q", s.Encryption.EncryptionMode())
	}
	if linkTransport(ShareLink{Tr: "tcpmux", Enc: config.EncSudoku}) != "sudoku" || linkTransport(ShareLink{Tr: "tcpmux"}) != "tcpmux" {
		t.Fatal("a link for Sudoku does not read as Sudoku")
	}
	var g TunnelSpec
	if err := switchTransport(&g, "ledger"); err != nil || g.Transport != "tcpmux" || g.Encryption.EncryptionMode() != config.EncLedger ||
		selectedTransport(g) != "ledger" || transportLabel("ledger") != "Ledger" {
		t.Fatalf("ledger became %q with %q: %v", g.Transport, g.Encryption.EncryptionMode(), err)
	}
	if TunnelCarrier(Tunnel{Transport: "tcpmux", Encryption: config.EncLedger}) != "ledger" {
		t.Fatal("the card does not name Ledger")
	}
	if TunnelCarrier(Tunnel{Transport: "tcpmux", Encryption: config.EncSudoku}) != "sudoku" {
		t.Fatal("the card does not name Sudoku")
	}
}

// The Experimental family is the last in the menu, and picking Sudoku there
// asks no encryption: the transport is its encryption.
func TestTheExperimentalFamilyOffersSudoku(t *testing.T) {
	groups := cliTransportGroups()
	last := groups[len(groups)-1]
	if last.label != "Experimental" || len(last.entries) == 0 || last.entries[0].value != "sudoku" {
		t.Fatalf("last family %q %+v", last.label, last.entries)
	}
	restore := tui.SetInput(strings.NewReader(fmt.Sprintf("%d\n1\n", len(groups))))
	var got string
	capture(t, func() { got = chooseTransport() })
	restore()
	if got != "sudoku" {
		t.Fatalf("the Experimental family picked %q", got)
	}
	s := TunnelSpec{Role: "server"}
	_ = switchTransport(&s, "sudoku")
	if !chooseEncryption(&s, config.EncNone) || s.Encryption.EncryptionMode() != config.EncSudoku {
		t.Fatal("the encryption question changed Sudoku")
	}
	plain := TunnelSpec{Role: "server", Transport: "tcpmux"}
	out := capture(t, func() {
		restore := tui.SetInput(strings.NewReader("1\n"))
		chooseEncryption(&plain, config.EncNone)
		restore()
	})
	if strings.Contains(out, "Sudoku") || strings.Contains(out, "Ledger") || strings.Contains(out, "Tide") || strings.Contains(out, "Chameleon") {
		t.Fatal("tcpmux's encryption question offers an Experimental transport")
	}
}

// The panel builds Sudoku as the wizard does, whatever its encryption drawer says.
func TestThePanelBuildsSudoku(t *testing.T) {
	n := NewTunnel{Role: "server", Transport: "sudoku", Name: "sudoku-panel", TunnelPort: "2083", Ports: "18080=127.0.0.1:8081",
		Token: "a-long-enough-token-for-the-test", Tune: &FineTune{Encryption: config.EncStealth, sent: map[string]bool{"encryption": true}}}
	s, err := specFromNew(n)
	if err != nil {
		t.Fatal(err)
	}
	if s.Transport != "tcpmux" || s.Encryption.EncryptionMode() != config.EncSudoku {
		t.Fatalf("the panel built %q with %q", s.Transport, s.Encryption.EncryptionMode())
	}
}

// Editing an Experimental tunnel keeps it what it is: no encryption question
// (choosing Stealth there would quietly make it TCP Mux), the panel's form
// selects it by its own name, and saving that form unchanged changes nothing.
// Picking TCP Mux on purpose does turn it back into one.
func TestEditingAnExperimentalTunnelKeepsItsTransport(t *testing.T) {
	for _, name := range []string{"sudoku", "ledger", "tide", "chameleon"} {
		var s TunnelSpec
		s.Role = "server"
		if err := switchTransport(&s, name); err != nil {
			t.Fatal(err)
		}
		if encryptionEditable(s) {
			t.Errorf("%s offers an encryption to change", name)
		}
		changed, err := TunnelEdit{Transport: name}.editTransport(&s)
		if err != nil || changed || selectedTransport(s) != name {
			t.Errorf("%s: saving the form unchanged changed it (%v, %v)", name, changed, err)
		}
		changed, err = TunnelEdit{Transport: "tcpmux"}.editTransport(&s)
		if err != nil || !changed || selectedTransport(s) != "tcpmux" || s.Encryption.Encrypted() {
			t.Errorf("%s → tcpmux left %q with %q", name, selectedTransport(s), s.Encryption.EncryptionMode())
		}
	}
	plain := TunnelSpec{Role: "server", Transport: "tcpmux"}
	if !encryptionEditable(plain) {
		t.Fatal("tcpmux lost its encryption question")
	}
	for _, m := range append(encryptionChoicesFor(plain), EncryptionByTransport()["tcpmux"]...) {
		if m == config.EncSudoku || m == config.EncLedger || m == config.EncTide || m == config.EncChameleon {
			t.Fatalf("tcpmux offers %q as an encryption; it is a transport", m)
		}
	}
}

// The panel's Edit form, filled from a saved Sudoku tunnel, names it Sudoku.
func TestThePanelEditFormNamesAnExperimentalTunnel(t *testing.T) {
	if err := os.MkdirAll(app.ConfigDir, 0755); err != nil {
		t.Skipf("needs a writable %s: %v", app.ConfigDir, err)
	}
	name := "exp-edit-" + randomToken(6)
	s := TunnelSpec{Name: name, Role: "server", BindAddr: "0.0.0.0:18443", Token: "a-long-enough-token-for-the-test",
		Ports: []string{"18081=127.0.0.1:8081"}}
	ApplyPreset(&s, PresetTurbo)
	if err := switchTransport(&s, "ledger"); err != nil {
		t.Fatal(err)
	}
	path := app.ConfigPath(name)
	if err := os.WriteFile(path, []byte(s.Render()), 0600); err != nil {
		t.Skipf("cannot write %s: %v", path, err)
	}
	defer os.Remove(path)
	got, err := TunnelSettingsOf(name)
	if err != nil {
		t.Fatal(err)
	}
	if got.Transport != "ledger" {
		t.Fatalf("the Edit form selects %q", got.Transport)
	}
}

// Chameleon's covers and their ports are the Iran server's: the link carries
// them, the kharej built from it has the same list, and its config file says
// so. Leaving Chameleon takes the list with it.
func TestAChameleonLinkCarriesItsCovers(t *testing.T) {
	covers := []string{"ledger", "sudoku:2083", "entropy:2087", "stealth+:8443"}
	s := TunnelSpec{Name: "cham", Role: "server", BindAddr: "0.0.0.0:8080", Token: "a-long-enough-token-for-the-test",
		Ports: []string{"443"}}
	ApplyPreset(&s, PresetTurbo)
	if err := switchTransport(&s, "chameleon"); err != nil {
		t.Fatal(err)
	}
	s.Encryption.Chameleon = covers
	var cfg config.Config
	if _, err := toml.Decode(s.Render(), &cfg); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(cfg.Server.Chameleon) != fmt.Sprint(covers) {
		t.Fatalf("the Iran config has %v", cfg.Server.Chameleon)
	}
	raw, err := shareLinkOf("cham", "198.51.100.7", cfg)
	if err != nil {
		t.Fatal(err)
	}
	link, err := DecodeShareLink(raw)
	if err != nil {
		t.Fatal(err)
	}
	k, err := kharejFromLink(link, LinkApplyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if selectedTransport(k) != "chameleon" || fmt.Sprint(k.Encryption.Chameleon) != fmt.Sprint(covers) {
		t.Fatalf("the kharej is %q with %v", selectedTransport(k), k.Encryption.Chameleon)
	}
	if !strings.Contains(k.Render(), `chameleon = ["ledger", "sudoku:2083", "entropy:2087", "stealth+:8443"]`) {
		t.Fatalf("the kharej's config does not name the covers:\n%s", k.Render())
	}
	if err := switchTransport(&k, "tcpmux"); err != nil || len(k.Encryption.Chameleon) != 0 {
		t.Fatalf("leaving Chameleon kept %v (%v)", k.Encryption.Chameleon, err)
	}
}

// A forwarded port on one of Chameleon's cover ports is caught.
func TestForwardsPort(t *testing.T) {
	specs := []string{"443", "2000-2100=127.0.0.1:9000", "127.0.0.1:8443=1.2.3.4:443"}
	for port, want := range map[string]bool{"443": true, "2083": true, "8443": true, "8080": false} {
		if forwardsPort(specs, port) != want {
			t.Errorf("port %s: %v", port, !want)
		}
	}
}
