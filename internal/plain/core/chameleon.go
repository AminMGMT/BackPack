package core

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/sirupsen/logrus"
)

// Chameleon (encryption = "chameleon") gives every tunnel connection a cover
// of its own, so no one signature fits the tunnel: Sudoku's text, Sudoku's
// low-entropy binary layout, Ledger's log uploads, or Stealth+'s random
// bytes. A cover may listen on a port of its own (Ledger on 8080, Sudoku on
// 2083, ...) or share one; where several share a port, Iran tells which one a
// connection speaks from its first bytes, which every cover sends before it
// waits for an answer. So nothing about the choice is announced, and the two
// ends need no shared schedule: the kharej picks at random, never the same
// cover twice running, and Iran follows.
//
// Connections do not live long either. Iran gives every pooled one a
// lifetime of a few minutes (Lifetime); when it is up the connection takes no
// new streams, the kharej is asked for another — under another cover — and
// the old one closes once the streams on it have ended, so no stream is cut.

// chameleonSniff is how much Iran reads to tell covers on one port apart.
// Every cover's first message is longer: a Noise hello is at least 51 bytes,
// and Ledger's request line and headers far more.
const chameleonSniff = 32

// chameleonLifeMin and chameleonLifeMax bound a pooled connection's
// lifetime. Variables, for tests.
var (
	chameleonLifeMin = 2 * time.Minute
	chameleonLifeMax = 30 * time.Minute
)

// modeEntropy is Sudoku in its entropy layout, a layer only Chameleon uses.
const modeEntropy = "sudoku-entropy"

// coverMode is the layer mode that speaks cover name.
func coverMode(name string) string {
	switch name {
	case config.CoverSudoku:
		return config.EncSudoku
	case config.CoverEntropy:
		return modeEntropy
	case config.CoverLedger:
		return config.EncLedger
	}
	return config.EncStealthPlus
}

// chameleonState is what a Chameleon layer keeps: its list and the cover the
// kharej used last.
type chameleonState struct {
	list []string
	last atomic.Int32
}

// coversFor is the layer's covers against the tunnel port; a list the config
// check would have refused reads as every cover on the tunnel port.
func (l *Layer) coversFor(tunnelPort int) []config.ChameleonCover {
	covers, err := config.ChameleonCovers(l.cham.list, tunnelPort)
	if err != nil {
		covers, _ = config.ChameleonCovers(nil, tunnelPort)
	}
	return covers
}

// cover is the layer that speaks one cover, with this layer's splash, token,
// host and Stripe.
func (l *Layer) cover(name string) *Layer {
	return &Layer{mode: coverMode(name), splash: l.splash, token: l.token, host: l.host, stripe: l.stripe}
}

// Cover is the layer and the address for the kharej's next connection to
// addr: for Chameleon a cover picked at random, never the last one when
// there is another, and its port; the control channel takes one on the
// tunnel port. Any other layer is itself, to addr.
func (l *Layer) Cover(addr string, control bool) (*Layer, string) {
	if l == nil || l.mode != config.EncChameleon {
		return l, addr
	}
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return l.cover(config.CoverStealth), addr
	}
	port, _ := strconv.Atoi(portText)
	var pick []int
	covers := l.coversFor(port)
	for i, c := range covers {
		if !control || c.Port == 0 {
			pick = append(pick, i)
		}
	}
	last := int(l.cham.last.Load()) - 1
	if len(pick) > 1 {
		for i, p := range pick {
			if p == last {
				pick = append(pick[:i], pick[i+1:]...)
				break
			}
		}
	}
	i := pick[rand.IntN(len(pick))]
	l.cham.last.Store(int32(i + 1))
	c := covers[i]
	if c.Port != 0 {
		addr = net.JoinHostPort(host, strconv.Itoa(c.Port))
	}
	return l.cover(c.Name), addr
}

// Lifetime is how long Iran keeps a new pooled connection taking streams:
// a random 2–30 minutes for Chameleon, and 0 — for ever — otherwise.
func (l *Layer) Lifetime() time.Duration {
	if l == nil || l.mode != config.EncChameleon {
		return 0
	}
	return chameleonLifeMin + rand.N(chameleonLifeMax-chameleonLifeMin+1)
}

// portCovers is the layers that answer on one port.
type portCovers []*Layer

