package network

import (
	"bufio"
	"bytes"
	"net"
	"reflect"
	"unsafe"

	"github.com/gorilla/websocket"
)

// UnderWebSocket is the connection a websocket runs on, for a caller that
// stops speaking websocket after the upgrade and carries its own protocol on
// the socket.
//
// ws.NetConn alone loses data. The dialer reads the upgrade response through a
// buffer, and whatever the server sent right behind it (a mux server opens a
// stream the moment it has a session, when users are waiting) lands in that
// buffer. It never reached the protocol underneath, and those users were never
// answered.
func UnderWebSocket(ws *websocket.Conn) net.Conn {
	raw := ws.NetConn()
	br := readerOf(ws)
	if br == nil || br.Buffered() == 0 {
		return raw
	}
	ahead, _ := br.Peek(br.Buffered())
	return &readAheadConn{Conn: raw, ahead: bytes.Clone(ahead)}
}

// readerOf reaches the websocket's read buffer, which the library does not
// expose. TestUnderWebSocket fails if it is renamed.
func readerOf(ws *websocket.Conn) *bufio.Reader {
	f := reflect.ValueOf(ws).Elem().FieldByName("br")
	if !f.IsValid() || f.Type() != reflect.TypeOf((*bufio.Reader)(nil)) {
		return nil
	}
	return *(**bufio.Reader)(unsafe.Pointer(f.UnsafeAddr()))
}

// readAheadConn gives out what was already read from the socket before reading
// the socket again.
type readAheadConn struct {
	net.Conn
	ahead []byte
}

func (c *readAheadConn) Read(p []byte) (int, error) {
	if len(c.ahead) > 0 {
		n := copy(p, c.ahead)
		c.ahead = c.ahead[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// NetConn is the socket, for the options set on it.
func (c *readAheadConn) NetConn() net.Conn { return c.Conn }
