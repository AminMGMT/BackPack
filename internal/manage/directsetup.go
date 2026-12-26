package manage

import (
	"fmt"
	"math"
	"net"
	"os"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/optimize"
	"github.com/backpack/backpack/internal/snispoof"
	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/tunnel/l3"
	"github.com/backpack/backpack/internal/tunnel/paqet"
)

// The direct tunnel wizard.
//
// Nobody should have to write TOML. This asks the questions in the order the
// answers depend on each other, and writes the file itself.
//
// The order matters and is not the reverse wizard's. There, the transport is
// chosen first because every transport works. Here, the answers narrow each
// other: which machine you are on decides which questions are even asked, and
// a layer-3 tunnel cannot run over a reliable transport at all, so only the
// datagram carriers are offered. Asking in dependency order means an
// impossible combination is never offered, rather than offered and then
// rejected.
//
//	1. which machine  — Iran or kharej
//	2. how it travels — pck, xdi, sni, spoof, or kernel GRE
//	3. the details    — ports, addresses, whatever the choices above imply
//
// (There used to be a step between the first two, forwarded ports or a full IP
// tunnel. The first was the [direct] stream tunnel, which the wizard stopped
// offering in v1.7.3 and v2.0.0 removed.)
//
// Geography is the user-facing name throughout. It is what stays true in both
// directions: Iran exposes the ports either way, and only who dials changes.
// "server" and "client" would be actively misleading here, because in a direct
// tunnel the Iran machine is the one that dials.

// Which machine this is running on is settled by the menu entry the operator
// chose — Setup Iran or Setup Kharej — so nothing here asks it again. See
// setupentry.go for the two ways in.

// ---------------------------------------------------------------- shared

// askSharedToken settles the one value both machines must hold identically.
//
// It is asked differently on the two sides, and that asymmetry is the whole
// point. Offering a freshly generated token as the default on both ends means
// somebody sets up the first machine, presses Enter, sets up the second,
// presses Enter again — and now the two tokens differ. Nothing says so: a
// mismatched token is answered with silence by design, so the tunnel looks
// exactly like a blocked port, which is the single most expensive way this can
// go wrong.
//
// So only one side offers one, and it is the Iran side: that is where the
// tunnel is set up first, since it is the side that knows the kharej's address,
// and it hands the token over inside the setup link it prints (sharelink.go). The
// kharej, set up by hand, is asked for the Iran server's token with no default
// to accept by reflex.
func askSharedToken(side directSide) (string, bool) {
	fmt.Println()

	if side == sideIran {
		// Enter takes the generated one; the setup link carries it to kharej.
		token := strings.TrimSpace(tui.PromptDefault("Security Token", randomToken(64)))
		if token == "" {
			tui.Error("A token is required.")
			tui.PressEnter()
			return "", false
		}
		return token, true
	}

	// No default here: a token that does not match looks identical to a
	// blocked port, because a wrong one is answered with silence.
	token := strings.TrimSpace(tui.Prompt("Security Token (From The Iran Server): "))
	if token == "" {
		fmt.Println()
		tui.Error("Set up the Iran server first — its setup link fills this side in.")
		tui.PressEnter()
		return "", false
	}
	return token, true
}

// ---------------------------------------------------------------- layer 3

