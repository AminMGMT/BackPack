package core

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
)

// recorder keeps what crosses the socket one way.
type recorder struct {
	net.Conn
	mu  sync.Mutex
	buf bytes.Buffer
}

func (r *recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	r.buf.Write(p)
	r.mu.Unlock()
	return r.Conn.Write(p)
}

func (r *recorder) bytes() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.buf.Bytes()...)
}

// A Ledger tunnel carries its bytes both ways, unchanged, across batches: the
// kharej ships one POST after another on the connection, the collector
// answers each, and every body line is a JSON log line.
func TestLedgerCarriesATunnelAcrossBatches(t *testing.T) {
	prevMin, prevMax := ledgerBatchMin, ledgerBatchMax
	defer func() { ledgerBatchMin, ledgerBatchMax = prevMin, prevMax }()
	ledgerBatchMin, ledgerBatchMax = 40<<10, 80<<10

	l := NewLayer(config.EncryptionConfig{Encryption: config.EncLedger}, "tunnel-token").ForHost("198.51.100.4:8080")
	// Real sockets, not net.Pipe: a pipe holds no byte, and the collector's
	// rollover is a write the kharej reads only when it next reads.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			t.Error(err)
		}
		accepted <- conn
	}()
	a, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	b := <-accepted
	defer a.Close()
	defer b.Close()
	up := &recorder{Conn: a}
	down := &recorder{Conn: b}
	served := make(chan net.Conn, 1)
	go func() {
		s, err := l.Server(down)
		if err != nil {
			t.Error(err)
		}
		served <- s
	}()
	c, err := l.Client(up)
	if err != nil {
		t.Fatal(err)
	}
	s := <-served
	if s == nil {
		t.FailNow()
	}
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	_ = s.SetDeadline(time.Now().Add(20 * time.Second))

	upward := make([]byte, 600<<10)
	downward := make([]byte, 300<<10)
	rand.Read(upward)
	rand.Read(downward)
	go func() { _, _ = c.Write(upward) }()
	go func() { _, _ = s.Write(downward) }()
	gotUp, gotDown := make([]byte, len(upward)), make([]byte, len(downward))
	errs := make(chan error, 2)
	go func() { _, err := io.ReadFull(s, gotUp); errs <- err }()
	go func() { _, err := io.ReadFull(c, gotDown); errs <- err }()
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(gotUp, upward) || !bytes.Equal(gotDown, downward) {
		t.Fatal("the tunnel's bytes changed on the way")
	}

	requests := bytes.Count(up.bytes(), []byte("POST /"))
	responses := bytes.Count(down.bytes(), []byte("HTTP/1.1 200 OK"))
	if requests < 5 || responses < requests-1 {
		t.Fatalf("%d requests and %d responses for 600 KiB in batches of under 80 KiB", requests, responses)
	}
	if bytes.Contains(up.bytes(), []byte("tunnel-token")) {
		t.Fatal("the token crossed in the clear")
	}
	assertLogLines(t, up.bytes(), "msg")
	assertLogLines(t, down.bytes(), "detail")
}

// assertLogLines reads raw as HTTP/1.1 messages with chunked bodies and
// requires every body line to be a JSON object with a string field key.
func assertLogLines(t *testing.T, raw []byte, key string) {
	t.Helper()
	r := bufio.NewReader(bytes.NewReader(raw))
	lines := 0
	var body []byte
	for {
		head, err := r.ReadString('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(head, "POST ") || strings.HasPrefix(head, "HTTP/1.1 ") {
			for {
				h, err := r.ReadString('\n')
				if err != nil || h == "\r\n" {
					break
				}
			}
			continue
		}
		var n int
		if _, err := fmtSscanHex(strings.TrimSpace(head), &n); err != nil {
			t.Fatalf("not a chunk header: %q", head)
		}
		if n == 0 {
			_, _ = r.ReadString('\n')
			continue
		}
		chunk := make([]byte, n+2)
		if _, err := io.ReadFull(r, chunk); err != nil {
			break // the capture can end mid-chunk
		}
		body = append(body, chunk[:n]...)
	}
	for _, line := range bytes.Split(bytes.TrimSuffix(body, []byte("\n")), []byte("\n")) {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatalf("a body line is not JSON: %v: %.80q", err, line)
		}
		if _, ok := m[key].(string); !ok {
			t.Fatalf("a body line has no %q: %.80q", key, line)
		}
		lines++
	}
	if lines < 10 {
		t.Fatalf("only %d log lines", lines)
	}
}

func fmtSscanHex(s string, n *int) (int, error) {
	v := 0
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			v = v*16 + int(c-'0')
		case c >= 'a' && c <= 'f':
			v = v*16 + int(c-'a'+10)
		case c >= 'A' && c <= 'F':
			v = v*16 + int(c-'A'+10)
		default:
			return 0, io.ErrUnexpectedEOF
		}
	}
	*n = v
	return 1, nil
}

// Ledger's alphabet needs no escaping in a JSON string.
func TestLedgerTextIsJSONSafe(t *testing.T) {
	for _, b := range append(ledgerText.chars[:], append(ledgerText.pad, ledgerText.marker)...) {
		if b == '"' || b == '\\' || b < 0x20 || b > 0x7e {
			t.Fatalf("0x%02x needs escaping in JSON", b)
		}
	}
	p := make([]byte, 5000)
	rand.Read(p)
	var dec = sudokuDecoder{a: ledgerText}
	out := newSudokuEncoderFor(ledgerText).encode(nil, p)
	got, err := dec.decode(nil, out)
	if err != nil || !bytes.Equal(got, p) {
		t.Fatalf("round trip: %v", err)
	}
}
