package manage

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tunnel/portmap"
)

// An edit that adds a forwarded port another program holds was saved and
// restarted: the tunnel came up, reported nothing, and that one port never
// worked. Creating a reverse or direct tunnel already refused it.

// addedBusyPorts is the ports in now that were not in before and that something
// else listens on. A port the tunnel already listens on is held by itself.
func addedBusyPorts(before, now []string) []string {
	had := map[string]bool{}
	for _, m := range expandQuietly(before) {
		_, p, _ := net.SplitHostPort(m.Listen)
		had[p] = true
	}
	var busy []string
	for _, m := range expandQuietly(now) {
		if _, p, _ := net.SplitHostPort(m.Listen); !had[p] && portHeld(m.Listen) {
			busy = append(busy, p)
		}
	}
	return busy
}

// expandQuietly is nothing for specs that do not parse: the validator says so.
func expandQuietly(specs []string) []portmap.Mapping {
	ms, err := portmap.Expand(specs, "127.0.0.1") // only the listen side is read
	if err != nil {
		return nil
	}
	return ms
}

// forwardedPorts is the ports a config file listens on for forwarding.
func forwardedPorts(body string) []string {
	var c config.Config
	if _, err := toml.Decode(body, &c); err != nil {
		return nil
	}
	var out []string
	for _, ports := range [][]string{c.Server.Ports, c.L3.Ports, c.AWG.Ports, c.Kernel.Ports} {
		out = append(out, ports...)
	}
	return out
}

// refuseBusyAdditions is asked before tunnel name's config is replaced by body.
func refuseBusyAdditions(name, body string) error {
	old, err := os.ReadFile(app.ConfigPath(name))
	if err != nil {
		return nil // nothing to compare with; the write will say what is wrong
	}
	if busy := addedBusyPorts(forwardedPorts(string(old)), forwardedPorts(body)); len(busy) > 0 {
		return fmt.Errorf("already in use on this server: %s — pick other ports", strings.Join(busy, ", "))
	}
	return nil
}

// applySpec is tunnelspec.Apply, which every edit of a reverse tunnel goes
// through, with that check in front of it.
func applySpec(s TunnelSpec) error {
	if err := refuseBusyAdditions(s.Name, s.Render()); err != nil {
		return err
	}
	return tunnelspecApply(s)
}