// setupL3 builds an [l3] tunnel: a private network between the two servers.
func setupL3(side directSide) {
	fmt.Println()
	carrier, native, ok := askSetupCarrier()
	if !ok {
		return
	}
	// AmneziaWG and the kernel tunnels are direct tunnels with their own
	// wizards: the carrier list is where they are chosen, as in the panel.
	switch native {
	case NativeAWG:
		setupAWG(side)
		return
	case nativeKernelChoice:
		setupKernel(side)
		return
	}
	// The Iran side decides everything the two ends must agree on and hands
	// it over as one setup link (see sharelink.go). Typing it in by hand stays
	// possible, for a code that cannot be carried across, but it is the
	// second choice rather than the only one.
	if side == sideKharej {
		switch tui.ChooseOpt("How Do You Want To Set Up This Side?", []tui.Option{
			{Title: "Setup Link", Desc: "recommended — paste the Iran server's link"},
			{Title: "Manual", Desc: "type the port, addresses and token"},
		}) {
		case 0:
			setupL3FromLink(carrier)
			return
		case 1:
		default:
			return
		}
	}
	// A kernel GRE link has its own, shorter set of questions: no port, no
	// token, no error correction, and the other server's real address on both
	// sides. See directgre.go.
	if l3.KernelCarrier(carrier) {
		setupGRE(side)
		return
	}
	// MASQUE's Iran end listens, which is the other way round from every
	// carrier below, so it has its own short flow: see masquesetup.go.
	if carrier == l3.CarrierMasque {
		setupMasque(side)
		return
	}
	// PCK forwards ports over KCP and has no TUN: none of the questions below
	// about interfaces, addresses, MTU or error correction apply. See directpck.go.
	if carrier == l3.CarrierPck {
		setupPck(side)
		return
	}

	// There is nothing to ask about the encapsulation. Every direct tunnel is
	// GRE inside the Noise session — the framing Backpack writes itself, not
	// the kernel's protocol 47 — and offering a choice between that and IPIP
	// was offering four bytes of saving in exchange for one more decision and
	// one more thing the two ends can silently disagree about. The engine still
	// reads "ipip" from a config that has it as GRE, so nothing already built
	// stops loading — but both ends have to be updated together, which the
	// handshake says plainly if they are not.
	const encap = "gre"
	greKey := uint32(0)

	cfg := l3Spec{Side: side, Carrier: carrier, Encap: encap, GREKey: greKey}
	var own, ownRecord string
	cfg.Name, own, ownRecord = askDirectIdentity(side, carrier)
	// Chosen against what is already on the machine, so a second tunnel does
	// not land on the first one's subnet. See freeL3Subnet. On Iran they are
	// not asked at all — the code carries them to kharej — and can be changed
	// under the advanced settings.
	cfg.LocalIP, cfg.PeerIP = freeL3Subnet(side)

	// The Iran side dials out, which is the whole point of "direct". Its
	// questions are short and in the order an operator has the answers:
	// where, which port, what to forward, then the name and the token.
	if side == sideIran {
		host := tui.Prompt("Kharej IP Or Domain: ")
		if strings.TrimSpace(host) == "" {
			tui.Error("An address is required.")
			tui.PressEnter()
			return
		}
		offered := "9000"
		if usesPckPort(carrier) {
			offered = suggestPckPort(strings.TrimSpace(host))
		}
		port := tui.PromptDefault("Tunnel Port", offered)
		if !validPort(port) {
			tui.Error("Invalid port.")
			tui.PressEnter()
			return
		}
		if err := refuseDialledPckPort(carrier, strings.TrimSpace(host), port); err != nil {
			tui.Error(err.Error())
			tui.PressEnter()
			return
		}
		cfg.Addr = net.JoinHostPort(strings.TrimSpace(host), port)

		// Ports over a layer-3 tunnel are optional: without them it is a
		// plain private network (TUN) and routes whatever it is given.
		if raw := tui.Prompt("Forwarded Ports (Blank For TUN): "); strings.TrimSpace(raw) != "" {
			cfg.Ports = parsePorts(raw)
			if err := validatePortSpecs(cfg.Ports); err != nil {
				tui.Error(err.Error())
				tui.PressEnter()
				return
			}
		}
	} else {
		offered := "9000"
		if usesPckPort(carrier) {
			offered = suggestPckPort("")
		}
		port := tui.PromptDefault("Tunnel Port", offered)
		if !validPort(port) {
			tui.Error("Invalid port.")
			tui.PressEnter()
			return
		}
		if err := refuseTakenPckPort(carrier, port); err != nil {
			tui.Error(err.Error())
			tui.PressEnter()
			return
		}
		cfg.Addr = net.JoinHostPort("0.0.0.0", port)

		// Exactly as the Iran server printed them: this machine's comes first.
		cfg.LocalIP = tui.PromptDefault("This Server's Tunnel Address", cfg.LocalIP)
		cfg.PeerIP = tui.PromptDefault("The Iran Server's Tunnel Address", cfg.PeerIP)
		for l3.CheckTunnelEnds(cfg.LocalIP, cfg.PeerIP) != nil {
			tui.Error("The Iran server's address cannot be this machine's own (" +
				hostOnly(cfg.LocalIP) + "). It is the address the Iran server has on the tunnel.")
			cfg.PeerIP = tui.PromptDefault("The Iran Server's Tunnel Address", "")
		}
	}

	if !askL3Token(&cfg) {
		return
	}

	if side == sideIran && len(cfg.Ports) > 0 {
		proto, ok := askPortProtocol(allPortProtocols, config.PortsTCP)
		if !ok {
			return
		}
		cfg.SetPortProtocol(proto)
		// A second kharej asking for the first one's ports means "serve them
		// from both", not "fail to bind". See l3share.go. Asked after UDP,
		// because a shared port takes this tunnel's answer to it.
		cfg.Ports = offerL3Sharing(cfg)
		if busy := busyForwardPorts(cfg.Ports, cfg.PeerIP); len(busy) > 0 {
			tui.Error("Already in use on this server: " + strings.Join(busy, ", ") +
				" — the web panel's own port is the usual one. Pick other ports.")
			tui.PressEnter()
			return
		}
	}

	if !askL3CarrierExtras(&cfg, side) {
		return
	}

	askL3FEC(&cfg, side)

	cfg.MTU, cfg.Iface = defaultL3MTU, freeL3Iface()
	chooseL3Preset(false).apply(&cfg)
	if tui.Confirm("Fine-Tune The Advanced Settings", false) {
		askL3Advanced(&cfg, side, side == sideIran)
	}

	// The Iran side shows the kharej's setup link before anything is written,
	// so the whole tunnel — and what to paste on the other server — is on one
	// screen when the operator says yes.
	link := ""
	var extras linkExtras
	extras.own = ownRecord
	if side == sideIran {
		extras.restartHours, extras.restartMinute = askScheduledRestart()
		// The spoof carrier's kharej cannot learn this server's real address
		// from packets that carry a forged one, so the link takes it along.
		// An address typed above is the one it names.
		host := own
		if carrier == "spoof" && host == "" {
			host = linkHost()
		}
		link = pendingShareLinkFrom(cfg, host, extras)
	}
	summariseL3(cfg, link)
	if extras.restartHours > 0 {
		tui.Info("Scheduled Restart: " + scheduleLabel(extras.restartHours, extras.restartMinute))
	}
	if !tui.Confirm("Create This Tunnel", true) {
		return
	}
	if writeAndStart(cfg.Name, cfg.Render(), cfg.Side, cfg.Token, link != "") {
		applyLinkExtras(cfg.Name, extras)
		tui.PressEnter()
	}
}

