package handlers

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/backpack/backpack/internal/metrics"
	"github.com/backpack/backpack/internal/utils/network"
	"github.com/backpack/backpack/internal/web"
	"github.com/sirupsen/logrus"
)

func TCPConnectionHandler(ctx context.Context, proxyProtocol bool, from net.Conn, to net.Conn, logger *logrus.Logger, usage *web.Usage, remotePort int, sniffer bool) {
	stop := context.AfterFunc(ctx, func() { from.Close(); to.Close() })
	defer stop()

	// Write Proxy Protocol V2 Header
	if proxyProtocol {
		err := WriteProxyProtocol(from, to)
		if err != nil {
			logger.Error(err)
			from.Close()
			to.Close()
			return
		}
	}

	// Both directions run in their own goroutine so that cancellation is seen
	// even when the connection is completely idle. Running one of them here
	// meant the ctx case was not reached until that Read returned, and an idle
	// Read returns when the peer sends something — which on a connection
	// nobody is using is never. A tunnel could shut down or reload and leave
	// the previous generation's forwarded connections open behind it, holding
	// their descriptors and their goroutines for as long as the process ran.
	forward, backward := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(forward)
		transferData(from, to, logger, usage, remotePort, sniffer)
	}()
	go func() {
		defer close(backward)
		transferData(to, from, logger, usage, remotePort, sniffer)
	}()

	AwaitDirections(ctx, forward, backward, from, to)
}

// awaitRelay waits for a two-directional copy to finish, or for the context to
// end, and leaves nothing of it running either way.
//
// Closing is the only thing that interrupts a blocked Read, so both ends are
// closed on the way out whichever case wins. Waiting for the second copy
// afterwards is what makes that a guarantee rather than a hope: the caller
// releases its connection quota when this returns, so no copy from this
// connection may still be running at that point.
func awaitRelay(ctx context.Context, done <-chan struct{}, ends ...io.Closer) {
	finished := 0
	select {
	case <-ctx.Done():
	case <-done:
		finished = 1
	}

	for _, end := range ends {
		end.Close()
	}

	for finished < 2 {
		<-done
		finished++
	}
}

// transferData moves one direction of a forwarded connection.
//
// It prefers the zero-copy path, which needs a real socket at each end: the
// counting wrapper is unwrapped for it (the loop below counts instead), but a
// bandwidth-limited connection is not, because pacing bytes means looking at
// them. Anything that is not two plain TCP sockets — a mux stream, a KCP
// session, a websocket, a rate-limited conn, or any platform that is not
// Linux — falls through to the buffered copy, which is also where the fast
// path lands if the kernel declines it.
func transferData(from net.Conn, to net.Conn, logger *logrus.Logger, usage *web.Usage, remotePort int, sniffer bool) {
	if spliceTransfer(from, to, logger, usage, remotePort, sniffer) {
		countSpliced()
		return
	}
	countBuffered()

	bufp := getRelayBuffer()
	defer putRelayBuffer(bufp)
	buf := *bufp
	for {
		// Read data from the source connection
		r, err := from.Read(buf)
		// A Read is allowed to return bytes and an error together, and io.Reader
		// says plainly that the bytes come first: process them, then the error.
		// Returning here on the error threw away whatever it had just read, so a
		// connection whose last read carries data and EOF in one call loses that
		// data — the final record of a response, silently, on a path that
		// otherwise carries everything faithfully.
		//
		// None of the readers on this path does it today: noiseConn, smux and
		// kcp all return (0, err) at the end. So this is latent rather than a
		// bug anybody has seen, and it stays latent only for as long as nobody
		// puts a different reader here.
		if r > 0 {
			if !writeAll(from, to, buf[:r], logger, usage, remotePort, sniffer) {
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				logger.Trace("reader stream closed or EOF received")
			} else {
				logger.Trace("unable to read from the connection: ", err)
			}
			FinishDirection(from, to, err)
			return
		}
	}
}

// writeAll puts one read's worth of bytes on the far side, reporting false when
// the pair has been closed and the caller should stop.
func writeAll(from, to net.Conn, data []byte, logger *logrus.Logger, usage *web.Usage, remotePort int, sniffer bool) bool {
	totalWritten := 0
	for totalWritten < len(data) {
		// Write data to the destination connection
		w, err := to.Write(data[totalWritten:])
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				logger.Trace("writer stream closed or EOF received")
			} else {
				logger.Trace("unable to write to the connection: ", err)
			}
			from.Close()
			to.Close()
			return false
		}
		if w == 0 {
			from.Close()
			to.Close()
			return false
		}
		totalWritten += w
	}

	// Avoid boxing byte counts when tracing is disabled.
	if logger.IsLevelEnabled(logrus.TraceLevel) {
		logger.Tracef("read data: %d bytes, written data: %d bytes", len(data), totalWritten)
	}
	if sniffer {
		usage.AddOrUpdatePort(remotePort, uint64(totalWritten))
	}
	return true
}

