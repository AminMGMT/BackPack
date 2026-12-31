package manage

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/amneziawg"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tunnel/kernel"
)

// Making an AmneziaWG or kernel tunnel from the panel.
//
// The menu has always made both (setupAWG, setupKernel); the panel could show,
// edit and share them but not create one. This is the Iran side, which makes
// the pair and hands the kharej a setup link; the kharej side is the link, which
// the panel already applies.
//
// The same routines as the menu write the files — installAWG and installKernel
// — so a tunnel made here is exactly the one the menu would have made, with the
// same conflict checks between interfaces and subnets.

// NativeAWG is the form's name for the AmneziaWG choice; every other value is a
// kernel method (fou-gre, gue-ipip, ipip, sit, xgre).
const NativeAWG = "awg"

// NewNativeTunnel is a filled AmneziaWG or kernel form, Iran side.
type NewNativeTunnel struct {
	// Kind is "awg" or a kernel method name.
	Kind string `json:"kind"`
	Name string `json:"name"`
	// LocalHost is this server's address as the kharej reaches it: the literal
	// public IP. Empty takes this machine's own.
	LocalHost string `json:"localHost"`
	// RemoteHost is the kharej's literal IPv4 underlay address. Kernel only:
	// AmneziaWG waits for the kharej to dial in.
	RemoteHost string `json:"remoteHost"`
	// Port is the UDP port: what AmneziaWG listens on, or the GUE/FOU port.
	// Zero takes the default.
	Port int `json:"port"`
	// LocalIP and PeerIP are the tunnel's two addresses. Empty takes a free pair.
	LocalIP string `json:"localIp"`
	PeerIP  string `json:"peerIp"`
	MTU     int    `json:"mtu"`
	// Ports are the forwarded ports, in the menu's syntax, and AcceptUDP
	// carries UDP on them as well.
	Ports         string `json:"ports"`
	AcceptUDP     bool   `json:"acceptUdp"`
	ProxyProtocol bool   `json:"proxyProtocol"`
	// GREKey is the 32-bit key of an xgre tunnel; zero derives one.
	GREKey uint32 `json:"greKey"`
}

// NativeCreated is what a creation reports back.
type NativeCreated struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
	Link   string `json:"link"`
}

// NativeMethods is what the panel offers, in the menu's order: AmneziaWG first,
// then each kernel method. Every entry says in a line what it is and that the
// kernel ones are not encrypted.
func NativeMethods() []map[string]string {
	out := []map[string]string{{"value": NativeAWG, "label": "AmneziaWG",
		"desc": "encrypted WireGuard with obfuscation, over one UDP port"}}
	for _, m := range kernel.Methods() {
		desc := "IPv4 underlay · unencrypted standard network tunnel"
		switch m.Name {
		case "fou-gre":
			desc = "GRE over UDP · IPv4 inside · unencrypted"
		case "gue-ipip":
			desc = "IPIP over UDP (GUE) · IPv4 inside · unencrypted"
		case "ipip":
			desc = "bare IP protocol 4 · IPv4 inside · unencrypted"
		case "sit":
			desc = "bare IP protocol 41 · IPv6 inside · unencrypted"
		case "xgre":
			desc = "plain GRE with a 32-bit key · joins an existing GRE peer · unencrypted"
		}
		e := map[string]string{"value": m.Name, "label": m.Name, "desc": desc, "kernel": "1"}
		if m.UDPPort {
			e["udpPort"] = "1"
		}
		if m.InnerV6Only {
			e["innerV6Only"] = "1"
		}
		out = append(out, e)
	}
	return out
}

// NativeCarriers is NativeMethods shaped as entries of the direct carriers list,
// so the panel offers AmneziaWG and each kernel method in the same grid as the
// other direct carriers. "native" marks them: they are built by NewNativeTunnel,
// not by the layer-3 create path, and only the Iran end is made here.
func NativeCarriers() []map[string]string {
	var out []map[string]string
	for _, m := range NativeMethods() {
		c := map[string]string{"value": m["value"], "label": m["label"], "desc": m["desc"], "native": "1"}
		if m["kernel"] != "" {
			c["needsRoot"] = "1"
			c["kernel"] = "1"
		}
		for _, k := range []string{"udpPort", "innerV6Only"} {
			if m[k] != "" {
				c[k] = m[k]
			}
		}
		out = append(out, c)
	}
	return out
}

// SuggestNative fills a blank form for a method: this machine's public IP, a
// free tunnel pair, a free name and the default port.
//
// The address is handed in: looking it up can take half a minute on a server
// with none of its own, and a form must not sit empty for that. Empty leaves the
// field for the operator.
func SuggestNative(kind, publicIP string) map[string]any {
	out := map[string]any{"localHost": publicIP}
	if kind == NativeAWG {
		port, local, peer := suggestAWG(awgConfigs())
		out["port"], out["localIp"], out["peerIp"] = port, local, peer
		out["name"] = freeNativeName("awg-iran-" + strconv.Itoa(port))
		return out
	}
	m, ok := kernel.Lookup(kind)
	if !ok {
		return out
	}
	out["localIp"], out["peerIp"] = suggestKernelPair(m.InnerV6Only)
	out["name"] = freeNativeName("kernel-" + m.Name)
	out["mtu"] = 1380
	if m.UDPPort {
		out["port"] = suggestKernelPort()
	}
	if m.Name == "xgre" {
		out["mtu"] = 1472
	}
	return out
}

