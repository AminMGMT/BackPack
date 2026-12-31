package manage

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/tunnel/kernel"
)

func kernelBody(input config.KernelConfig) (string, error) {
	c, err := kernel.Resolve(input)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	err = toml.NewEncoder(&b).Encode(struct {
		Kernel config.KernelConfig `toml:"kernel"`
	}{c})
	return b.String(), err
}

func kernelLink(name string, c config.KernelConfig) (string, error) {
	c, err := kernel.Resolve(c)
	if err != nil {
		return "", err
	}
	peer := kernel.Peer(c)
	raw, err := json.Marshal(peer)
	if err != nil {
		return "", err
	}
	return (ShareLink{Kind: "kernel", From: c.Role, Name: name, Tr: c.Method, Tok: c.Token, Host: c.LocalAddr, Port: strconv.Itoa(c.Port), KernelPeer: string(raw)}).Encode()
}

func kernelFromLink(l ShareLink) (config.KernelConfig, error) {
	var c config.KernelConfig
	if l.Kind != "kernel" || (l.From != "iran" && l.From != "kharej") || len(l.KernelPeer) > 16<<10 {
		return c, fmt.Errorf("invalid kernel setup link")
	}
	d := json.NewDecoder(strings.NewReader(l.KernelPeer))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, fmt.Errorf("invalid kernel peer configuration")
	}
	if d.Decode(new(any)) != io.EOF {
		return c, fmt.Errorf("unexpected trailing kernel configuration")
	}
	if c.Token != l.Tok || c.Method != l.Tr || c.Role != l.PeerSide() || c.RemoteAddr != l.Host || strconv.Itoa(c.Port) != l.Port || len(c.Ports) > 0 {
		return c, fmt.Errorf("kernel setup metadata does not match the peer configuration")
	}
	return kernel.Resolve(c)
}

// sameKernelLink reports whether the kernel would see two tunnels as one
// device: it keeps one IPIP link for a pair of addresses, whether or not it is
// wrapped in GUE, and one SIT link likewise.
func sameKernelLink(a, b config.KernelConfig) bool {
	family := func(method string) string {
		switch method {
		case "ipip", "gue-ipip":
			return "ipip"
		case "sit":
			return "sit"
		}
		return ""
	}
	return family(a.Method) != "" && family(a.Method) == family(b.Method) &&
		a.LocalAddr == b.LocalAddr && a.RemoteAddr == b.RemoteAddr
}

// kernelClash is why c cannot stand beside the tunnels already here, or nil.
// The wizard asks before it prints a setup link for a tunnel that would then be
// refused.
func kernelClash(c config.KernelConfig) error {
	if busy := busyForwardPorts(c.Ports, c.PeerIP); len(busy) > 0 {
		return fmt.Errorf("already in use on this server: %s — pick other ports", strings.Join(busy, ", "))
	}
	for _, t := range List() {
		v, e := LoadTunnelConfig(t.Name)
		if e != nil {
			continue
		}
		if v.L3.Enabled() && (orDefault(v.L3.Iface, "bp0") == c.Interface || kernelAddressConflict(c, config.KernelConfig{LocalIP: v.L3.LocalIP, PeerIP: hostOnly(v.L3.PeerIP)})) {
			return fmt.Errorf("kernel interface or subnet conflicts with L3 tunnel %q", t.Name)
		}
		if v.AWG.Enabled() && (v.AWG.Interface == c.Interface || kernelAddressConflict(c, config.KernelConfig{LocalIP: v.AWG.Address, PeerIP: hostOnly(v.AWG.PeerAddress)})) {
			return fmt.Errorf("kernel interface or subnet conflicts with AmneziaWG tunnel %q", t.Name)
		}
		if !v.Kernel.Enabled() {
			continue
		}
		other, e := kernel.Resolve(v.Kernel)
		if e != nil {
			continue
		}
		if other.Interface == c.Interface || kernelAddressConflict(c, other) {
			return fmt.Errorf("kernel interface or local address already belongs to tunnel %q", t.Name)
		}
		if sameKernelLink(c, other) {
			return fmt.Errorf("tunnel %q is already a %s link between these two servers, and the kernel "+
				"allows only one — use fou-gre here, or remove that tunnel first", t.Name, other.Method)
		}
		if other.Port > 0 && c.Port == other.Port && other.LocalAddr == c.LocalAddr {
			return fmt.Errorf("kernel port already belongs to tunnel %q", t.Name)
		}
	}
	return nil
}

