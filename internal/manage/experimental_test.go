package manage

import (
	"fmt"
	"strings"
	"testing"

	"github.com/backpack/backpack/config"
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
	if strings.Contains(out, "Sudoku") {
		t.Fatal("tcpmux's encryption question offers Sudoku, which is a transport")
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
