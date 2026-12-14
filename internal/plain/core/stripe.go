package core

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

// Stripe (speed = "stripe", Backpack): one tunnel connection carried over
// several TCP sockets at once.
//
// An Iran route throttles each TCP flow on its own, and a little loss cuts
// one flow's rate hard; several flows together get more. With mux or a pool,
// one download still rides one tunnel connection, so one socket. Stripe cuts
// the connection's bytes into numbered pieces and lets every socket of a
// bundle take the next piece as soon as it has room for it (TCP_NOTSENT_LOWAT
// keeps what a socket holds small), so a fast socket carries more and a slow
// one less. The other end puts the pieces back in order.
//
// Putting them back in order is what makes striping slow on a lossy path: a
// piece on a socket stuck in loss recovery holds back every piece behind it.
// So both ends acknowledge what they have, and say how long the first piece
// still missing has been missing while later ones came in. Once that is well
// past the path's round trip, the piece and the next few missing are sent
// again on other sockets; whichever copy comes first is kept. The receiver
// times the gap, not the sender, so a piece that waited in a socket's queue,
// or a reader that fell behind, is not taken for one lost: sending copies
// then would only load the path more. A socket that dies costs nothing
// either: its pieces not yet acknowledged go again on the others, and the
// kharej opens a socket to replace it.
//
// Every socket is its own connection under the tunnel's encryption, and
// opens with a hello inside it: the bundle it belongs to, and whether it
// opens the bundle or joins it. The control channel says it is alone.

const (
	// stripePiece is the most one piece carries.
	stripePiece = 16 << 10
	// stripeWindowBytes is how much may be sent and not yet read by the
	// other end, each way: what about 1.3 Gbit/s across a 100 ms path needs.
	// In bytes, not pieces: tcpmux writes a frame's header and its data as
	// one write each, and half its pieces would be eight bytes.
	stripeWindowBytes = 16 << 20
	// stripeWindow bounds the pieces in that window, however small.
	stripeWindow = 4096
	// stripeAckEvery is how many pieces read make an acknowledgement go at
	// once rather than after stripeAckDelay.
	stripeAckEvery = 64
	// stripeMissing is how many missing pieces an acknowledgement names, and
	// stripeResendAtOnce how many of them go again when the gap is too old.
	stripeMissing      = 16
	stripeResendAtOnce = 4
	// stripeAckDelay gathers what arrives within it into one
	// acknowledgement.
	stripeAckDelay = 5 * time.Millisecond
	// stripeTick is how often a sender looks for its last pieces stuck with
	// nothing after them to show them missing.
	stripeTick = 10 * time.Millisecond
	// stripeStuckMin is the least time a gap stays open before its pieces go
	// again, whatever the round trip.
	stripeStuckMin = 50 * time.Millisecond
	// stripeTailMin is the least time the last piece sent waits for an
	// acknowledgement before it goes again.
	stripeTailMin = 250 * time.Millisecond
	// stripeOrphan is how long a bundle stays with no socket before it ends.
	stripeOrphan = 30 * time.Second
	// stripeCloseWait bounds how long Close waits for what was written to
	// arrive.
	stripeCloseWait = 10 * time.Second
	// stripePending bounds the bundles Iran keeps at once.
	stripePending = 4096
)

// stripeLowat bounds what each socket holds in the kernel unsent, so pieces
// wait where any socket can take them rather than behind a slow one. Two
// pieces: one download over eight sockets, 70 ms, measured 501 Mbit/s with
// 1% loss and 302 with each flow held to 32 Mbit/s, against 490 and 233 at
// the 128 KiB mux sessions take, and 441 and 262 with no bound. A variable,
// for the benchmark.
var stripeLowat = 32 << 10

// The hello: [magic][version][role][bundle].
var stripeMagic = [4]byte{'S', 'T', 'R', 'P'}

const stripeHelloLen = 4 + 1 + 1 + 16

const (
	stripeSolo byte = iota // the control channel, not striped
	stripeOpen             // the first socket of a new bundle
	stripeJoin             // one more socket of a bundle
)

