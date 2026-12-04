package core

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/utils/acceptloop"
	"github.com/backpack/backpack/internal/utils/network"
	"github.com/sirupsen/logrus"
)

// Backpack: the encryption a stream tunnel may wrap its connections in
// (config.EncryptionConfig). With the mode left at none nothing
// here runs and the wire is the plain one.
//
// The layer goes on every tunnel connection — the control channel and each
// pooled one — directly over the socket, before the plain engine's own handshake, so
// that handshake and everything after it travel inside.

// layerHandshakeTimeout bounds one connection's encryption handshake.
const layerHandshakeTimeout = 10 * time.Second

// layerHandshakes bounds the handshakes a listener runs at once, so a flood
// of connections that never finish cannot hold unbounded goroutines.
const layerHandshakes = 256

// Layer is one tunnel's encryption. A nil *Layer is none: every method passes
// the connection through.
type Layer struct {
	mode   string // an encryption mode; none with splash alone
	splash bool
	token  string
	host   string // the Iran server's host, which scrap's request names
	cham   *chameleonState
	stripe int // sockets to a tunnel connection under Stripe; 0 is off
}

// ForHost sets the host scrap's request names (the kharej's remote address)
// and returns l.
func (l *Layer) ForHost(addr string) *Layer {
	if l != nil {
		if h, _, err := net.SplitHostPort(addr); err == nil {
			addr = h
		}
		l.host = addr
	}
	return l
}

// NewLayer returns the tunnel's layer, or nil for none without splash.
func NewLayer(e config.EncryptionConfig, token string) *Layer {
	if !e.Encrypted() && !e.Splash {
		return nil
	}
	l := &Layer{mode: e.EncryptionMode(), splash: e.Splash, token: token}
	if l.mode == config.EncChameleon {
		l.cham = &chameleonState{list: e.Chameleon}
	}
	return l
}

// WithStripe turns Stripe on (see stripe.go) when s asks for it, with
// stripe_conns sockets to a tunnel connection, and returns the layer: a
// tunnel with no encryption gets one for it.
func (l *Layer) WithStripe(s config.SpeedConfig) *Layer {
	if s.SpeedMode() != config.SpeedStripe {
		return l
	}
	n := s.StripeConns
	if n <= 0 {
		n = config.StripeDefaultConns
	}
	if l == nil {
		l = &Layer{mode: config.EncNone}
	}
	if l.mode != config.EncTide { // Tide's sockets are its own
		l.stripe = n
	}
	return l
}

// Mode names the layer, for logs.
func (l *Layer) Mode() string {
	switch {
	case l == nil:
		return config.EncNone
	case l.mode == config.EncNone && l.splash:
		return "splash"
	}
	return l.mode
}

var errUnknownMode = errors.New("unknown encryption mode")

// Client runs the kharej's half of the handshake on c and returns the
// connection to use from then on: the control channel's, or a tunnel
// connection's when it is one socket. On failure c is closed.
func (l *Layer) Client(c net.Conn) (net.Conn, error) {
	w, err := l.handshake(c)
	if err != nil || l == nil || l.stripe == 0 {
		return w, err
	}
	// Under Stripe every socket says what it is; this one is alone.
	if _, err := w.Write(stripeHello(stripeSolo, [16]byte{})); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}

// Pool opens one of the kharej's pooled tunnel connections to addr, its
// sockets opened with dial: one socket under the layer, Tide's group of
// them, or a Stripe bundle. Each connection returned is one place in the
// pool.
func (l *Layer) Pool(addr string, dial func(addr string) (net.Conn, error)) ([]net.Conn, error) {
	if l != nil && l.stripe > 0 {
		// Every socket its own cover, under Chameleon.
		c, err := stripeClient(l.stripe, func() (net.Conn, error) {
			cover, at := l.Cover(addr, false)
			raw, err := dial(at)
			if err != nil {
				return nil, err
			}
			return cover.handshake(raw)
		})
		if err != nil {
			return nil, err
		}
		return []net.Conn{c}, nil
	}
	layer, at := l.Cover(addr, false)
	raw, err := dial(at)
	if err != nil {
		return nil, err
	}
	return layer.ClientPool(raw, func() (net.Conn, error) { return dial(at) })
}

