package manage

import (
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/amneziawg"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/tunnel/kernel"
	"github.com/backpack/backpack/internal/tunnel/l3"
)

func awgBody(c config.AWGConfig) (string, error) {
	if err := amneziawg.Config(c).Validate(); err != nil {
		return "", err
	}
	if _, err := l3.NewForwarder(l3.Config{PeerIP: hostOf(c.PeerAddress), Ports: c.Ports, AcceptUDP: c.AcceptUDP, MaxConnections: c.MaxConnections, BandwidthMbps: c.BandwidthMbps}, nil); err != nil {
		return "", err
	}
	var b strings.Builder
	err := toml.NewEncoder(&b).Encode(struct {
		AWG config.AWGConfig `toml:"awg"`
	}{c})
	return b.String(), err
}

// The creator retains the peer's generated setup identity in its private TOML,
// just as `awg init` retains client.json. Only that identity is handed over;
// the listening machine's own private key never travels in a setup link.
func awgPeer(c config.AWGConfig, host string) (config.AWGConfig, error) {
	if c.Endpoint != "" || c.PeerSetupKey == "" {
		return config.AWGConfig{}, fmt.Errorf("only the pair creator can regenerate its peer link; import the original peer configuration on the other machine")
	}
	if net.ParseIP(host) == nil {
		return config.AWGConfig{}, fmt.Errorf("AmneziaWG setup needs the listener's literal public IP")
	}
	raw, err := base64.StdEncoding.DecodeString(c.PrivateKey)
	if err != nil {
		return config.AWGConfig{}, fmt.Errorf("invalid local identity")
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return config.AWGConfig{}, err
	}
	peer := c
	peer.PrivateKey, peer.PeerPublicKey, peer.PeerSetupKey = c.PeerSetupKey, base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), ""
	peer.Address, peer.PeerAddress = c.PeerAddress, c.Address
	peer.Endpoint = net.JoinHostPort(host, strconv.Itoa(c.ListenPort))
	peer.ListenPort, peer.Keepalive = 0, 20
	peer.Ports, peer.AcceptUDP, peer.MaxConnections, peer.BandwidthMbps = nil, false, 0, 0
	return peer, amneziawg.Config(peer).Validate()
}

func awgLink(name, host string, c config.AWGConfig) (string, error) {
	peer, err := awgPeer(c, host)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(peer)
	if err != nil {
		return "", err
	}
	return (ShareLink{Kind: "awg", From: "iran", Name: name, Tr: "awg", Tok: c.PresharedKey, Host: host, Port: strconv.Itoa(c.ListenPort), AWGPeer: string(body)}).Encode()
}

func awgFromLink(l ShareLink) (config.AWGConfig, error) {
	if l.Kind != "awg" || l.From != "iran" || l.Tr != "awg" || len(l.AWGPeer) > 16<<10 {
		return config.AWGConfig{}, fmt.Errorf("invalid AmneziaWG setup link")
	}
	var c config.AWGConfig
	d := json.NewDecoder(strings.NewReader(l.AWGPeer))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, fmt.Errorf("invalid AmneziaWG peer configuration")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return config.AWGConfig{}, fmt.Errorf("unexpected trailing AmneziaWG configuration")
	}
	if c.PresharedKey != l.Tok || c.Endpoint != net.JoinHostPort(l.Host, l.Port) || c.ListenPort != 0 || c.PeerSetupKey != "" || len(c.Ports) != 0 {
		return config.AWGConfig{}, fmt.Errorf("AmneziaWG link metadata does not match its peer identity")
	}
	// The interface name is this machine's own business: two Iran servers that
	// named their tunnel alike send the same one.
	c.Interface = freeAWGIface(c.Interface, awgConfigs())
	return c, amneziawg.Config(c).Validate()
}

// freeAWGIface is name, or name with the first number that makes it one no
// tunnel here uses.
func freeAWGIface(name string, existing []config.AWGConfig) string {
	used := map[string]bool{}
	for _, c := range existing {
		used[c.Interface] = true
	}
	if !used[name] {
		return name
	}
	for i := 2; ; i++ {
		suffix := strconv.Itoa(i)
		if n := name[:min(len(name), 15-len(suffix))] + suffix; !used[n] {
			return n
		}
	}
}

// sharesTunnelAddress reports whether c would put an address on this machine
// that another tunnel here already has. A second Iran server proposes the same
// pair as the first one did, and the kharej they share is the only end that can
// see it: two interfaces come up with one address and the second carries nothing.
func sharesTunnelAddress(c config.AWGConfig, other config.Config) bool {
	mine := config.KernelConfig{LocalIP: c.Address, PeerIP: hostOnly(c.PeerAddress)}
	var theirs config.KernelConfig
	switch {
	case other.AWG.Enabled():
		theirs = config.KernelConfig{LocalIP: other.AWG.Address, PeerIP: hostOnly(other.AWG.PeerAddress)}
	case other.L3.Enabled():
		theirs = config.KernelConfig{LocalIP: other.L3.LocalIP, PeerIP: hostOnly(other.L3.PeerIP)}
	case other.Kernel.Enabled():
		resolved, err := kernel.Resolve(other.Kernel)
		if err != nil {
			return false
		}
		theirs = resolved
	}
	return kernelAddressConflict(mine, theirs)
}