// pendingShareLink is the setup link the tunnel will have once it is written,
// built from the config the wizard is about to write. Empty if it cannot be
// built, in which case the link is printed after the tunnel is created, from
// the file, as before.
func pendingShareLink(cfg l3Spec, extras linkExtras) string {
	return pendingShareLinkFrom(cfg, "", extras)
}

// pendingShareLinkFrom is pendingShareLink carrying this server's address.
func pendingShareLinkFrom(cfg l3Spec, host string, extras linkExtras) string {
	var c config.Config
	if _, err := toml.Decode(cfg.Render(), &c); err != nil {
		return ""
	}
	link, err := shareLinkWith(cfg.Name, host, c, extras)
	if err != nil {
		return ""
	}
	return link
}

// askL3CarrierExtras asks the questions only some carriers have. It reports
// false when the setup cannot go on.
func askL3CarrierExtras(cfg *l3Spec, side directSide) bool {
	// The SNI carrier has one question: which name to announce. It matters
	// more than most defaults do — the whole technique is that the box in
	// front already lets that name through, and which names those are is a
	// property of the route rather than of this program.
	// The kharej takes it from the link, so the two announce the same name.
	if cfg.Carrier == "sni" && (side == sideIran || cfg.SNIDomain == "") {
		cfg.SNIDomain = strings.ToLower(strings.TrimSpace(
			tui.PromptDefault("SNI Domain (A Site Your Route Reaches)", orDefault(cfg.SNIDomain, snispoof.DefaultDomain))))
	}

	// The forged-source carrier has a screen of its own: what the packets
	// should look like, where the replies go, and which address to forge. It
	// used to hang off the reverse spoof transport, which is where all of that
	// explanation was written; the carrier is a direct one now, so the screen
	// came with it. See askSpoofCarrier.
	if cfg.Carrier == "spoof" {
		// On Iran the kharej's real address is the one just given, when it is
		// an address; it is asked only when it is not.
		if side == sideIran {
			if host, _, err := net.SplitHostPort(cfg.Addr); err == nil {
				cfg.Spoof.SpoofPeerIP = ctIPv4(host)
			}
		}
		askSpoofCarrier(&cfg.Spoof, side == sideIran)
		// Whatever the operator chose above, the listening side cannot work out
		// where to answer: every packet it receives carries a forged source. The
		// wizard asks for it, and the engine refuses to start without it, so it
		// is worth not letting the setup finish without it either.
		if side == sideKharej && net.ParseIP(cfg.Spoof.SpoofPeerIP) == nil {
			fmt.Println()
			tui.Error("The Iran server's real IP is required.")
			tui.PressEnter()
			return false
		}
		// The one piece of host setup the tunnel cannot do for itself: a strict
		// reverse-path filter drops every forged-source packet before the tunnel
		// sees it. The peer's real address tells us which interface receives, so
		// the offer names the right one.
		peerReal := cfg.Spoof.SpoofPeerIP
		if side == sideIran {
			if host, _, err := net.SplitHostPort(cfg.Addr); err == nil {
				peerReal = host
			}
		}
		OfferRelaxRPFilter(cfg.Spoof.SpoofInterface, peerReal)
	}
	return true
}