// handshake is Client without what Stripe adds.
func (l *Layer) handshake(c net.Conn) (net.Conn, error) {
	if l == nil {
		return c, nil
	}
	if l.mode == config.EncChameleon {
		// A cover on the port c reached; the pool picks its port with Cover.
		cover, _ := l.Cover(c.RemoteAddr().String(), true)
		return cover.handshake(c)
	}
	var (
		w   net.Conn
		err error
	)
	switch l.mode {
	case config.EncNone:
		w = c
	case config.EncStealth:
		w, err = network.NoiseClientConn(c, l.token, layerHandshakeTimeout)
	case config.EncStealthPlus:
		w, err = network.StealthPlusClientConn(c, l.token, layerHandshakeTimeout)
	case config.EncScrap:
		w, err = scrapClient(c, l.token, l.host)
	case config.EncSudoku:
		w, err = network.NoiseClientConn(newSudokuConn(c), l.token, layerHandshakeTimeout)
	case modeEntropy:
		w, err = network.NoiseClientConn(newSudokuConnWith(c, sudokuEntropy), l.token, layerHandshakeTimeout)
	case config.EncLedger:
		w, err = ledgerClient(c, l.token, l.host)
	case config.EncTide:
		w, err = tideClientSolo(c, l.token, l.host)
	default:
		err = errUnknownMode
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return l.wrapSplash(w), nil
}

// Server runs the Iran server's half of the handshake on c. On failure c is
// closed and nothing is sent back: a probe without the token finds a port
// that says nothing.
func (l *Layer) Server(c net.Conn) (net.Conn, error) {
	if l == nil {
		return c, nil
	}
	if l.mode == config.EncChameleon {
		// Every cover the tunnel port takes, told apart by what c sends.
		var covers portCovers
		for _, cv := range l.coversFor(0) {
			if cv.Port == 0 {
				covers = append(covers, l.cover(cv.Name))
			}
		}
		return covers.server(c)
	}
	var (
		w   net.Conn
		err error
	)
	switch l.mode {
	case config.EncNone:
		w = c
	case config.EncStealth:
		w, err = network.NoiseServerConn(c, l.token, layerHandshakeTimeout)
	case config.EncStealthPlus:
		w, err = network.StealthPlusServerConn(c, l.token, layerHandshakeTimeout)
	case config.EncScrap:
		w, err = scrapServer(c, l.token)
	case config.EncSudoku:
		w, err = network.NoiseServerConn(newSudokuConn(c), l.token, layerHandshakeTimeout)
	case modeEntropy:
		w, err = network.NoiseServerConn(newSudokuConnWith(c, sudokuEntropy), l.token, layerHandshakeTimeout)
	case config.EncLedger:
		w, err = ledgerServer(c, l.token)
	case config.EncTide:
		w, err = ledgerServerAs(c, l.token, true)
	default:
		err = errUnknownMode
	}
	if err != nil {
		if l.mode == config.EncStealthPlus {
			// Where a probe is cut off would say how much it took to be
			// refused; stealth+ reads on for a while it chooses at random.
			go drainAndClose(c)
			return nil, err
		}
		c.Close()
		return nil, err
	}
	if l.mode == config.EncTide {
		// Splash, when on, goes on once the connection's session is known
		// (Listener).
		return w, nil
	}
	return l.wrapSplash(w), nil
}

// ClientPool is Client for tcpmux's pooled connections: the one connection,
// except that Tide opens a group — the rest of its sockets with dial, which
// must reach the same server as c — and returns each of its legs.
func (l *Layer) ClientPool(c net.Conn, dial func() (net.Conn, error)) ([]net.Conn, error) {
	if l == nil || l.mode != config.EncTide {
		w, err := l.handshake(c)
		if err != nil {
			return nil, err
		}
		return []net.Conn{w}, nil
	}
	legs, err := tideClient(c, dial, l.token, l.host)
	if err != nil {
		return nil, err
	}
	for i, leg := range legs {
		legs[i] = l.wrapSplash(leg)
	}
	return legs, nil
}

// drainSlots bounds the refused connections being drained at once; past it a
// refusal closes at once.
var drainSlots = make(chan struct{}, 128)

// drainAndClose reads and discards from a refused connection for a random
// while, or a random number of bytes, before closing it.
func drainAndClose(c net.Conn) {
	select {
	case drainSlots <- struct{}{}:
		defer func() { <-drainSlots }()
	default:
		c.Close()
		return
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(time.Duration(2+rand.IntN(14)) * time.Second))
	_, _ = io.CopyN(io.Discard, c, int64(rand.IntN(16*1024)))
}

// wrapSplash puts splash inside the encryption, when it is on.
func (l *Layer) wrapSplash(c net.Conn) net.Conn {
	if !l.splash {
		return c
	}
	return newSplash(c)
}

// Listener returns ln with the server's half of the handshake run on every
// accepted connection. Handshakes run side by side, so one slow peer does not
// hold the others back; Accept hands over only the ones that completed.
func (l *Layer) Listener(ln net.Listener, logger *logrus.Logger) net.Listener {
	if l == nil {
		return ln
	}
	ll := newLayerListener(ln)
	go ll.serve(ln, l.Server, l.admitter(ll, logger), logger)
	return ll
}

// admitter is what takes a connection whose handshake is done, when it is
// not simply handed on: Tide's connections come in parts, and a part is
// handed on only with the rest of its session; Stripe's sockets join their
// bundles.
func (l *Layer) admitter(ll *layerListener, logger *logrus.Logger) func(net.Conn) {
	switch {
	case l.mode == config.EncTide:
		tide := newTideJoiner(func(w net.Conn) bool { return ll.hand(l.wrapSplash(w)) }, logger)
		go func() {
			<-ll.done
			tide.closeAll()
		}()
		return tide.admit
	case l.stripe > 0:
		return newStripeJoiner(ll.hand, logger).admit
	}
	return nil
}

type layerListener struct {
	net.Listener
	extra []net.Listener // more ports whose connections come out of this one
	ready chan net.Conn
	done  chan struct{}
	once  sync.Once
	err   error // why the accept loop ended; set before done is closed
}

func newLayerListener(ln net.Listener) *layerListener {
	return &layerListener{Listener: ln, ready: make(chan net.Conn), done: make(chan struct{})}
}

// hand passes a connection that completed its handshake to Accept.
func (ll *layerListener) hand(w net.Conn) bool {
	select {
	case ll.ready <- w:
		return true
	case <-ll.done:
		return false
	}
}

// serve accepts on raw and runs handshake on each connection; admit, when
// set, takes it from there (Layer.admitter).
func (ll *layerListener) serve(raw net.Listener, handshake func(net.Conn) (net.Conn, error), admit func(net.Conn), logger *logrus.Logger) {
	sem := make(chan struct{}, layerHandshakes)
	// Only a closed listener ends the loop. Anything else — above all running
	// out of file descriptors, which every accept returns at once until some
	// are free — is waited out and retried, or one bad moment would close the
	// tunnel port until the next restart.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-ll.done
		cancel()
	}()
	var backoff acceptloop.Backoff
	for {
		c, err := raw.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				ll.closeWith(err)
				return
			}
			logger.Debugf("accepting a connection failed, retrying: %v", err)
			if !backoff.Fail(ctx) {
				return
			}
			continue
		}
		backoff = acceptloop.Backoff{}
		select {
		case sem <- struct{}{}:
		case <-ll.done:
			c.Close()
			return
		}
		go func() {
			defer func() { <-sem }()
			w, err := handshake(c)
			if err != nil {
				logger.Debugf("handshake failed from %s: %v", c.RemoteAddr(), err)
				return
			}
			if admit != nil {
				admit(w)
				return
			}
			if !ll.hand(w) {
				w.Close()
			}
		}()
	}
}