// server runs the handshake of the cover c speaks. On failure c is closed
// (or drained, for Stealth+).
func (p portCovers) server(c net.Conn) (net.Conn, error) {
	if len(p) == 1 {
		return p[0].Server(c)
	}
	_ = c.SetReadDeadline(time.Now().Add(layerHandshakeTimeout))
	head := make([]byte, 0, chameleonSniff)
	for {
		n, err := c.Read(head[len(head):cap(head)])
		head = head[:len(head)+n]
		if l, ok := p.tell(head); ok {
			_ = c.SetReadDeadline(time.Time{})
			return l.Server(&prefixConn{Conn: c, head: head})
		}
		if err != nil {
			c.Close()
			return nil, err
		}
	}
}

// tell is the cover that head opens, once it is enough to tell: an HTTP
// request is Ledger, Sudoku's alphabets are Sudoku in that layout, and
// anything else is Stealth+. A cover not on this port falls to the first one
// that is, whose handshake then refuses it.
func (p portCovers) tell(head []byte) (*Layer, bool) {
	mode := ""
	switch {
	case httpRequestStart(head):
		mode = config.EncLedger
	case len(head) < chameleonSniff:
		return nil, false
	case inAlphabet(head, sudokuText):
		mode = config.EncSudoku
	case inAlphabet(head, sudokuEntropy):
		mode = modeEntropy
	default:
		mode = config.EncStealthPlus
	}
	for _, l := range p {
		if l.mode == mode {
			return l, true
		}
	}
	return p[0], true
}

// httpMethods are the request lines' starts an HTTP server reads.
var httpMethods = [][]byte{[]byte("GET "), []byte("POST "), []byte("PUT "), []byte("HEAD "),
	[]byte("DELETE "), []byte("OPTIONS "), []byte("PATCH "), []byte("CONNECT "), []byte("TRACE ")}

func httpRequestStart(head []byte) bool {
	for _, m := range httpMethods {
		if bytes.HasPrefix(head, m) {
			return true
		}
	}
	return false
}

func inAlphabet(head []byte, a *sudokuAlphabet) bool {
	for _, b := range head {
		if a.kinds[b] == sudokuIsBad {
			return false
		}
	}
	return true
}

// prefixConn reads head before the connection it wraps.
type prefixConn struct {
	net.Conn
	head []byte
}

func (c *prefixConn) Read(p []byte) (int, error) {
	if len(c.head) > 0 {
		n := copy(p, c.head)
		c.head = c.head[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// NetConn is the connection under it (see Underlying).
func (c *prefixConn) NetConn() net.Conn { return c.Conn }

// CloseWrite half-closes the connection under it, when that can.
func (c *prefixConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return errors.ErrUnsupported
}

var _ io.Reader = (*prefixConn)(nil)

// ListenAll is Listener for a transport that can listen on more ports than
// its own: Chameleon's covers on ports of their own are opened with listen,
// and every port's connections come out of the one listener ln becomes.
// Closing it closes them all. Any other layer is Listener(ln).
func (l *Layer) ListenAll(ln net.Listener, listen func(port int) (net.Listener, error), logger *logrus.Logger) (net.Listener, error) {
	if l == nil || l.mode != config.EncChameleon {
		return l.Listener(ln, logger), nil
	}
	tunnelPort := 0
	if a, ok := ln.Addr().(*net.TCPAddr); ok {
		tunnelPort = a.Port
	}
	byPort := map[int]portCovers{}
	var order []int
	for _, c := range l.coversFor(tunnelPort) {
		if _, seen := byPort[c.Port]; !seen {
			order = append(order, c.Port)
		}
		byPort[c.Port] = append(byPort[c.Port], l.cover(c.Name))
	}
	ll := newLayerListener(ln)
	raws := make([]net.Listener, len(order))
	for i, port := range order {
		if port == 0 {
			raws[i] = ln
			continue
		}
		raw, err := listen(port)
		if err != nil {
			ll.Close()
			return nil, err
		}
		raws[i] = raw
		ll.extra = append(ll.extra, raw)
	}
	admit := l.admitter(ll, logger)
	for i, port := range order {
		go ll.serve(raws[i], byPort[port].server, admit, logger)
	}
	return ll, nil
}
