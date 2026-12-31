// Package kernel runs standard Linux IP tunnels: fou-gre, xgre, gue-ipip, ipip
// and sit. They are the kernel's own tunnel devices set up with iproute2, so they
// interoperate with any standard endpoint. They are NOT encrypted. The network
// state belongs to one configuration and is removed, in reverse order, when the
// tunnel stops or a step fails.
//
// Ported in part from the dr-hoseyn/BackPack fork.
package kernel

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/tunnel/l3"
)

// Method describes one supported tunnel type.
type Method struct {
	Name string
	// InnerV6Only methods carry IPv6 only (sit); InnerV4Only carry IPv4 only.
	InnerV6Only, InnerV4Only bool
	// UDPPort methods are encapsulated in UDP (FOU/GUE) and need a port.
	UDPPort bool
}

var methods = []Method{
	{Name: "fou-gre", UDPPort: true},
	{Name: "gue-ipip", InnerV4Only: true, UDPPort: true},
	{Name: "ipip", InnerV4Only: true},
	{Name: "sit", InnerV6Only: true},
	{Name: "xgre"},
}

// Methods lists the supported methods.
func Methods() []Method { return append([]Method(nil), methods...) }

// Lookup finds a method by name.
func Lookup(name string) (Method, bool) {
	for _, m := range methods {
		if name == m.Name {
			return m, true
		}
	}
	return Method{}, false
}

var interfaceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,10}$`)

// Resolve validates a configuration and fills in every derived default.
func Resolve(c config.KernelConfig) (config.KernelConfig, error) {
	c.Method, c.Role = strings.ToLower(strings.TrimSpace(c.Method)), strings.ToLower(strings.TrimSpace(c.Role))
	m, ok := Lookup(c.Method)
	if !ok {
		return c, fmt.Errorf("kernel: unknown method %q (use fou-gre, xgre, gue-ipip, ipip or sit)", c.Method)
	}
	if c.Role != "iran" && c.Role != "kharej" {
		return c, fmt.Errorf("kernel: role must be iran or kharej")
	}
	local, le := netip.ParseAddr(c.LocalAddr)
	remote, re := netip.ParseAddr(c.RemoteAddr)
	if le != nil || re != nil || local.IsUnspecified() || remote.IsUnspecified() || local.IsMulticast() || remote.IsMulticast() || local == remote || local.Zone() != "" || remote.Zone() != "" {
		return c, fmt.Errorf("kernel: distinct literal unicast local_addr and remote_addr are required")
	}
	if !local.Is4() || !remote.Is4() {
		return c, fmt.Errorf("kernel: %s runs over IPv4 addresses", c.Method)
	}
	addr, ae := netip.ParsePrefix(c.LocalIP)
	peer, pe := netip.ParseAddr(c.PeerIP)
	if ae != nil || pe != nil || addr.Addr().IsUnspecified() || peer.IsUnspecified() || addr.Addr().IsMulticast() || peer.IsMulticast() || addr.Addr() == peer || addr.Addr().Is6() != peer.Is6() {
		return c, fmt.Errorf("kernel: local_ip needs a prefix and peer_ip must be a distinct address of the same family")
	}
	c.LocalAddr, c.RemoteAddr = local.String(), remote.String()
	c.LocalIP, c.PeerIP = addr.String(), peer.String()
	if m.InnerV6Only && !peer.Is6() || m.InnerV4Only && !peer.Is4() {
		return c, fmt.Errorf("kernel: %s cannot carry this inner IP family", c.Method)
	}
	if len(c.Ports) > 0 && (c.Role != "iran" || peer.Is6()) {
		return c, fmt.Errorf("kernel: forwarded ports require an Iran endpoint that carries IPv4")
	}
	if c.MaxConnections < 0 || c.BandwidthMbps < 0 {
		return c, fmt.Errorf("kernel: forwarding limits cannot be negative")
	}
	if len(c.Token) < 24 || len(c.Token) > 4096 {
		return c, fmt.Errorf("kernel: token must contain 24..4096 characters (use a random secret)")
	}
	seed := sha256.Sum256([]byte("backpack-kernel-v1|" + c.Token + "|" + c.Method))
	if c.ID == 0 {
		c.ID = binary.BigEndian.Uint32(seed[:4])
		if c.Method != "xgre" {
			c.ID &= 0xffffff
		}
		if c.ID == 0 {
			c.ID = 1
		}
	}
	// xgre takes the whole 32-bit GRE key, so it can join an existing GRE peer
	// whatever key that peer uses.
	if c.Method != "xgre" && c.ID > 0xffffff {
		return c, fmt.Errorf("kernel: id is outside the method's range")
	}
	if c.Interface == "" {
		c.Interface = fmt.Sprintf("bpk%x", seed[:4])
	}
	if !interfaceName.MatchString(c.Interface) {
		return c, fmt.Errorf("kernel: interface must be 1..11 letters, digits, underscores or hyphens")
	}
	if c.MTU == 0 {
		c.MTU = 1380
		if c.Method == "xgre" {
			c.MTU = 1472
		}
	}
	if c.Method == "xgre" {
		if c.GREIgnoreDF == nil {
			ignore := c.Role == "iran"
			c.GREIgnoreDF = &ignore
		}
	} else if c.GREIgnoreDF != nil {
		return c, fmt.Errorf("kernel: gre_ignore_df requires method xgre")
	}
	if c.MTU < 576 || c.MTU > 9000 || peer.Is6() && c.MTU < 1280 {
		return c, fmt.Errorf("kernel: invalid mtu")
	}
	if m.UDPPort {
		if c.Port == 0 {
			c.Port = 5555
		}
		if c.Port < 1 || c.Port > 65535 {
			return c, fmt.Errorf("kernel: invalid port")
		}
	} else if c.Port != 0 {
		return c, fmt.Errorf("kernel: %s has no port", c.Method)
	}
	if _, err := Forwarder(c); err != nil {
		return c, err
	}
	return c, nil
}

// Forwarder builds the port forwarder for an Iran endpoint, or nil.
func Forwarder(c config.KernelConfig) (*l3.Forwarder, error) {
	return l3.NewForwarder(l3.Config{PeerIP: c.PeerIP, Ports: c.Ports, AcceptUDP: c.AcceptUDP, ProxyProtocol: c.ProxyProtocol, MaxConnections: c.MaxConnections, BandwidthMbps: c.BandwidthMbps}, nil)
}

// Peer returns the configuration the other end should use.
func Peer(c config.KernelConfig) config.KernelConfig {
	if c.Role == "iran" {
		c.Role = "kharej"
	} else {
		c.Role = "iran"
	}
	c.LocalAddr, c.RemoteAddr = c.RemoteAddr, c.LocalAddr
	if c.Method == "xgre" {
		// The DF policy belongs to the local end, not to the paired key.
		ignore := c.Role == "iran"
		c.GREIgnoreDF = &ignore
	}
	p, _ := netip.ParsePrefix(c.LocalIP)
	other, _ := netip.ParseAddr(c.PeerIP)
	c.LocalIP, c.PeerIP = netip.PrefixFrom(other, p.Bits()).String(), p.Addr().String()
	c.Ports = nil
	c.AcceptUDP = false
	c.ProxyProtocol = false
	return c
}