// freeNativeName is name, or name-2, name-3… until the file is not taken.
func freeNativeName(name string) string {
	if !fileExists(app.ConfigPath(name)) {
		return name
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s-%d", name, i); !fileExists(app.ConfigPath(n)) {
			return n
		}
	}
}

// awgConfigOf turns the form into the Iran side's AmneziaWG config.
func (n NewNativeTunnel) awgConfigOf() (host string, c config.AWGConfig, err error) {
	host = strings.Trim(strings.TrimSpace(n.LocalHost), "[]")
	if net.ParseIP(host) == nil {
		return "", c, fmt.Errorf("AmneziaWG needs this server's literal public IP, not a name")
	}
	freePort, freeLocal, freePeer := suggestAWG(awgConfigs())
	port := n.Port
	if port == 0 {
		port = freePort
	}
	if port < 1 || port > 65535 {
		return "", c, fmt.Errorf("the UDP port must be 1 to 65535")
	}
	local := orDefault(strings.TrimSpace(n.LocalIP), freeLocal)
	peer := orDefault(strings.TrimSpace(n.PeerIP), freePeer)
	a, b, err := amneziawg.NewPair(net.JoinHostPort(host, strconv.Itoa(port)), local, peer)
	if err != nil {
		return "", c, err
	}
	c = config.AWGConfig(a)
	c.PeerSetupKey = b.PrivateKey
	sum := sha256.Sum256([]byte(n.Name))
	c.Interface = fmt.Sprintf("bpawg%x", sum[:4])
	if strings.TrimSpace(n.Ports) != "" {
		c.Ports = parsePorts(n.Ports)
		if err := validatePortSpecs(c.Ports); err != nil {
			return "", c, err
		}
		c.AcceptUDP = n.AcceptUDP
	}
	return host, c, nil
}

// kernelConfigOf turns the form into the Iran side's kernel config.
func (n NewNativeTunnel) kernelConfigOf() (config.KernelConfig, error) {
	m, ok := kernel.Lookup(n.Kind)
	if !ok {
		return config.KernelConfig{}, fmt.Errorf("unknown method %q", n.Kind)
	}
	c := config.KernelConfig{Method: m.Name, Role: "iran", Token: randomToken(48)}
	c.LocalAddr = strings.Trim(strings.TrimSpace(n.LocalHost), "[]")
	c.RemoteAddr = strings.Trim(strings.TrimSpace(n.RemoteHost), "[]")
	if c.RemoteAddr == "" {
		return c, fmt.Errorf("the kharej server's IPv4 address is required")
	}
	local, peer := suggestKernelPair(m.InnerV6Only)
	c.LocalIP = orDefault(strings.TrimSpace(n.LocalIP), local)
	c.PeerIP = orDefault(strings.TrimSpace(n.PeerIP), peer)
	if m.UDPPort {
		if c.Port = n.Port; c.Port == 0 {
			c.Port = suggestKernelPort()
		}
	}
	c.MTU = n.MTU
	if c.MTU == 0 {
		c.MTU = 1380
		if m.Name == "xgre" {
			c.MTU = 1472
		}
	}
	if m.Name == "xgre" {
		c.ID = n.GREKey
	}
	if !m.InnerV6Only && strings.TrimSpace(n.Ports) != "" {
		c.Ports = parsePorts(n.Ports)
		if err := validatePortSpecs(c.Ports); err != nil {
			return c, err
		}
		c.AcceptUDP = n.AcceptUDP
		c.ProxyProtocol = n.ProxyProtocol
	}
	return kernel.Resolve(c)
}

// check is everything the form can be refused for before anything is written.
func (n NewNativeTunnel) check() error {
	if !validName(n.Name) {
		return fmt.Errorf("the name may use letters, digits, dots and dashes (up to 40)")
	}
	if fileExists(app.ConfigPath(n.Name)) {
		return fmt.Errorf("a tunnel named %q already exists", n.Name)
	}
	for _, p := range []string{n.LocalIP, n.PeerIP} {
		if p = strings.TrimSpace(p); p != "" {
			if _, err := netip.ParsePrefix(p); err != nil {
				if _, err2 := netip.ParseAddr(p); err2 != nil {
					return fmt.Errorf("%q is not a tunnel address", p)
				}
			}
		}
	}
	return nil
}

// CreateNativeTunnel writes the Iran side of an AmneziaWG or kernel tunnel,
// starts it, and returns the setup link for the kharej.
func CreateNativeTunnel(n NewNativeTunnel) (NativeCreated, error) {
	n.Name = strings.TrimSpace(n.Name)
	if err := n.check(); err != nil {
		return NativeCreated{}, err
	}
	if n.Kind == NativeAWG {
		host, c, err := n.awgConfigOf()
		if err != nil {
			return NativeCreated{}, err
		}
		link, err := awgLink(n.Name, host, c)
		if err != nil {
			return NativeCreated{}, err
		}
		res, err := installAWG(n.Name, c)
		if err != nil {
			return NativeCreated{}, err
		}
		return NativeCreated{Name: n.Name, Active: res.Active, Link: link}, nil
	}
	c, err := n.kernelConfigOf()
	if err != nil {
		return NativeCreated{}, err
	}
	link, err := kernelLink(n.Name, c)
	if err != nil {
		return NativeCreated{}, err
	}
	res, err := installKernel(n.Name, c)
	if err != nil {
		return NativeCreated{}, err
	}
	return NativeCreated{Name: n.Name, Active: res.Active, Link: link}, nil
}
