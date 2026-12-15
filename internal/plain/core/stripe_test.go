package core

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/sirupsen/logrus"
)

// stripeRig is an Iran listener with Stripe on, and a kharej dialling it
// through sockets the test can hold up or cut.
type stripeRig struct {
	layer *Layer
	ln    net.Listener
	addr  string

	mu    sync.Mutex
	socks []*testSock
	dials atomic.Int32
}

// testSock is a kharej socket whose writes the test can stall, or which it
// can cut.
type testSock struct {
	net.Conn
	stallUntil atomic.Int64
}

func (s *testSock) Write(p []byte) (int, error) {
	if d := time.Until(time.Unix(0, s.stallUntil.Load())); d > 0 {
		time.Sleep(d)
	}
	return s.Conn.Write(p)
}

func (s *testSock) NetConn() net.Conn { return s.Conn }

func newStripeRig(t *testing.T, enc string, n int) *stripeRig {
	t.Helper()
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &stripeRig{addr: raw.Addr().String()}
	r.layer = NewLayer(config.EncryptionConfig{Encryption: enc}, "stripe-token").WithStripe(config.SpeedConfig{Speed: config.SpeedStripe, StripeConns: n}).ForHost(r.addr)
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	r.ln = r.layer.Listener(raw, logger)
	t.Cleanup(func() { r.ln.Close() })
	return r
}

func (r *stripeRig) dial(addr string) (net.Conn, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	r.dials.Add(1)
	s := &testSock{Conn: c}
	r.mu.Lock()
	r.socks = append(r.socks, s)
	r.mu.Unlock()
	return s, nil
}

// open opens a bundle as the pool does, and returns both ends.
func (r *stripeRig) open(t *testing.T) (kharej, iran net.Conn) {
	t.Helper()
	got := make(chan net.Conn, 1)
	go func() {
		c, err := r.ln.Accept()
		if err != nil {
			t.Error(err)
		}
		got <- c
	}()
	conns, err := r.layer.Pool(r.addr, r.dial)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case iran = <-got:
	case <-time.After(10 * time.Second):
		t.Fatal("Iran never took the bundle")
	}
	t.Cleanup(func() {
		conns[0].Close()
		iran.Close()
	})
	return conns[0], iran
}

