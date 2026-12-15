package authtest

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/plain/client"
	"github.com/backpack/backpack/internal/plain/core"
	"github.com/backpack/backpack/internal/plain/server"
	"github.com/backpack/backpack/internal/testport"
	"github.com/backpack/backpack/internal/utils/network"
	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
)

const token = "a-long-private-token-for-these-tests"

// freeAddr hands out a port the test can bind itself. It used to listen on :0
// and close, which let two tests, or two packages' tests, be given the same
// port; the server then failed to bind and exited the whole test binary.
// testport claims it across processes.
func freeAddr(t *testing.T) string {
	t.Helper()
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(testport.Free(t)))
}

// backend echoes, and counts who reached it.
func backend(t *testing.T) (string, *sync.Map) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var seen sync.Map
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			seen.Store(c.RemoteAddr().String(), true)
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return ln.Addr().String(), &seen
}

// path sits between the two ends: it records every byte, and rewrite, when
// set, alters what the Iran side sends.
type path struct {
	addr    string
	mu      sync.Mutex
	wire    bytes.Buffer
	rewrite func([]byte) []byte
}

func newPath(t *testing.T, to string, rewrite func([]byte) []byte) *path {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	p := &path{addr: ln.Addr().String(), rewrite: rewrite}
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", to)
			if err != nil {
				in.Close()
				continue
			}
			go p.pipe(out, in, nil)
			go p.pipe(in, out, p.rewrite)
		}
	}()
	return p
}

func (p *path) pipe(dst, src net.Conn, rewrite func([]byte) []byte) {
	defer dst.Close()
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			p.mu.Lock()
			p.wire.Write(buf[:n])
			p.mu.Unlock()
			out := buf[:n]
			if rewrite != nil {
				out = rewrite(out)
			}
			if _, werr := dst.Write(out); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (p *path) sawToken() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return bytes.Contains(p.wire.Bytes(), []byte(token))
}

func quiet() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

func guard(strict bool) *network.PeerGuard {
	mode := ""
	if strict {
		mode = network.PeerAuthRequired
	}
	return network.NewPeerGuard(token, mode, "")
}

type starter func(ctx context.Context, bind, entry, target, remote string, serverGuard, clientGuard *network.PeerGuard)

var transports = map[string]starter{
	"tcp": func(ctx context.Context, bind, entry, target, remote string, sg, cg *network.PeerGuard) {
		s := server.NewTCPServer(ctx, &server.TcpConfig{BindAddr: bind, Token: token, Ports: []string{entry + "=" + target},
			Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Guard: sg}, quiet())
		go s.Start()
		c := client.NewTCPClient(ctx, &client.TcpConfig{RemoteAddr: remote, Token: token, ConnPoolSize: 2, KeepAlive: time.Minute,
			RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Guard: cg}, quiet())
		go c.Start()
	},
	"tcpmux": func(ctx context.Context, bind, entry, target, remote string, sg, cg *network.PeerGuard) {
		s := server.NewTcpMuxServer(ctx, &server.TcpMuxConfig{BindAddr: bind, Token: token, Ports: []string{entry + "=" + target},
			Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Guard: sg,
			MuxCon: 4, MuxVersion: 1, MaxFrameSize: 32 << 10, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 64 << 10}, quiet())
		go s.Start()
		c := client.NewMuxClient(ctx, &client.TcpMuxConfig{RemoteAddr: remote, Token: token, ConnPoolSize: 2, KeepAlive: time.Minute,
			RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Guard: cg,
			MuxVersion: 1, MaxFrameSize: 32 << 10, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 64 << 10}, quiet())
		go c.Start()
	},
	"ws": func(ctx context.Context, bind, entry, target, remote string, sg, cg *network.PeerGuard) {
		s := server.NewWSServer(ctx, &server.WsConfig{BindAddr: bind, Token: token, Ports: []string{entry + "=" + target},
			Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Mode: config.WS, Guard: sg}, quiet())
		go s.Start()
		c := client.NewWSClient(ctx, &client.WsConfig{RemoteAddr: remote, Token: token, ConnPoolSize: 2, KeepAlive: time.Minute,
			RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Mode: config.WS, Guard: cg}, quiet())
		go c.Start()
	},
	"wsmux": func(ctx context.Context, bind, entry, target, remote string, sg, cg *network.PeerGuard) {
		s := server.NewWSMuxServer(ctx, &server.WsMuxConfig{BindAddr: bind, Token: token, Ports: []string{entry + "=" + target},
			Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Mode: config.WSMUX, Guard: sg,
			MuxCon: 4, MuxVersion: 1, MaxFrameSize: 32 << 10, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 64 << 10}, quiet())
		go s.Start()
		c := client.NewWSMuxClient(ctx, &client.WsMuxConfig{RemoteAddr: remote, Token: token, ConnPoolSize: 2, KeepAlive: time.Minute,
			RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Mode: config.WSMUX, Guard: cg,
			MuxVersion: 1, MaxFrameSize: 32 << 10, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 64 << 10}, quiet())
		go c.Start()
	},
}

