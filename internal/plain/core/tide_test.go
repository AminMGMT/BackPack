package core

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/sirupsen/logrus"
)

// tideRig is a Tide listener and a way to dial it, recording what each of
// the kharej's sockets sent.
type tideRig struct {
	layer *Layer
	ln    net.Listener
	mu    sync.Mutex
	sent  []*recorder
}

func newTideRig(t testing.TB) *tideRig {
	t.Helper()
	l := NewLayer(config.EncryptionConfig{Encryption: config.EncTide}, "tunnel-token").ForHost("198.51.100.4:8080")
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	r := &tideRig{layer: l, ln: l.Listener(raw, logger)}
	t.Cleanup(func() { r.ln.Close() })
	return r
}

func (r *tideRig) dial() (net.Conn, error) {
	c, err := net.Dial("tcp", r.ln.Addr().String())
	if err != nil {
		return nil, err
	}
	rec := &recorder{Conn: c}
	r.mu.Lock()
	r.sent = append(r.sent, rec)
	r.mu.Unlock()
	return rec, nil
}

// group opens a Tide group and returns its legs on both sides, matched by
// what they carry.
func (r *tideRig) group(t testing.TB) (kharej, iran []net.Conn) {
	t.Helper()
	first, err := r.dial()
	if err != nil {
		t.Fatal(err)
	}
	type opened struct {
		legs []net.Conn
		err  error
	}
	out := make(chan opened, 1)
	go func() {
		legs, err := r.layer.ClientPool(first, r.dial)
		out <- opened{legs, err}
	}()
	accepted := make(chan net.Conn, tideDowns)
	go func() {
		for range tideDowns {
			c, err := r.ln.Accept()
			if err != nil {
				t.Error(err)
				return
			}
			accepted <- c
		}
	}()
	o := <-out
	if o.err != nil {
		t.Fatal(o.err)
	}
	kharej = o.legs
	if len(kharej) != tideDowns {
		t.Fatalf("a group is %d legs, want %d", len(kharej), tideDowns)
	}
	iran = make([]net.Conn, tideDowns)
	for range tideDowns {
		select {
		case c := <-accepted:
			iran[c.(*tideLeg).index] = c
		case <-time.After(10 * time.Second):
			t.Fatal("Iran never handed the legs on")
		}
	}
	t.Cleanup(func() {
		closeConns(kharej)
		closeConns(iran)
	})
	return kharej, iran
}

// A Tide group is tideDowns tunnel connections, each carrying its bytes both
// ways unchanged: the kharej's over its own log-batch socket, Iran's over the
// shared configuration watch.
func TestTideLegsCarryATunnelEach(t *testing.T) {
	prevMin, prevMax := ledgerBatchMin, ledgerBatchMax
	defer func() { ledgerBatchMin, ledgerBatchMax = prevMin, prevMax }()
	ledgerBatchMin, ledgerBatchMax = 40<<10, 80<<10

	r := newTideRig(t)
	kharej, iran := r.group(t)

	r.mu.Lock()
	if len(r.sent) != tideDowns+1 {
		t.Fatalf("Tide opened %d sockets, want %d", len(r.sent), tideDowns+1)
	}
	r.mu.Unlock()

	var wg sync.WaitGroup
	for i := range tideDowns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			up := make([]byte, 1<<20+i)
			_, _ = rand.Read(up)
			go func() { _, _ = kharej[i].Write(up) }()
			got := make([]byte, len(up))
			if _, err := io.ReadFull(iran[i], got); err != nil || !bytes.Equal(got, up) {
				t.Errorf("leg %d: Iran read something else (%v)", i, err)
				return
			}
			down := make([]byte, 200<<10+i)
			_, _ = rand.Read(down)
			go func() { _, _ = iran[i].Write(down) }()
			back := make([]byte, len(down))
			if _, err := io.ReadFull(kharej[i], back); err != nil || !bytes.Equal(back, down) {
				t.Errorf("leg %d: the kharej read something else (%v)", i, err)
			}
		}()
	}
	wg.Wait()

	// The first socket is the watch, and carried almost nothing from the
	// kharej; every other one opens as a log batch and carried its leg.
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, s := range r.sent {
		b := s.bytes()
		head := b[:min(len(b), 64)]
		if i == 0 {
			if !bytes.Contains(head, []byte("/config/")) {
				t.Errorf("the first socket is not the configuration watch: %q", head)
			}
			if len(b) > 64<<10 {
				t.Errorf("the watch carried %d bytes from the kharej", len(b))
			}
			continue
		}
		if !bytes.HasPrefix(b, []byte("POST /")) || bytes.Contains(head, []byte("/config/")) {
			t.Errorf("socket %d does not open as a log batch: %q", i, head)
		}
		if len(b) < 1<<20 {
			t.Errorf("socket %d carried only %d bytes", i, len(b))
		}
	}
}

