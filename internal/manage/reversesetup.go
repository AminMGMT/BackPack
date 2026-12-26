package manage

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/optimize"
	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/utils/network"
)

// The reverse wizard, in the direct wizard's style.
//
// The Iran server is set up first. Its questions are short and in the order
// the operator has the answers — its own address, the port, what to forward,
// the name and the token — then the transport's own few, the tuning, and one
// short summary with the kharej's setup link under it. The kharej server picks
// the same transport and pastes that link; typing it in by hand stays possible.
//
// Each transport keeps what is its own: a certificate for WSS, the flag
// pattern for PCK, the edge address for a WebSocket client, the PROXY header
// where it can be carried. Only the wording and the order are shared.

// SetupServer runs the Iran side of a reverse tunnel: it listens, and exposes
// the forwarded ports.
func SetupServer() {
	tui.Clear()
	tui.Title("Reverse Tunnel — Iran")
	fmt.Println()

	transport := chooseTransport()
	if transport == "" {
		return
	}
	if managedTransport(transport) {
		defer tui.QuickDefaults()()
		tui.Info("Space/Enter keeps each suggestion; type a replacement to change it.")
	}

	// AcceptUDP starts off: a forwarded port carries TCP only unless the
	// operator turns UDP on, which is asked for below. See
	// config.ServerConfig.ForwardsUDP.
	s := TunnelSpec{Role: "server", Transport: transport}
	if managedTransport(transport) {
		s.Transport = "tcp"
	}
	if _, _, ok := experimentalBase(transport); ok {
		_ = switchTransport(&s, transport) // its engine transport and encryption
	}

	// The two servers, in the order the operator knows them: the tunnel's
	// name, this server, then the kharej. Both addresses travel in the setup
	// link, so nothing is asked again on the other side.
	s.Name = uniqueName(tui.PromptDefault("Tunnel Name", "server-"+transport))

	// The address the kharej will dial, which the setup link carries to it.
	// The machine's own public address is the default; a domain, or another
	// address when this server is reached through one, replaces it.
	detected := PublicIPv4()
	if detected == "-" {
		detected = ""
	}
	host := strings.Trim(strings.TrimSpace(tui.PromptDefault("Iran IP Or Domain (What Kharej Dials)", detected)), "[]")
	kharejAddr := askKharejAddress()

	// A port alone listens on every address; "85.10.11.51:443" pins it to
	// one, so another service can hold the same port on another address.
	portAnswer := ""
	if managedTransport(transport) {
		portAnswer = tui.PromptDefault("Tunnel Port", managedPublicPort())
	} else if transport == "ledger" || transport == "tide" || transport == "chameleon" {
		portAnswer = tui.PromptDefault("Tunnel Port", "8080") // where a log collector listens
	} else {
		portAnswer = tui.Prompt("Tunnel Port: ")
	}
	bind, err := parseTunnelBind(portAnswer)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	// Binding the IPv6 wildcard accepts IPv4 as well on a normal dual-stack
	// host, so this is "IPv6 too" rather than "IPv6 instead".
	ipv6 := false
	if !bind.HasHost() {
		ipv6 = tui.Confirm("Listen On IPv6 As Well", false)
	} else if !localAddrExists(bind.Host) {
		// A warning, not a refusal: a floating address or one that arrives
		// with a later interface is a real setup. See localAddrExists.
		tui.Warn(bind.Host + " Is Not On This Server Yet — The Tunnel Cannot Bind Until It Is.")
	}
	s.BindAddr = bind.Addr(ipv6)
	if tunnelListenHeld(transport, s.BindAddr) {
		tui.Error(fmt.Sprintf("Port %s is already in use by another program on this server. Pick another.", bind.Port))
		tui.PressEnter()
		return
	}
	if host == "" && bind.HasHost() {
		host = bind.Host
	}
	var backups []string
	if !managedTransport(transport) {
		backups = askLinkBackupHosts()
	}
	if host == "" {
		// This server's address could not be found (no public address on an
		// interface, and the lookup services out of reach — common from Iran),
		// and none was typed. The link is still made; the kharej asks for it.
		tui.Warn("No Address — The Kharej Will Be Asked For It.")
	}

	if transport == "chameleon" && !askChameleonCovers(&s, bind.Port, true) {
		tui.PressEnter()
		return
	}

	// A bare 443 is Iran's 443 to the kharej's own 127.0.0.1:443. Elsewhere:
	// 443=127.0.0.1:2096; several backends: 443=127.0.0.1:2096|127.0.0.1:2097.
	s.Ports = parsePorts(tui.Prompt("Forwarded Ports (e.g. 443, 8080=127.0.0.1:2096): "))
	if len(s.Ports) == 0 {
		tui.Error("No valid ports.")
		tui.PressEnter()
		return
	}
	if err := validatePortSpecs(s.Ports); err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	busy := reverseBusyPorts(s.Ports, s.BindAddr, s.Transport)
	for _, p := range chameleonPorts(s.Encryption) {
		if forwardsPort(s.Ports, p) {
			busy = append(busy, p)
		}
	}
	if len(busy) > 0 {
		tui.Error("Already in use on this server: " + strings.Join(busy, ", ") +
			" — the tunnel port or the web panel's own port is the usual one. Pick other ports.")
		tui.PressEnter()
		return
	}

	// Iran makes the token; the setup link carries it to kharej.
	if managedTransport(transport) {
		s.Token = randomToken(64)
	} else {
		s.Token = strings.TrimSpace(tui.PromptDefault("Security Token", randomToken(64)))
	}
	if s.Token == "" {
		tui.Error("A token is required.")
		tui.PressEnter()
		return
	}

	// Off by default: yes for Xray/Shadowsocks UDP, WireGuard, DNS or games;
	// no for a plain web tunnel, where a browser's QUIC would crowd out the
	// TCP forwards. See config.ServerConfig.ForwardsUDP.
	// The udp transport's forwarded ports are UDP by nature, so it has
	// nothing to ask here.
	if transport != "udp" && !managedTransport(transport) {
		if !choosePortProtocol(&s, config.PortsTCP) {
			return
		}
	}
	if !managedTransport(transport) && !chooseEncryption(&s, config.EncNone) {
		return
	}
	if !chooseSpeed(&s) {
		return
	}

	// The transport's own questions.
	if managedTransport(transport) {
		if !setupManagedCarrier(&s, transport, s.BindAddr, host) {
			tui.PressEnter()
			return
		}
		// The helper carries an encryption inside it, asked once the helper
		// is set; the setup link takes the answer to the kharej.
		if !chooseEncryption(&s, config.EncNone) {
			return
		}
	} else {
		if needsTLS(transport) && !setupServerTLS(&s) {
			return
		}
		askSimpleAuth(&s, transport)
		askPck(&s)
		askProxyProtocol(&s)
	}

	ApplyPreset(&s, choosePreset(s.Transport))
	if tui.Confirm("Fine-Tune The Advanced Settings", false) {
		applyManualTuning(&s)
	}

	restartHours, restartMinute := askScheduledRestart()

	extras := linkExtras{hosts: backups, peer: kharejAddr, restartHours: restartHours, restartMinute: restartMinute}
	link := pendingReverseLink(s, host, extras)
	summariseReverse(s, host, link)
	if restartHours > 0 {
		tui.Info("Scheduled Restart: " + scheduleLabel(restartHours, restartMinute))
	}
	if !tui.Confirm("Create This Tunnel", true) {
		return
	}
	if !finishSetup(s) {
		return
	}
	applyLinkExtras(s.Name, extras)
	if host != "" && host != detected {
		SetLinkDial(s.Name, host, LinkEdge(s.Name))
	}
	if link != "" {
		tui.Info("Also Under Manage Tunnels → This Tunnel → Setup Link.")
	}
	tui.PressEnter()
}

