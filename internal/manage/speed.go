package manage

import (
	"fmt"
	"strconv"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/tui"
)

// How a tcp or tcpmux tunnel speeds itself up past what an Iran route allows
// one TCP flow — asked at setup and changeable later, in the CLI/TUI and in
// the panel alike. Both ends must carry the same; the setup link carries it
// to the kharej. See config.SpeedConfig.

// speedOptions is the question's answers, in the order shown.
var speedOptions = []struct {
	value string
	opt   tui.Option
}{
	{config.SpeedNone, tui.Option{Title: "None", Desc: "one socket per connection"}},
	{config.SpeedStripe, tui.Option{Title: "Stripe", Desc: "each connection over several sockets — for throttled or lossy paths"}},
}

// speedLabel names a tunnel's speed for a summary line.
func speedLabel(s config.SpeedConfig) string {
	if n := s.Stripes(); n > 0 {
		return "Stripe (" + strconv.Itoa(n) + " Sockets)"
	}
	return "None"
}

// speedEditable reports whether s has a speed to choose.
func speedEditable(s TunnelSpec) bool { return len(s.SpeedModes()) > 1 }

// chooseSpeed asks how the tunnel speeds itself up. It returns false when the
// operator went back. A tunnel with no choice is not asked.
func chooseSpeed(s *TunnelSpec) bool {
	if !speedEditable(*s) {
		return true
	}
	v, ok := askSpeed(s.Speed.SpeedMode())
	if ok {
		s.SetSpeed(v)
	}
	return ok
}

// askSpeed is the question itself, starting on current.
func askSpeed(current string) (string, bool) {
	opts := make([]tui.Option, len(speedOptions))
	def := 0
	for i, o := range speedOptions {
		opts[i] = o.opt
		if o.value == current {
			def = i
		}
	}
	i := tui.ChooseOptDefault("Speed", opts, def)
	if i < 0 {
		return "", false
	}
	return speedOptions[i].value, true
}

// changeSpeed is the Edit menu's entry.
func changeSpeed(name string, spec TunnelSpec) {
	fmt.Println()
	tui.Info("Now: " + speedLabel(spec.Speed) + " (The Other Side Must Match)")
	fmt.Println()
	v, ok := askSpeed(spec.Speed.SpeedMode())
	if !ok || v == spec.Speed.SpeedMode() {
		return
	}
	if err := SetSpeed(name, v); err != nil {
		tui.Error("Failed: " + err.Error())
		tui.PressEnter()
		return
	}
	tui.Success("Speed: " + speedLabel(config.SpeedConfig{Speed: v, StripeConns: spec.Speed.StripeConns}) + " — Restarted.")
	tui.Warn("Set The Same On The Other Side.")
	tui.PressEnter()
}

// SetSpeed changes a tunnel's speed and restarts it.
func SetSpeed(name, mode string) error {
	s, err := LoadSpec(name)
	if err != nil {
		return err
	}
	if mode != config.SpeedNone && mode != config.SpeedStripe {
		return fmt.Errorf("speed %q: use %q", mode, config.SpeedModes)
	}
	if mode == config.SpeedStripe && !speedEditable(s) {
		return fmt.Errorf("stripe runs on tcp and tcpmux only, and not with Tide")
	}
	if s.Speed.SpeedMode() == mode {
		return fmt.Errorf("the speed is already %s", speedLabel(s.Speed))
	}
	s.SetSpeed(mode)
	return applySpec(s)
}

// SpeedChoice is one speed mode as the panel's menu shows it.
type SpeedChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
}

// SpeedChoices is every mode, in the CLI's order, for the panel.
func SpeedChoices() []SpeedChoice {
	out := make([]SpeedChoice, 0, len(speedOptions))
	for _, o := range speedOptions {
		out = append(out, SpeedChoice{Value: o.value, Label: o.opt.Title, Desc: o.opt.Desc})
	}
	return out
}

// StripeTransports is the transports, as the panel names them, that carry
// stripe: tcp and tcpmux, and the Experimental ones on tcpmux but Tide.
func StripeTransports() []string {
	var out []string
	for _, tr := range []string{"tcp", "tcpmux", "sudoku", "ledger", "tide", "chameleon"} {
		s := TunnelSpec{Transport: tr}
		if _, _, ok := experimentalBase(tr); ok {
			_ = switchTransport(&s, tr)
		}
		if speedEditable(s) {
			out = append(out, tr)
		}
	}
	return out
}
