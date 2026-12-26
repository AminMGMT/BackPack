package handlers

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Half-close on a websocket.
//
// An end that has nothing more to send says so with an ordinary close frame and
// leaves the connection open, so the answer can still come the other way. A
// peer too old to know this echoes the frame and closes, which is what it did
// before when the connection was simply closed. Neither end treats a dropped
// connection, the old way of ending, as anything but the end of both
// directions.

// WSEnds is which directions of one relayed websocket have ended.
type WSEnds struct {
	ws        *websocket.Conn
	mu        sync.Mutex
	sent, got bool
}

// NewWSEnds readies ws for a relay; it must be called before ws is read.
func NewWSEnds(ws *websocket.Conn) *WSEnds {
	// No echo: it would end this side's sending too.
	ws.SetCloseHandler(func(int, string) error { return nil })
	return &WSEnds{ws: ws}
}

// SendEnd is called when reading tcp has failed. True means the peer was told
// that this side has finished, and the other direction goes on; otherwise the
// caller closes both.
func (e *WSEnds) SendEnd(tcp net.Conn, readErr error) bool {
	if !errors.Is(readErr, io.EOF) || halfCloser(tcp) == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.got {
		return false
	}
	end := websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")
	if e.ws.WriteControl(websocket.CloseMessage, end, time.Now().Add(10*time.Second)) != nil {
		return false
	}
	e.sent = true
	return true
}

// PeerEnded is called when reading the websocket has failed. Where that was the
// peer's half-close, it passes it on to tcp and returns only once the peer has
// gone altogether. The caller closes both afterwards either way.
func (e *WSEnds) PeerEnded(tcp net.Conn, readErr error) {
	var closed *websocket.CloseError
	if !errors.As(readErr, &closed) || closed.Code != websocket.CloseNormalClosure {
		return
	}
	conn := halfCloser(tcp)
	e.mu.Lock()
	// With this side's end already sent, both directions are over.
	over := e.sent || conn == nil
	e.got = true
	e.mu.Unlock()
	if over || conn.CloseWrite() != nil {
		return
	}
	// Nothing more arrives on the websocket; this returns when the socket
	// under it does, which a peer that stops altogether closes.
	_, _ = io.Copy(io.Discard, e.ws.NetConn())
}
