package manage

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/tunnel/l3"
)

// The MASQUE carrier's setup, from the menu.
//
// MASQUE is the one carrier whose Iran end LISTENS: its listening end needs a
// certificate and key for a name the other end verifies, and a domain points at
// Iran. So everything the direct wizard assumes — Iran dials, kharej waits — is
// the other way round here, which is why it has a short flow of its own. The
// questions are the form the panel fills (NewDirectTunnel), checked by the same
// spec(), so the two cannot disagree about what is refused.
//
// The kharej end is normally the Iran server's setup link (setupL3FromLink),
// which carries the name to verify, the port, the token and the private target.
// What is asked here for the kharej is the manual way, for a link that cannot
// be carried across.

// defaultMasqueTarget is the loopback socket the engine uses when none is set.
const defaultMasqueTarget = "127.0.0.1:62101"

// freeMasqueTarget is a loopback UDP target no tunnel on this machine uses.
// Two MASQUE tunnels on one host must not share one (docs/masque-carrier.md).
func freeMasqueTarget() string {
	used := map[string]bool{}
	eachL3Config(func(l config.L3Config) {
		if strings.EqualFold(strings.TrimSpace(l.Carrier), l3.CarrierMasque) {
			used[l.TargetAddr()] = true
		}
	})
	return nextMasqueTarget(used)
}

// nextMasqueTarget is the first 127.0.0.1 port from 62101 not in used.
func nextMasqueTarget(used map[string]bool) string {
	for p := 62101; p < 62101+1000; p++ {
		t := net.JoinHostPort("127.0.0.1", strconv.Itoa(p))
		if !used[t] {
			return t
		}
	}
	return defaultMasqueTarget
}

// masqueForm is what the wizard collected, as the form the panel sends.
type masqueAnswers struct {
	Side                      directSide
	Name, Token, Domain, Port string
	Cert, Key, Target         string
	Ports                     string
	AcceptUDP                 bool
	LocalIP, PeerIP, Preset   string
}

// form is the NewDirectTunnel these answers are.
func (a masqueAnswers) form() NewDirectTunnel {
	n := NewDirectTunnel{
		Side: a.Side.String(), Carrier: l3.CarrierMasque, Name: a.Name, Token: a.Token,
		TunnelPort: a.Port, Ports: a.Ports, AcceptUDP: a.AcceptUDP,
		LocalIP: a.LocalIP, PeerIP: a.PeerIP, Preset: a.Preset,
		MasqueTarget: a.Target,
	}
	if a.Side == sideIran {
		n.MasqueCert, n.MasqueKey, n.MasqueServerName = a.Cert, a.Key, a.Domain
	} else {
		n.PeerAddr = a.Domain
	}
	return n
}

func setupMasque(side directSide) {
	fmt.Println()
	if side == sideIran {
		tui.Info("MASQUE: this Iran server LISTENS. It needs a domain that points here and a")
		tui.Info("certificate and key for it (for example from Let's Encrypt). The kharej")
		tui.Info("verifies that certificate, so a self-signed one will not work. UDP must pass.")
	} else {
		tui.Info("MASQUE: this kharej server DIALS the Iran server's domain and verifies its certificate.")
		tui.Info("UDP must pass between the two.")
	}
	fmt.Println()

	a := masqueAnswers{Side: side}
	if side == sideIran {
		a.Domain = strings.ToLower(strings.TrimSpace(tui.Prompt("Domain Name (Points At This Server): ")))
		if a.Domain == "" {
			tui.Error("A domain is required: the certificate is checked against it.")
			tui.PressEnter()
			return
		}
		a.Cert = strings.TrimSpace(tui.PromptDefault("Certificate File (PEM, Full Chain)", "/etc/letsencrypt/live/"+a.Domain+"/fullchain.pem"))
		a.Key = strings.TrimSpace(tui.PromptDefault("Private Key File (PEM)", "/etc/letsencrypt/live/"+a.Domain+"/privkey.pem"))
		a.Port = tui.PromptDefault("UDP Port", "443")
		if udpHeld(":" + a.Port) {
			tui.Error("UDP port " + a.Port + " is already in use on this server. Pick another.")
			tui.PressEnter()
			return
		}
		a.Target = freeMasqueTarget()
		if raw := tui.Prompt("Forwarded Ports (Blank For TUN): "); strings.TrimSpace(raw) != "" {
			a.Ports = raw
		}
	} else {
		a.Domain = strings.Trim(strings.TrimSpace(tui.Prompt("Iran Domain (The Name Its Certificate Is For): ")), "[]")
		a.Port = tui.PromptDefault("UDP Port", "443")
		a.Target = tui.PromptDefault("MASQUE Target (Same As On Iran)", defaultMasqueTarget)
	}
	a.LocalIP, a.PeerIP = freeL3Subnet(side)
	if side == sideKharej {
		a.LocalIP = tui.PromptDefault("This Server's Tunnel Address", a.LocalIP)
		a.PeerIP = tui.PromptDefault("The Iran Server's Tunnel Address", a.PeerIP)
	}
	a.Name = uniqueName(tui.PromptDefault("Tunnel Name", "masque-"+side.String()+"-"+a.Port))
	token, ok := askSharedToken(side)
	if !ok {
		return
	}
	a.Token = token
	if side == sideIran && a.Ports != "" {
		proto, ok := askPortProtocol(allPortProtocols, "tcp")
		if !ok {
			return
		}
		a.AcceptUDP = proto != "tcp"
	}
	a.Preset = chooseL3Preset(false).Name

	spec, err := a.form().spec()
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	link := ""
	if side == sideIran {
		link = pendingShareLinkFrom(spec, a.Domain, linkExtras{})
	}
	summariseL3(spec, link)
	if !tui.Confirm("Create This Tunnel", true) {
		return
	}
	if writeAndStart(spec.Name, spec.Render(), spec.Side, spec.Token, link != "") {
		tui.Info("Config File: " + app.ConfigPath(spec.Name))
		tui.PressEnter()
	}
}
