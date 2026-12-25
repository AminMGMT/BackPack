package server

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/xtaci/smux"
)

// failingConn writes left frames and then fails: a session that opens a
// stream and cannot send on it.
type failingConn struct {
	net.Conn
	left atomic.Int32
}

func (c *failingConn) Write(p []byte) (int, error) {
	if c.left.Add(-1) < 0 {
		return 0, errors.New("the path is gone")
	}
	return c.Conn.Write(p)
}

// An address that could not be sent kept its slot, so a session with no slot
// to spare waited for one for ever and was never closed.
func TestAMuxSessionGivesBackTheSlotOfAnAddressItCouldNotSend(t *testing.T) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	for name, handle := range map[string]func(ctx context.Context, session *smux.Session, queue chan LocalTCPConn, asked chan struct{}){
		"tcpmux": func(ctx context.Context, session *smux.Session, queue chan LocalTCPConn, asked chan struct{}) {
			s := &TcpMuxTransport{config: &TcpMuxConfig{MuxCon: 1}, logger: logger}
			s.handleSession(&tcpMuxGen{ctx: ctx, localChannel: queue, reqNewConnChan: asked}, session)
		},
		"wsmux": func(ctx context.Context, session *smux.Session, queue chan LocalTCPConn, asked chan struct{}) {
			s := &WsMuxTransport{config: &WsMuxConfig{MuxCon: 1}, logger: logger}
			s.handleSession(&wsMuxGen{ctx: ctx, localChannel: queue, reqNewConnChan: asked}, session)
		},
	} {
		t.Run(name, func(t *testing.T) {
			near, far := net.Pipe()
			defer far.Close()
			go io.Copy(io.Discard, far)

			path := &failingConn{Conn: near}
			path.left.Store(1) // the stream opens, the address does not go
			config := smux.DefaultConfig()
			config.KeepAliveDisabled = true
			session, err := smux.Client(path, config)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()

			user, other := net.Pipe()
			defer other.Close()
			defer user.Close()
			queue, asked := make(chan LocalTCPConn, 4), make(chan struct{}, 4)
			queue <- LocalTCPConn{conn: user, remoteAddr: "80", timeCreated: time.Now().UnixMilli()}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				handle(ctx, session, queue, asked)
			}()

			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("the session is stuck waiting for a slot")
			}
			if len(queue) != 1 {
				t.Errorf("the connection was not queued for another session")
			}
			if len(asked) != 1 {
				t.Errorf("no replacement session was asked for")
			}
		})
	}
}
