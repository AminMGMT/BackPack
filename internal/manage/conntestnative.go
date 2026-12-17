package manage

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/amneziawg"
	"github.com/backpack/backpack/internal/tunnel/kernel"
)

// The Connection Test's AmneziaWG and kernel cases.
//
// They are direct tunnels in the test's own terms: the Iran side dials an echo
// on the kharej's tunnel address through the interface, and the row is judged
// like any other direct row. What differs is how each end is built. The link
// carries the case as a setup link of its own kind ("awg" or "kernel"), and the
// kharej builds its end from it, as it would from a real setup link.
//
// The rows are measurements only. The recommendation and Setup From Test do not
// know these engines, so these rows never become the "best" one.

// ctNativeKinds are the setup-link kinds the test builds a case from.
func ctNativeKind(kind string) bool { return kind == "awg" || kind == "kernel" }

// ctNativeRow is the transport name of the Iran side's row for a case's link.
func ctNativeRow(c ShareLink) string {
	if c.Kind == "kernel" {
		return ctKernelCaseName(c.Tr)
	}
	return c.Tr
}

// ctNativeCases is how many rows the AmneziaWG and kernel cases add.
func ctNativeCases() int { return 1 + len(kernel.Methods()) }

// ctKernelCaseName is the row's transport name for a kernel method.
func ctKernelCaseName(method string) string { return "kernel-" + method }

// ctIsNativeTransport reports whether a direct row is one of these cases.
func ctIsNativeTransport(tr string) bool {
	return tr == "awg" || strings.HasPrefix(tr, "kernel-")
}