// SetupClient runs the kharej side of a reverse tunnel: it dials the Iran
// server and hands each connection to the real service.
func SetupClient() {
	tui.Clear()
	tui.Title("Reverse Tunnel — Kharej")
	fmt.Println()

	transport := chooseTransport()
	if transport == "" {
		return
	}
	if managedTransport(transport) {
		defer tui.QuickDefaults()()
		tui.Info("Space/Enter keeps each suggestion; type a replacement to change it.")
	}

	switch tui.ChooseOpt("How Do You Want To Set Up This Side?", []tui.Option{
		{Title: "Setup Link", Desc: "recommended — paste the Iran server's link"},
		{Title: "Manual", Desc: "type the address, port and token"},
	}) {
	case 0:
		setupClientFromLink(transport)
		return
	case 1:
	default:
		return
	}

	s := TunnelSpec{Role: "client", Transport: transport}
	if managedTransport(transport) {
		s.Transport = "tcp"
	}
	if _, _, ok := experimentalBase(transport); ok {
		_ = switchTransport(&s, transport) // its engine transport and encryption
	}

	// Name, then Iran, then this server: the same order as the Iran side asks.
	s.Name = uniqueName(tui.PromptDefault("Tunnel Name", "client-"+transport))
	remoteHost := strings.Trim(strings.TrimSpace(tui.Prompt("Iran IP Or Domain: ")), "[]")
	kharejAddr := ""
	if !managedTransport(transport) {
		kharejAddr = askOwnAddress()
	}
	remotePort := ""
	if managedTransport(transport) {
		remotePort = tui.PromptDefault("Tunnel Port (From Iran)", "443")
	} else {
		remotePort = strings.TrimSpace(tui.Prompt("Tunnel Port: "))
	}
	if remoteHost == "" || !validPort(remotePort) {
		tui.Error("Invalid address or port.")
		tui.PressEnter()
		return
	}
	// JoinHostPort adds the brackets an IPv6 literal needs, and leaves a
	// hostname or IPv4 address alone.
	s.RemoteAddr = net.JoinHostPort(remoteHost, remotePort)
	if !managedTransport(transport) && !checkServerAddress(remoteHost, transport, remotePort) {
		return
	}

	// No default: a token that does not match looks exactly like a blocked
	// port, and the Iran server is where it was made.
	s.Token = strings.TrimSpace(tui.Prompt("Security Token (From The Iran Server): "))
	if s.Token == "" {
		tui.Error("Set up the Iran server first — its setup link fills this side in.")
		tui.PressEnter()
		return
	}

	// The transport's own questions.
	if transport == "chameleon" && !askChameleonCovers(&s, remotePort, false) {
		tui.PressEnter()
		return
	}
	if managedTransport(transport) {
		if !setupManagedCarrier(&s, transport, s.RemoteAddr, remoteHost) {
			tui.PressEnter()
			return
		}
		// Typed by hand, the encryption must be the Iran server's.
		if !chooseEncryption(&s, config.EncNone) {
			return
		}
	} else {
		if isWS(transport) {
			// A CDN edge (e.g. Cloudflare) to connect to instead of resolving the
			// server address directly.
			s.EdgeIP = strings.TrimSpace(tui.PromptDefault("Edge IP (Optional, For A CDN)", ""))
		}
		askSimpleAuth(&s, transport)
		askPck(&s)
		// Typed by hand, the speed must be the Iran server's.
		if !chooseSpeed(&s) {
			return
		}
		useKharejAddr(&s, kharejAddr)
		askConnectionOptions(&s, remotePort)
	}

	ApplyPreset(&s, choosePreset(s.Transport))
	if tui.Confirm("Fine-Tune The Advanced Settings", false) {
		applyManualTuning(&s)
	}

	summariseReverse(s, "", "")
	if !tui.Confirm("Create This Tunnel", true) {
		return
	}
	if finishSetup(s) {
		tui.PressEnter()
	}
}