// setupL3FromLink builds the kharej side of a tunnel from the Iran server's
// setup link (sharelink.go). Everything the two ends must agree on comes from
// the link, mirrored by MirrorForPeer; what is this machine's own business —
// the interface, the name — is chosen here.
func setupL3FromLink(chosen string) {
	// The one line the Iran server printed under its summary.
	link, err := DecodeShareLink(FindSetupLink(tui.Prompt("Setup Link: ")))
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	if link.Kind != "direct" || !strings.EqualFold(link.From, "iran") {
		tui.Error("This link is for the " + link.PeerSide() + " side of a " + link.Kind +
			" tunnel, not for the kharej side of a direct one.")
		tui.PressEnter()
		return
	}
	if link.Tr != chosen {
		tui.Warn("This link is for a " + link.Tr + " tunnel, not " + chosen +
			" — setting up " + link.Tr + ", as the Iran server has it.")
	}

	form := MirrorForPeer(link)
	form.Name = uniqueName(tui.PromptDefault("Tunnel Name", form.Name))
	if link.Tr == l3.CarrierPck && !paqet.PcapAvailable {
		tui.Error(paqet.ErrNoPcap.Error())
		tui.PressEnter()
		return
	}
	if l3.KernelCarrier(link.Tr) {
		// The kharej's GRE link names the Iran server's real address, which
		// the link carries — unless it was made where that could not be found.
		tui.Warn(greUnencryptedWarning)
		if strings.TrimSpace(form.ServerAddr) == "" {
			host := strings.Trim(strings.TrimSpace(tui.Prompt("Iran IP Or Domain: ")), "[]")
			if _, err := greCarrierForHost(host, link.Tr); host == "" || err != nil {
				if err == nil {
					err = fmt.Errorf("the Iran server's address is required")
				}
				tui.Error(err.Error())
				tui.PressEnter()
				return
			}
			form.ServerAddr = host
		}
	}
	if link.Tr == l3.CarrierMasque && strings.TrimSpace(form.ServerAddr) == "" {
		// The link names the domain the certificate is for; from one made
		// without it, it is asked.
		form.ServerAddr = strings.Trim(strings.TrimSpace(tui.Prompt("Iran Domain (The Name Its Certificate Is For): ")), "[]")
	}
	if link.Tr == "spoof" {
		// What the link cannot carry is this side's own: the source it forges,
		// its interface — and, from a link made without it, where the Iran
		// server really is, behind its forged sources.
		var own config.SpoofConfig
		own.SpoofPeerIP = form.SpoofPeerIP
		askSpoofLocal(&own, false)
		form.SpoofPeerIP = own.SpoofPeerIP
		if form.Spoof == nil {
			form.Spoof = &SpoofTune{}
		}
		form.Spoof.SrcIPs = strings.Join(spoofSources(own), ", ")
		form.Spoof.Interface = own.SpoofInterface
		OfferRelaxRPFilter(own.SpoofInterface, own.SpoofPeerIP)
	}

	row := func(label, value string) {
		fmt.Printf("%s%-16s:%s %s\n", tui.Gray, label, tui.Reset, tui.Color(tui.White, value))
	}
	fmt.Println()
	tui.Rule()
	tui.Title("Direct " + carrierLabel(link.Tr) + " (Kharej)")
	fmt.Println()
	row("Name", form.Name)
	switch {
	case l3.KernelCarrier(form.Carrier):
		row(greKharejRow(form))
	case form.Carrier == l3.CarrierMasque:
		row("Dials", net.JoinHostPort(form.ServerAddr, form.TunnelPort)+" (UDP, certificate verified)")
	default:
		row("Listens On", "port "+form.TunnelPort)
	}
	if form.Carrier == l3.CarrierPck {
		row("Tuning", presetLabel(orDefault(form.Preset, PresetTurbo))+" — "+pckParamsFor(l3Spec{
			Preset: form.Preset, PckConns: form.PckConns, PckKCPMode: form.PckKCPMode, PckKCPMTU: form.PckKCPMTU,
			PckKCPSndWnd: form.PckKCPSndWnd, PckKCPRcvWnd: form.PckKCPRcvWnd, PckKCPBlock: form.PckKCPBlock,
		}).Summary())
	} else {
		row("Interface", form.LocalIP+" ↔ "+form.PeerIP+" (the Iran server)")
	}
	row("Config File", app.ConfigPath(form.Name))
	tui.Rule()
	fmt.Println()
	if !tui.Confirm("Create This Tunnel", true) {
		return
	}
	service, active, err := applyPeerForm(form)
	if err != nil {
		tui.Error("Failed: " + err.Error())
		tui.PressEnter()
		return
	}
	fmt.Println()
	if active {
		tui.Success("Created And Running: " + service)
	} else {
		tui.Warn("Created, But " + service + " Is Not Running — Check Its Log.")
	}
	scheduleFromLink(form.Name, link)
	if link.Tr == l3.CarrierMasque {
		tui.Info("Dials The Iran Server, Which Must Already Be Listening.")
	} else {
		tui.Info("Comes Up When The Iran Server Dials In.")
	}
	tui.PressEnter()
}

