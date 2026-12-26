package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// A client may end what it is sending and still wait for the answer: an
// HTTP/1.0 request piped through netcat, rsync, a database dump. TCP carries
// that, so a forwarded port has to as well, on every transport.

// halfCloseCases is every way a reverse tunnel can carry a TCP connection.
func halfCloseCases() []struct{ name, transport, extra string } {
	type c = struct{ name, transport, extra string }
	var cases []c
	for _, tr := range []string{"tcp", "tcpmux", "ws", "wss", "wsmux", "wssmux", "kcp", "quic", "stealth"} {
		cases = append(cases, c{tr, tr, ""})
	}
	for _, e := range encryptionCases {
		cases = append(cases, c{e.transport + "+" + e.mode, e.transport, encLines(e.mode)})
	}
	for _, tr := range []string{"tcp", "tcpmux", "ws", "wsmux"} {
		cases = append(cases, c{tr + "+stealth+splash", tr, encLines("stealth+splash")})
	}
	for _, tr := range []string{"wss", "wssmux"} {
		cases = append(cases, c{tr + "+splash", tr, encLines("none+splash")})
	}
	for _, tr := range []string{"tcp", "tcpmux", "ws", "kcp", "stealth"} {
		cases = append(cases, c{tr + "+limits", tr, "max_connections = 64\nbandwidth_mbps = 2000\n"})
	}
	cases = append(cases, c{"tcpmux+stripe", "tcpmux", "speed = \"stripe\"\n"})
	return cases
}

// halfBackend picks what to do by the first byte it is sent.
type halfBackend struct {
	addr     string
	uploaded chan []byte // what arrived after the answer had ended
	gone     chan error  // a download whose user left has stopped
}

func startHalfBackend(t *testing.T) *halfBackend {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	b := &halfBackend{addr: l.Addr().String(), uploaded: make(chan []byte, 1), gone: make(chan error, 1)}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go b.serve(conn.(*net.TCPConn))
		}
	}()
	return b
}

func (b *halfBackend) serve(conn *net.TCPConn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	kind := make([]byte, 1)
	if _, err := io.ReadFull(conn, kind); err != nil {
		return
	}
	switch kind[0] {
	case 'P': // ping
		_, _ = conn.Write(kind)
	case 'G': // a response the service ends by closing
		_, _ = conn.Write(bytes.Repeat([]byte("g"), 4<<20))
	case 'R': // the answer waits for the whole request
		request, err := io.ReadAll(conn)
		if err != nil {
			return
		}
		_, _ = conn.Write(request)
	case 'A': // the answer ends first, the upload goes on
		_, _ = conn.Write([]byte("bye"))
		_ = conn.CloseWrite()
		upload, _ := io.ReadAll(conn)
		b.uploaded <- upload
	case 'D': // an endless download
		chunk := make([]byte, 32*1024)
		for {
			if _, err := conn.Write(chunk); err != nil {
				b.gone <- err
				return
			}
		}
	}
}

func dialEntry(t *testing.T, entry string) *net.TCPConn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", entry, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	return conn.(*net.TCPConn)
}

func startHalfPair(t *testing.T, serverBin, clientBin, transport, extra string) (string, *halfBackend) {
	t.Helper()
	backend := startHalfBackend(t)
	entry, _ := startMixedPair(t, serverBin, clientBin, transport, backend.addr, extra)
	deadline := time.Now().Add(tunnelReadyTimeout)
	for {
		conn, err := net.DialTimeout("tcp", entry, time.Second)
		if err == nil {
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			_, _ = conn.Write([]byte("P"))
			_, err = io.ReadFull(conn, make([]byte, 1))
			conn.Close()
		}
		if err == nil {
			return entry, backend
		}
		if time.Now().After(deadline) {
			t.Fatalf("the tunnel never carried traffic: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// aClosedResponseArrivesWhole: the ordinary case, a service that answers and
// closes.
func aClosedResponseArrivesWhole(t *testing.T, entry string) {
	t.Helper()
	conn := dialEntry(t, entry)
	defer conn.Close()
	_, _ = conn.Write([]byte("G"))
	got, err := io.ReadAll(conn)
	if err != nil || len(got) != 4<<20 {
		t.Fatalf("got %d of %d bytes (%v)", len(got), 4<<20, err)
	}
}

// leavingStopsTheDownload is the other side of the bargain: a user who goes
// away altogether must not leave the download running behind them.
func leavingStopsTheDownload(t *testing.T, entry string, backend *halfBackend) {
	t.Helper()
	conn := dialEntry(t, entry)
	_, _ = conn.Write([]byte("D"))
	if _, err := io.ReadFull(conn, make([]byte, 256*1024)); err != nil {
		t.Fatalf("the download never started: %v", err)
	}
	conn.Close()
	select {
	case <-backend.gone:
	case <-time.After(20 * time.Second):
		t.Fatal("the service was still being read from 20 s after the user had gone")
	}
}

func TestAHalfClosedConnectionStillGetsItsAnswer(t *testing.T) {
	bin := currentBinary(t)
	for _, tc := range halfCloseCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			entry, backend := startHalfPair(t, bin, bin, tc.transport, tc.extra)

			t.Run("the request ends first", func(t *testing.T) {
				payload := randomPayload(t, 4<<20)
				conn := dialEntry(t, entry)
				defer conn.Close()
				go func() {
					_, _ = conn.Write([]byte("R"))
					_, _ = conn.Write(payload)
					_ = conn.CloseWrite()
				}()
				got, err := io.ReadAll(conn)
				if err != nil || !bytes.Equal(got, payload) {
					t.Fatalf("got %d of %d bytes back (%v)", len(got), len(payload), err)
				}
			})

			t.Run("the answer ends first", func(t *testing.T) {
				payload := randomPayload(t, 4<<20)
				conn := dialEntry(t, entry)
				defer conn.Close()
				_, _ = conn.Write([]byte("A"))
				if got, err := io.ReadAll(conn); err != nil || string(got) != "bye" {
					t.Fatalf("the answer was %q (%v)", got, err)
				}
				if _, err := conn.Write(payload); err != nil {
					t.Fatalf("uploading after the answer: %v", err)
				}
				_ = conn.CloseWrite()
				select {
				case got := <-backend.uploaded:
					if !bytes.Equal(got, payload) {
						t.Fatalf("the service got %d of %d bytes", len(got), len(payload))
					}
				case <-time.After(20 * time.Second):
					t.Fatal("the upload never ended at the service")
				}
			})

			t.Run("a response ended by closing", func(t *testing.T) {
				aClosedResponseArrivesWhole(t, entry)
			})

			t.Run("leaving stops the download", func(t *testing.T) {
				leavingStopsTheDownload(t, entry, backend)
			})
		})
	}
}

// With one server updated and not the other, a half-close cannot be carried,
// but everything else must go on as it did.
func TestAMixedPairStillClosesAsBefore(t *testing.T) {
	old := os.Getenv(prevBinaryEnv)
	if old == "" {
		t.Skipf("set %s to a build of the previous release", prevBinaryEnv)
	}
	bin := currentBinary(t)
	for _, pair := range []struct{ name, server, client string }{
		{"old kharej", bin, old},
		{"old iran", old, bin},
	} {
		for _, tc := range halfCloseCases() {
			t.Run(fmt.Sprintf("%s/%s", pair.name, tc.name), func(t *testing.T) {
				t.Parallel()
				entry, backend := startHalfPair(t, pair.server, pair.client, tc.transport, tc.extra)
				aClosedResponseArrivesWhole(t, entry)
				leavingStopsTheDownload(t, entry, backend)
			})
		}
	}
}