// askConnectionOptions is the kharej's optional connectivity: a proxy to reach
// Iran through, an interface to leave by, and backup addresses. Most tunnels
// need none of it, so it is one question that defaults to no.
func askConnectionOptions(s *TunnelSpec, remotePort string) {
	if !tui.Confirm("Optional Connection Settings (Proxy, Interface, Backup Addresses)", false) {
		return
	}
	// A TCP proxy cannot relay the datagram transports' UDP.
	if !isDatagram(s.Transport) {
		for {
			raw := strings.TrimSpace(tui.PromptDefault("Proxy URL (socks5://… Or http://…, Blank = None)", ""))
			if raw == "" {
				break
			}
			if _, err := network.ParseProxy(raw); err != nil {
				tui.Error(fmt.Sprintf("%v", err))
				continue
			}
			s.Proxy = raw
			break
		}
		// Only worth asking on a machine with somewhere else to go.
		if names := routableInterfaces(); len(names) > 1 {
			tui.Info("Interfaces: " + strings.Join(names, ", "))
			for {
				raw := strings.TrimSpace(tui.PromptDefault("Interface (Blank = Automatic)", ""))
				if raw == "" {
					break
				}
				if _, err := net.InterfaceByName(raw); err != nil {
					tui.Error(fmt.Sprintf("No such interface: %v", err))
					continue
				}
				s.Interface = raw
				break
			}
			s.LocalAddr = strings.TrimSpace(tui.PromptDefault("Source Address (Optional)", s.LocalAddr))
		}
	}

	// Tried in turn when the main address stops answering; a bare IP reuses
	// the main port.
	if raw := strings.TrimSpace(tui.PromptDefault("Backup Addresses (Comma Separated, Optional)", "")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if _, _, err := net.SplitHostPort(part); err != nil {
				part = net.JoinHostPort(strings.Trim(part, "[]"), remotePort)
			}
			s.FallbackAddrs = append(s.FallbackAddrs, part)
		}
	}
	if len(s.FallbackAddrs) > 0 {
		// Every address must reach the SAME server — a second IP of it,
		// another port, or a CDN edge in front of it.
		if !supportsAddressHealth(s) {
			tui.Info("Automatic Failover Is Not Offered On This Transport (No TCP Port To Check); A Backup Is Still Tried When A Connection Fails.")
			s.LoadBalance = tui.Confirm("Load Balance Over All Addresses", false)
		} else if tui.Confirm("Automatic Failover To The Healthiest Address", false) {
			s.HealthFailover = true
		} else {
			s.LoadBalance = tui.Confirm("Load Balance Over All Addresses", false)
		}
	}
}