// stripeOK is Iran's answer to a socket that opens or joins a bundle: the
// bundle is known, and the socket is in it. A join to a bundle Iran does not
// have is closed instead, which the kharej reads as the bundle gone.
const stripeOK byte = 0x5a

// The frames on a bundle's sockets.
const (
	stripeData byte = 1 + iota // [seq 8][len 2][bytes]
	stripeAck                  // [read 8][next 8][flags 1][gap ms 2][n 1][seq 8]×n
	stripeFin                  // [end 8]
)

const stripeAckFin = 1 // flag: the end the other side sent has arrived

var (
	errStripeHello    = errors.New("stripe: not a Stripe connection")
	errStripeProtocol = errors.New("stripe: the other end broke the protocol")
	errStripeLost     = errors.New("stripe: every socket was lost")
	errStripeRefused  = errors.New("stripe: the Iran server no longer has this connection")
)

func stripeHello(role byte, bundle [16]byte) []byte {
	b := make([]byte, 0, stripeHelloLen)
	b = append(b, stripeMagic[:]...)
	b = append(b, 1, role)
	return append(b, bundle[:]...)
}

func readStripeHello(r io.Reader) (role byte, bundle [16]byte, err error) {
	var b [stripeHelloLen]byte
	if _, err = io.ReadFull(r, b[:]); err != nil {
		return 0, bundle, err
	}
	if [4]byte(b[:4]) != stripeMagic || b[4] != 1 || b[5] > stripeJoin {
		return 0, bundle, errStripeHello
	}
	copy(bundle[:], b[6:])
	return b[5], bundle, nil
}

// stripePieceOut is a piece sent and not yet known to have arrived.
type stripePieceOut struct {
	seq      uint64
	data     []byte
	sock     int // the socket it last went on; -1 before it has gone
	sentAt   time.Time
	resentAt time.Time
	queued   bool // waiting in the resend queue
}

// stripeSock is one socket of a bundle.
type stripeSock struct {
	c    net.Conn
	id   int
	dead bool // under the bundle's lock
	gone chan struct{}
	buf  []byte // the writer's frame
}

// stripeConn is a bundle: the one connection its sockets carry together.
type stripeConn struct {
	client bool
	first  net.Conn // the socket it opened on, for addresses and options
	// redial, on the kharej, opens one more socket to the bundle, its hello
	// written.
	redial func() (net.Conn, error)
	want   int // sockets the kharej keeps open
	onDone func()

	mu       sync.Mutex
	socks    []*stripeSock
	nextID   int
	dialing  int
	sockWake chan struct{} // closed when a socket dies or joins
	orphan   *time.Timer
	closed   bool  // Close was called
	failure  error // why it ended; set once
	done     chan struct{}
	kick     chan struct{} // closed when an ack, the end or a resend waits

	// Sending.
	nextSeq   uint64
	unacked   map[uint64]*stripePieceOut // every piece from peerNext on
	fresh     chan *stripePieceOut
	resend    []*stripePieceOut
	peerRead  uint64 // the other end has read every piece below it
	peerNext  uint64 // ... and has every piece below it
	peerFin   bool   // ... and has our end
	sizes     []int  // the pieces from peerRead on, by size
	inflight  int    // their bytes
	winWake   chan struct{}
	wDeadline time.Time
	ticking   bool
	rtt       atomic.Int64 // the sockets' smallest round trip, in ns

	// Receiving.
	next      uint64 // the first piece not yet here
	highest   uint64 // one past the highest piece here
	early     map[uint64][]byte
	ready     [][]byte
	cur       []byte
	read      uint64 // pieces read whole
	ackedRead uint64 // read, as last acknowledged
	fin       bool
	end       uint64
	gapAt     uint64    // the missing piece the open gap is at
	gapSince  time.Time // when it opened; zero with no gap
	gapTimer  bool      // a timer acknowledges again while the gap stays
	readWake  chan struct{}
	rDeadline time.Time

	ackWant atomic.Bool
	ackSet  bool // an acknowledgement is scheduled
	finWant atomic.Bool
}

