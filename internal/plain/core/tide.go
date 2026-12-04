package core

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
)

// Tide (Backpack, experimental): tunnel connections whose two directions
// travel on different TCP connections, each under the cover that suits it.
//
// In a reverse tunnel the heavy direction is kharej → Iran. A Tide group is
// tideDowns connections that carry only that direction, each a Ledger log
// shipper (HTTP POSTs of NDJSON), and one more that carries the other
// direction for all of them: a configuration watch, one long POST whose
// streamed answer holds Iran's bytes, tagged with the connection they belong
// to. No connection carries much both ways, the thing a log shipper's or a
// watcher's never does. Every connection is its own Stealth (Noise) session.
//
// Each down connection and its share of the watch is one tunnel connection to
// tcpmux (a tideLeg): a group fills tideDowns places in the pool. A leg's
// bytes stay on its own socket, in order — nothing is spread over several
// and put back together, which on a lossy path held every byte behind the
// slowest socket (measured: eight groups, a path that drops, 340 Mbit/s
// against Ledger's 1030). A leg ends when its socket does; the watch ending
// ends them all.
//
// Every connection opens with a hello inside its Noise session: the group it
// belongs to and its part in it. The control channel is a Ledger connection
// alone (tideSolo).

const (
	tideDowns = 4
	// tideFrameMax bounds one piece of a leg's bytes on the watch.
	tideFrameMax = 32 << 10
	// tideLegQueue is how many pieces the kharej holds for a leg its reader
	// has not taken yet, before the watch waits for it.
	tideLegQueue = 64
	// tideJoinWait bounds how long Iran holds the first connections of a
	// group for the rest; tidePending bounds how many groups it holds at once.
	tideJoinWait = 15 * time.Second
	tidePending  = 128
)

const (
	tideSolo byte = iota
	tideUp
	tideDown
)

var tideMagic = [4]byte{'T', 'I', 'D', 'E'}

const tideHelloLen = 4 + 1 + 1 + 1 + 1 + 16

// tideHello is what a connection says first: [magic][version][role][index]
// [downs][group].
type tideHello struct {
	role    byte
	index   byte
	downs   byte
	session [16]byte
}

func (h tideHello) marshal() []byte {
	b := make([]byte, 0, tideHelloLen)
	b = append(b, tideMagic[:]...)
	b = append(b, 1, h.role, h.index, h.downs)
	return append(b, h.session[:]...)
}

var errTideHello = errors.New("tide: not a Tide connection")

func readTideHello(r io.Reader) (tideHello, error) {
	var b [tideHelloLen]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return tideHello{}, err
	}
	h := tideHello{role: b[5], index: b[6], downs: b[7]}
	copy(h.session[:], b[8:])
	if [4]byte(b[:4]) != tideMagic || b[4] != 1 || h.role > tideDown ||
		h.role != tideSolo && (h.downs == 0 || h.downs > 16 || h.role == tideDown && h.index >= h.downs) {
		return tideHello{}, errTideHello
	}
	return h, nil
}

// tideClientSolo opens the control channel: one Ledger connection.
func tideClientSolo(c net.Conn, token, host string) (net.Conn, error) {
	w, err := ledgerClientAs(c, token, host, false)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(tideHello{role: tideSolo}.marshal()); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}

// tideClient opens a Tide group as the kharej: the watch on c, and tideDowns
// more connections from dial. It returns the group's legs. On failure every
// connection it opened is closed, c among them.
func tideClient(c net.Conn, dial func() (net.Conn, error), token, host string) ([]net.Conn, error) {
	var session [16]byte
	if _, err := rand.Read(session[:]); err != nil {
		c.Close()
		return nil, err
	}
	type opened struct {
		i   int
		c   net.Conn
		err error
	}
	results := make(chan opened, tideDowns+1)
	open := func(i int, raw net.Conn) {
		h := tideHello{role: tideDown, index: byte(i), downs: tideDowns, session: session}
		if i < 0 {
			h.role, h.index = tideUp, 0
		}
		if raw == nil {
			var err error
			if raw, err = dial(); err != nil {
				results <- opened{i, nil, err}
				return
			}
		}
		w, err := ledgerClientAs(raw, token, host, i < 0)
		if err == nil {
			if _, err = w.Write(h.marshal()); err != nil {
				w.Close()
			}
		} else {
			raw.Close()
		}
		results <- opened{i, w, err}
	}
	go open(-1, c)
	for i := range tideDowns {
		go open(i, nil)
	}
	var (
		up    net.Conn
		downs = make([]net.Conn, tideDowns)
		first error
	)
	for range tideDowns + 1 {
		r := <-results
		switch {
		case r.err != nil:
			if first == nil {
				first = r.err
			}
		case r.i < 0:
			up = r.c
		default:
			downs[r.i] = r.c
		}
	}
	if first != nil {
		closeConns(append(downs, up))
		return nil, fmt.Errorf("tide: %w", first)
	}
	g := newTideGroup(up, downs, true)
	go g.watchReader()
	legs := make([]net.Conn, len(g.legs))
	for i, l := range g.legs {
		go l.drain() // the collector's answers between batches
		legs[i] = l
	}
	return legs, nil
}