// A leg ends on its own: closing one leaves the others working, on both
// sides.
func TestTideLegEndsAlone(t *testing.T) {
	r := newTideRig(t)
	kharej, iran := r.group(t)

	kharej[1].Close()
	if _, err := iran[1].Read(make([]byte, 1)); err == nil {
		t.Fatal("Iran's side of a closed leg still reads")
	}
	for _, i := range []int{0, 2, 3} {
		if _, err := kharej[i].Write([]byte("ping")); err != nil {
			t.Fatalf("leg %d: %v", i, err)
		}
		got := make([]byte, 4)
		if _, err := io.ReadFull(iran[i], got); err != nil || string(got) != "ping" {
			t.Fatalf("leg %d after another closed: %q, %v", i, got, err)
		}
		if _, err := iran[i].Write([]byte("pong")); err != nil {
			t.Fatalf("leg %d: %v", i, err)
		}
		if _, err := io.ReadFull(kharej[i], got); err != nil || string(got) != "pong" {
			t.Fatalf("leg %d answer after another closed: %q, %v", i, got, err)
		}
	}
}

// When the watch ends, every leg does, on both sides: nothing waits forever
// for an answer that cannot come.
func TestTideWatchEndsTheGroup(t *testing.T) {
	r := newTideRig(t)
	kharej, iran := r.group(t)

	r.mu.Lock()
	r.sent[0].Conn.Close()
	r.mu.Unlock()

	done := make(chan error, 2*tideDowns)
	for i := range tideDowns {
		go func() {
			_, err := iran[i].Read(make([]byte, 10))
			done <- err
		}()
		go func() {
			_, err := kharej[i].Read(make([]byte, 10))
			done <- err
		}()
	}
	for range 2 * tideDowns {
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("a read returned without an error")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("a leg did not notice the watch ended")
		}
	}
}

// The control channel is one Ledger connection by itself.
func TestTideControlChannelIsOneConnection(t *testing.T) {
	r := newTideRig(t)
	raw, err := r.dial()
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan net.Conn, 1)
	go func() {
		c, err := r.layer.Client(raw)
		if err != nil {
			t.Error(err)
		}
		out <- c
	}()
	iran, err := r.ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer iran.Close()
	kharej := <-out
	if kharej == nil {
		t.FailNow()
	}
	defer kharej.Close()
	if _, err := kharej.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(iran, buf); err != nil || string(buf) != "hello" {
		t.Fatalf("read %q, %v", buf, err)
	}
	if _, isLeg := iran.(*tideLeg); isLeg {
		t.Fatal("the control channel was made a leg of a group")
	}
}

// The kharej's reads keep their deadline although they are served from the
// watch.
func TestTideReadDeadline(t *testing.T) {
	r := newTideRig(t)
	kharej, _ := r.group(t)
	_ = kharej[0].SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	start := time.Now()
	_, err := kharej[0].Read(make([]byte, 10))
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("read gave %v, want a timeout", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("the deadline was not kept")
	}
}

// A hello that is not Tide's, or does not fit, is refused.
func TestTideHelloIsChecked(t *testing.T) {
	good := tideHello{role: tideDown, index: 1, downs: 4}
	if _, err := readTideHello(bytes.NewReader(good.marshal())); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []tideHello{
		{role: tideDown, index: 4, downs: 4},
		{role: tideUp, downs: 0},
		{role: 9},
	} {
		if _, err := readTideHello(bytes.NewReader(bad.marshal())); err == nil {
			t.Errorf("hello %+v accepted", bad)
		}
	}
	b := good.marshal()
	b[0] = 'X'
	if _, err := readTideHello(bytes.NewReader(b)); err == nil {
		t.Error("a hello without the magic accepted")
	}
}