// waitSockets waits for the kharej to have opened n sockets.
func (r *stripeRig) waitSockets(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for int(r.dials.Load()) < n {
		if time.Now().After(deadline) {
			t.Fatalf("the kharej opened %d sockets, want %d", r.dials.Load(), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond) // and Iran has joined them
}

// pump sends n random bytes from w to r and reports whether they came in
// whole and in order.
func pump(t *testing.T, w, r net.Conn, n int) <-chan error {
	t.Helper()
	data := make([]byte, n)
	_, _ = rand.Read(data)
	want := sha256.Sum256(data)
	go func() {
		for p := data; len(p) > 0; {
			k := min(len(p), 1+int(p[0])*300) // writes of every size
			if _, err := w.Write(p[:k]); err != nil {
				return
			}
			p = p[k:]
		}
	}()
	out := make(chan error, 1)
	go func() {
		got := make([]byte, n)
		if _, err := io.ReadFull(r, got); err != nil {
			out <- err
			return
		}
		if sha256.Sum256(got) != want {
			out <- errors.New("the bytes came back changed")
			return
		}
		out <- nil
	}()
	return out
}

func wait(t *testing.T, what string, ch <-chan error, d time.Duration) {
	t.Helper()
	select {
	case err := <-ch:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(d):
		t.Fatalf("%s took over %v", what, d)
	}
}

// A bundle carries bytes both ways at once, whole and in order, over all its
// sockets, under every encryption that takes Stripe.
func TestStripeCarriesBothWaysOverEverySocket(t *testing.T) {
	for _, enc := range []string{config.EncNone, config.EncStealthPlus, config.EncLedger, config.EncChameleon} {
		t.Run(enc, func(t *testing.T) {
			r := newStripeRig(t, enc, 6)
			kharej, iran := r.open(t)
			r.waitSockets(t, 6)
			down := pump(t, kharej, iran, 24<<20)
			up := pump(t, iran, kharej, 8<<20)
			wait(t, "down", down, 30*time.Second)
			wait(t, "up", up, 30*time.Second)
		})
	}
}

// A socket that stops moving does not hold the bundle back: what is stuck
// on it goes again on the others.
func TestStripeGoesAroundAStuckSocket(t *testing.T) {
	r := newStripeRig(t, config.EncNone, 4)
	kharej, iran := r.open(t)
	r.waitSockets(t, 4)
	// One socket stalls for longer than the whole transfer may take.
	r.mu.Lock()
	r.socks[1].stallUntil.Store(time.Now().Add(20 * time.Second).UnixNano())
	r.mu.Unlock()
	start := time.Now()
	wait(t, "a transfer past a stuck socket", pump(t, kharej, iran, 16<<20), 10*time.Second)
	t.Logf("16 MiB in %v with one socket of four stuck", time.Since(start))
}

// A socket that dies costs no bytes, and the kharej opens one in its place.
func TestStripeSurvivesASocketDying(t *testing.T) {
	r := newStripeRig(t, config.EncStealthPlus, 4)
	kharej, iran := r.open(t)
	r.waitSockets(t, 4)
	down := pump(t, kharej, iran, 32<<20)
	up := pump(t, iran, kharej, 8<<20)
	time.Sleep(50 * time.Millisecond)
	r.mu.Lock()
	r.socks[2].Conn.Close()
	r.mu.Unlock()
	wait(t, "down past a dead socket", down, 30*time.Second)
	wait(t, "up past a dead socket", up, 30*time.Second)
	r.waitSockets(t, 5)
}

// Close hands over everything written before it, then the end.
func TestStripeCloseDeliversWhatWasWritten(t *testing.T) {
	r := newStripeRig(t, config.EncNone, 4)
	for range 3 {
		kharej, iran := r.open(t)
		data := make([]byte, 3<<20+77)
		_, _ = rand.Read(data)
		go func() {
			_, _ = kharej.Write(data)
			kharej.Close()
		}()
		got, err := io.ReadAll(iran)
		if err != nil {
			t.Fatalf("reading to the end: %v", err)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("got %d bytes of %d, or changed", len(got), len(data))
		}
		// Writing to a bundle whose other end closed fails, in time.
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, err := iran.Write([]byte("x")); err != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("writes to a closed bundle kept succeeding")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// A reader that does not read holds the writer at the window, and a write
// deadline ends the wait.
func TestStripeWindowHoldsTheWriter(t *testing.T) {
	r := newStripeRig(t, config.EncNone, 2)
	kharej, iran := r.open(t)
	_ = kharej.SetWriteDeadline(time.Now().Add(time.Second))
	n, err := kharej.Write(make([]byte, 2*stripeWindowBytes))
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a write past the window gave %v", err)
	}
	if n > stripeWindowBytes+stripePiece || n < stripeWindowBytes/2 {
		t.Fatalf("%d bytes went before the window held", n)
	}
	_ = kharej.SetWriteDeadline(time.Time{})
	// Reading frees it.
	done := make(chan error, 1)
	go func() {
		_, err := kharej.Write(make([]byte, stripeWindowBytes))
		done <- err
	}()
	go func() { _, _ = io.Copy(io.Discard, iran) }()
	wait(t, "the write once read", done, 10*time.Second)
}

// The control channel is one socket, not a bundle, and reads as itself.
func TestStripeControlChannelIsAlone(t *testing.T) {
	r := newStripeRig(t, config.EncStealth, 4)
	got := make(chan net.Conn, 1)
	go func() {
		c, _ := r.ln.Accept()
		got <- c
	}()
	raw, err := net.Dial("tcp", r.addr)
	if err != nil {
		t.Fatal(err)
	}
	c, err := r.layer.Client(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	iran := <-got
	defer iran.Close()
	if _, ok := iran.(*stripeConn); ok {
		t.Fatal("the control channel came out a bundle")
	}
	wait(t, "the control channel", pump(t, c, iran, 1<<20), 10*time.Second)
}

// A socket that names a bundle Iran does not have is closed, and nothing is
// handed on.
func TestStripeRefusesAJoinToNoBundle(t *testing.T) {
	r := newStripeRig(t, config.EncNone, 4)
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := r.ln.Accept()
		if err == nil {
			accepted <- c
		}
	}()
	c, err := net.Dial("tcp", r.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var key [16]byte
	_, _ = rand.Read(key[:])
	_, _ = c.Write(stripeHello(stripeJoin, key))
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, err := c.Read(make([]byte, 1)); n != 0 || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a stray join was kept open (%d, %v)", n, err)
	}
	select {
	case <-accepted:
		t.Fatal("a stray join was handed on")
	case <-time.After(200 * time.Millisecond):
	}
}

// A bundle Iran drops without a word (a restart) ends on the kharej as soon
// as Iran refuses its sockets back, rather than redialling for ever.
func TestStripeEndsWhenIranForgetsTheBundle(t *testing.T) {
	r := newStripeRig(t, config.EncNone, 4)
	kharej, iran := r.open(t)
	r.waitSockets(t, 4)
	b := iran.(*stripeConn)
	b.mu.Lock()
	b.finishLocked(errors.New("the Iran server restarted"))
	b.mu.Unlock()
	start := r.dials.Load()
	done := make(chan error, 1)
	go func() {
		_, err := kharej.Read(make([]byte, 1))
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a dropped bundle read on")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the kharej kept a bundle Iran had dropped")
	}
	time.Sleep(time.Second)
	if n := r.dials.Load() - start; n > 8 {
		t.Fatalf("the kharej dialled %d sockets for a bundle Iran had dropped", n)
	}
}

// The kharej opens as many sockets as it was told, no more.
func TestStripeOpensItsSocketsOnce(t *testing.T) {
	r := newStripeRig(t, config.EncNone, 8)
	for range 4 {
		r.open(t)
	}
	time.Sleep(time.Second)
	if n := r.dials.Load(); n != 32 {
		t.Fatalf("four bundles of eight opened %d sockets", n)
	}
}

// Iran forgets an ended bundle from a goroutine of its own. A join that lands
// before it has must be refused all the same: answered, the socket closed at
// once and the kharej dialled the next one straight away, round and round.
func TestStripeRefusesAJoinToAnEndedBundleStillListed(t *testing.T) {
	r := newStripeRig(t, config.EncNone, 4)
	kharej, iran := r.open(t)
	r.waitSockets(t, 4)
	b := iran.(*stripeConn)
	forget := make(chan struct{})
	b.mu.Lock()
	done := b.onDone
	b.onDone = func() { <-forget; done() }
	b.finishLocked(errors.New("the Iran server restarted"))
	b.mu.Unlock()
	defer close(forget)
	start := r.dials.Load()

	ended := make(chan error, 1)
	go func() {
		_, err := kharej.Read(make([]byte, 1))
		ended <- err
	}()
	select {
	case err := <-ended:
		if err == nil {
			t.Fatal("a dropped bundle read on")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the kharej kept a bundle Iran had ended")
	}
	if n := r.dials.Load() - start; n > 8 {
		t.Fatalf("the kharej dialled %d sockets for a bundle Iran had ended", n)
	}
}