// spliceTransfer runs one direction through the kernel when both ends are plain
// TCP sockets, and reports whether it did. A false return means nothing was
// moved and the caller must copy the stream itself.
func spliceTransfer(from net.Conn, to net.Conn, logger *logrus.Logger, usage *web.Usage, remotePort int, sniffer bool) bool {
	// Off unless the operator asked for it. See zerocopy.go for why the
	// default is the slower path.
	if !ZeroCopy() {
		return false
	}

	// Unwrapping the counter is safe because onChunk below counts exactly what
	// it would have. Unwrapping anything else would not be — a bandwidth cap
	// disappears if the bytes stop passing through it — so nothing else is
	// unwrapped, and a limited connection simply is not a *net.TCPConn here.
	fromConn, fromCounted := metrics.Uncount(from)
	toConn, toCounted := metrics.Uncount(to)

	src, ok := fromConn.(*net.TCPConn)
	if !ok {
		return false
	}
	dst, ok := toConn.(*net.TCPConn)
	if !ok {
		return false
	}

	// CountedConn is applied to the tunnel side only, so at most one of these
	// is true and the same bytes are never counted twice.
	onChunk := func(n int) {
		switch {
		case fromCounted:
			metrics.AddBytes(uint64(n), 0)
		case toCounted:
			metrics.AddBytes(0, uint64(n))
		}
		if sniffer {
			usage.AddOrUpdatePort(remotePort, uint64(n))
		}
	}

	handled, err := spliceRelay(dst, src, onChunk)
	if !handled {
		return false
	}
	if err != nil && !errors.Is(err, net.ErrClosed) {
		logger.Trace("zero-copy transfer ended: ", err)
	}

	FinishDirection(from, to, err)
	return true
}

// Unwrapping here only identifies capabilities; copies still use the original
// connections so pacing and usage accounting stay on the data path.
func relayConn(c net.Conn) net.Conn {
	for range 8 {
		raw, counted := metrics.Uncount(c)
		if counted {
			c = raw
			continue
		}
		if wrapper, ok := c.(interface{ UnderlyingConn() net.Conn }); ok {
			c = wrapper.UnderlyingConn()
			continue
		}
		return c
	}
	return nil
}

// halfCloser is what ends one direction of c by itself, or nil where only the
// whole connection can be closed.
func halfCloser(c net.Conn) interface{ CloseWrite() error } {
	for range 8 {
		switch conn := relayConn(c).(type) {
		case *net.TCPConn:
			return conn
		case *network.QUICStreamConn:
			return conn
		case interface {
			CloseWrite() error
			PreservesDirectionalEOF()
		}:
			return conn
		case interface{ HalfCloseOn() net.Conn }:
			// A record layer whose stream ends where the socket under it does.
			c = conn.HalfCloseOn()
		default:
			return nil
		}
	}
	return nil
}

// endsByHalves reports whether end of stream from c means only that the other
// side has stopped sending. A mux stream says so itself: a peer too old to
// half-close ends a stream only by closing it.
func endsByHalves(c net.Conn) bool {
	if h, ok := relayConn(c).(interface{ HalfClosed() bool }); ok {
		return h.HalfClosed()
	}
	return halfCloser(c) != nil
}

// FinishDirection ends the direction from → to after reading from failed with
// err: at the end of the stream it half-closes to, where both connections carry
// a directional EOF, and otherwise closes both.
func FinishDirection(from, to net.Conn, err error) {
	if (err == nil || errors.Is(err, io.EOF)) && endsByHalves(from) {
		if conn := halfCloser(to); conn != nil && conn.CloseWrite() == nil {
			return
		}
	}
	from.Close()
	to.Close()
}

// peerClosed closes when the far end of c will take nothing more. Nil, which
// never fires, for a connection that shows that by failing on its own.
func peerClosed(c net.Conn) <-chan struct{} {
	if p, ok := relayConn(c).(interface{ PeerClosed() <-chan struct{} }); ok {
		return p.PeerClosed()
	}
	return nil
}

// AwaitDirections waits for the two copies of a relay — forward reading from,
// backward reading to — and closes both connections once neither has anything
// left to do, or the context ends. A direction that cannot half-close has
// already closed both, which ends the other.
func AwaitDirections(ctx context.Context, forward, backward <-chan struct{}, from, to net.Conn) {
	cancelled := ctx.Done()
	goneFrom, goneTo := peerClosed(from), peerClosed(to)
	shut := func() {
		from.Close()
		to.Close()
		cancelled, goneFrom, goneTo = nil, nil, nil
	}
	// last delivers what a peer that has left had already sent, then closes.
	last := func(delivery <-chan struct{}) {
		if delivery != nil {
			select {
			case <-delivery:
			case <-ctx.Done():
			}
		}
		shut()
	}
	for forward != nil || backward != nil {
		select {
		case <-forward:
			forward = nil
		case <-backward:
			backward = nil
		case <-goneFrom:
			last(forward)
		case <-goneTo:
			last(backward)
		case <-cancelled:
			shut()
		}
	}
	from.Close()
	to.Close()
}
