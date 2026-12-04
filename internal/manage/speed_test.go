package manage

import (
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/backpack/backpack/config"
)

// Stripe set on Iran reaches the kharej through the setup link, sockets and
// all, and the two configs say the same.
func TestAStripeLinkCarriesItsSpeed(t *testing.T) {
	for _, tr := range []string{"tcp", "tcpmux", "ledger", "chameleon"} {
		t.Run(tr, func(t *testing.T) {
			s := TunnelSpec{Name: "fast", Role: "server", BindAddr: "0.0.0.0:8080", Token: "a-long-enough-token-for-the-test",
				Ports: []string{"443"}, Transport: tr}
			if _, _, ok := experimentalBase(tr); ok {
				if err := switchTransport(&s, tr); err != nil {
					t.Fatal(err)
				}
			}
			ApplyPreset(&s, PresetTurbo)
			s.Speed.StripeConns = 12
			s.SetSpeed(config.SpeedStripe)
			var cfg config.Config
			if _, err := toml.Decode(s.Render(), &cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.Server.Stripes() != 12 {
				t.Fatalf("the Iran config has %+v", cfg.Server.SpeedConfig)
			}
			raw, err := shareLinkOf("fast", "198.51.100.7", cfg)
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
			if k.Speed.Stripes() != 12 || !strings.Contains(k.Render(), "speed = \"stripe\"\nstripe_conns = 12\n") {
				t.Fatalf("the kharej's config:\n%s", k.Render())
			}
		})
	}
}

// A tunnel without stripe writes no speed keys, and keeps a file
// byte-identical to what it was.
func TestNoSpeedWritesNothing(t *testing.T) {
	s := TunnelSpec{Name: "plain", Role: "client", RemoteAddr: "198.51.100.7:8080", Token: "a-long-enough-token-for-the-test",
		Transport: "tcpmux"}
	ApplyPreset(&s, PresetTurbo)
	if out := s.Render(); strings.Contains(out, "speed") || strings.Contains(out, "stripe") {
		t.Fatalf("a tunnel without stripe wrote:\n%s", out)
	}
}

// Stripe goes where it runs, and falls away where it does not: another
// transport, or Tide.
func TestStripeGoesOnlyWhereItRuns(t *testing.T) {
	s := TunnelSpec{Role: "server", Transport: "tcpmux"}
	s.SetSpeed(config.SpeedStripe)
	if s.Speed.Stripes() == 0 {
		t.Fatal("tcpmux refused stripe")
	}
	if err := switchTransport(&s, "ws"); err != nil {
		t.Fatal(err)
	}
	if s.Speed.Stripes() != 0 || strings.Contains(s.Render(), "stripe") {
		t.Fatal("stripe stayed on ws")
	}
	s = TunnelSpec{Role: "server", Transport: "tcpmux"}
	s.SetSpeed(config.SpeedStripe)
	if err := switchTransport(&s, "tide"); err != nil {
		t.Fatal(err)
	}
	if s.Speed.Stripes() != 0 {
		t.Fatal("stripe stayed on Tide")
	}
	got := StripeTransports()
	want := []string{"tcp", "tcpmux", "sudoku", "ledger", "chameleon"}
	if !slices.Equal(got, want) {
		t.Fatalf("stripe is offered on %v, want %v", got, want)
	}
}

// The panel's speed field: posted, it sets stripe and its sockets; on a
// transport without stripe it is none.
func TestThePanelSetsTheSpeed(t *testing.T) {
	s := TunnelSpec{Role: "server", Transport: "tcpmux"}
	f := FineTune{Speed: config.SpeedStripe, StripeConns: 40, sent: map[string]bool{"speed": true, "stripeConns": true}}
	f.apply(&s)
	if s.Speed.Speed != config.SpeedStripe || s.Speed.StripeConns != config.StripeMaxConns {
		t.Fatalf("the panel set %+v", s.Speed)
	}
	s = TunnelSpec{Role: "server", Transport: "kcp"}
	f.apply(&s)
	if s.Speed.Stripes() != 0 {
		t.Fatalf("kcp took %+v", s.Speed)
	}
}