// Picking an interface and a subnet that are not already taken.
//
// A layer-3 tunnel creates a real network interface and claims a real subnet,
// so two of them cannot have the same of either: the second interface fails to
// come up, and the tunnel restarts every five seconds forever with an error
// only visible in the journal.
//
// This is not a hypothetical second tunnel. The GRE key question a few screens
// earlier exists precisely so that several tunnels can run between the same two
// servers, and tells the operator so — offering them "bp0" and "10.10.0.1/30"
// each time would be handing out a collision on the same screen that suggested
// the arrangement.
//
// Existing tunnels are read rather than guessed at. What is already on the
// machine is the only thing that settles this, and an interface a tunnel is not
// currently running still owns its name the moment it starts.

// eachL3Config visits the [l3] table of every tunnel already set up here.
func eachL3Config(visit func(config.L3Config)) {
	for _, t := range List() {
		cfg, err := LoadTunnelConfig(t.Name)
		if err != nil || !cfg.L3.Enabled() {
			continue
		}
		visit(cfg.L3)
	}
}

// existingL3Configs is the [l3] table of every tunnel already set up here.
func existingL3Configs() []config.L3Config {
	var out []config.L3Config
	eachL3Config(func(l config.L3Config) { out = append(out, l) })
	return out
}

// freeL3Iface is the first bpN not already claimed.
func freeL3Iface() string { return freeL3IfaceIn(existingL3Configs()) }

// freeL3IfaceIn is freeL3Iface against a given set of tunnels, so the choice can
// be tested without a machine full of them.
func freeL3IfaceIn(existing []config.L3Config) string {
	used := map[string]bool{}
	for _, l := range existing {
		if l.Carrier == l3.CarrierPck {
			continue // no interface: see directpck.go
		}
		used[orDefault(l.Iface, "bp0")] = true
	}
	for i := 0; i < 256; i++ {
		name := fmt.Sprintf("bp%d", i)
		if !used[name] {
			return name
		}
	}
	return "bp0"
}

// freeL3Subnet is the two ends of the first 10.10.N.0/30 not already claimed,
// returned in this side's order. The two machines have them the other way
// round, which is what the wizard tells the operator on the next screen.
func freeL3Subnet(side directSide) (localIP, peerIP string) {
	return freeL3SubnetIn(existingL3Configs(), side)
}

// freeL3SubnetIn is freeL3Subnet against a given set of tunnels.
func freeL3SubnetIn(existing []config.L3Config, side directSide) (localIP, peerIP string) {
	used := map[string]bool{}
	for _, l := range existing {
		if l.Carrier == l3.CarrierPck {
			continue // no tunnel addresses: see directpck.go
		}
		// The prefix is what collides, not the individual address, so both ends
		// of an existing tunnel mark the same block.
		used[l3Block(l.LocalIP)] = true
		used[l3Block(l.PeerIP)] = true
	}
	for n := 0; n < 256; n++ {
		block := fmt.Sprintf("10.10.%d.", n)
		if used[block] {
			continue
		}
		if side == sideIran {
			return block + "1/30", block + "2"
		}
		return block + "2/30", block + "1"
	}
	if side == sideIran {
		return "10.10.0.1/30", "10.10.0.2"
	}
	return "10.10.0.2/30", "10.10.0.1"
}

// l3Block reduces an address to the "10.10.N." it belongs to, which is the
// granularity two tunnels can collide at.
func l3Block(addr string) string {
	addr, _, _ = strings.Cut(strings.TrimSpace(addr), "/")
	if idx := strings.LastIndex(addr, "."); idx >= 0 {
		return addr[:idx+1]
	}
	return ""
}

// defaultL3MTU is deliberately low. A tunnel whose packets are slightly too
// big does not fail loudly: small things work and downloads stall. Starting
// under the budget and letting an operator raise it once the tunnel is proven
// is the cheaper mistake.
const defaultL3MTU = 1400

// defaultMasqueMTU is lower: MASQUE's QUIC and HTTP/3 framing leaves less of a
// 1500-byte path, and at 1400 every start warned and lowered the interface.
const defaultMasqueMTU = 1320

func l3DefaultMTU(carrier string) int {
	if carrier == l3.CarrierMasque {
		return defaultMasqueMTU
	}
	return defaultL3MTU
}