func newStripeConn(client bool, first net.Conn) *stripeConn {
	b := &stripeConn{
		client:   client,
		first:    first,
		done:     make(chan struct{}),
		kick:     make(chan struct{}),
		sockWake: make(chan struct{}),
		winWake:  make(chan struct{}),
		readWake: make(chan struct{}),
		unacked:  map[uint64]*stripePieceOut{},
		early:    map[uint64][]byte{},
		fresh:    make(chan *stripePieceOut, stripeWindow),
	}
	b.rtt.Store(int64(100 * time.Millisecond))
	return b
}

// broadcast wakes every waiter on *ch.
func broadcast(ch *chan struct{}) {
	close(*ch)
	*ch = make(chan struct{})
}

// stripeClient opens a bundle as the kharej: open gives a socket with its
// encryption handshake done. The first socket opens the bundle, and once Iran
// has it the others join, in the background.
func stripeClient(n int, open func() (net.Conn, error)) (net.Conn, error) {
	var bundle [16]byte
	if _, err := rand.Read(bundle[:]); err != nil {
		return nil, err
	}
	c, err := open()
	if err != nil {
		return nil, err
	}
	if err := stripeGreet(c, stripeOpen, bundle); err != nil {
		return nil, err
	}
	b := newStripeConn(true, c)
	b.want = max(1, min(n, config.StripeMaxConns))
	b.redial = func() (net.Conn, error) {
		c, err := open()
		if err != nil {
			return nil, err
		}
		return c, stripeGreet(c, stripeJoin, bundle)
	}
	b.attach(c)
	go b.keepSockets()
	return b, nil
}

// stripeGreet sends c's hello and waits for Iran's stripeOK. On failure c is
// closed; a socket Iran took and closed with no answer is errStripeRefused.
func stripeGreet(c net.Conn, role byte, bundle [16]byte) error {
	if _, err := c.Write(stripeHello(role, bundle)); err != nil {
		c.Close()
		return err
	}
	_ = c.SetReadDeadline(time.Now().Add(layerHandshakeTimeout))
	var ok [1]byte
	_, err := io.ReadFull(c, ok[:])
	switch {
	case err == nil && ok[0] != stripeOK:
		err = errStripeHello
	case errors.Is(err, io.EOF) || errors.Is(err, unix.ECONNRESET):
		err = errStripeRefused
	}
	if err != nil {
		c.Close()
		return err
	}
	_ = c.SetReadDeadline(time.Time{})
	return nil
}

// keepSockets is the kharej keeping the bundle at want sockets: opening the
// rest at first, and one for each that dies.
func (b *stripeConn) keepSockets() {
	var lastFail time.Time
	for {
		b.mu.Lock()
		if b.failure != nil {
			b.mu.Unlock()
			return
		}
		missing := 0
		if !b.closed && !b.fin {
			missing = b.want - len(b.socks) - b.dialing
		}
		wake := b.sockWake
		if missing > 0 && time.Since(lastFail) < time.Second {
			missing = 0 // a dial just failed: wait a little first
		}
		b.dialing += max(missing, 0)
		b.mu.Unlock()
		for range missing {
			go func() {
				c, err := b.redial()
				// Attached before it stops counting as dialling, or the
				// loop could open one more in between.
				if err == nil && !b.attach(c) {
					c.Close()
				}
				b.mu.Lock()
				b.dialing--
				if err != nil {
					lastFail = time.Now()
				}
				if errors.Is(err, errStripeRefused) && len(b.socks) == 0 {
					// Iran no longer has the bundle: it restarted, or ended it.
					b.finishLocked(err)
				}
				broadcast(&b.sockWake)
				b.mu.Unlock()
			}()
		}
		retry := time.NewTimer(time.Second)
		select {
		case <-wake:
		case <-retry.C:
		case <-b.done:
			retry.Stop()
			return
		}
		retry.Stop()
	}
}

// attach adds socket c to the bundle and starts its reader and writer. It
// reports false when the bundle has ended or is full.
func (b *stripeConn) attach(c net.Conn) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failure != nil || len(b.socks) >= config.StripeMaxConns {
		return false
	}
	if raw, ok := rawOf(c); ok && stripeLowat > 0 {
		setNotSentLowatTo(raw, stripeLowat)
	}
	s := &stripeSock{c: c, id: b.nextID, gone: make(chan struct{}), buf: make([]byte, 0, 11+stripePiece)}
	b.nextID++
	b.socks = append(b.socks, s)
	if b.orphan != nil {
		b.orphan.Stop()
		b.orphan = nil
	}
	if b.closed {
		b.finWant.Store(true)
	}
	broadcast(&b.sockWake)
	broadcast(&b.kick)
	go b.reader(s)
	go b.writer(s)
	return true
}