// carries reports whether bytes make the round trip through entry within wait.
func carries(entry string, wait time.Duration) bool {
	for until := time.Now().Add(wait); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
		c, err := net.DialTimeout("tcp", entry, time.Second)
		if err != nil {
			continue
		}
		_ = c.SetDeadline(time.Now().Add(time.Second))
		got := make([]byte, 4)
		_, err = c.Write([]byte("ping"))
		if err == nil {
			_, err = io.ReadFull(c, got)
		}
		c.Close()
		if err == nil && string(got) == "ping" {
			return true
		}
	}
	return false
}

func tunnel(t *testing.T, start starter, sg, cg *network.PeerGuard, rewrite func(target string) func([]byte) []byte) (entry string, p *path, bind string, reached *sync.Map) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); time.Sleep(300 * time.Millisecond) })
	target, reached := backend(t)
	bind, entry = freeAddr(t), freeAddr(t)
	var r func([]byte) []byte
	if rewrite != nil {
		r = rewrite(target)
	}
	p = newPath(t, bind, r)
	_, port, _ := net.SplitHostPort(entry)
	start(ctx, bind, port, target, p.addr, sg, cg)
	return entry, p, bind, reached
}

func droppedConn(t *testing.T, bind string) {
	t.Helper()
	stranger, err := net.Dial("tcp", bind)
	if err != nil {
		t.Fatal(err)
	}
	defer stranger.Close()
	_, _ = stranger.Write(bytes.Repeat([]byte{0x41}, 80))
	_ = stranger.SetReadDeadline(time.Now().Add(8 * time.Second))
	if n, err := stranger.Read(make([]byte, 1)); n != 0 || err == nil {
		t.Fatal("the server answered a stranger")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("the server kept a stranger's connection")
	}
}