// askL3Advanced is what sits behind "fine-tune by hand", matching where the
// reverse wizard keeps its own. None of it needs answering.
//
// addresses asks the tunnel addresses here, which the Iran side of the
// link-based flow does: they are chosen there, from the blocks free on the
// Iran server, and the link carries them to kharej. The classic flow asks
// them in the main questions instead.
func askL3Advanced(cfg *l3Spec, side directSide, addresses bool) {
	if addresses {
		fmt.Println()
		cfg.LocalIP = tui.PromptDefault("This Server's Tunnel Address", cfg.LocalIP)
		cfg.PeerIP = tui.PromptDefault("Kharej Tunnel Address", cfg.PeerIP)
		for l3.CheckTunnelEnds(cfg.LocalIP, cfg.PeerIP) != nil {
			tui.Error("The kharej server's address cannot be this server's own (" + hostOnly(cfg.LocalIP) + ").")
			cfg.PeerIP = tui.PromptDefault("Kharej Tunnel Address", "")
		}
	}

	fmt.Println()
	cfg.MTU = tui.PromptInt("Starting MTU", cfg.MTU)
	if !tui.Confirm("Auto MTU (Measure And Correct)", true) {
		off := false
		cfg.AutoMTU = &off
	}

	cfg.Iface = tui.PromptDefault("Interface Name", cfg.Iface)

	fmt.Println()
	cfg.GREKey = askGREKey()

	fmt.Println()
	cfg.MSSClamp = tui.PromptInt("TCP MSS Clamp (0 = From MTU, -1 = Off)", cfg.MSSClamp)

	askL3FECPair(cfg)

	// Only the forwarded ports can be capped: routed traffic goes through the
	// interface and never passes the forwarder, so there is nothing to count.
	if side == sideIran && len(cfg.Ports) > 0 {
		fmt.Println()
		cfg.MaxConnections = tui.PromptInt("Max Connections (0 = No Limit)", cfg.MaxConnections)
		cfg.BandwidthMbps = tui.PromptInt("Bandwidth Mbit/s (0 = No Limit)", cfg.BandwidthMbps)
	}
}

// askL3Carrier offers the direct carriers, in the operator's order: xDi,
// PCK, then IP and SNI spoofing for a route that needs them, then kernel GRE.
//
// A layer-3 tunnel carries IP packets, which already belong to something that
// handles its own loss; stacking that on a retransmitting transport makes
// throughput collapse rather than degrade, so tcp, ws and kcp are not offered
// at all.
func askL3Carrier() (string, bool) {
	// Built from the same list the panel offers, so the two cannot drift: they
	// used to be two literals in two files, which is a difference nobody sees
	// until an operator is told about a carrier one of the screens does not have.
	carriers := DirectCarriers()
	opts := make([]tui.Option, 0, len(carriers))
	for _, c := range carriers {
		desc := c["desc"]
		if c["needsRoot"] != "" {
			desc += " · needs root"
		}
		opts = append(opts, tui.Option{Title: c["label"], Desc: desc})
	}
	i := tui.ChooseOpt("How Should The Packets Travel?", opts)
	if i < 0 || i >= len(carriers) {
		return "", false
	}
	return carriers[i]["value"], true
}

// nativeKernelChoice is the setup list's name for "a kernel tunnel"; setupKernel
// asks which method itself.
const nativeKernelChoice = "kernel"

// askSetupCarrier is askL3Carrier with the two native tunnels at the end, for
// setting a tunnel up. An edit does not offer them: a tunnel is not moved from
// one kind to the other. native is "" for a layer-3 carrier.
func askSetupCarrier() (carrier, native string, ok bool) {
	carriers := DirectCarriers()
	opts := make([]tui.Option, 0, len(carriers)+2)
	for _, c := range carriers {
		desc := c["desc"]
		if c["needsRoot"] != "" {
			desc += " · needs root"
		}
		opts = append(opts, tui.Option{Title: c["label"], Desc: desc})
	}
	opts = append(opts,
		tui.Option{Title: "AmneziaWG", Desc: "independent native IP tunnel — UDP, Linux and TUN required"},
		tui.Option{Title: "Kernel Tunnel", Desc: "FOU-GRE, GUE-IPIP, IPIP, SIT and xGRE, built by the Linux kernel — NOT encrypted"})
	i := tui.ChooseOpt("How Should The Packets Travel?", opts)
	switch {
	case i < 0:
		return "", "", false
	case i < len(carriers):
		return carriers[i]["value"], "", true
	case i == len(carriers):
		return "", NativeAWG, true
	}
	return "", nativeKernelChoice, true
}

// askGREKey is the RFC 2890 key, which both GRE kinds offer and mean the same
// thing by: a number that separates tunnels sharing the same two endpoints.
func askGREKey() uint32 {
	for {
		key := tui.PromptInt("GRE Key (0 = None, Same On Both Ends)", 0)
		// Compared as int64, not int.
		//
		// The upper bound is 2^32-1, which does not fit an int on a 32-bit
		// build — so `key <= 4294967295` was a constant overflow and the whole
		// package refused to compile for 386 and every 32-bit ARM. On a 32-bit
		// machine the prompt cannot return a number that large anyway; widening
		// the comparison keeps the check honest on 64-bit without asking the
		// compiler for something impossible on 32.
		if k := int64(key); k >= 0 && k <= math.MaxUint32 {
			return uint32(k)
		}
		tui.Error("The key must be between 0 and 4294967295.")
	}
}

func askL3Token(cfg *l3Spec) bool {
	token, ok := askSharedToken(cfg.Side)
	cfg.Token = token
	return ok
}

// ---------------------------------------------------------------- summaries