// sockDied drops a socket: what was on it and not yet acknowledged goes again
// on the others.
func (b *stripeConn) sockDied(s *stripeSock) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if s.dead {
		return
	}
	s.dead = true
	close(s.gone)
	s.c.Close()
	for i, x := range b.socks {
		if x == s {
			b.socks = append(b.socks[:i], b.socks[i+1:]...)
			break
		}
	}
	for _, p := range b.unacked {
		if p.sock == s.id && !p.queued {
			p.queued = true
			b.resend = append(b.resend, p)
		}
	}
	// An acknowledgement or the end may have been on it.
	b.ackWant.Store(true)
	if b.closed {
		b.finWant.Store(true)
	}
	broadcast(&b.sockWake)
	broadcast(&b.kick)
	if b.failure != nil || len(b.socks) > 0 {
		return
	}
	if b.closed || b.fin {
		b.finishLocked(net.ErrClosed)
		return
	}
	b.orphan = time.AfterFunc(stripeOrphan, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if len(b.socks) == 0 {
			b.finishLocked(errStripeLost)
		}
	})
}

// finishLocked ends the bundle: every socket closes, and every Read and
// Write from then on returns why (or io.EOF, once the other end's bytes
// have all been read).
func (b *stripeConn) finishLocked(why error) {
	if b.failure != nil {
		return
	}
	b.failure = why
	close(b.done)
	for _, s := range b.socks {
		s.dead = true
		close(s.gone)
		s.c.Close()
	}
	b.socks = nil
	if b.orphan != nil {
		b.orphan.Stop()
	}
	broadcast(&b.readWake)
	broadcast(&b.winWake)
	if b.onDone != nil {
		go b.onDone()
	}
}

// ended reports whether the bundle is over.
func (b *stripeConn) ended() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.failure != nil
}

// writer sends on one socket: an acknowledgement or the end when one waits,
// then a piece to send again, then the next new piece.
func (b *stripeConn) writer(s *stripeSock) {
	for {
		frame, ok := b.nextFrame(s)
		if !ok {
			return
		}
		if _, err := s.c.Write(frame); err != nil {
			b.sockDied(s)
			return
		}
	}
}

func (b *stripeConn) nextFrame(s *stripeSock) ([]byte, bool) {
	for {
		b.mu.Lock()
		if s.dead {
			b.mu.Unlock()
			return nil, false
		}
		if b.ackWant.Swap(false) {
			frame := b.ackFrameLocked(s.buf[:0])
			b.mu.Unlock()
			return frame, true
		}
		if b.closed && b.finWant.Swap(false) {
			frame := append(s.buf[:0], stripeFin)
			frame = binary.BigEndian.AppendUint64(frame, b.nextSeq)
			b.mu.Unlock()
			return frame, true
		}
		if p := b.takeResendLocked(s); p != nil {
			p.resentAt = time.Now()
			frame := b.dataFrameLocked(s, p)
			b.mu.Unlock()
			return frame, true
		}
		kick := b.kick
		b.mu.Unlock()
		select {
		case p := <-b.fresh:
			b.mu.Lock()
			if s.dead {
				// Not sent: it goes on another socket.
				if !p.queued && p.seq >= b.peerNext {
					p.queued = true
					b.resend = append(b.resend, p)
					broadcast(&b.kick)
				}
				b.mu.Unlock()
				return nil, false
			}
			if p.seq < b.peerNext {
				b.mu.Unlock()
				continue
			}
			p.sentAt = time.Now()
			frame := b.dataFrameLocked(s, p)
			b.mu.Unlock()
			return frame, true
		case <-kick:
		case <-s.gone:
			return nil, false
		}
	}
}