// setupClientFromLink builds the kharej side from the Iran server's setup
// link: the token, the port, the transport and every paired setting come
// from it, and only a name is asked.
func setupClientFromLink(chosen string) {
	link, err := DecodeShareLink(FindSetupLink(tui.Prompt("Setup Link: ")))
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	if link.Kind != "reverse" || !strings.EqualFold(link.From, "iran") {
		tui.Error("This link is for the " + link.PeerSide() + " side of a " + link.Kind +
			" tunnel, not for the kharej side of a reverse one.")
		tui.PressEnter()
		return
	}
	if tr := linkTransport(link); tr != chosen {
		tui.Warn("This link is for a " + transportLabel(tr) + " tunnel, not " + transportLabel(chosen) +
			" — setting up " + transportLabel(tr) + ", as the Iran server has it.")
	}

	host := strings.Trim(strings.TrimSpace(link.Host), "[]")
	if host == "" {
		host = strings.Trim(strings.TrimSpace(tui.Prompt("Iran IP Or Domain: ")), "[]")
		if host == "" {
			tui.Error("An address is required.")
			tui.PressEnter()
			return
		}
	}

	s := reverseClientFromLink(link, host)
	s.Name = uniqueName(tui.PromptDefault("Tunnel Name", s.Name))
	switch {
	case s.LocalAddr != "":
		tui.Info("Iran: " + host + " · This Server: " + s.LocalAddr + " (From The Link) — The Tunnel Leaves By It.")
	case link.KharejAddr != "":
		tui.Warn("The Link Names " + link.KharejAddr + " As This Server's Address, But It Is Not On This Machine — The Route Chooses.")
	}

	// What the link cannot carry, because it is this side's own answer: a CDN
	// edge to reach Iran through, PCK's flag pattern and interface, a proxy or
	// backup addresses. The same questions the manual path asks.
	if isWS(s.Transport) {
		s.EdgeIP = strings.TrimSpace(tui.PromptDefault("Edge IP (Optional, For A CDN)", ""))
	}
	askPck(&s)
	if !managedTransport(link.Tr) {
		askConnectionOptions(&s, link.Port)
	}

	summariseReverse(s, "", "")
	if !tui.Confirm("Create This Tunnel", true) {
		return
	}
	if err := prepareManagedLink(s, link); err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	if finishSetup(s) {
		scheduleFromLink(s.Name, link)
		tui.Info("Comes Up When It Reaches The Iran Server.")
		tui.PressEnter()
	}
}