func closeConns(cs []net.Conn) {
	for _, c := range cs {
		if c != nil {
			c.Close()
		}
	}
}

// tideGroup is the watch and the legs that share it.
type tideGroup struct {
	up     net.Conn
	legs   []*tideLeg
	client bool
	live   atomic.Int32 // legs not closed yet; the last one closes the watch
	upMu   sync.Mutex   // Iran: the legs' writes to the watch
	ended  atomic.Bool
}

func newTideGroup(up net.Conn, downs []net.Conn, client bool) *tideGroup {
	g := &tideGroup{up: up, client: client, legs: make([]*tideLeg, len(downs))}
	for i, d := range downs {
		g.legs[i] = &tideLeg{g: g, index: byte(i), down: d, done: make(chan struct{})}
		if client {
			g.legs[i].in = make(chan []byte, tideLegQueue)
		}
	}
	g.live.Store(int32(len(downs)))
	return g
}

// end closes the watch and every leg: the watch is gone, or the last leg.
func (g *tideGroup) end(err error) {
	if !g.ended.CompareAndSwap(false, true) {
		return
	}
	g.up.Close()
	for _, l := range g.legs {
		l.fail(err)
	}
}

// watchReader is the kharej reading Iran's side of every leg off the watch.
func (g *tideGroup) watchReader() {
	br := bufio.NewReaderSize(g.up, 64<<10)
	var head [5]byte
	for {
		if _, err := io.ReadFull(br, head[:]); err != nil {
			g.end(err)
			return
		}
		i, n := int(head[0]), binary.BigEndian.Uint32(head[1:])
		if i >= len(g.legs) || n == 0 || n > tideFrameMax {
			g.end(errors.New("tide: bad piece on the watch"))
			return
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(br, b); err != nil {
			g.end(err)
			return
		}
		l := g.legs[i]
		select {
		case l.in <- b:
		case <-l.done: // a leg already closed here: what was on its way is dropped
		}
	}
}

// watchDrain is Iran noticing the watch end: the kharej writes nothing on it
// after its hello.
func (g *tideGroup) watchDrain() {
	_, err := io.Copy(io.Discard, g.up)
	if err == nil {
		err = io.EOF
	}
	g.end(err)
}

// tideLeg is one tunnel connection of a group: its own down connection one
// way, its share of the watch the other.
type tideLeg struct {
	g     *tideGroup
	index byte
	down  net.Conn

	done    chan struct{}
	once    sync.Once
	errMu   sync.Mutex
	failure error

	// Iran: this leg's pieces on their way to the watch.
	wmu  sync.Mutex
	wbuf []byte

	// The kharej: what the watch brought for this leg.
	in       chan []byte
	rmu      sync.Mutex
	cur      []byte
	dlMu     sync.Mutex
	deadline time.Time
	dlChange chan struct{}
}

// fail closes the leg; the first reason is what Read and Write give from then
// on. The last leg to close closes the watch.
func (l *tideLeg) fail(err error) {
	l.errMu.Lock()
	if l.failure == nil {
		l.failure = err
	}
	l.errMu.Unlock()
	last := false
	l.once.Do(func() {
		close(l.done)
		l.down.Close()
		last = l.g.live.Add(-1) == 0
	})
	if last {
		l.g.end(net.ErrClosed)
	}
}

func (l *tideLeg) err() error {
	l.errMu.Lock()
	defer l.errMu.Unlock()
	if l.failure == nil {
		return net.ErrClosed
	}
	return l.failure
}

// drain is the kharej reading what Iran sends on the down connection — only
// the collector's answers between batches — and noticing it end.
func (l *tideLeg) drain() {
	_, err := io.Copy(io.Discard, l.down)
	if err == nil {
		err = io.EOF
	}
	l.fail(err)
}

func (l *tideLeg) Read(p []byte) (int, error) {
	if !l.g.client { // Iran: the down connection carries it
		return l.down.Read(p)
	}
	if len(p) == 0 {
		return 0, nil
	}
	l.rmu.Lock()
	defer l.rmu.Unlock()
	for len(l.cur) == 0 {
		l.dlMu.Lock()
		deadline, changed := l.deadline, l.dlChange
		if changed == nil {
			changed = make(chan struct{})
			l.dlChange = changed
		}
		l.dlMu.Unlock()
		var (
			timer   *time.Timer
			timeout <-chan time.Time
		)
		if !deadline.IsZero() {
			d := time.Until(deadline)
			if d <= 0 {
				return 0, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(d)
			timeout = timer.C
		}
		select {
		case b := <-l.in:
			l.cur = b
		case <-l.done:
			// What arrived before the end is still read.
			select {
			case b := <-l.in:
				l.cur = b
			default:
				if timer != nil {
					timer.Stop()
				}
				return 0, l.err()
			}
		case <-timeout:
		case <-changed:
		}
		if timer != nil {
			timer.Stop()
		}
	}
	n := copy(p, l.cur)
	l.cur = l.cur[n:]
	return n, nil
}

func (l *tideLeg) Write(p []byte) (int, error) {
	if l.g.client { // the kharej: the down connection carries it
		return l.down.Write(p)
	}
	l.wmu.Lock()
	defer l.wmu.Unlock()
	written := 0
	for len(p) > 0 {
		n := min(len(p), tideFrameMax)
		l.wbuf = append(l.wbuf[:0], l.index, 0, 0, 0, 0)
		binary.BigEndian.PutUint32(l.wbuf[1:5], uint32(n))
		l.wbuf = append(l.wbuf, p[:n]...)
		select {
		case <-l.done:
			return written, l.err()
		default:
		}
		l.g.upMu.Lock()
		_, err := l.g.up.Write(l.wbuf)
		l.g.upMu.Unlock()
		if err != nil {
			l.g.end(err)
			return written, err
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

func (l *tideLeg) Close() error {
	l.fail(net.ErrClosed)
	return nil
}

func (l *tideLeg) LocalAddr() net.Addr  { return l.down.LocalAddr() }
func (l *tideLeg) RemoteAddr() net.Addr { return l.down.RemoteAddr() }

// NetConn is the leg's down connection, for the socket options the engine
// sets.
func (l *tideLeg) NetConn() net.Conn { return l.down }

func (l *tideLeg) SetDeadline(d time.Time) error {
	_ = l.SetWriteDeadline(d)
	return l.SetReadDeadline(d)
}

func (l *tideLeg) SetReadDeadline(d time.Time) error {
	if !l.g.client {
		return l.down.SetReadDeadline(d)
	}
	l.dlMu.Lock()
	l.deadline = d
	if l.dlChange != nil {
		close(l.dlChange)
		l.dlChange = nil
	}
	l.dlMu.Unlock()
	return nil
}

func (l *tideLeg) SetWriteDeadline(d time.Time) error {
	if l.g.client {
		return l.down.SetWriteDeadline(d)
	}
	return nil // the watch is shared: one leg's deadline is not its to set
}

// tideJoiner is Iran's table of groups being opened: their connections come
// one by one, in any order.
type tideJoiner struct {
	mu       sync.Mutex
	sessions map[[16]byte]*tideJoining
	ready    func(net.Conn) bool
	logger   *logrus.Logger
}

type tideJoining struct {
	up    net.Conn
	downs []net.Conn
	have  int
	timer *time.Timer
}

func newTideJoiner(ready func(net.Conn) bool, logger *logrus.Logger) *tideJoiner {
	return &tideJoiner{sessions: map[[16]byte]*tideJoining{}, ready: ready, logger: logger}
}

// admit reads c's hello and hands c on: alone for the control channel, or as
// its group's legs once the whole group is in.
func (j *tideJoiner) admit(c net.Conn) {
	_ = c.SetReadDeadline(time.Now().Add(layerHandshakeTimeout))
	h, err := readTideHello(c)
	if err != nil {
		j.logger.Debugf("tide: %s: %v", c.RemoteAddr(), err)
		c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	if h.role == tideSolo {
		if !j.ready(c) {
			c.Close()
		}
		return
	}
	j.mu.Lock()
	s := j.sessions[h.session]
	if s == nil {
		if len(j.sessions) >= tidePending {
			j.mu.Unlock()
			j.logger.Debugf("tide: too many groups opening; dropping a connection from %s", c.RemoteAddr())
			c.Close()
			return
		}
		s = &tideJoining{downs: make([]net.Conn, h.downs)}
		key := h.session
		s.timer = time.AfterFunc(tideJoinWait, func() { j.expire(key, s) })
		j.sessions[h.session] = s
	}
	var slot *net.Conn
	switch {
	case int(h.downs) != len(s.downs):
	case h.role == tideUp:
		slot = &s.up
	default:
		slot = &s.downs[h.index]
	}
	if slot == nil || *slot != nil {
		j.mu.Unlock()
		j.logger.Debugf("tide: a connection from %s does not fit its group", c.RemoteAddr())
		c.Close()
		return
	}
	*slot = c
	s.have++
	if s.have < len(s.downs)+1 {
		j.mu.Unlock()
		return
	}
	delete(j.sessions, h.session)
	s.timer.Stop()
	j.mu.Unlock()

	g := newTideGroup(s.up, s.downs, false)
	go g.watchDrain()
	for _, l := range g.legs {
		if !j.ready(l) {
			l.Close()
		}
	}
}

func (j *tideJoiner) expire(key [16]byte, s *tideJoining) {
	j.mu.Lock()
	if j.sessions[key] != s {
		j.mu.Unlock()
		return
	}
	delete(j.sessions, key)
	j.mu.Unlock()
	j.logger.Debugf("tide: a group did not open in %s; dropping its %d connections", tideJoinWait, s.have)
	closeConns(append(s.downs, s.up))
}

// closeAll drops every group still opening, when the listener closes.
func (j *tideJoiner) closeAll() {
	j.mu.Lock()
	sessions := j.sessions
	j.sessions = map[[16]byte]*tideJoining{}
	j.mu.Unlock()
	for _, s := range sessions {
		s.timer.Stop()
		closeConns(append(s.downs, s.up))
	}
}