// takeResendLocked is the first piece waiting to go again that did not last
// go on s, unless s is the only socket.
func (b *stripeConn) takeResendLocked(s *stripeSock) *stripePieceOut {
	alone := len(b.socks) == 1
	for i := 0; i < len(b.resend); i++ {
		p := b.resend[i]
		if p.seq < b.peerNext {
			b.resend = append(b.resend[:i], b.resend[i+1:]...)
			p.queued = false
			i--
			continue
		}
		if p.sock != s.id || alone {
			b.resend = append(b.resend[:i], b.resend[i+1:]...)
			p.queued = false
			return p
		}
	}
	return nil
}

func (b *stripeConn) dataFrameLocked(s *stripeSock, p *stripePieceOut) []byte {
	p.sock = s.id
	frame := append(s.buf[:0], stripeData)
	frame = binary.BigEndian.AppendUint64(frame, p.seq)
	frame = binary.BigEndian.AppendUint16(frame, uint16(len(p.data)))
	return append(frame, p.data...)
}

// ackFrameLocked says what has arrived: every piece below next, every piece
// below read read, and the pieces past next still missing.
func (b *stripeConn) ackFrameLocked(frame []byte) []byte {
	frame = append(frame, stripeAck)
	frame = binary.BigEndian.AppendUint64(frame, b.read)
	frame = binary.BigEndian.AppendUint64(frame, b.next)
	var flags byte
	if b.fin {
		flags |= stripeAckFin
	}
	var gap uint16
	if !b.gapSince.IsZero() {
		gap = uint16(min(time.Since(b.gapSince).Milliseconds(), 65535))
	}
	frame = append(frame, flags)
	frame = binary.BigEndian.AppendUint16(frame, gap)
	frame = append(frame, 0)
	n := 0
	for seq := b.next; seq < b.highest && n < stripeMissing; seq++ {
		if _, ok := b.early[seq]; !ok {
			frame = binary.BigEndian.AppendUint64(frame, seq)
			n++
		}
	}
	frame[1+8+8+1+2] = byte(n)
	b.ackedRead = b.read
	return frame
}

// wantAckLocked schedules an acknowledgement: at once when the reader has
// freed a quarter of the window, else after stripeAckDelay.
func (b *stripeConn) wantAckLocked(now bool) {
	if now {
		b.ackWant.Store(true)
		broadcast(&b.kick)
		return
	}
	if b.ackSet {
		return
	}
	b.ackSet = true
	time.AfterFunc(stripeAckDelay, func() {
		b.mu.Lock()
		b.ackSet = false
		if b.failure == nil {
			b.ackWant.Store(true)
			broadcast(&b.kick)
		}
		b.mu.Unlock()
	})
}

// reader takes the frames one socket brings.
func (b *stripeConn) reader(s *stripeSock) {
	br := bufio.NewReaderSize(s.c, 64<<10)
	var head [8 + 8 + 1 + 2 + 1]byte
	fail := func() { b.sockDied(s) }
	for {
		kind, err := br.ReadByte()
		if err != nil {
			fail()
			return
		}
		switch kind {
		case stripeData:
			if _, err := io.ReadFull(br, head[:10]); err != nil {
				fail()
				return
			}
			seq, n := binary.BigEndian.Uint64(head[:8]), int(binary.BigEndian.Uint16(head[8:10]))
			if n == 0 || n > stripePiece {
				b.protocolError()
				return
			}
			data := make([]byte, n)
			if _, err := io.ReadFull(br, data); err != nil {
				fail()
				return
			}
			if !b.gotData(seq, data) {
				return
			}
		case stripeAck:
			if _, err := io.ReadFull(br, head[:20]); err != nil {
				fail()
				return
			}
			read, next := binary.BigEndian.Uint64(head[:8]), binary.BigEndian.Uint64(head[8:16])
			flags, n := head[16], int(head[19])
			gap := time.Duration(binary.BigEndian.Uint16(head[17:19])) * time.Millisecond
			if n > stripeMissing {
				b.protocolError()
				return
			}
			miss := make([]uint64, n)
			for i := range miss {
				if _, err := io.ReadFull(br, head[:8]); err != nil {
					fail()
					return
				}
				miss[i] = binary.BigEndian.Uint64(head[:8])
			}
			if !b.gotAck(read, next, flags, gap, miss) {
				return
			}
		case stripeFin:
			if _, err := io.ReadFull(br, head[:8]); err != nil {
				fail()
				return
			}
			b.gotFin(binary.BigEndian.Uint64(head[:8]))
		default:
			b.protocolError()
			return
		}
	}
}