// summariseL3 is the one screen before "Create This Tunnel": short, one fact a
// line, and on Iran the kharej's setup link under it.
//
// The kharej set up by hand is not left out: the link carries its port, its
// addresses and the token, and the same values are under Manage tunnels → the
// tunnel for anyone who types them in.
func summariseL3(cfg l3Spec, link string) {
	row := func(label, value string) {
		fmt.Printf("%s%-16s:%s %s\n", tui.Gray, label, tui.Reset, tui.Color(tui.White, value))
	}
	fmt.Println()
	tui.Rule()
	tui.Title("Direct " + carrierLabel(cfg.Carrier))
	fmt.Println()
	row("Interface", cfg.Iface+"  "+cfg.LocalIP+" ↔ "+hostOnly(cfg.PeerIP))
	kernel := l3.KernelCarrier(cfg.Carrier)
	if kernel {
		greSummaryRows(cfg, row)
	}
	// MASQUE turns round: its certificate is on Iran, so Iran listens.
	dial, listen := "Dials", "Listens On"
	if cfg.Carrier == l3.CarrierMasque {
		dial, listen = listen, dial
	}
	if cfg.Side == sideIran {
		if !kernel {
			row(dial, cfg.Addr)
		}
		ports := "none (TUN)"
		if len(cfg.Ports) > 0 {
			ports = strings.Join(cfg.Ports, ", ")
			ports += "  (" + portProtocolLabel(cfg.PortProtocol()) + ")"
		}
		row("Forwarded Ports", ports)
	} else if !kernel {
		row(listen, cfg.Addr)
	}
	if cfg.FECData > 0 && cfg.FECParity > 0 {
		row("Error Correction", fmt.Sprintf("%d spare per %d", cfg.FECParity, cfg.FECData))
	}
	if cfg.GREKey != 0 && !kernel {
		row("GRE Key", fmt.Sprint(cfg.GREKey))
	}
	row("Tuning", presetLabel(cfg.Preset))
	row("Config File", app.ConfigPath(cfg.Name))
	if link != "" {
		printLinkBlock(link, "sudo backpack → Setup Kharej → Direct → Setup Link")
	}
	tui.Rule()
	fmt.Println()
}

// carrierLabel is the name a carrier has in the menu — PCK, ICMP — so the
// summary says what the operator chose in the words they chose it in.
func carrierLabel(value string) string {
	// One menu entry, GRE, covers both kernel links; the IPv6 one is told apart
	// wherever a tunnel is shown.
	if value == l3.CarrierIP6GRE {
		return "GRE (IPv6)"
	}
	for _, c := range DirectCarriers() {
		if c["value"] == value {
			return c["label"]
		}
	}
	return strings.ToUpper(value)
}

// remindOtherSide says what has to happen on the machine this is not, and
// prints the token so it can be copied.
//
// Printing it here matters more than it looks. The token is offered while it
// is being entered, near the top of a long wizard, and by the time the tunnel
// exists it has scrolled away — leaving an operator who has just been told to
// "use the same token" with no token in front of them. Saying what to do
// without showing what to do it with is how a setup ends in `cat`-ing a config
// file to find the one value the wizard already knew.
func remindOtherSide(side directSide, token string) {
	if side == sideIran {
		tui.Warn("Next: Setup Kharej On The Kharej Server, With This Token.")
	} else {
		tui.Warn("Next: Setup Iran On The Iran Server, With This Token, Address And Port.")
	}
	fmt.Println()
	tui.Info("Token (Copy Exactly):")
	fmt.Println("  " + tui.Color(tui.Bold+tui.White, token))
	fmt.Println()
}

// ---------------------------------------------------------------- writing

// createAndStart puts the rendered config on disk and brings the service up. It
// deliberately mirrors what finishSetup does for a reverse tunnel, so a direct
// tunnel is managed, backed up and deleted by exactly the same machinery. It
// reports false, having already said why and waited for Enter, on a failure.
func createAndStart(name, body string) bool {
	tui.Info("Applying Network Optimizations...")
	optimize.ApplyQuiet(ReservedPorts())

	if err := os.MkdirAll(app.ConfigDir, 0755); err != nil {
		tui.Error("Cannot create the config directory: " + err.Error())
		tui.PressEnter()
		return false
	}
	if err := app.WriteFileAtomic(app.ConfigPath(name), []byte(body), app.TunnelConfigMode); err != nil {
		tui.Error("Cannot write the config: " + err.Error())
		tui.PressEnter()
		return false
	}
	if err := writeUnit(name); err != nil {
		tui.Error("Cannot create the service: " + err.Error())
		tui.PressEnter()
		return false
	}
	if err := DaemonReload(); err != nil {
		tui.Error("systemd reload failed: " + err.Error())
		tui.PressEnter()
		return false
	}

	service := app.ServiceName(name)
	if err := StartService(service); err != nil {
		tui.Error("The tunnel was created but would not start: " + err.Error())
		tui.Warn("Log: journalctl -u " + service + " -n 50")
		tui.PressEnter()
		return false
	}

	fmt.Println()
	if IsActive(service) {
		tui.Success(fmt.Sprintf("Tunnel %q Is Running (%s).", name, service))
	} else {
		tui.Warn(fmt.Sprintf("Tunnel %q Created But Not Active — Log: journalctl -u %s -n 50", name, service))
	}
	return true
}