// reverseClientFromLink is the kharej's spec, mirrored from the Iran server's
// link. Pure, so the mirroring can be tested without a terminal.
func reverseClientFromLink(link ShareLink, host string) TunnelSpec {
	s := TunnelSpec{
		Role:       "client",
		Transport:  link.Tr,
		RemoteAddr: net.JoinHostPort(host, link.Port),
		Token:      link.Tok,
		Name:       peerName(link),
	}
	// The Iran default "server-443" would suggest "server-443-kharej"; the
	// kharej's own default is "client-443".
	if strings.HasPrefix(link.Name, "server-") || s.Name == "" || !validName(s.Name) {
		s.Name = "client-" + link.Port
	}
	preset := link.Preset
	if preset == "" {
		preset = PresetTurbo
	}
	ApplyPreset(&s, preset)
	// What the two ends must agree on, taken as the Iran server has it rather
	// than as this side's preset would have it.
	s.MSS = link.MSS
	s.SimpleAuth = link.SimpleAuth
	if link.PeerAuth {
		s.PeerAuth = network.PeerAuthRequired
	}
	// A link that names no version comes from a tunnel whose config has none,
	// which the plain engine runs as 1.
	if link.MuxVer > 0 {
		s.MuxVersion = link.MuxVer
	} else if PlainMux(s.Transport) {
		s.MuxVersion = 1
	}
	s.Encryption = link.encryptionOf()
	if _, _, ok := experimentalBase(link.Tr); ok {
		_ = switchTransport(&s, link.Tr) // its engine transport and encryption
	}
	s.Speed = link.speedOf()
	s.SetSpeed(s.Speed.SpeedMode())
	if link.Tr == "kcp" {
		s.KCPDataShards, s.KCPParityShards = link.FECData, link.FECParity
	}
	// The Iran server's other addresses are this side's backups from the day
	// it is made, tried in turn when the main one stops answering.
	for _, h := range link.Hosts {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(h); err != nil {
			h = net.JoinHostPort(strings.Trim(h, "[]"), link.Port)
		}
		s.FallbackAddrs = append(s.FallbackAddrs, h)
	}
	if len(s.FallbackAddrs) > 0 && supportsAddressHealth(&s) {
		s.HealthFailover = true
	}
	// The carrier chain is paired: the kharej sweeps the list the Iran side
	// holds, in the same order.
	s.FallbackTransports = append([]string(nil), link.Fallbacks...)
	s.FallbackDwell = link.Dwell
	if edge := strings.TrimSpace(link.Edge); edge != "" && isWS(link.Tr) && net.ParseIP(edge) != nil {
		s.EdgeIP = edge
	}
	if managedTransport(link.Tr) {
		managedClientFromLink(&s, link, host)
	} else {
		useKharejAddr(&s, link.KharejAddr)
	}
	return s
}

// useKharejAddr leaves by the address the Iran side was told this server has,
// when it is one of this machine's own: on a server with several addresses the
// tunnel then leaves from that one rather than the route's default. An address
// that is not on this machine — a NAT's outside address, a typo — is left
// alone, because binding to it would stop the tunnel from connecting at all.
func useKharejAddr(s *TunnelSpec, addr string) {
	addr = strings.Trim(strings.TrimSpace(addr), "[]")
	if addr == "" || s.LocalAddr != "" || net.ParseIP(addr) == nil || !localAddrExists(addr) {
		return
	}
	s.LocalAddr = addr
}

// pendingReverseLink is the setup link the Iran tunnel will have once it is
// written, built from the config about to be written, with the address the
// kharej dials. Empty when it cannot be built; the link is then under Manage.
func pendingReverseLink(s TunnelSpec, host string, extras linkExtras) string {
	var c config.Config
	if _, err := toml.Decode(s.Render(), &c); err != nil {
		return ""
	}
	link, err := shareLinkWith(s.Name, host, c, extras)
	if err != nil {
		return ""
	}
	return link
}

