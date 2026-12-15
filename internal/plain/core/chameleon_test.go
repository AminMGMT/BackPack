package core

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"io"
	"math/bits"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/sirupsen/logrus"
)

// chameleonRig is a Chameleon listener on a tunnel port and, for the covers
// given a port of their own, the listeners it opens there.
type chameleonRig struct {
	layer  *Layer
	ln     net.Listener
	tunnel string
	ports  map[string]int // cover → its own port, for those that have one
}

// newChameleonRig listens with the covers on the tunnel port and, for each
// name in own, a port of its own.
func newChameleonRig(t *testing.T, onTunnel, own []string) *chameleonRig {
	t.Helper()
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &chameleonRig{tunnel: raw.Addr().String(), ports: map[string]int{}}
	free := map[int]net.Listener{}
	list := append([]string{}, onTunnel...)
	for _, name := range own {
		x, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := x.Addr().(*net.TCPAddr).Port
		free[port] = x
		r.ports[name] = port
		list = append(list, name+":"+strconv.Itoa(port))
	}
	r.layer = NewLayer(config.EncryptionConfig{Encryption: config.EncChameleon, Chameleon: list}, "tunnel-token").ForHost(r.tunnel)
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	r.ln, err = r.layer.ListenAll(raw, func(port int) (net.Listener, error) {
		if x, ok := free[port]; ok {
			return x, nil
		}
		return nil, fmt.Errorf("port %d was not reserved", port)
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.ln.Close() })
	return r
}

// open dials the next connection the way the pool does, and returns both
// sides, the cover it took, the port it reached, and what the kharej sent.
func (r *chameleonRig) open(t *testing.T, control bool) (kharej, iran net.Conn, cover string, port int, sent *recorder) {
	t.Helper()
	layer, addr := r.layer.Cover(r.tunnel, control)
	raw, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	sent = &recorder{Conn: raw}
	out := make(chan error, 1)
	go func() {
		kharej, err = layer.Client(sent)
		out <- err
	}()
	got := make(chan net.Conn, 1)
	go func() {
		c, err := r.ln.Accept()
		if err != nil {
			t.Error(err)
		}
		got <- c
	}()
	if err := <-out; err != nil {
		t.Fatalf("%s: %v", layer.Mode(), err)
	}
	select {
	case iran = <-got:
	case <-time.After(10 * time.Second):
		t.Fatalf("Iran never took a %s connection", layer.Mode())
	}
	t.Cleanup(func() {
		kharej.Close()
		iran.Close()
	})
	_, p, _ := net.SplitHostPort(addr)
	port, _ = strconv.Atoi(p)
	return kharej, iran, layer.Mode(), port, sent
}

// roundTrip sends n bytes each way.
func roundTrip(t *testing.T, kharej, iran net.Conn, n int) {
	t.Helper()
	for _, dir := range [][2]net.Conn{{kharej, iran}, {iran, kharej}} {
		want := make([]byte, n)
		_, _ = rand.Read(want)
		go func() { _, _ = dir[0].Write(want) }()
		got := make([]byte, n)
		if _, err := io.ReadFull(dir[1], got); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("the bytes did not come through (%v)", err)
		}
	}
}

// On one port, Iran tells every cover from its first bytes, and each carries
// its bytes both ways; the kharej never takes one cover twice running, and
// in a while it has taken them all.
func TestChameleonTellsItsCoversApartOnOnePort(t *testing.T) {
	r := newChameleonRig(t, nil, nil)
	seen := map[string]bool{}
	last := ""
	for range 24 {
		kharej, iran, cover, _, sent := r.open(t, false)
		if cover == last {
			t.Fatalf("%s twice running", cover)
		}
		last = cover
		seen[cover] = true
		roundTrip(t, kharej, iran, 100<<10)
		wire := sent.bytes()
		switch cover {
		case config.EncLedger:
			if !bytes.HasPrefix(wire, []byte("POST /")) {
				t.Errorf("Ledger opened with %q", wire[:16])
			}
		case config.EncSudoku:
			if !inAlphabet(wire, sudokuText) {
				t.Error("Sudoku sent a byte outside its text")
			}
		case modeEntropy:
			if !inAlphabet(wire, sudokuEntropy) {
				t.Error("the entropy layout sent a byte outside its alphabet")
			}
		}
	}
	if len(seen) != 4 {
		t.Fatalf("24 connections took only %v", seen)
	}
}

