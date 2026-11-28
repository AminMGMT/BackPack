package manage

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Why a tunnel failed the Connection Test, in its own words: a row that only
// says "never carried traffic" leaves the operator to guess between a path
// that drops the carrier, a firewall on this server, and a helper that gave
// up — and only the last of those is visible from the path.

var ctLogNoise = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// ctEngineComplaint is what an engine's log says went wrong, without colour
// codes and timestamps: its last error, else its last warning that is about
// the connection; "" when it said neither. Warnings that only describe the
// test's own settings (a generated certificate, an experimental carrier)
// say nothing about why traffic did not pass, and are left out.
func ctEngineComplaint(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(ctLogNoise.ReplaceAllString(string(b), ""), "\n")
	var warning string
	reclaimed := false
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if msg, ok := ctLogMessage(l, "[ERROR]", "level=error"); ok {
			return ctClip(msg)
		}
		if msg, ok := ctLogMessage(l, "[WARN]", "[WARNING]", "level=warning"); ok {
			switch {
			case strings.Contains(msg, "new control channel claim"):
				reclaimed = true
			case warning == "" && !ctBenignWarning(msg):
				warning = msg
			}
		}
	}
	if warning != "" {
		return ctClip(warning)
	}
	if reclaimed {
		// The kharej's packets reach this server, and it keeps starting
		// over: what this server sends back does not reach it.
		return "the kharej reached this server but kept reconnecting — this server's answers did not reach it " +
			"(a firewall on the kharej, or this server answering from another address)"
	}
	return ""
}

func ctLogMessage(line string, levels ...string) (string, bool) {
	for _, level := range levels {
		if at := strings.Index(line, level); at >= 0 {
			return strings.TrimSpace(line[at+len(level):]), true
		}
	}
	return "", false
}

// ctBenignWarning is a warning about the test's own settings.
func ctBenignWarning(msg string) bool {
	for _, s := range []string{"no certificate configured", "has no effect", "is experimental", "skip_optz"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func ctClip(s string) string {
	if len(s) > 220 {
		return s[:217] + "..."
	}
	return s
}

// ctNotOverTCP is a case whose traffic is not ordinary TCP to a listening
// port, which a firewall that lets in only known TCP ports stops first.
func ctNotOverTCP(c *connTestCase) bool {
	if c.kind == "spoof" {
		return false // its own row says what a forged source meets
	}
	switch c.tr {
	case "udp", "kcp", "quic", "xdi", "xdi+fec", "pck", "gre", "sni":
		return true
	}
	return c.kind == "direct"
}

// ctSourceFor is the address this server's answers to peer leave from: the
// one the kernel picks for a socket that is not bound to an address, which
// is what UDP, ICMP and raw carriers answer with.
var ctSourceFor = func(peer string) (net.IP, error) {
	c, err := net.Dial("udp", net.JoinHostPort(peer, "9")) // connect only; nothing is sent
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP, nil
}

// ctLocalAddress reports whether ip is on one of this server's interfaces.
var ctLocalAddress = func(ip net.IP) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return true // unknown: say nothing
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// ctSourceNote says when this server's answers to the kharej leave from an
// address other than the one the kharej dials: TCP always answers from the
// address it was reached on, so its tunnels pass, but a kharej drops a UDP,
// ICMP or GRE answer from an address it never sent to.
func ctSourceNote(host, kharej string) string {
	if kharej == "" {
		return ""
	}
	dialed := net.ParseIP(host)
	if dialed == nil {
		ips, err := net.LookupIP(host)
		if err != nil || len(ips) == 0 {
			return ""
		}
		dialed = ips[0]
	}
	src, err := ctSourceFor(kharej)
	if err != nil || src == nil || src.Equal(dialed) {
		return ""
	}
	if ctLocalAddress(dialed) {
		return fmt.Sprintf("this server answers UDP, ICMP and GRE from %s, but the kharej dials %s, and drops answers "+
			"from an address it did not dial: use %s as this server's address, or make it the source of the route to the kharej", src, dialed, src)
	}
	return fmt.Sprintf("%s is not an address on this server (it sends from %s): it is reached through NAT, "+
		"and UDP, ICMP and GRE answers pass only if the NAT maps them back", dialed, src)
}

// ctFirewallNote says, once read, whether this server's firewall drops what
// it was not told to let in; "" when it does not or cannot be read.
var ctFirewallNote = func() string {
	if out, err := exec.Command("iptables", "-S", "INPUT").Output(); err == nil {
		if strings.Contains(string(out), "-P INPUT DROP") || strings.Contains(string(out), "-P INPUT REJECT") {
			return "this server's firewall drops incoming packets it was not told to accept (iptables INPUT policy DROP): " +
				"the test's UDP ports, GRE, ICMP and raw packets need letting in"
		}
	}
	if out, err := exec.Command("ufw", "status").Output(); err == nil && strings.Contains(string(out), "Status: active") {
		return "ufw is active on this server: the test's UDP ports, GRE and raw packets are dropped unless allowed " +
			"(ufw allow from <kharej IP>)"
	}
	return ""
}

// ctExplain adds to each failed row what the Iran engine last complained of,
// and, for a carrier that is not plain TCP, a firewall here that drops it.
func (s *ConnTestIran) ctExplain(results []ConnTestResult) {
	logs := map[string]string{}
	s.mu.Lock()
	for _, e := range s.engines {
		logs[e.name] = e.log
	}
	s.mu.Unlock()
	firewall, source, read := "", "", false
	s.coord.mu.Lock()
	kharejFirewall := s.coord.kharejFirewall
	s.coord.mu.Unlock()
	for i, c := range s.cases {
		r := &results[i]
		if r.Status != ctDown && r.Status != ctUnstable {
			continue
		}
		if why := ctEngineComplaint(logs[c.name]); why != "" && !strings.Contains(r.Detail, why) {
			r.Detail += " — Iran engine: " + why
		}
		if r.Status == ctDown && ctNotOverTCP(c) {
			if !read {
				firewall, source, read = ctFirewallNote(), ctSourceNote(s.link.Host, s.Kharej()), true
			}
			for _, note := range []string{source, firewall} {
				if note != "" {
					r.Detail += " — " + note
				}
			}
			if kharejFirewall != "" {
				r.Detail += " — on the kharej, " + kharejFirewall
			}
		}
	}
}