// summariseReverse is the one screen before "Create This Tunnel": the
// transport in the menu's words, one fact a line, and on Iran the kharej's
// setup link under it.
func summariseReverse(s TunnelSpec, host, link string) {
	row := func(label, value string) {
		fmt.Printf("%s%-16s:%s %s\n", tui.Gray, label, tui.Reset, tui.Color(tui.White, value))
	}
	fmt.Println()
	tui.Rule()
	if s.Role == "server" {
		tui.Title("Reverse " + transportLabel(selectedTransport(s)))
	} else {
		tui.Title("Reverse " + transportLabel(selectedTransport(s)) + " (Kharej)")
	}
	fmt.Println()

	if s.Role == "server" {
		row("Listens On", managedEndpoint(s))
		switch {
		case s.XrayServer.Vision():
			row("Cover Site", s.XrayServer.Target)
		case s.XrayServer.Enabled():
			row("TLS Name", s.XrayServer.ServerName)
			row("Certificate", managedCertLabel(s.XrayServer.Certificate))
		case s.NaiveServer.Enabled():
			row("Certificate", managedCertLabel(s.NaiveServer.Certificate))
		}
		if host != "" {
			row("Kharej Dials", net.JoinHostPort(host, addrPort(managedEndpoint(s))))
		}
		ports := strings.Join(s.Ports, ", ") + "  (" + portProtocolLabel(s.PortProtocol()) + ")"
		row("Forwarded Ports", ports)
		row("Kharej Serves", strings.Join(forwardTargets(s.Ports), ", "))
		if ports := chameleonPorts(s.Encryption); len(ports) > 0 {
			row("Cover Ports", strings.Join(ports, ", ")+"  (open them too)")
		}
		if s.Encryption.Encrypted() && experimentalOf(s.Transport, s.Encryption.EncryptionMode()) == "" {
			row("Encryption", encryptionLabel(s.Encryption.EncryptionMode()))
		}
		if s.Speed.Stripes() > 0 {
			row("Speed", speedLabel(s.Speed))
		}
		if needsTLS(s.Transport) {
			switch {
			case s.ACMEDomain != "":
				row("TLS", "Let's Encrypt for "+s.ACMEDomain)
			case strings.HasPrefix(s.TLSCert, app.ConfigDir):
				row("TLS", "Self-Signed")
			case s.TLSCert != "":
				row("TLS", s.TLSCert)
			}
		}
		if s.ProxyProtocol {
			row("Real Client IP", "PROXY protocol on")
		}
	} else {
		row("Dials", managedEndpoint(s))
		if s.XrayClient.Vision() {
			row("Cover Site", s.XrayClient.ServerName)
		}
		if managedTransport(selectedTransport(s)) && s.Encryption.Encrypted() {
			row("Encryption", encryptionLabel(s.Encryption.EncryptionMode()))
		}
		if s.Speed.Stripes() > 0 {
			row("Speed", speedLabel(s.Speed))
		}
		if s.EdgeIP != "" {
			row("Edge IP", s.EdgeIP)
		}
		if s.Proxy != "" {
			row("Proxy", s.Proxy)
		}
		if len(s.FallbackAddrs) > 0 {
			mode := "failover"
			switch {
			case s.HealthFailover:
				mode = "healthiest first"
			case s.LoadBalance:
				mode = "load balanced"
			}
			row("Backup Addresses", strings.Join(s.FallbackAddrs, ", ")+"  ("+mode+")")
		}
	}
	if s.SimpleAuth {
		row("Simple Auth", "on")
	}
	if len(s.PckFlags) > 0 {
		row("Flag Pattern", strings.Join(s.PckFlags, ","))
	}
	row("Tuning", presetLabel(s.Preset))
	row("Config File", app.ConfigPath(s.Name))
	if managedTransport(selectedTransport(s)) {
		internal := s.BindAddr
		if s.Role == "client" {
			internal = s.RemoteAddr
		}
		row("Internal Target", internal)
		tui.Info("Kharej Must Use The Same Internal Port, Security Token And HTTPS Credentials.")
		tui.Info("Use Iran's Setup Link On Kharej To Copy The Paired HTTPS Settings.")
	}
	if link != "" {
		printLinkBlock(link, "sudo backpack → Setup Kharej → Reverse → Setup Link")
	}
	tui.Rule()
	fmt.Println()
}

// forwardTargets is each mapping as "exposed → what the kharej must have
// listening", the one line that settles where a bare "443" goes.
func forwardTargets(ports []string) []string {
	var out []string
	for _, p := range ports {
		exposed, dest, found := strings.Cut(strings.TrimSpace(p), "=")
		exposed = strings.TrimSpace(exposed)
		if !found {
			out = append(out, exposed+" → 127.0.0.1:"+exposed)
			continue
		}
		var parts []string
		for _, d := range strings.Split(strings.TrimSpace(dest), "|") {
			if d = strings.TrimSpace(d); d == "" {
				continue
			}
			if !strings.Contains(d, ":") {
				d = "127.0.0.1:" + d
			}
			parts = append(parts, d)
		}
		out = append(out, exposed+" → "+strings.Join(parts, "|"))
	}
	return out
}