// suggestKernelPort is the UDP port a new fou-gre or gue-ipip tunnel is offered:
// the usual one, moved past those a kernel tunnel or another program here holds.
func suggestKernelPort() int {
	used := map[int]bool{}
	for _, t := range List() {
		if v, e := LoadTunnelConfig(t.Name); e == nil && v.Kernel.Enabled() {
			if c, e := kernel.Resolve(v.Kernel); e == nil {
				used[c.Port] = true
			}
		}
	}
	return freeKernelPort(used)
}

func freeKernelPort(used map[int]bool) int {
	for p := 5555; p < 5655; p++ {
		if !used[p] && !udpHeld(":"+strconv.Itoa(p)) {
			return p
		}
	}
	return 5555
}

func installKernel(name string, input config.KernelConfig) (LinkApplied, error) {
	if runtime.GOOS != "linux" {
		return LinkApplied{}, fmt.Errorf("kernel tunnels require Linux")
	}
	if !validName(name) {
		return LinkApplied{}, fmt.Errorf("invalid tunnel name")
	}
	c, err := kernel.Resolve(input)
	if err != nil {
		return LinkApplied{}, err
	}
	body, err := kernelBody(c)
	if err != nil {
		return LinkApplied{}, err
	}
	if fileExists(app.ConfigPath(name)) {
		return LinkApplied{}, fmt.Errorf("tunnel %q already exists", name)
	}
	if err = kernelClash(c); err != nil {
		return LinkApplied{}, err
	}
	if err = os.MkdirAll(app.ConfigDir, 0755); err != nil {
		return LinkApplied{}, err
	}
	if err = writeNewKernelConfig(app.ConfigPath(name), []byte(body)); err != nil {
		return LinkApplied{}, err
	}
	if err = writeUnit(name); err != nil {
		return LinkApplied{}, err
	}
	if err = DaemonReload(); err != nil {
		return LinkApplied{}, err
	}
	if err = StartService(app.ServiceName(name)); err != nil {
		return LinkApplied{}, err
	}
	return LinkApplied{Name: name, Kind: "kernel", Transport: c.Method, Dials: c.RemoteAddr, Service: app.ServiceName(name), Active: WaitServiceActive(app.ServiceName(name), 10*time.Second)}, nil
}

func applyKernelLink(l ShareLink, o LinkApplyOptions) (LinkApplied, error) {
	c, err := kernelFromLink(l)
	if err != nil {
		return LinkApplied{}, err
	}
	name := freeName(peerName(l))
	if o.Name != "" {
		name = o.Name
	}
	if resolved, err := kernel.Resolve(c); err == nil {
		if err := kernelClash(resolved); err != nil {
			// A second Iran server proposes what the first one did, and only
			// this end can see it: say where it is changed.
			return LinkApplied{}, fmt.Errorf("%w — if this is a second Iran server, make the tunnel again "+
				"there with other tunnel addresses and UDP port, and paste its new link here", err)
		}
	}
	return installKernel(name, c)
}