// awgAddressTaken says what to do about it, with a pair that is free here.
func awgAddressTaken(owner string, c config.AWGConfig) error {
	_, iran, kharej := suggestAWG(awgConfigs())
	taken := fmt.Sprintf("tunnel %s on this server already uses the tunnel address %s or %s",
		owner, hostOnly(c.Address), hostOnly(c.PeerAddress))
	if c.Endpoint == "" { // the Iran end, which chooses them
		return fmt.Errorf("%s: pick others, for example %s and %s", taken, iran, kharej)
	}
	return fmt.Errorf("%s: delete the new tunnel on the Iran server, make it again there with other "+
		"addresses (for example %s for Iran and %s for kharej) and paste its new link here", taken, iran, kharej)
}

func installAWG(name string, c config.AWGConfig) (LinkApplied, error) {
	if !validName(name) {
		return LinkApplied{}, fmt.Errorf("invalid tunnel name")
	}
	body, err := awgBody(c)
	if err != nil {
		return LinkApplied{}, err
	}
	if fileExists(app.ConfigPath(name)) {
		return LinkApplied{}, fmt.Errorf("tunnel %q already exists", name)
	}
	if busy := busyForwardPorts(c.Ports, c.PeerAddress); len(busy) > 0 {
		return LinkApplied{}, fmt.Errorf("already in use on this server: %s — pick other ports", strings.Join(busy, ", "))
	}
	for _, t := range List() {
		v, err := LoadTunnelConfig(t.Name)
		if err == nil && v.AWG.Enabled() && (v.AWG.Interface == c.Interface || v.AWG.PrivateKey == c.PrivateKey) {
			return LinkApplied{}, fmt.Errorf("AmneziaWG identity or interface already belongs to tunnel %q", t.Name)
		}
		if err == nil && sharesTunnelAddress(c, v) {
			return LinkApplied{}, awgAddressTaken(t.Name, c)
		}
	}
	if err := os.MkdirAll(app.ConfigDir, 0755); err != nil {
		return LinkApplied{}, err
	}
	if err := app.WriteFileAtomic(app.ConfigPath(name), []byte(body), app.TunnelConfigMode); err != nil {
		return LinkApplied{}, err
	}
	if err := writeUnit(name); err != nil {
		return LinkApplied{}, err
	}
	if err := DaemonReload(); err != nil {
		return LinkApplied{}, err
	}
	if err := StartService(app.ServiceName(name)); err != nil {
		return LinkApplied{}, err
	}
	return LinkApplied{Name: name, Kind: "awg", Dials: c.Endpoint, Transport: "awg", Service: app.ServiceName(name), Active: WaitServiceActive(app.ServiceName(name), 10*time.Second)}, nil
}

func applyAWGLink(l ShareLink, o LinkApplyOptions) (LinkApplied, error) {
	c, err := awgFromLink(l)
	if err != nil {
		return LinkApplied{}, err
	}
	name := freeName(peerName(l))
	if o.Name != "" {
		name = o.Name
	}
	return installAWG(name, c)
}

// suggestAWG is what a new Iran end is offered: the usual UDP port and host
// pair, moved past those another AmneziaWG tunnel on this server holds. A
// second tunnel on the same peer address cannot add its route and never starts.
func suggestAWG(existing []config.AWGConfig) (port int, local, peer string) {
	ports, blocks := map[int]bool{}, map[string]bool{}
	for _, c := range existing {
		ports[c.ListenPort] = true
		blocks[l3Block(c.Address)] = true
		blocks[l3Block(c.PeerAddress)] = true
	}
	for port = 25999; ports[port] && port < 65535; port++ {
	}
	block := "10.254.248."
	for i := 0; i < 256; i++ {
		if b := fmt.Sprintf("10.254.%d.", (248+i)%256); !blocks[b] {
			block = b
			break
		}
	}
	return port, block + "1/32", block + "2/32"
}

// awgConfigs is the AmneziaWG tunnels already on this server.
func awgConfigs() []config.AWGConfig {
	var out []config.AWGConfig
	for _, t := range List() {
		if v, err := LoadTunnelConfig(t.Name); err == nil && v.AWG.Enabled() {
			out = append(out, v.AWG)
		}
	}
	return out
}