// reverseBusyPorts lists the forwarded ports this Iran server could not listen
// on: one something on this machine already holds, or one that is the tunnel's
// own port. The direct wizard has refused these since v1.8.4 (busyForwardPorts);
// the reverse one wrote the tunnel anyway and its listener failed to bind.
func reverseBusyPorts(specs []string, bindAddr, transport string) []string {
	bindHost, bindPort, _ := net.SplitHostPort(bindAddr)
	wildcard := func(h string) bool { return h == "" || h == "0.0.0.0" || h == "::" }
	var busy []string
	for _, spec := range specs {
		local, _, _ := strings.Cut(strings.TrimSpace(spec), "=")
		local = strings.TrimSpace(local)
		host, lo, hi := "", local, local
		if h, p, err := net.SplitHostPort(local); err == nil {
			host, lo, hi = h, p, p
		} else if a, b, ok := strings.Cut(local, "-"); ok {
			lo, hi = strings.TrimSpace(a), strings.TrimSpace(b)
		}
		from, err1 := strconv.Atoi(lo)
		to, err2 := strconv.Atoi(hi)
		if err1 != nil || err2 != nil || to < from {
			continue // validatePortSpecs has already said so
		}
		for p := from; p <= to; p++ {
			port := strconv.Itoa(p)
			// The tunnel's own listener is not up yet, so asking the kernel
			// would say the port is free. A datagram transport listens on UDP
			// and leaves the TCP port to the forward.
			if !isDatagram(transport) && port == bindPort &&
				(wildcard(bindHost) || wildcard(host) || bindHost == host) {
				busy = append(busy, port)
				continue
			}
			if portHeld(net.JoinHostPort(host, port)) {
				busy = append(busy, port)
			}
		}
	}
	return busy
}

// tunnelListenHeld reports whether something already listens where this
// transport's Iran end would. xDi rides in ICMP and spoofing sends raw packets,
// so neither needs a port of its own.
func tunnelListenHeld(transport, addr string) bool {
	switch {
	case transport == "xdi" || transport == "spoof":
		return false
	case isDatagram(transport) && transport != "pck":
		return udpHeld(addr)
	}
	return portHeld(addr)
}

// busyTunnelPort is the port the tunnel itself could not listen on — its tunnel
// port, or one of Chameleon's own — or "". Such a tunnel was written, started,
// and died in its log.
func busyTunnelPort(s TunnelSpec) string {
	if s.Role != "server" {
		return ""
	}
	if addr := managedEndpoint(s); tunnelListenHeld(s.Transport, addr) {
		return addrPort(addr)
	}
	for _, p := range chameleonPorts(s.Encryption) {
		if portHeld(net.JoinHostPort(addrHost(s.BindAddr, ""), p)) {
			return p
		}
	}
	return ""
}

// finishSetup persists the tunnel, applies system-level tuning, and reports
// the result. It reports false, having said why and waited for Enter, when
// the tunnel was not created; on success the caller finishes the screen.
func finishSetup(s TunnelSpec) bool {
	// The same refusal the panel makes, at the same point: before anything is
	// written. Two creation paths that disagree about what is allowed is how a
	// check ends up covering half the product — see portClash for what this is
	// for.
	addr := s.BindAddr
	if s.Role == "client" {
		addr = s.RemoteAddr
	}
	why := ""
	if s.Role == "client" && managedTransport(selectedTransport(s)) {
		// The loopback address identifies a target on Iran, not this host's
		// outgoing channel. Different HTTPS endpoints may share that port.
		why = managedEndpointClash(s)
	} else {
		why = portClash(s.Role, addr, s.Name)
	}
	if why == "" {
		if p := busyTunnelPort(s); p != "" {
			why = fmt.Sprintf("Port %s is already in use by another program on this server.", p)
		}
	}
	if why != "" {
		fmt.Println()
		tui.Error(why)
		fmt.Println()
		tui.Info("Nothing Written — Run Setup Again With Another Port.")
		tui.PressEnter()
		return false
	}

	tui.Info("Applying Network Optimizations...")
	optimize.ApplyQuiet(ReservedPorts())

	service, err := s.Save()
	if err != nil {
		tui.Error("Failed to create tunnel: " + err.Error())
		tui.PressEnter()
		return false
	}

	fmt.Println()
	if IsActive(service) {
		tui.Success(fmt.Sprintf("Tunnel %q Is Running (%s).", s.Name, service))
	} else {
		tui.Warn(fmt.Sprintf("Tunnel %q Created But Not Active — Check Its Log.", s.Name))
	}
	return true
}

// chameleonOwnPorts is what the wizard suggests for the covers that get a
// port of their own, in ChameleonCoverNames order after Ledger, which keeps
// the tunnel port: ports other HTTPS and plain services use.
var chameleonOwnPorts = []int{2083, 2087, 8443, 2053, 2096, 8880, 2052, 2082}

