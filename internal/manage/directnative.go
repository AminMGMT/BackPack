package manage

import (
	"fmt"
	"strings"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/tunnel/kernel"
)

// What the panel shows and edits for an AmneziaWG or kernel tunnel.
//
// They are not [l3] tunnels, but the panel's direct form fits them: an
// interface, two tunnel addresses, forwarded ports and limits. Neither has a
// token to show or error correction to turn on, which is what Kernel means in
// DirectSettings, and the carrier menu holds the one entry the tunnel runs.
// What the two ends have to agree on (identity, method, addresses) is never
// edited here, because changing it on one end alone breaks the tunnel.

// nativeSettings is the panel's view of an AmneziaWG or kernel tunnel.
func nativeSettings(name string, cfg config.Config) (DirectSettings, bool) {
	switch {
	case cfg.AWG.Enabled():
		c := cfg.AWG
		side, addr := "iran", fmt.Sprintf("UDP :%d", c.ListenPort)
		if c.Endpoint != "" {
			side, addr = "kharej", c.Endpoint
		}
		return DirectSettings{Name: name, Side: side, Carrier: "awg", Addr: addr, Iface: c.Interface,
			LocalIP: c.Address, PeerIP: c.PeerAddress, MTU: c.MTU, Ports: strings.Join(c.Ports, ", "),
			AcceptUDP: c.AcceptUDP, PortProtocol: nativePortProtocol(c.AcceptUDP), HoldsPorts: true, Kernel: true,
			MaxConnections: c.MaxConnections, BandwidthMbps: c.BandwidthMbps,
			Carriers: []map[string]string{{"value": "awg", "label": "AmneziaWG"}}}, true
	case cfg.Kernel.Enabled():
		c, err := kernel.Resolve(cfg.Kernel)
		if err != nil {
			c = cfg.Kernel
		}
		carrier := ctKernelCaseName(c.Method)
		return DirectSettings{Name: name, Side: strings.ToLower(c.Role), Carrier: carrier, Addr: fmt.Sprintf("%s ↔ %s", c.LocalAddr, c.RemoteAddr),
			Iface: c.Interface, LocalIP: c.LocalIP, PeerIP: c.PeerIP, MTU: c.MTU, Ports: strings.Join(c.Ports, ", "),
			AcceptUDP: c.AcceptUDP, ProxyProtocol: c.ProxyProtocol, PortProtocol: nativePortProtocol(c.AcceptUDP), HoldsPorts: strings.EqualFold(c.Role, "iran"), Kernel: true,
			MaxConnections: c.MaxConnections, BandwidthMbps: c.BandwidthMbps,
			Carriers: []map[string]string{{"value": carrier, "label": "Kernel " + strings.ToUpper(c.Method)}}}, true
	}
	return DirectSettings{}, false
}

func nativePortProtocol(udp bool) string {
	if udp {
		return "both"
	}
	return "tcp"
}

// nativeEditBody is the file an edit of an AmneziaWG or kernel tunnel writes,
// and whether the tunnel was one.
func nativeEditBody(cfg config.Config, e DirectEdit) (string, bool, error) {
	switch {
	case cfg.AWG.Enabled():
		c, err := applyAWGEdit(cfg.AWG, e)
		if err != nil {
			return "", true, err
		}
		body, err := awgBody(c)
		return body, true, err
	case cfg.Kernel.Enabled():
		c, err := applyKernelEdit(cfg.Kernel, e)
		if err != nil {
			return "", true, err
		}
		body, err := kernelBody(c)
		return body, true, err
	}
	return "", false, nil
}

// applyKernelEdit applies what the panel may change on a kernel tunnel:
// forwarded ports, UDP, proxy protocol, the limits and the MTU.
func applyKernelEdit(c config.KernelConfig, e DirectEdit) (config.KernelConfig, error) {
	if e.Carrier != nil || e.AutoMTU != nil || e.FEC != nil || e.Spoof != nil || e.Stealth != nil || e.Preset != nil ||
		e.PckConns != nil || e.PckKCPMode != nil || e.PckKCPMTU != nil || e.PckKCPSndWnd != nil || e.PckKCPRcvWnd != nil || e.PckKCPBlock != nil {
		return c, fmt.Errorf("kernel tunnels edit forwarded ports, UDP, proxy protocol, limits and MTU; the method and addresses must match the other end")
	}
	if e.Ports != nil {
		if !strings.EqualFold(c.Role, "iran") {
			return c, fmt.Errorf("only the Iran end of a kernel tunnel forwards ports")
		}
		c.Ports = parsePorts(*e.Ports)
	}
	if e.PortProtocol != nil {
		switch *e.PortProtocol {
		case "tcp":
			c.AcceptUDP = false
		case "both":
			c.AcceptUDP = true
		default:
			return c, fmt.Errorf("kernel tunnels forward TCP, or TCP and UDP")
		}
	}
	if e.AcceptUDP != nil {
		c.AcceptUDP = *e.AcceptUDP
	}
	if e.ProxyProtocol != nil {
		c.ProxyProtocol = *e.ProxyProtocol
	}
	if e.MTU != nil {
		c.MTU = *e.MTU
	}
	if e.MaxConnections != nil {
		c.MaxConnections = *e.MaxConnections
	}
	if e.BandwidthMbps != nil {
		c.BandwidthMbps = *e.BandwidthMbps
	}
	_, err := kernel.Resolve(c)
	return c, err
}

// IsNativeKind reports whether a tunnel runs the AmneziaWG or the kernel
// engine. It is kept apart from IsDirectKind on purpose: health, the watchdog
// and the stats read an [l3] table that these tunnels do not have.
func IsNativeKind(t Tunnel) bool {
	return t.Transport == "awg" || strings.HasPrefix(t.Transport, "kernel/")
}