func setupAWG(side directSide) {
	tui.Clear()
	tui.Title("AmneziaWG — " + sideName(side))
	if side == sideKharej {
		raw := FindSetupLink(tui.Prompt("AmneziaWG Setup Link From Iran: "))
		l, err := DecodeShareLink(raw)
		if err != nil {
			tui.Error(err.Error())
			tui.PressEnter()
			return
		}
		c, err := awgFromLink(l)
		if err != nil {
			tui.Error(err.Error())
			tui.PressEnter()
			return
		}
		name := tui.PromptDefault("Tunnel Name", freeName(peerName(l)))
		c.Interface = tui.PromptDefault("Exclusive Interface Name", c.Interface)
		tui.Info("Peer: " + c.Endpoint + " · local " + c.Address + " · peer " + c.PeerAddress)
		if tui.Confirm("Create This AmneziaWG Tunnel", true) {
			_, err = installAWG(name, c)
			if err != nil {
				tui.Error(err.Error())
			} else {
				tui.Success("Installed; verify traffic after the handshake.")
			}
		}
		tui.PressEnter()
		return
	}
	host := strings.Trim(strings.TrimSpace(tui.PromptDefault("Iran Literal Public IP", PublicIPv4())), "[]")
	freePort, freeLocal, freePeer := suggestAWG(awgConfigs())
	port := tui.PromptDefault("Public UDP Port", strconv.Itoa(freePort))
	if udpHeld(":" + port) {
		tui.Error("UDP port " + port + " is already in use on this server. Pick another.")
		tui.PressEnter()
		return
	}
	name := uniqueName(tui.PromptDefault("Tunnel Name", "awg-iran-"+port))
	local := tui.PromptDefault("Iran Tunnel Host Prefix", freeLocal)
	peer := tui.PromptDefault("Kharej Tunnel Host Prefix", freePeer)
	a, b, err := amneziawg.NewPair(net.JoinHostPort(host, port), local, peer)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	c := config.AWGConfig(a)
	c.PeerSetupKey = b.PrivateKey
	sum := sha256.Sum256([]byte(name))
	c.Interface = tui.PromptDefault("Exclusive Interface Name", fmt.Sprintf("bpawg%x", sum[:4]))
	c.Ports = parsePorts(tui.Prompt("Forwarded Ports (Optional; Bare Targets Reach Kharej's Tunnel IP): "))
	if busy := busyForwardPorts(c.Ports, peer); len(busy) > 0 {
		tui.Error("Already in use on this server: " + strings.Join(busy, ", ") + ". Pick other ports.")
		tui.PressEnter()
		return
	}
	if len(c.Ports) > 0 {
		c.AcceptUDP = tui.Confirm("Also Carry UDP On Forwarded Ports", false)
	}
	link, err := awgLink(name, host, c)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	if _, err := awgBody(c); err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	tui.Info("UDP " + port + " · " + c.Address + " ↔ " + c.PeerAddress + " · " + c.Interface)
	tui.Info("Only the peer host route is installed. A backend must listen on its tunnel IP or wildcard.")
	if tui.Confirm("Create This AmneziaWG Tunnel", true) {
		if _, err := installAWG(name, c); err != nil {
			tui.Error(err.Error())
		} else {
			printLinkBlock(link, "Setup Kharej → Direct → AmneziaWG")
			tui.Success("Installed; the peer link contains private credentials.")
		}
	}
	tui.PressEnter()
}

func editAWG(t Tunnel) {
	cfg, err := LoadTunnelConfig(t.Name)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	c := cfg.AWG
	tui.Info("AmneziaWG · " + c.Interface + " · " + c.Address + " ↔ " + c.PeerAddress)
	chosen := tui.ChooseOpt("Edit", []tui.Option{{Title: "Forwarding Settings", Desc: "ports and UDP"}, {Title: "Undo A Change", Desc: "preview and restore an earlier configuration"}})
	if chosen != 0 {
		if chosen == 1 {
			editConfigHistory(t.Name)
		}
		return
	}
	c.Ports = parsePorts(tui.PromptDefault("Forwarded Ports (Targets Must Be Reachable Through The Peer Host Route)", strings.Join(c.Ports, ", ")))
	c.AcceptUDP = tui.Confirm("Also Carry UDP", c.AcceptUDP)
	body, err := awgBody(c)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	applyEdit(t, body)
}

func applyAWGEdit(c config.AWGConfig, e DirectEdit) (config.AWGConfig, error) {
	if e.Carrier != nil || e.MTU != nil || e.AutoMTU != nil || e.FEC != nil || e.Spoof != nil || e.Stealth != nil || e.Preset != nil || e.PckConns != nil || e.PckKCPMode != nil || e.PckKCPMTU != nil || e.PckKCPSndWnd != nil || e.PckKCPRcvWnd != nil || e.PckKCPBlock != nil {
		return c, fmt.Errorf("AmneziaWG edits support forwarded ports, UDP and forwarding limits; paired identity and MTU changes require matching peer configuration")
	}
	if e.Ports != nil {
		c.Ports = parsePorts(*e.Ports)
	}
	if e.PortProtocol != nil {
		switch *e.PortProtocol {
		case "tcp":
			c.AcceptUDP = false
		case "both":
			c.AcceptUDP = true
		default:
			return c, fmt.Errorf("AmneziaWG forwards TCP, or TCP and UDP")
		}
	}
	if e.AcceptUDP != nil {
		c.AcceptUDP = *e.AcceptUDP
	}
	if e.MaxConnections != nil {
		c.MaxConnections = *e.MaxConnections
	}
	if e.BandwidthMbps != nil {
		c.BandwidthMbps = *e.BandwidthMbps
	}
	_, err := awgBody(c)
	return c, err
}