// writeAndStart creates the tunnel and says what to do on the other server:
// on Iran, paste the setup link.
func writeAndStart(name, body string, side directSide, token string, linkShown bool) bool {
	if !createAndStart(name, body) {
		return false
	}

	// Repeated here, after the tunnel exists, because this is the moment the
	// operator turns to the other machine — and the token they need has been
	// off the screen since the middle of the wizard.
	//
	// A kernel GRE tunnel has no token at all, and printing an empty one under
	// "copy this exactly" would be worse than saying nothing.
	if side == sideIran {
		// The setup link is what the kharej side is built from: everything
		// the two ends must agree on, in one line, so none of it is typed
		// twice. The summary showed it already; it is printed here only when
		// it could not be built before the file existed.
		if linkShown {
			tui.Info("Also Under Manage Tunnels → This Tunnel → Setup Link.")
		} else {
			fmt.Println()
			tui.Rule()
			if !printShareLink(name) && token != "" {
				remindOtherSide(side, token)
			}
		}
	} else {
		fmt.Println()
		tui.Info("Ready — Comes Up When The Iran Server Dials In.")
	}

	return true
}

// defaultL3FEC is the scheme the one-question answer picks.
//
// It comes from RecommendFEC rather than being written again here: that
// function already decides how much parity a given loss deserves, it is tested,
// and the Link Test uses it to retune a tunnel later. An unmeasured path is its
// "not measurable" tier, which is the case the wizard is in — nothing has been
// probed yet. Two places choosing this independently is how they come to
// disagree.
//
// Measured, on a link dropping 20%: an application saw 3.5% loss with this on
// and 39% with it off, for about a third more traffic.
func defaultL3FEC() FECPlan { return RecommendFEC(PathQuality{}) }

// askL3FEC offers forward error correction as one question about the path,
// rather than two numbers about Reed-Solomon.
//
// It is in the main flow rather than behind Fine Tune because it is the answer
// to a symptom people arrive with — a route that drops packets, a game that
// stutters — and because it is paired: the two ends must be set the same, and a
// setting buried in an optional screen is one that gets set on one machine.
func askL3FEC(cfg *l3Spec, side directSide) {
	there := "kharej"
	if side == sideKharej {
		there = "Iran"
	}

	// Worth it on a route that drops packets; about a third more traffic, so
	// pure waste on a clean one — hence the default no. On Iran the setup link
	// carries the answer; a kharej set up by hand must give the same one.
	if side == sideKharej {
		tui.Warn("Answer The Same On The " + titleWord(there) + " Side.")
	}
	if !tui.Confirm("Turn On Error Correction (FEC)", false) {
		return
	}
	plan := defaultL3FEC()
	cfg.FECData, cfg.FECParity = plan.Data, plan.Parity
}

// askL3FECPair is the exact-numbers version for the advanced screen, for a path
// somebody has measured. Zero for either turns it off.
func askL3FECPair(cfg *l3Spec) {
	fmt.Println()
	cfg.FECData = tui.PromptInt("FEC Data Packets (0 = Off, Same On Both Ends)", cfg.FECData)
	cfg.FECParity = tui.PromptInt("FEC Spare Packets", cfg.FECParity)
	if cfg.FECData <= 0 || cfg.FECParity <= 0 {
		cfg.FECData, cfg.FECParity = 0, 0
		tui.Info("FEC Off.")
		return
	}
	if cfg.FECParity >= cfg.FECData {
		tui.Warn("More Spare Than Data — Using The Recommended Pair.")
		plan := defaultL3FEC()
		cfg.FECData, cfg.FECParity = plan.Data, plan.Parity
	}
}

// askDirectIdentity opens a direct tunnel's wizard the way the reverse one
// opens: the tunnel's name, then this server's address when it is the Iran
// side — the kharej reads it from the setup link — and the kharej's own after
// it, which each flow asks as it always did. own is what to put in the link as
// this server's address; record is the part of it worth keeping, which is
// nothing when it is just what detection would have found.
func askDirectIdentity(side directSide, carrier string) (name, own, record string) {
	name = uniqueName(tui.PromptDefault("Tunnel Name", freeName(strings.ToLower(carrier)+"-"+side.String())))
	if side != sideIran {
		return name, "", ""
	}
	detected := PublicIPv4()
	if detected == "-" {
		detected = ""
	}
	for {
		raw := tui.PromptDefault("Iran IP Or Domain (This Server, What The Link Names)", detected)
		a, err := cleanAddress("this server's address", raw)
		if err != nil {
			tui.Error(err.Error())
			continue
		}
		own = a
		break
	}
	if own != detected {
		record = own
	}
	return name, own, record
}
