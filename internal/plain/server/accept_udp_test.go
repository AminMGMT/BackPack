package server

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/plain/core"
	"github.com/backpack/backpack/internal/web"
	"github.com/sirupsen/logrus"
)

// udpRig is one forwarded UDP flow being carried: the user's socket, the flow,
// and the far end of its tunnel connection.
type udpRig struct {
	user  *net.UDPConn
	flow  *LocalAcceptUDPConn
	table *udpTable
	far   net.Conn
	done  chan struct{}
}

func newUDPRig(t *testing.T, rtt int64) *udpRig {
	t.Helper()
	loopback := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
	listener, err := net.ListenUDP("udp", loopback)
	if err != nil {
		t.Fatal(err)
	}
	user, err := net.ListenUDP("udp", loopback)
	if err != nil {
		t.Fatal(err)
	}
	near, far := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		far.Close()
		listener.Close()
		user.Close()
	})

	table := &udpTable{m: map[string]*LocalAcceptUDPConn{}}
	clientAddr := user.LocalAddr().(*net.UDPAddr)
	flow := &LocalAcceptUDPConn{
		payload:    make(chan []byte, udpQueue),
		listener:   listener,
		clientAddr: clientAddr,
		table:      table,
	}
	table.m[clientAddr.String()] = flow

	logger := logrus.New()
	logger.SetOutput(io.Discard)
	rig := &udpRig{user: user, flow: flow, table: table, far: far, done: make(chan struct{})}
	go func() {
		defer close(rig.done)
		UDPConnectionHandler(ctx, flow, near, logger, &web.Usage{}, 0, false, rtt)
	}()
	return rig
}

// reply sends one datagram from the target, stamped with the kharej's clock,
// and waits for the user to get it.
func (r *udpRig) reply(t *testing.T, clock time.Duration, data string) {
	t.Helper()
	stamp := (time.Now().Add(clock).UnixMilli()) % (10 * 60 * 1000)
	frame := binary.BigEndian.AppendUint32(nil, uint32(stamp))
	frame = binary.BigEndian.AppendUint16(frame, uint16(len(data)))
	frame = append(frame, data...)
	r.far.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := r.far.Write(frame); err != nil {
		t.Fatalf("the tunnel connection was closed: %v", err)
	}
	r.user.SetReadDeadline(time.Now().Add(2 * time.Second))
	got := make([]byte, 1500)
	n, _, err := r.user.ReadFromUDP(got)
	if err != nil || string(got[:n]) != data {
		t.Fatalf("the user got %q, %v; want %q", got[:n], err, data)
	}
}

func (r *udpRig) ended(within time.Duration) bool {
	select {
	case <-r.done:
		return true
	case <-time.After(within):
		return false
	}
}

func shortIdle(t *testing.T, d time.Duration) {
	old := udpIdleTimeout
	udpIdleTimeout = d
	// Registered before the rig, so it runs after the rig has stopped.
	t.Cleanup(func() { udpIdleTimeout = old })
}

// A flow where only the target sends, a stream of video or sensor readings, was
// closed a minute after the user's last packet.
func TestAUDPFlowThatOnlyReceivesStaysOpen(t *testing.T) {
	shortIdle(t, 300*time.Millisecond)
	r := newUDPRig(t, 0)
	for range 10 {
		time.Sleep(100 * time.Millisecond)
		r.reply(t, 0, "frame")
	}
	if !r.ended(2 * time.Second) {
		t.Fatal("a flow with no traffic either way stayed open")
	}
	r.table.mu.Lock()
	defer r.table.mu.Unlock()
	if len(r.table.m) != 0 {
		t.Fatal("the closed flow is still in the table")
	}
}

func TestAUDPFlowEndsWithItsTunnelConnection(t *testing.T) {
	r := newUDPRig(t, 0)
	r.flow.payload <- []byte("hello")
	got := make([]byte, 7)
	if _, err := io.ReadFull(r.far, got); err != nil || string(got[2:]) != "hello" {
		t.Fatalf("the tunnel got %q, %v", got, err)
	}
	r.far.Close()
	if !r.ended(2 * time.Second) {
		t.Fatal("the flow outlived its tunnel connection")
	}
}

func TestEachDatagramIsFramedWithItsOwnLength(t *testing.T) {
	r := newUDPRig(t, 0)
	for _, want := range []string{"a long first datagram", "short", ""} {
		r.flow.payload <- []byte(want)
		head := make([]byte, 2)
		if _, err := io.ReadFull(r.far, head); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, binary.BigEndian.Uint16(head))
		if _, err := io.ReadFull(r.far, got); err != nil || string(got) != want {
			t.Fatalf("the tunnel got %q, %v; want %q", got, err, want)
		}
	}
}

// The kharej stamps its packets with its own clock. However far that is from
// this server's, the flow is not congested for it.
func TestAUDPFlowIsNotCongestedByClocksThatDisagree(t *testing.T) {
	for _, offset := range []time.Duration{-time.Hour, -4 * time.Second, 0, 4 * time.Second} {
		r := newUDPRig(t, 100)
		for range 3 {
			r.reply(t, offset, "packet")
		}
		if r.flow.IsCongested.Load() {
			t.Fatalf("clocks %s apart made the flow congested", offset)
		}
		// A packet that really did wait, 1s behind the ones before it.
		r.reply(t, offset-time.Second, "late")
		r.reply(t, offset, "next")
		if !r.flow.IsCongested.Load() {
			t.Fatalf("with clocks %s apart a packet a second late was not noticed", offset)
		}
	}
}

func TestQueueDelayIsMeasuredFromTheQuickestPacket(t *testing.T) {
	var d queueDelay
	for _, step := range []struct{ diff, want int64 }{
		{5000, 0},                     // the first packet sets the offset
		{5200, 200},                   // 200ms slower
		{4900, 0},                     // quicker: the new offset
		{5200, 300},                   // measured from it
		{4900 - stampPeriod + 50, 50}, // the stamp wrapped
		{4900 + stampPeriod, 0},       // and the arrival time
	} {
		if got := d.of(step.diff); got != step.want {
			t.Fatalf("of(%d) = %d, want %d", step.diff, got, step.want)
		}
	}
}

// Each flow used to reserve 2.3 MB for its queue, used or not.
func TestAUDPFlowReservesLittleMemory(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	probe, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.LocalAddr().String()
	probe.Close()

	flows := make(chan *LocalAcceptUDPConn, 1)
	go listenUDP(ctx, new(core.Holds), logger, addr, "9", func(f *LocalAcceptUDPConn) bool {
		flows <- f
		return true
	})
	user, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer user.Close()

	deadline := time.After(5 * time.Second)
	for {
		user.Write([]byte("x"))
		select {
		case f := <-flows:
			if reserved := cap(f.payload) * 24; reserved > 64<<10 {
				t.Fatalf("a flow reserved %d bytes for its queue", reserved)
			}
			return
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			t.Fatal("no flow was accepted")
		}
	}
}
