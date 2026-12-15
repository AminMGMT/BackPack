package kernel

import (
	"net/netip"
	"strconv"

	"github.com/backpack/backpack/config"
)

// A Step has an undo only when it creates a resource. Failed creation never
// schedules deletion: another tunnel's resource must survive an ID collision.
type Step struct{ Args, Undo []string }

// Plan is the ordered list of iproute2 commands for one tunnel.
type Plan struct {
	Config     config.KernelConfig
	Steps      []Step
	Interfaces []string
}

func number(n int) string { return strconv.Itoa(n) }
func id(n uint32) string  { return strconv.FormatUint(uint64(n), 10) }

func owner(c config.KernelConfig) string { return "backpack-kernel:" + c.Interface }

func (p *Plan) step(args, undo []string) { p.Steps = append(p.Steps, Step{args, undo}) }

// Build resolves the configuration and lists the commands that create it.
func Build(input config.KernelConfig) (Plan, error) {
	c, err := Resolve(input)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Config: c}
	dev := c.Interface
	base := []string{"local", c.LocalAddr, "remote", c.RemoteAddr}
	var args []string
	switch c.Method {
	case "fou-gre":
		p.step([]string{"fou", "add", "port", number(c.Port), "ipproto", "47", "local", c.LocalAddr},
			[]string{"fou", "del", "port", number(c.Port), "local", c.LocalAddr})
		args = append([]string{"type", "gre"}, base...)
		args = append(args, "key", id(c.ID), "encap", "fou", "encap-sport", "auto", "encap-dport", number(c.Port))
	case "xgre":
		// Plain GRE, keyed, with the settings an existing GRE peer is known to
		// use: a fixed TTL, the inner TOS, and no path-MTU discovery.
		args = append([]string{"type", "gre"}, base...)
		args = append(args, "key", id(c.ID), "ttl", "255", "tos", "inherit", "nopmtudisc")
		if *c.GREIgnoreDF {
			args = append(args, "ignore-df")
		}
	case "gue-ipip":
		p.step([]string{"fou", "add", "port", number(c.Port), "gue", "local", c.LocalAddr},
			[]string{"fou", "del", "port", number(c.Port), "local", c.LocalAddr})
		args = append([]string{"type", "ipip"}, base...)
		args = append(args, "encap", "gue", "encap-sport", "auto", "encap-dport", number(c.Port))
	default: // ipip, sit
		args = append([]string{"type", c.Method}, base...)
	}
	p.Interfaces = append(p.Interfaces, dev)
	p.step(append([]string{"link", "add", dev}, args...), []string{"link", "del", dev})
	p.step([]string{"link", "set", "dev", dev, "alias", owner(c)}, nil)
	p.step([]string{"address", "add", c.LocalIP, "dev", dev}, nil)
	p.step([]string{"link", "set", "dev", dev, "mtu", number(c.MTU), "up"}, nil)
	peer, _ := netip.ParseAddr(c.PeerIP)
	target := netip.PrefixFrom(peer, peer.BitLen()).String()
	p.step([]string{"route", "add", target, "dev", dev, "proto", "static"},
		[]string{"route", "del", target, "dev", dev, "proto", "static"})
	return p, nil
}