// askChameleonCovers asks where Chameleon's covers listen: Ledger on the
// tunnel port and Sudoku, its entropy layout and Stealth+ on ports of their
// own (free ones suggested), or all four on the tunnel port. The kharej,
// typed by hand, gives the ports as the Iran server has them.
func askChameleonCovers(s *TunnelSpec, tunnelPort string, iran bool) bool {
	own := []string{config.CoverSudoku, config.CoverEntropy, config.CoverStealth}
	question := "Ports For Sudoku, Entropy, Stealth+ (Empty: All On The Tunnel Port)"
	suggest := ""
	if iran {
		if !tui.Confirm("Give Each Cover A Port Of Its Own", true) {
			s.Encryption.Chameleon = nil
			return true
		}
		question = "Ports For Sudoku, Entropy, Stealth+"
		var free []string
		for _, p := range chameleonOwnPorts {
			if ps := strconv.Itoa(p); ps != tunnelPort && !portHeld(net.JoinHostPort("", ps)) {
				free = append(free, ps)
			}
			if len(free) == len(own) {
				break
			}
		}
		suggest = strings.Join(free, ", ")
	}
	answer := strings.TrimSpace(tui.PromptDefault(question, suggest))
	if answer == "" {
		s.Encryption.Chameleon = nil
		return true
	}
	ports := strings.FieldsFunc(answer, func(r rune) bool { return r == ',' || r == ' ' })
	if len(ports) != len(own) {
		tui.Error(fmt.Sprintf("Give %d ports, one for each of Sudoku, Entropy and Stealth+.", len(own)))
		return false
	}
	list := []string{config.CoverLedger}
	for i, p := range ports {
		if !validPort(p) || p == tunnelPort || slices.Contains(ports[:i], p) {
			tui.Error(p + " Is Not A Free Port Of Its Own.")
			return false
		}
		if iran && portHeld(net.JoinHostPort("", p)) {
			tui.Error(p + " Is Already In Use On This Server.")
			return false
		}
		list = append(list, own[i]+":"+p)
	}
	s.Encryption.Chameleon = list
	return true
}

// chameleonPorts is the ports Chameleon's covers have of their own.
func chameleonPorts(e config.EncryptionConfig) []string {
	if e.EncryptionMode() != config.EncChameleon {
		return nil
	}
	var out []string
	for _, item := range e.Chameleon {
		if _, p, ok := strings.Cut(item, ":"); ok {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return out
}

// forwardsPort reports whether one of the forwarded port specs listens on
// port.
func forwardsPort(specs []string, port string) bool {
	n, err := strconv.Atoi(port)
	if err != nil {
		return false
	}
	for _, spec := range specs {
		local, _, _ := strings.Cut(strings.TrimSpace(spec), "=")
		local = strings.TrimSpace(local)
		if _, p, err := net.SplitHostPort(local); err == nil {
			local = p
		}
		lo, hi, isRange := strings.Cut(local, "-")
		if !isRange {
			hi = lo
		}
		from, err1 := strconv.Atoi(strings.TrimSpace(lo))
		to, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 == nil && err2 == nil && from <= n && n <= to {
			return true
		}
	}
	return false
}

// askKharejAddress asks for the kharej server's own address, the second of the
// two a setup asks for. It is optional: blank records nothing, and the link then
// leaves the kharej to its own default route. A server with several addresses is
// where it matters — the link tells the kharej which one to leave by.
func askKharejAddress() string {
	for {
		raw := tui.PromptDefault("Kharej IP Or Domain (Blank = Not Recorded)", "")
		a, err := cleanAddress("the kharej address", raw)
		if err == nil {
			return a
		}
		tui.Error(err.Error())
	}
}

// askOwnAddress asks this kharej server's own address, to leave by when the
// server has several. Blank leaves it to the route; an address that is not on
// this machine is refused at once, because binding to it would stop the tunnel
// from connecting.
func askOwnAddress() string {
	for {
		raw := tui.PromptDefault("This Server's IP (Blank = Automatic)", "")
		a, err := cleanAddress("this server's address", raw)
		switch {
		case err != nil:
			tui.Error(err.Error())
		case a == "":
			return ""
		case net.ParseIP(a) == nil || !localAddrExists(a):
			tui.Error(a + " Is Not An Address On This Server.")
		default:
			return a
		}
	}
}