func refusedUpgrade(t *testing.T, bind string) {
	t.Helper()
	for _, path := range []string{"/tunnel/1", "/channel"} {
		h := http.Header{"Authorization": {"Bearer " + token}}
		c, resp, err := websocket.DefaultDialer.Dial("ws://"+bind+path, h)
		if err == nil {
			c.Close()
			t.Fatalf("%s: a strict tunnel admitted the token", path)
		}
		if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestPlainAndStrictEnds(t *testing.T) {
	for name, start := range transports {
		t.Run(name, func(t *testing.T) {
			t.Run("plain pair keeps the plain wire", func(t *testing.T) {
				entry, p, _, _ := tunnel(t, start, guard(false), guard(false), nil)
				if !carries(entry, 15*time.Second) {
					t.Fatal("no traffic")
				}
				if !p.sawToken() {
					t.Fatal("the plain wire changed: the token no longer travels as the reference engine sends it")
				}
			})
			t.Run("strict kharej never sends the token", func(t *testing.T) {
				sg := guard(false)
				entry, p, bind, _ := tunnel(t, start, sg, guard(true), nil)
				if !carries(entry, 15*time.Second) {
					t.Fatal("no traffic")
				}
				if p.sawToken() {
					t.Fatal("the token crossed the wire")
				}
				if !sg.Strict() {
					t.Fatal("the server did not remember the proof")
				}
				// Someone at the same address without the session's tag, even
				// one who has the token, is not paired.
				if name == "ws" || name == "wsmux" {
					refusedUpgrade(t, bind)
				} else {
					droppedConn(t, bind)
				}
				if !carries(entry, 5*time.Second) {
					t.Fatal("traffic stopped after the stranger")
				}
			})
			t.Run("strict server refuses a plain kharej", func(t *testing.T) {
				entry, _, _, _ := tunnel(t, start, guard(true), guard(false), nil)
				if carries(entry, 4*time.Second) {
					t.Fatal("a kharej that sent the token was let in")
				}
			})
			// The control for the case below: on the plain wire the same rewrite
			// does steer the kharej, so the test below is testing something.
			t.Run("on the plain wire a rewritten destination is dialled", func(t *testing.T) {
				other, reachedDecoy := backend(t)
				entry, _, _, _ := tunnel(t, start, guard(false), guard(false), func(target string) func([]byte) []byte {
					return func(b []byte) []byte { return bytes.ReplaceAll(b, []byte(target), []byte(other)) }
				})
				if !carries(entry, 15*time.Second) {
					t.Fatal("no traffic")
				}
				dialled := false
				reachedDecoy.Range(func(_, _ any) bool { dialled = true; return false })
				if !dialled {
					t.Fatal("the rewrite did not reach the kharej")
				}
			})
			t.Run("a rewritten destination is not dialled", func(t *testing.T) {
				other, reachedDecoy := backend(t)
				entry, _, _, reached := tunnel(t, start, guard(true), guard(true), func(target string) func([]byte) []byte {
					return func(b []byte) []byte { return bytes.ReplaceAll(b, []byte(target), []byte(other)) }
				})
				if carries(entry, 4*time.Second) {
					t.Fatal("traffic crossed with a destination changed on the way")
				}
				for _, m := range []*sync.Map{reached, reachedDecoy} {
					m.Range(func(k, _ any) bool {
						t.Fatalf("the kharej dialled for %v", k)
						return false
					})
				}
			})
		})
	}
}

// A server that only echoes what it is sent, as something posing as the Iran
// server might, gets nothing from a strict kharej.
func TestStrictKharejRefusesAnImpostor(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var mu sync.Mutex
	var heard bytes.Buffer
	tried := make(chan struct{}, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				message, signal, err := core.ReceiveBinaryTransportString(c)
				if err != nil {
					return
				}
				mu.Lock()
				heard.WriteString(message)
				mu.Unlock()
				_ = core.SendBinaryTransportString(c, message, signal)
				select {
				case tried <- struct{}{}:
				default:
				}
				_, _ = io.Copy(io.Discard, c)
			}()
		}
	}()
	moved := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := client.NewTCPClient(ctx, &client.TcpConfig{RemoteAddr: ln.Addr().String(), Token: token, ConnPoolSize: 1, KeepAlive: time.Minute,
		RetryInterval: 50 * time.Millisecond, DialTimeOut: time.Second, Guard: guard(true),
		OnLegacyServer: func() { moved <- struct{}{} }}, quiet())
	go c.Start()
	for range 3 {
		select {
		case <-tried:
		case <-time.After(10 * time.Second):
			t.Fatal("the kharej stopped trying")
		}
	}
	select {
	case <-moved:
		t.Fatal("a wrong proof moved the tunnel to another engine")
	default:
	}
	mu.Lock()
	defer mu.Unlock()
	if bytes.Contains(heard.Bytes(), []byte(token)) {
		t.Fatal("the impostor was told the token")
	}
}