// ctLocalToward is the address this server would use to reach host, which is
// the one a kernel tunnel has to be bound to.
func ctLocalToward(host string) (string, error) {
	host = strings.Trim(host, "[]")
	c, err := net.Dial("udp4", net.JoinHostPort(host, "9"))
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

// startAWGCase prepares the AmneziaWG case and starts its engine here: the
// kharej dials this server's UDP port, so nothing waits for it.
func (s *ConnTestIran) startAWGCase(ctx context.Context, id string, used map[int]bool, k int) error {
	if !s.wants("direct", "awg") {
		return nil
	}
	c := &connTestCase{kind: "direct", tr: "awg", name: "ct-" + id + "-awg"}
	s.cases = append(s.cases, c)
	if !s.root {
		c.skip = "needs root and TUN access on both servers"
		return nil
	}
	if ctFamily(s.link.Host) == "IPv6" {
		c.skip = "AmneziaWG's endpoint here is a literal IPv4 address"
		return nil
	}
	port := ctPickPort(used, true)
	if port == 0 {
		return fmt.Errorf("no free ports for the awg test")
	}
	block := ctFreeL3Block(k)
	c.peerIP = block + "2"
	a, b, err := amneziawg.NewPair(net.JoinHostPort(s.link.Host, strconv.Itoa(port)), block+"1/32", block+"2/32")
	if err != nil {
		c.skip = err.Error()
		return nil
	}
	psk := ctCaseToken(s.link.Tok, "awg", "awg")
	a.PresharedKey, b.PresharedKey = psk, psk
	a.Interface, b.Interface = "bpawg"+id, "bpawg"+id
	a.PeerSetupKey = b.PrivateKey
	body, err := awgBody(config.AWGConfig(a))
	if err != nil {
		c.skip = err.Error()
		return nil
	}
	peer, err := json.Marshal(config.AWGConfig(b))
	if err != nil {
		c.skip = err.Error()
		return nil
	}
	c.link = ShareLink{Kind: "awg", From: "iran", Name: c.name, Tr: "awg", Tok: psk, Host: s.link.Host, Port: strconv.Itoa(port)}
	e, err := startCTEngine(s.dir, c.name, body)
	if err != nil {
		c.skip = err.Error()
		return nil
	}
	c.ready = true
	s.engines = append(s.engines, e)
	s.coord.mu.Lock()
	if s.coord.carriers == nil {
		s.coord.carriers = map[string]string{}
	}
	s.coord.carriers["awg"] = gzipB64(peer)
	s.coord.mu.Unlock()
	return nil
}

// startKernelCases prepares one case per kernel method. The kernel tunnel is
// bound to this server's address toward the kharej, which is known only once
// the kharej has joined, so the engine starts in Run.
func (s *ConnTestIran) startKernelCases(ctx context.Context, id string, used map[int]bool, k int) error {
	for i, m := range kernel.Methods() {
		tr := ctKernelCaseName(m.Name)
		if !s.wants("direct", tr) {
			continue // i still numbers the block
		}
		c := &connTestCase{kind: "direct", tr: tr, name: fmt.Sprintf("ct-%s-k%d", id, i)}
		s.cases = append(s.cases, c)
		switch {
		case !s.root:
			c.skip = "needs root on both servers"
			continue
		case ctFamily(s.link.Host) == "IPv6":
			c.skip = "kernel tunnels run over IPv4 addresses"
			continue
		}
		port := 0
		if m.UDPPort {
			if port = ctPickPort(used, true); port == 0 {
				return fmt.Errorf("no free ports for the %s test", tr)
			}
		}
		var local, peer string
		block := ctFreeL3Block(k + i)
		local, peer = block+"1/30", block+"2"
		if m.InnerV6Only {
			// sit carries IPv6: a unique-local /64 per case.
			local, peer = fmt.Sprintf("fd77:7a:%x::1/64", 0x100+i), fmt.Sprintf("fd77:7a:%x::2", 0x100+i)
		}
		token := ctCaseToken(s.link.Tok, "kernel", m.Name)
		c.peerIP = peer
		c.link = ShareLink{Kind: "kernel", From: "iran", Name: c.name, Tr: m.Name, Tok: token, Host: s.link.Host,
			Port: strconv.Itoa(port), LocalIP: peerPrefix(local, peer), PeerIP: strings.SplitN(local, "/", 2)[0]}
		method := m
		c.native = func(kharej string) (string, error) {
			here, err := ctLocalToward(kharej)
			if err != nil {
				return "", err
			}
			cfg, err := kernel.Resolve(config.KernelConfig{Method: method.Name, Role: "iran", LocalAddr: here,
				RemoteAddr: strings.Trim(kharej, "[]"), LocalIP: local, PeerIP: peer, Token: token, Port: port,
				Interface: fmt.Sprintf("bpk%s%d", id[:min(len(id), 4)], i)})
			if err != nil {
				return "", err
			}
			return kernelBody(cfg)
		}
	}
	return nil
}

// peerPrefix is the peer's tunnel address with the prefix length of local.
func peerPrefix(local, peer string) string {
	if i := strings.IndexByte(local, '/'); i >= 0 {
		return peer + local[i:]
	}
	return peer
}

// ctAWGKharej builds the kharej's AmneziaWG end: its identity comes from the
// coordinator, bounded and authenticated by the test's secret.
func ctAWGKharej(ctx context.Context, link ConnTestLink, c ShareLink, name string) (config.AWGConfig, error) {
	reply, err := ctAskContext(ctx, link.Host, link.Coord, "carrier "+link.Tok+" awg")
	if err != nil || !strings.HasPrefix(reply, "carrier ") {
		return config.AWGConfig{}, fmt.Errorf("the AmneziaWG peer identity is not available")
	}
	raw, err := unGzipB64(strings.TrimPrefix(reply, "carrier "))
	if err != nil || len(raw) > 16<<10 {
		return config.AWGConfig{}, fmt.Errorf("the AmneziaWG peer identity is damaged")
	}
	c.AWGPeer = string(raw)
	peer, err := awgFromLink(c)
	if err != nil {
		return peer, err
	}
	peer.Interface = "bpawg" + strings.TrimPrefix(name, "ct-")[:min(len(strings.TrimPrefix(name, "ct-")), 6)]
	return peer, nil
}

// ctKernelKharej builds the kharej's kernel end from the case's link.
func ctKernelKharej(link ConnTestLink, c ShareLink, name string) (config.KernelConfig, error) {
	here, err := ctLocalToward(link.Host)
	if err != nil {
		return config.KernelConfig{}, err
	}
	port, _ := strconv.Atoi(c.Port)
	return kernel.Resolve(config.KernelConfig{Method: c.Tr, Role: "kharej", LocalAddr: here, RemoteAddr: strings.Trim(link.Host, "[]"),
		LocalIP: c.LocalIP, PeerIP: c.PeerIP, Token: c.Tok, Port: port,
		Interface: "bpk" + strings.TrimPrefix(name, "ct-")[:min(len(strings.TrimPrefix(name, "ct-")), 8)]})
}