func setupKernel(side directSide) {
	tui.Clear()
	tui.Title("Kernel Tunnel — " + sideName(side))
	defer tui.PressEnter()
	if side == sideKharej {
		l, err := DecodeShareLink(FindSetupLink(tui.Prompt("Kernel Setup Link From Iran: ")))
		if err != nil {
			tui.Error(err.Error())
			return
		}
		c, err := kernelFromLink(l)
		if err != nil {
			tui.Error(err.Error())
			return
		}
		name := tui.PromptDefault("Tunnel Name", freeName(peerName(l)))
		if tui.Confirm("Create This Kernel Tunnel", true) {
			if result, e := installKernel(name, c); e != nil {
				err = e
				tui.Error(err.Error())
			} else {
				if result.Active {
					tui.Success("Created. Verify traffic to the peer tunnel address.")
				} else {
					tui.Warn("Created, but local startup is not ready. Inspect the tunnel log.")
				}
			}
		}
		return
	}
	methods := kernel.Methods()
	options := make([]tui.Option, len(methods))
	for i, m := range methods {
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
		options[i] = tui.Option{Title: m.Name, Desc: desc}
	}
	selected := tui.ChooseOpt("Method", options)
	if selected < 0 {
		return
	}
	m := methods[selected]
	tui.Warn("Kernel Tunnels Are Not Encrypted. Whatever Crosses One Is In The Clear Unless It Is Encrypted Itself.")
	name := uniqueName(tui.PromptDefault("Tunnel Name", "kernel-"+m.Name))
	c := config.KernelConfig{Method: m.Name, Role: "iran", Token: randomToken(48)}
	c.LocalAddr = strings.Trim(tui.PromptDefault("Iran Literal IPv4 Underlay Address", PublicIPv4()), "[]")
	c.RemoteAddr = strings.Trim(tui.Prompt("Kharej Literal IPv4 Underlay Address: "), "[]")
	localDefault, peerDefault := suggestKernelPair(m.InnerV6Only)
	c.LocalIP = tui.PromptDefault("Iran Tunnel Address With Prefix", localDefault)
	c.PeerIP = tui.PromptDefault("Kharej Tunnel Address", peerDefault)
	if m.UDPPort {
		c.Port = tui.PromptInt("UDP Port", suggestKernelPort())
	}
	mtuDefault := 1380
	if m.Name == "xgre" {
		mtuDefault = 1472
		c.ID = promptXGREKey(0)
	}
	c.MTU = tui.PromptInt("MTU", mtuDefault)
	if !m.InnerV6Only {
		c.Ports = parsePorts(tui.Prompt("Forwarded Ports (Optional): "))
		if len(c.Ports) > 0 {
			c.AcceptUDP = tui.Confirm("Also Forward UDP", false)
			c.ProxyProtocol = tui.Confirm("Send PROXY Protocol v2 (Real Client IP, TCP Only)", false)
		}
	}
	resolved, err := kernel.Resolve(c)
	if err != nil {
		tui.Error(err.Error())
		return
	}
	if err := kernelClash(resolved); err != nil {
		tui.Error(err.Error())
		return
	}
	link, err := kernelLink(name, resolved)
	if err != nil {
		tui.Error(err.Error())
		return
	}
	fmt.Printf("\nMethod: %s · interface %s · peer %s\nSetup link for Kharej:\n%s\n\n", resolved.Method, resolved.Interface, resolved.PeerIP, link)
	if tui.Confirm("Create This Kernel Tunnel", true) {
		if result, e := installKernel(name, resolved); e != nil {
			err = e
			tui.Error(err.Error())
		} else {
			if result.Active {
				tui.Success("Created. Apply the setup link on Kharej, then verify traffic.")
			} else {
				tui.Warn("Created, but local startup is not ready. Inspect the tunnel log.")
			}
		}
	}
}

// promptXGREKey asks for the whole 32-bit GRE key, in decimal or 0x hex. Zero
// derives one from the token, so both ends agree without typing it.
func promptXGREKey(current uint32) uint32 {
	for {
		raw := strings.TrimSpace(tui.PromptDefault("GRE Key (decimal or 0x hex, 0 = derive)", strconv.FormatUint(uint64(current), 10)))
		v, err := parseXGREKey(raw)
		if err == nil {
			return v
		}
		tui.Error(err.Error())
	}
}