func (ll *layerListener) Accept() (net.Conn, error) {
	select {
	case c := <-ll.ready:
		return c, nil
	case <-ll.done:
		if ll.err != nil {
			return nil, ll.err
		}
		return nil, net.ErrClosed
	}
}

func (ll *layerListener) Close() error { return ll.closeWith(nil) }

// closeWith ends the listener once; why, when set, is what Accept returns
// from then on. It is written before done is closed, so reading it after is
// safe.
func (ll *layerListener) closeWith(why error) error {
	var err error
	ll.once.Do(func() {
		ll.err = why
		close(ll.done)
		err = ll.Listener.Close()
		for _, x := range ll.extra {
			x.Close()
		}
	})
	return err
}

// Underlying unwraps a layered connection to the socket under it (via
// NetConn, as tls.Conn has), for the socket options the engine sets.
func Underlying(c net.Conn) net.Conn {
	for {
		u, ok := c.(interface{ NetConn() net.Conn })
		if !ok {
			return c
		}
		c = u.NetConn()
	}
}

// TCPOf is the TCP socket under c, layered or not.
func TCPOf(c net.Conn) (*net.TCPConn, bool) {
	t, ok := Underlying(c).(*net.TCPConn)
	return t, ok
}

// rawOf is the socket under c for a syscall-level option.
func rawOf(c net.Conn) (syscall.RawConn, bool) {
	sc, ok := Underlying(c).(syscall.Conn)
	if !ok {
		return nil, false
	}
	raw, err := sc.SyscallConn()
	return raw, err == nil
}