func (b *stripeConn) protocolError() {
	b.mu.Lock()
	b.finishLocked(errStripeProtocol)
	b.mu.Unlock()
}

func (b *stripeConn) gotData(seq uint64, data []byte) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if seq >= b.read+stripeWindow || b.fin && seq >= b.end {
		b.finishLocked(errStripeProtocol)
		return false
	}
	if seq < b.next {
		return true // a copy of one already here
	}
	if _, dup := b.early[seq]; dup {
		return true
	}
	if seq == b.next {
		b.ready = append(b.ready, data)
		b.next++
		for {
			more, ok := b.early[b.next]
			if !ok {
				break
			}
			delete(b.early, b.next)
			b.ready = append(b.ready, more)
			b.next++
		}
		broadcast(&b.readWake)
	} else {
		b.early[seq] = data
	}
	b.highest = max(b.highest, seq+1)
	switch {
	case b.highest <= b.next:
		b.gapSince = time.Time{}
	case b.gapSince.IsZero() || b.gapAt != b.next:
		b.gapAt, b.gapSince = b.next, time.Now()
	}
	if !b.gapSince.IsZero() {
		b.watchGapLocked()
	}
	b.wantAckLocked(false)
	return true
}

// watchGapLocked acknowledges again every stripeStuckMin while a gap stays
// open, so the sender learns how old it is even when nothing more arrives.
func (b *stripeConn) watchGapLocked() {
	if b.gapTimer {
		return
	}
	b.gapTimer = true
	time.AfterFunc(stripeStuckMin, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.gapTimer = false
		if b.failure != nil || b.gapSince.IsZero() {
			return
		}
		b.ackWant.Store(true)
		broadcast(&b.kick)
		b.watchGapLocked()
	})
}

func (b *stripeConn) gotAck(read, next uint64, flags byte, gap time.Duration, miss []uint64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if read > next || next > b.nextSeq {
		b.finishLocked(errStripeProtocol)
		return false
	}
	if read > b.peerRead {
		for ; b.peerRead < read; b.peerRead++ {
			b.inflight -= b.sizes[0]
			b.sizes = b.sizes[1:]
		}
		broadcast(&b.winWake)
	}
	for ; b.peerNext < next; b.peerNext++ {
		delete(b.unacked, b.peerNext)
	}
	if flags&stripeAckFin != 0 {
		b.peerFin = true
	}
	// A gap open well past the round trip: the piece at it, and the next few
	// missing, go again on other sockets — each once in that time.
	if stuck := b.stuckAfter(); gap >= stuck {
		now := time.Now()
		queued := false
		for i, seq := range append([]uint64{next}, miss...) {
			if i == stripeResendAtOnce {
				break
			}
			p := b.unacked[seq]
			if p == nil || p.queued || p.sock < 0 || now.Sub(p.resentAt) < stuck {
				continue
			}
			p.queued = true
			b.resend = append(b.resend, p)
			queued = true
		}
		if queued {
			broadcast(&b.kick)
		}
	}
	b.closeIfDoneLocked()
	return true
}

// stuckAfter is how long a gap stays open before its pieces go again: well
// past the sockets' round trip, which is about what TCP takes to recover a
// lost packet itself.
func (b *stripeConn) stuckAfter() time.Duration {
	rtt := time.Duration(b.rtt.Load())
	return max(stripeStuckMin, rtt+rtt/2)
}

func (b *stripeConn) gotFin(end uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if end < b.next {
		b.finishLocked(errStripeProtocol)
		return
	}
	b.fin, b.end = true, end
	broadcast(&b.readWake)
	b.wantAckLocked(true)
	if b.closed {
		b.finishLocked(net.ErrClosed)
	}
}