func parseXGREKey(raw string) (uint32, error) {
	v, err := strconv.ParseUint(strings.TrimSpace(raw), 0, 32)
	if err != nil {
		return 0, fmt.Errorf("the GRE key must be a number from 0 to 4294967295")
	}
	return uint32(v), nil
}

func kernelAddressConflict(a, b config.KernelConfig) bool {
	first, ae := netip.ParsePrefix(a.LocalIP)
	second, be := netip.ParsePrefix(b.LocalIP)
	if ae != nil || be != nil {
		return false
	}
	ap, _ := netip.ParseAddr(a.PeerIP)
	bp, _ := netip.ParseAddr(b.PeerIP)
	return first.Overlaps(second) || (ap.IsValid() && bp.IsValid() && ap == bp) || first.Contains(bp) || second.Contains(ap)
}

// Suggestions consider configured and live addresses, including broader host
// prefixes. Two different host IPs inside the same /30 are still a collision.
func kernelUsedPrefixes() []netip.Prefix {
	var used []netip.Prefix
	add := func(raw string) {
		if p, e := netip.ParsePrefix(raw); e == nil {
			used = append(used, p)
		}
	}
	for _, t := range List() {
		if c, e := LoadTunnelConfig(t.Name); e == nil {
			add(c.Kernel.LocalIP)
			add(c.L3.LocalIP)
			add(c.AWG.Address)
		}
	}
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		addresses, _ := iface.Addrs()
		for _, a := range addresses {
			add(a.String())
		}
	}
	return used
}

func suggestKernelPair(ipv6 bool) (string, string) {
	return nextKernelPair(ipv6, kernelUsedPrefixes())
}

func nextKernelPair(ipv6 bool, used []netip.Prefix) (string, string) {
	for i := 0; i < 16384; i++ {
		local, peer := fmt.Sprintf("10.77.%d.%d/30", i/64, (i%64)*4+1), fmt.Sprintf("10.77.%d.%d", i/64, (i%64)*4+2)
		if ipv6 {
			local, peer = fmt.Sprintf("fd77:77:%x::1/64", i), fmt.Sprintf("fd77:77:%x::2", i)
		}
		p, _ := netip.ParsePrefix(local)
		busy := false
		for _, other := range used {
			if p.Overlaps(other) {
				busy = true
				break
			}
		}
		if !busy {
			return local, peer
		}
	}
	return "", ""
}

// Link a fully written private temporary file into place without replacement.
// Concurrent link imports cannot overwrite each other's configuration between
// the existence check and service creation.
func writeNewKernelConfig(path string, body []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".kernel-new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Chmod(app.TunnelConfigMode); err != nil {
		return err
	}
	if _, err = f.Write(body); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}

func editKernel(t Tunnel) {
	cfg, err := LoadTunnelConfig(t.Name)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	c := cfg.Kernel
	tui.Title("Kernel Tunnel — " + t.Name)
	tui.Info("Apply paired port and MTU changes on the other server too.")
	if c.Method == "xgre" {
		tui.Info("The GRE key must be the same on both ends; change it on the other server too.")
		c.ID = promptXGREKey(c.ID)
		ignore := c.GREIgnoreDF != nil && *c.GREIgnoreDF
		v := tui.Confirm("Ignore The Inner DF Bit On This End", ignore)
		c.GREIgnoreDF = &v
	}
	c.MTU = tui.PromptInt("MTU", c.MTU)
	if c.Port > 0 {
		c.Port = tui.PromptInt("Carrier Port", c.Port)
	}
	if c.Role == "iran" {
		c.Ports = parsePorts(tui.PromptDefault("Forwarded Ports", strings.Join(c.Ports, ", ")))
		if len(c.Ports) > 0 {
			c.AcceptUDP = tui.Confirm("Also Forward UDP", c.AcceptUDP)
			c.ProxyProtocol = tui.Confirm("Send PROXY Protocol v2 (Real Client IP, TCP Only)", c.ProxyProtocol)
		}
	}
	body, err := kernelBody(c)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	applyEdit(t, body)
}