// A cover on a port of its own is dialled there, and the control channel
// takes one on the tunnel port.
func TestChameleonDialsEachCoverOnItsPort(t *testing.T) {
	r := newChameleonRig(t, []string{config.CoverLedger}, []string{config.CoverSudoku, config.CoverEntropy, config.CoverStealth})
	tunnelPort := r.ln.Addr().(*net.TCPAddr).Port
	byMode := map[string]string{config.EncSudoku: config.CoverSudoku, modeEntropy: config.CoverEntropy, config.EncStealthPlus: config.CoverStealth}
	seen := map[string]bool{}
	// The cover is picked at random, so a fixed count can leave one out. Go on
	// until all four have been dialled; the bound only stops a broken picker.
	for i := 0; i < 64 && len(seen) < 4; i++ {
		kharej, iran, cover, port, _ := r.open(t, false)
		seen[cover] = true
		want := tunnelPort
		if name, own := byMode[cover]; own {
			want = r.ports[name]
		}
		if port != want {
			t.Fatalf("%s dialled port %d, want %d", cover, port, want)
		}
		roundTrip(t, kharej, iran, 16<<10)
	}
	if len(seen) != 4 {
		t.Fatalf("64 connections took only %v", seen)
	}
	for range 4 {
		_, _, cover, port, _ := r.open(t, true)
		if cover != config.EncLedger || port != tunnelPort {
			t.Fatalf("the control channel took %s on %d", cover, port)
		}
	}
}

// A probe to a port whose covers include Ledger meets the ingest API; one
// that sends what no cover speaks is answered with nothing.
func TestChameleonPortAnswersProbesAsItsCovers(t *testing.T) {
	r := newChameleonRig(t, nil, nil)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Get("http://" + r.tunnel + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("an HTTP probe got %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	c, err := net.Dial("tcp", r.tunnel)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	junk := make([]byte, 200)
	_, _ = rand.Read(junk)
	_, _ = c.Write(junk)
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if got, _ := io.ReadAll(c); len(got) != 0 {
		t.Fatalf("random bytes were answered with %d bytes", len(got))
	}
}

// The entropy layout's wire has under three bits set a byte, where random
// bytes have four, and is mostly not printable.
func TestSudokuEntropyLayoutIsLowWeightBinary(t *testing.T) {
	a, b := net.Pipe()
	w, r := newSudokuConnWith(a, sudokuEntropy), &recorder{Conn: b}
	data := make([]byte, 256<<10)
	_, _ = rand.Read(data)
	go func() {
		_, _ = w.Write(data)
		a.Close()
	}()
	var wire bytes.Buffer
	_, _ = io.Copy(&wire, r)
	ones, printable := 0, 0
	for _, c := range wire.Bytes() {
		ones += bits.OnesCount8(c)
		if c >= 0x20 && c < 0x7f {
			printable++
		}
	}
	n := float64(wire.Len())
	if perByte := float64(ones) / n; perByte > 3 {
		t.Errorf("%.2f bits set a byte", perByte)
	}
	if share := float64(printable) / n; share > 0.3 {
		t.Errorf("%.0f%% printable", share*100)
	}
	var dec sudokuDecoder
	dec.a = sudokuEntropy
	back, err := dec.decode(nil, wire.Bytes())
	if err != nil || !bytes.Equal(back, data) {
		t.Fatalf("the layout does not read back (%v)", err)
	}
}

// Iran gives a Chameleon session a lifetime of minutes, and nothing else
// one.
func TestChameleonLifetime(t *testing.T) {
	l := NewLayer(config.EncryptionConfig{Encryption: config.EncChameleon}, "t")
	for range 100 {
		if d := l.Lifetime(); d < 2*time.Minute || d > 30*time.Minute {
			t.Fatalf("a lifetime of %v", d)
		}
	}
	if d := NewLayer(config.EncryptionConfig{Encryption: config.EncLedger}, "t").Lifetime(); d != 0 {
		t.Fatalf("Ledger got a lifetime of %v", d)
	}
	var none *Layer
	if none.Lifetime() != 0 {
		t.Fatal("no layer got a lifetime")
	}
}