// closeIfDoneLocked ends a closed bundle once the other end has everything
// written to it, and knows it is the end.
func (b *stripeConn) closeIfDoneLocked() {
	if b.closed && b.peerFin && b.peerNext >= b.nextSeq {
		b.finishLocked(net.ErrClosed)
	}
}

// ticker sends again what has been missing too long, while anything is
// unacknowledged.
func (b *stripeConn) ticker() {
	t := time.NewTicker(stripeTick)
	defer t.Stop()
	lastRTT := time.Time{}
	for {
		select {
		case <-t.C:
		case <-b.done:
			return
		}
		now := time.Now()
		if now.Sub(lastRTT) > 500*time.Millisecond {
			lastRTT = now
			b.sampleRTT()
		}
		b.mu.Lock()
		if len(b.unacked) == 0 || b.failure != nil {
			b.ticking = false
			b.mu.Unlock()
			return
		}
		// The oldest piece unacknowledged long after it went: the last ones
		// sent, with nothing after them to open a gap.
		tail := max(stripeTailMin, 3*time.Duration(b.rtt.Load()))
		if p := b.unacked[b.peerNext]; p != nil && !p.queued && p.sock >= 0 &&
			now.Sub(p.sentAt) > tail && now.Sub(p.resentAt) > tail {
			p.queued = true
			b.resend = append(b.resend, p)
			broadcast(&b.kick)
		}
		b.mu.Unlock()
	}
}

// sampleRTT is the smallest smoothed round trip of the bundle's sockets.
func (b *stripeConn) sampleRTT() {
	b.mu.Lock()
	socks := make([]net.Conn, 0, len(b.socks))
	for _, s := range b.socks {
		socks = append(socks, s.c)
	}
	b.mu.Unlock()
	best := time.Duration(0)
	for _, c := range socks {
		raw, ok := rawOf(c)
		if !ok {
			continue
		}
		_ = raw.Control(func(fd uintptr) {
			info, err := unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
			if err == nil && info.Rtt > 0 {
				if d := time.Duration(info.Rtt) * time.Microsecond; best == 0 || d < best {
					best = d
				}
			}
		})
	}
	if best > 0 {
		b.rtt.Store(int64(best))
	}
}

func (b *stripeConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.cur) == 0 && len(b.ready) == 0 {
		switch {
		case b.fin && b.next >= b.end:
			return 0, io.EOF
		case b.closed:
			return 0, net.ErrClosed
		case b.failure != nil:
			return 0, b.failure
		}
		if err := b.waitLocked(b.readWake, b.rDeadline); err != nil {
			return 0, err
		}
	}
	n := 0
	for n < len(p) {
		if len(b.cur) == 0 {
			if len(b.ready) == 0 {
				break
			}
			b.cur, b.ready[0] = b.ready[0], nil
			b.ready = b.ready[1:]
		}
		k := copy(p[n:], b.cur)
		n += k
		b.cur = b.cur[k:]
		if len(b.cur) == 0 {
			b.read++
		}
	}
	b.wantAckLocked(b.read-b.ackedRead >= stripeAckEvery)
	return n, nil
}

func (b *stripeConn) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	written := 0
	for len(p) > 0 {
		switch {
		case b.closed:
			return written, net.ErrClosed
		case b.failure != nil:
			return written, b.failure
		}
		if b.nextSeq-b.peerRead >= stripeWindow || b.inflight >= stripeWindowBytes {
			if err := b.waitLocked(b.winWake, b.wDeadline); err != nil {
				return written, err
			}
			continue
		}
		n := min(len(p), stripePiece)
		piece := &stripePieceOut{seq: b.nextSeq, data: append([]byte(nil), p[:n]...), sock: -1}
		b.unacked[piece.seq] = piece
		b.nextSeq++
		b.sizes = append(b.sizes, n)
		b.inflight += n
		b.fresh <- piece // never full: it holds at most the window
		if !b.ticking {
			b.ticking = true
			go b.ticker()
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

// waitLocked waits, unlocked, for wake or deadline.
func (b *stripeConn) waitLocked(wake chan struct{}, deadline time.Time) error {
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		d := time.Until(deadline)
		if d <= 0 {
			return os.ErrDeadlineExceeded
		}
		t := time.NewTimer(d)
		defer t.Stop()
		timeout = t.C
	}
	b.mu.Unlock()
	defer b.mu.Lock()
	select {
	case <-wake:
		return nil
	case <-timeout:
		return os.ErrDeadlineExceeded
	}
}

// Close ends the bundle once the other end has everything written to it,
// or stripeCloseWait has passed.
func (b *stripeConn) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.failure != nil {
		b.closed = true
		return nil
	}
	b.closed = true
	broadcast(&b.readWake)
	broadcast(&b.winWake)
	if b.fin || len(b.socks) == 0 {
		b.finishLocked(net.ErrClosed)
		return nil
	}
	b.finWant.Store(true)
	broadcast(&b.kick)
	time.AfterFunc(stripeCloseWait, func() {
		b.mu.Lock()
		b.finishLocked(net.ErrClosed)
		b.mu.Unlock()
	})
	return nil
}

