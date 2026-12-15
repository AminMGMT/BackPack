package network

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// stutterConn hands over at most step bytes, then times out once, so a record
// and its length header are both cut by deadlines.
type stutterConn struct {
	net.Conn
	step  int
	stall bool
}

func (c *stutterConn) Read(p []byte) (int, error) {
	c.stall = !c.stall
	if c.stall {
		return 0, os.ErrDeadlineExceeded
	}
	return c.Conn.Read(p[:min(c.step, len(p))])
}

// readThrough reads want bytes from c, carrying on past every timeout.
func readThrough(t *testing.T, c net.Conn, want []byte) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	got := make([]byte, 0, len(want))
	buf := make([]byte, 4096)
	for tries := 0; len(got) < len(want); tries++ {
		if tries > 100000 {
			t.Fatalf("no progress after %d reads (%d bytes)", tries, len(got))
		}
		n, err := c.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("read after %d bytes: %v", len(got), err)
		}
	}
	if !bytes.Equal(got, want) {
		t.Fatal("the bytes changed on the way through")
	}
}

func TestNoiseReadResumesAfterATimeout(t *testing.T) {
	for _, step := range []int{1, 3, 700} {
		client, server, cerr, serr := noisePair(t, "resume-token", "resume-token")
		if cerr != nil || serr != nil {
			t.Fatalf("handshake: %v / %v", cerr, serr)
		}
		nc := server.(*noiseConn)
		nc.Conn = &stutterConn{Conn: nc.Conn, step: step}
		for _, size := range []int{5, 3000} {
			want := bytes.Repeat([]byte{byte(size)}, size)
			go func() { _, _ = client.Write(want) }()
			readThrough(t, server, want)
		}
		client.Close()
		server.Close()
	}
}

func TestStealthPlusReadResumesAfterATimeout(t *testing.T) {
	for _, step := range []int{1, 3, 700} {
		client, server, _ := plusPair(t)
		pc := server.(*plusConn)
		pc.Conn = &stutterConn{Conn: pc.Conn, step: step}
		for _, size := range []int{5, 3000} {
			want := bytes.Repeat([]byte{byte(size)}, size)
			go func() { _, _ = client.Write(want) }()
			readThrough(t, server, want)
		}
		client.Close()
		server.Close()
	}
}

func TestNoiseStreamEndingInsideARecordIsUnexpected(t *testing.T) {
	for name, wire := range map[string][]byte{"header": {0}, "record": {0, 9, 1, 2}} {
		var f noiseFrameReader
		r := bytes.NewReader(wire)
		_, err := f.read(r)
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := f.read(r); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("%s, read again: %v", name, err)
		}
	}
}
