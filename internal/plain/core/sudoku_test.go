package core

import (
	"bytes"
	"crypto/rand"
	"io"
	"net"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
)

// Whatever is written comes back byte for byte, across writes of any size
// and reads of any size, and the wire carries printable ASCII only.
func TestSudokuCarriesAnyStreamAsText(t *testing.T) {
	var wire bytes.Buffer
	enc := newSudokuEncoder()
	var dec sudokuDecoder
	var want, got []byte
	for _, n := range []int{0, 1, 2, 3, 5, 31, 64, 1000, 65537} {
		p := make([]byte, n)
		rand.Read(p)
		want = append(want, p...)
		out := enc.encode(nil, p)
		wire.Write(out)
		// Decoded in odd slices, as reads arrive.
		for len(out) > 0 {
			k := min(len(out), 7)
			var err error
			if got, err = dec.decode(got, out[:k]); err != nil {
				t.Fatal(err)
			}
			out = out[k:]
		}
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded %d bytes, wrote %d", len(got), len(want))
	}
	for _, b := range wire.Bytes() {
		if b != '\n' && (b < 0x20 || b > 0x7e) {
			t.Fatalf("byte 0x%02x on the wire is not printable", b)
		}
	}
	if ratio := float64(wire.Len()) / float64(len(want)); ratio > 1.5 {
		t.Fatalf("the wire carries %.2f bytes per byte", ratio)
	}
}

func TestSudokuRefusesWhatIsNotText(t *testing.T) {
	var dec sudokuDecoder
	if _, err := dec.decode(nil, []byte{0x41, 0x00, 0x42}); err == nil {
		t.Fatal("a control byte was taken for data")
	}
}

// encryption = "sudoku" is Stealth inside the characters: both ends agree,
// data crosses unchanged, and what crosses the socket is text.
func TestTheSudokuLayerCarriesATunnelAsText(t *testing.T) {
	l := NewLayer(config.EncryptionConfig{Encryption: config.EncSudoku}, "tunnel-token")
	a, b := net.Pipe()
	tap := &tapConn{Conn: a}
	done := make(chan net.Conn, 1)
	go func() {
		s, err := l.Server(b)
		if err != nil {
			t.Error(err)
		}
		done <- s
	}()
	c, err := l.Client(tap)
	if err != nil {
		t.Fatal(err)
	}
	s := <-done
	if s == nil {
		t.FailNow()
	}
	msg := make([]byte, 100000)
	rand.Read(msg)
	go func() { _, _ = c.Write(msg) }()
	got := make([]byte, len(msg))
	_ = s.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.ReadFull(s, got); err != nil || !bytes.Equal(got, msg) {
		t.Fatalf("the tunnel's bytes did not cross: %v", err)
	}
	if tap.n < len(msg) {
		t.Fatalf("only %d bytes crossed the socket", tap.n)
	}
	if tap.bad {
		t.Fatal("a byte that is not text crossed the socket")
	}
	if _, ok := TCPOf(c); ok {
		t.Fatal("a pipe was taken for a TCP socket")
	}
	if Underlying(c) != tap {
		t.Fatal("the layered connection does not unwrap to the socket")
	}
}

// tapConn notes what is written through it.
type tapConn struct {
	net.Conn
	n   int
	bad bool
}

func (t *tapConn) Write(p []byte) (int, error) {
	for _, b := range p {
		if b != '\n' && (b < 0x20 || b > 0x7e) {
			t.bad = true
		}
	}
	t.n += len(p)
	return t.Conn.Write(p)
}

func BenchmarkSudokuEncode(b *testing.B) {
	enc := newSudokuEncoder()
	p := make([]byte, sudokuChunk)
	rand.Read(p)
	out := make([]byte, 0, 2*len(p))
	b.SetBytes(int64(len(p)))
	for b.Loop() {
		out = enc.encode(out[:0], p)
	}
}

func BenchmarkSudokuDecode(b *testing.B) {
	p := make([]byte, sudokuChunk)
	rand.Read(p)
	wire := newSudokuEncoder().encode(nil, p)
	out := make([]byte, 0, len(p))
	b.SetBytes(int64(len(p)))
	for b.Loop() {
		var dec sudokuDecoder
		out, _ = dec.decode(out[:0], wire)
	}
}
