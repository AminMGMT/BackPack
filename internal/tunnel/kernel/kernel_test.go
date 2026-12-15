package kernel

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/backpack/backpack/config"
)

const token = "0123456789abcdef0123456789abcdef"

func base(method string) config.KernelConfig {
	c := config.KernelConfig{Method: method, Role: "iran", LocalAddr: "192.0.2.1", RemoteAddr: "198.51.100.2",
		LocalIP: "10.9.0.1/30", PeerIP: "10.9.0.2", Token: token}
	if method == "sit" {
		c.LocalIP, c.PeerIP = "fd00:9::1/64", "fd00:9::2"
	}
	return c
}

func joined(p Plan) []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, strings.Join(s.Args, " "))
	}
	return out
}

func TestEachMethodBuildsItsOwnDevice(t *testing.T) {
	want := map[string]string{
		"fou-gre":  "type gre local 192.0.2.1 remote 198.51.100.2 key ",
		"gue-ipip": "type ipip local 192.0.2.1 remote 198.51.100.2 encap gue encap-sport auto encap-dport 5555",
		"ipip":     "type ipip local 192.0.2.1 remote 198.51.100.2",
		"sit":      "type sit local 192.0.2.1 remote 198.51.100.2",
	}
	for m, frag := range want {
		p, err := Build(base(m))
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		all := strings.Join(joined(p), "\n")
		if !strings.Contains(all, frag) {
			t.Errorf("%s: no %q in\n%s", m, frag, all)
		}
		if strings.Contains(all, "wireguard") || strings.Contains(all, "xfrm") {
			t.Errorf("%s: plan mentions something outside the four methods", m)
		}
	}
}

func TestFouMethodsOpenAndCloseTheirPort(t *testing.T) {
	for _, m := range []string{"fou-gre", "gue-ipip"} {
		p, _ := Build(base(m))
		first := p.Steps[0]
		if first.Args[0] != "fou" || first.Args[1] != "add" || len(first.Undo) == 0 || first.Undo[1] != "del" {
			t.Errorf("%s: first step is %v, want fou add with a matching del", m, first)
		}
	}
	for _, m := range []string{"ipip", "sit"} {
		p, _ := Build(base(m))
		if p.Steps[0].Args[0] == "fou" {
			t.Errorf("%s must not open a fou port", m)
		}
	}
}

func TestResolveRefusesWhatTheMethodCannotCarry(t *testing.T) {
	cases := map[string]func(*config.KernelConfig){
		"unknown method":        func(c *config.KernelConfig) { c.Method = "wireguard" },
		"gre is not offered":    func(c *config.KernelConfig) { c.Method = "gre" },
		"bad role":              func(c *config.KernelConfig) { c.Role = "both" },
		"short token":           func(c *config.KernelConfig) { c.Token = "short" },
		"same underlay address": func(c *config.KernelConfig) { c.RemoteAddr = c.LocalAddr },
		"ipv6 underlay":         func(c *config.KernelConfig) { c.LocalAddr, c.RemoteAddr = "fd00::1", "fd00::2" },
		"ipip carrying ipv6":    func(c *config.KernelConfig) { c.Method, c.LocalIP, c.PeerIP = "ipip", "fd00::1/64", "fd00::2" },
		"sit carrying ipv4":     func(c *config.KernelConfig) { c.Method = "sit" },
		"port on ipip":          func(c *config.KernelConfig) { c.Method, c.Port = "ipip", 5555 },
		"bad mtu":               func(c *config.KernelConfig) { c.MTU = 100 },
		"id too large":          func(c *config.KernelConfig) { c.ID = 1 << 25 },
		"bad interface":         func(c *config.KernelConfig) { c.Interface = "bad name!" },
		"forward from kharej":   func(c *config.KernelConfig) { c.Role, c.Ports = "kharej", []string{"8080"} },
	}
	for name, mut := range cases {
		c := base("fou-gre")
		mut(&c)
		if _, err := Resolve(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDefaultsAreDerivedFromTheTokenAndMatchOnBothEnds(t *testing.T) {
	a, err := Resolve(base("fou-gre"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Resolve(Peer(base("fou-gre")))
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == 0 || a.ID != b.ID || a.Interface != b.Interface || a.Port != 5555 || a.MTU != 1380 {
		t.Fatalf("ends disagree: %+v vs %+v", a, b)
	}
	if b.Role != "kharej" || b.LocalAddr != a.RemoteAddr || b.PeerIP != "10.9.0.1" || b.LocalIP != "10.9.0.2/30" {
		t.Fatalf("peer wrong: %+v", b)
	}
}

type recorder struct {
	calls  []string
	failOn string
	alias  string // when set, "link show" finds an existing interface with this alias
}

func (r *recorder) run(_ context.Context, name string, args []string, _ io.Reader) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	r.calls = append(r.calls, line)
	if strings.Contains(line, "link show") {
		if r.alias == "" {
			return nil, errors.New("does not exist")
		}
		return []byte(`[{"ifalias":"` + r.alias + `"}]`), nil
	}
	if r.failOn != "" && strings.Contains(line, r.failOn) {
		return nil, errors.New("boom")
	}
	return nil, nil
}

func TestAFailedStepUndoesWhatWasCreatedInReverse(t *testing.T) {
	p, _ := Build(base("fou-gre"))
	r := &recorder{failOn: "address add"}
	if _, err := execute(context.Background(), p, r.run); err == nil {
		t.Fatal("no error")
	}
	var dels []string
	for _, c := range r.calls {
		if strings.Contains(c, " del ") {
			dels = append(dels, c)
		}
	}
	if len(dels) != 2 || !strings.Contains(dels[0], "link del") || !strings.Contains(dels[1], "fou del") {
		t.Fatalf("undo order wrong: %v", dels)
	}
}

func TestAnInterfaceThatIsNotOursIsNeverDeleted(t *testing.T) {
	p, _ := Build(base("ipip"))
	r := &recorder{alias: "someone-elses"}
	if _, err := execute(context.Background(), p, r.run); err == nil {
		t.Fatal("took over a foreign interface")
	}
	for _, c := range r.calls {
		if strings.Contains(c, "link del") || strings.Contains(c, "link add") {
			t.Fatalf("touched a foreign interface: %s", c)
		}
	}
}

func TestOurOwnLeftoverIsReplaced(t *testing.T) {
	p, _ := Build(base("ipip"))
	r := &recorder{alias: owner(p.Config)}
	if _, err := execute(context.Background(), p, r.run); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(strings.Fields(r.calls[1]), []string{"ip", "link", "del", p.Config.Interface}) {
		t.Fatalf("leftover not deleted first: %v", r.calls[:2])
	}
}

func TestMethodsListsExactlyFive(t *testing.T) {
	var names []string
	for _, m := range Methods() {
		names = append(names, m.Name)
	}
	if !reflect.DeepEqual(names, []string{"fou-gre", "gue-ipip", "ipip", "sit", "xgre"}) {
		t.Fatalf("methods: %v", names)
	}
}