func (b *stripeConn) LocalAddr() net.Addr  { return b.first.LocalAddr() }
func (b *stripeConn) RemoteAddr() net.Addr { return b.first.RemoteAddr() }

// NetConn is the socket the bundle opened on, for the options the engine
// sets.
func (b *stripeConn) NetConn() net.Conn { return b.first }

func (b *stripeConn) SetDeadline(t time.Time) error {
	_ = b.SetWriteDeadline(t)
	return b.SetReadDeadline(t)
}

func (b *stripeConn) SetReadDeadline(t time.Time) error {
	b.mu.Lock()
	b.rDeadline = t
	broadcast(&b.readWake)
	b.mu.Unlock()
	return nil
}

func (b *stripeConn) SetWriteDeadline(t time.Time) error {
	b.mu.Lock()
	b.wDeadline = t
	broadcast(&b.winWake)
	b.mu.Unlock()
	return nil
}

// stripeJoiner is Iran's table of bundles: an opening socket starts one and
// hands it on, a joining one is added to its bundle, and the control channel
// passes alone.
type stripeJoiner struct {
	mu      sync.Mutex
	bundles map[[16]byte]*stripeConn
	ready   func(net.Conn) bool
	logger  *logrus.Logger
}

func newStripeJoiner(ready func(net.Conn) bool, logger *logrus.Logger) *stripeJoiner {
	return &stripeJoiner{bundles: map[[16]byte]*stripeConn{}, ready: ready, logger: logger}
}

func (j *stripeJoiner) admit(c net.Conn) {
	_ = c.SetReadDeadline(time.Now().Add(layerHandshakeTimeout))
	role, key, err := readStripeHello(c)
	if err != nil {
		j.logger.Debugf("stripe: %s: %v", c.RemoteAddr(), err)
		c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	switch role {
	case stripeSolo:
		if !j.ready(c) {
			c.Close()
		}
	case stripeOpen:
		j.mu.Lock()
		if _, taken := j.bundles[key]; taken || len(j.bundles) >= stripePending {
			j.mu.Unlock()
			j.logger.Debugf("stripe: refused a bundle from %s", c.RemoteAddr())
			c.Close()
			return
		}
		b := newStripeConn(false, c)
		b.onDone = func() {
			j.mu.Lock()
			if j.bundles[key] == b {
				delete(j.bundles, key)
			}
			j.mu.Unlock()
		}
		j.bundles[key] = b
		j.mu.Unlock()
		if _, err := c.Write([]byte{stripeOK}); err != nil {
			b.mu.Lock()
			b.finishLocked(err)
			b.mu.Unlock()
			c.Close()
			return
		}
		b.attach(c)
		if !j.ready(b) {
			b.Close()
		}
	default:
		j.mu.Lock()
		b := j.bundles[key]
		j.mu.Unlock()
		// An ended bundle stays listed until its onDone has run. Answering a
		// join for it would tell the kharej the bundle lives, and have it dial
		// again as soon as the socket closed.
		if b == nil || b.ended() {
			j.logger.Debugf("stripe: a socket from %s joins no bundle", c.RemoteAddr())
			c.Close()
			return
		}
		if _, err := c.Write([]byte{stripeOK}); err != nil || !b.attach(c) {
			c.Close()
		}
	}
}
