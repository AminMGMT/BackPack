package core

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/utils/network"
)

// Ledger (Backpack, experimental): a tunnel connection dressed as a log
// shipper.
//
// The kharej looks like an agent — Fluent Bit, Vector — shipping its logs to a
// collector on the Iran server: HTTP/1.1 POSTs of NDJSON, one log line after
// another, each request a batch that ends after a megabyte or several and is
// followed by the next on the same keep-alive connection. That is the shape a
// heavy, steady upload from the side that connects naturally has, and in a
// reverse tunnel the heavy direction is exactly that one. The collector answers
// each batch with a chunked 200 of its own NDJSON, which carries the other
// direction.
//
// The tunnel is Stealth (Noise) inside the "msg" of the lines, written in a
// Sudoku alphabet without '"' or '\' (ledgerText): the lines are valid JSON
// with text in them, not base64 or random bytes. Every request proves the
// token in its Authorization header — a nonce and an HMAC over it and the
// minute, accepted within a few minutes and once — and anything else gets
// what an ingest API gives: 401 or 404 in JSON, or 400 for what is not HTTP.

const (
	ledgerHeadMax  = 8 << 10
	ledgerLine     = 3 << 10  // payload bytes in one log line
	ledgerChunk    = 24 << 10 // payload bytes in one HTTP chunk
	ledgerSkew     = 3        // minutes either way a bearer is accepted
	ledgerNonceLen = 16
	ledgerMACLen   = 16
	// ledgerReadChunk bounds one chunk this side accepts: the encoded size of
	// the largest chunk a writer sends, with room to spare.
	ledgerReadChunk = 128 << 10
)

// A batch (one POST) carries between these; variables so a test can roll
// batches over without megabytes.
var ledgerBatchMin, ledgerBatchMax = 1 << 20, 8 << 20

// ledgerText is the alphabet in the lines: 64 characters that need no
// escaping in a JSON string, padding from the same, '?' the marker.
var ledgerText = func() *sudokuAlphabet {
	var chars [64]byte
	copy(chars[:], "@ABCDEFGHIJKLMNOPQRSTUVWXYZ[]^_`abcdefghijklmnopqrstuvwxyz{|}~!#")
	return newSudokuAlphabet(chars, []byte(" $%&'()*+,-./0123456789:;<=>"), '?')
}()

var (
	ledgerPaths   = []string{"/api/v1/logs/bulk", "/api/v1/logs", "/ingest/v1/logs", "/v1/logs/bulk"}
	ledgerAgents  = []string{"Fluent-Bit/3.2.4", "Vector/0.43.1", "fluent-bit/3.1.9"}
	ledgerLoggers = []string{"app", "api", "worker", "nginx", "scheduler", "auth", "billing"}
	// tideWatchPaths are where a Tide kharej watches its configuration: the
	// one long request whose streamed answer carries Iran's direction.
	tideWatchPaths = []string{"/api/v1/config/watch", "/v1/agent/config/stream"}
)

func ledgerMAC(token string, nonce []byte, minute int64) []byte {
	m := hmac.New(sha256.New, []byte(token))
	m.Write([]byte("backpack-ledger-v1"))
	m.Write(nonce)
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(minute))
	m.Write(b[:])
	return m.Sum(nil)[:ledgerMACLen]
}

func ledgerBearer(token string) (string, error) {
	nonce := make([]byte, ledgerNonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(append(nonce, ledgerMAC(token, nonce, time.Now().Unix()/60)...)), nil
}

// ledgerSeen remembers accepted nonces until they could no longer be valid,
// so a captured request cannot be played again.
var ledgerSeen = struct {
	sync.Mutex
	m    map[string]time.Time
	last time.Time
}{m: map[string]time.Time{}}

func ledgerFresh(nonce []byte) bool {
	now := time.Now()
	ledgerSeen.Lock()
	defer ledgerSeen.Unlock()
	if now.Sub(ledgerSeen.last) > time.Minute {
		for k, until := range ledgerSeen.m {
			if now.After(until) {
				delete(ledgerSeen.m, k)
			}
		}
		ledgerSeen.last = now
	}
	k := string(nonce)
	if _, dup := ledgerSeen.m[k]; dup {
		return false
	}
	ledgerSeen.m[k] = now.Add((2*ledgerSkew + 1) * time.Minute)
	return true
}

// ledgerVerdict is what the collector makes of a request head: "" for this
// tunnel's, else the status it answers with. Tide's collector also takes the
// configuration watch.
func ledgerVerdict(req *http.Request, token string, tide bool) string {
	known := slices.Contains(ledgerPaths, req.URL.Path) || tide && slices.Contains(tideWatchPaths, req.URL.Path)
	if req.Method != http.MethodPost || !known {
		return "404 Not Found"
	}
	auth, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return "401 Unauthorized"
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(auth))
	if err != nil || len(raw) != ledgerNonceLen+ledgerMACLen {
		return "401 Unauthorized"
	}
	nonce, mac := raw[:ledgerNonceLen], raw[ledgerNonceLen:]
	now := time.Now().Unix() / 60
	for d := int64(-ledgerSkew); d <= ledgerSkew; d++ {
		if hmac.Equal(mac, ledgerMAC(token, nonce, now+d)) {
			if ledgerFresh(nonce) {
				return ""
			}
			return "401 Unauthorized"
		}
	}
	return "401 Unauthorized"
}

// ledgerRefusal is the collector's answer to a request it will not take.
func ledgerRefusal(status string) []byte {
	msg := strings.ToLower(strings.SplitN(status, " ", 2)[1])
	body := fmt.Sprintf("{\"error\":%q}\n", msg)
	return []byte(fmt.Sprintf("HTTP/1.1 %s\r\nContent-Type: application/json\r\nDate: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		status, time.Now().UTC().Format(http.TimeFormat), len(body), body))
}

func ledgerOK() []byte {
	return []byte(fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: application/x-ndjson\r\nDate: %s\r\n"+
		"Transfer-Encoding: chunked\r\nConnection: keep-alive\r\n\r\n", time.Now().UTC().Format(http.TimeFormat)))
}

var errLedgerRefused = errors.New("ledger: not this tunnel's request")

// ledgerClient opens c as the kharej: the agent's first POST goes out with
// the Noise handshake in its first lines.
func ledgerClient(c net.Conn, token, host string) (net.Conn, error) {
	return ledgerClientAs(c, token, host, false)
}

// ledgerClientAs is ledgerClient, or with watch Tide's configuration watch.
func ledgerClientAs(c net.Conn, token, host string, watch bool) (net.Conn, error) {
	if host == "" {
		host = "localhost"
	}
	lc := newLedgerConn(c, bufio.NewReaderSize(c, ledgerHeadMax), token, true)
	lc.host = host
	if watch {
		lc.watch = true
		lc.path = tideWatchPaths[lc.rng.IntN(len(tideWatchPaths))]
	}
	lc.awaitHead = true
	_ = c.SetDeadline(time.Now().Add(layerHandshakeTimeout))
	w, err := network.NoiseClientConn(lc, token, layerHandshakeTimeout)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Time{})
	return w, nil
}

// ledgerServer opens c as the Iran server: a request with the bearer gets
// the collector's 200 and the tunnel; anything else its refusal.
func ledgerServer(c net.Conn, token string) (net.Conn, error) {
	return ledgerServerAs(c, token, false)
}

// ledgerServerAs is ledgerServer, or with tide Tide's collector, which also
// takes the configuration watch.
func ledgerServerAs(c net.Conn, token string, tide bool) (net.Conn, error) {
	_ = c.SetDeadline(time.Now().Add(layerHandshakeTimeout))
	br := bufio.NewReaderSize(c, ledgerHeadMax)
	req, err := http.ReadRequest(br)
	if err != nil {
		var ne net.Error
		if !errors.As(err, &ne) || !ne.Timeout() {
			_, _ = c.Write(ledgerRefusal("400 Bad Request"))
		}
		return nil, errLedgerRefused
	}
	if why := ledgerVerdict(req, token, tide); why != "" {
		_, _ = c.Write(ledgerRefusal(why))
		return nil, errLedgerRefused
	}
	if _, err := c.Write(ledgerOK()); err != nil {
		return nil, err
	}
	lc := newLedgerConn(c, br, token, false)
	lc.tide = tide
	lc.watch = slices.Contains(tideWatchPaths, req.URL.Path)
	w, err := network.NoiseServerConn(lc, token, layerHandshakeTimeout)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Time{})
	return w, nil
}

// ledgerConn is the tunnel inside the log lines, both ways.
type ledgerConn struct {
	net.Conn
	token  string
	client bool
	host   string
	tide   bool // the collector: Tide's, which also takes the watch
	watch  bool // Tide's configuration watch, not a log batch
	rev    uint64

	wmu       sync.Mutex
	enc       *sudokuEncoder
	rng       *mrand.Rand
	path      string
	agent     string
	logger    string
	inBatch   bool // the kharej: a request is open
	batchLeft int
	wb        []byte

	rmu       sync.Mutex
	br        *bufio.Reader
	awaitHead bool // the kharej: a response head comes before the next chunk
	left      int
	line      []byte
	pending   []byte
	dec       sudokuDecoder
}

func newLedgerConn(c net.Conn, br *bufio.Reader, token string, client bool) *ledgerConn {
	var seed [32]byte
	_, _ = rand.Read(seed[:])
	rng := mrand.New(mrand.NewChaCha8(seed))
	return &ledgerConn{
		Conn: c, token: token, client: client, br: br,
		enc: newSudokuEncoderFor(ledgerText), rng: rng,
		path:   ledgerPaths[rng.IntN(len(ledgerPaths))],
		agent:  ledgerAgents[rng.IntN(len(ledgerAgents))],
		logger: ledgerLoggers[rng.IntN(len(ledgerLoggers))],
		dec:    sudokuDecoder{a: ledgerText},
	}
}

// NetConn is the socket under the lines.
func (l *ledgerConn) NetConn() net.Conn { return l.Conn }

// CloseWrite half-closes the socket under the lines, when it can.
func (l *ledgerConn) CloseWrite() error {
	if cw, ok := l.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return errors.ErrUnsupported
}

// requestHead starts a batch: a fresh bearer every time, as an agent that
// signs each request has.
func (l *ledgerConn) requestHead() ([]byte, error) {
	bearer, err := ledgerBearer(l.token)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "POST %s HTTP/1.1\r\n", l.path)
	fmt.Fprintf(&b, "Host: %s\r\n", l.host)
	b.WriteString("User-Agent: " + l.agent + "\r\n")
	b.WriteString("Content-Type: application/x-ndjson\r\n")
	b.WriteString("Authorization: Bearer " + bearer + "\r\n")
	b.WriteString("Transfer-Encoding: chunked\r\n")
	b.WriteString("Connection: keep-alive\r\n\r\n")
	return []byte(b.String()), nil
}

// appendLines writes p as log lines: the agent's, or the collector's
// acknowledgements.
func (l *ledgerConn) appendLines(out, p []byte) []byte {
	for len(p) > 0 {
		n := min(len(p), ledgerLine)
		ts := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
		if l.client {
			level := "info"
			switch r := l.rng.IntN(20); {
			case r == 0:
				level = "warn"
			case r < 3:
				level = "debug"
			}
			out = fmt.Appendf(out, `{"ts":"%s","level":"%s","logger":"%s","msg":"`, ts, level, l.logger)
		} else if l.watch {
			if l.rev == 0 {
				l.rev = 1000 + l.rng.Uint64N(1<<20)
			}
			l.rev++
			out = fmt.Appendf(out, `{"ts":"%s","rev":%d,"key":"/agents/%s/config","value":"`, ts, l.rev, l.logger)
		} else {
			out = fmt.Appendf(out, `{"ts":"%s","status":"accepted","id":"%08x","detail":"`, ts, l.rng.Uint32())
		}
		out = l.enc.encode(out, p[:n])
		out = append(out, '"', '}', '\n')
		p = p[n:]
	}
	return out
}

func (l *ledgerConn) Write(p []byte) (int, error) {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	total := 0
	for len(p) > 0 {
		n := min(len(p), ledgerChunk)
		l.wb = l.wb[:0]
		if l.client && !l.inBatch {
			head, err := l.requestHead()
			if err != nil {
				return total, err
			}
			l.wb = append(l.wb, head...)
			l.inBatch, l.batchLeft = true, ledgerBatchMin+l.rng.IntN(ledgerBatchMax-ledgerBatchMin)
		}
		body := l.appendLines(nil, p[:n])
		l.wb = strconv.AppendInt(l.wb, int64(len(body)), 16)
		l.wb = append(l.wb, '\r', '\n')
		l.wb = append(l.wb, body...)
		l.wb = append(l.wb, '\r', '\n')
		if l.client {
			if l.batchLeft -= n; l.batchLeft <= 0 {
				// The batch is shipped; the next write opens the next one.
				l.wb = append(l.wb, "0\r\n\r\n"...)
				l.inBatch = false
			}
		}
		if _, err := l.Conn.Write(l.wb); err != nil {
			return total, err
		}
		total += n
		p = p[n:]
	}
	return total, nil
}

// rollover is the collector's end of one batch's response and the start of
// the next: called by the reader once the next request is in.
func (l *ledgerConn) rollover() error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	_, err := l.Conn.Write(append([]byte("0\r\n\r\n"), ledgerOK()...))
	return err
}

func (l *ledgerConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	l.rmu.Lock()
	defer l.rmu.Unlock()
	for len(l.pending) == 0 {
		if err := l.readMore(); err != nil {
			return 0, err
		}
	}
	n := copy(p, l.pending)
	l.pending = l.pending[:copy(l.pending, l.pending[n:])]
	return n, nil
}

// readMore reads the next chunk, or the next head between batches, and
// decodes what lines it completes.
func (l *ledgerConn) readMore() error {
	if l.awaitHead {
		resp, err := http.ReadResponse(l.br, nil)
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("ledger: the server answered %s — not this tunnel, or another token", resp.Status)
		}
		l.awaitHead = false
	}
	if l.left == 0 {
		line, err := l.br.ReadSlice('\n')
		if err != nil {
			return err
		}
		size := strings.TrimSpace(string(line))
		if i := strings.IndexByte(size, ';'); i >= 0 {
			size = size[:i]
		}
		n, err := strconv.ParseInt(size, 16, 32)
		if err != nil || n < 0 || n > ledgerReadChunk {
			return fmt.Errorf("ledger: bad chunk header %q", size)
		}
		if n == 0 {
			return l.endOfBody()
		}
		l.left = int(n)
	}
	have := len(l.line)
	l.line = slices.Grow(l.line, l.left)[:have+l.left]
	if _, err := io.ReadFull(l.br, l.line[have:]); err != nil {
		return err
	}
	l.left = 0
	var crlf [2]byte
	if _, err := io.ReadFull(l.br, crlf[:]); err != nil {
		return err
	}
	if crlf != [2]byte{'\r', '\n'} {
		return errors.New("ledger: chunk not terminated")
	}
	return l.decodeLines()
}

// endOfBody is a batch, or its response, ending: past its empty trailer to
// the head of the next.
func (l *ledgerConn) endOfBody() error {
	for {
		t, err := l.br.ReadSlice('\n')
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(t)) == 0 {
			break
		}
	}
	if l.client {
		l.awaitHead = true
		return nil
	}
	req, err := http.ReadRequest(l.br)
	if err != nil {
		return err
	}
	if why := ledgerVerdict(req, l.token, l.tide); why != "" {
		return errLedgerRefused
	}
	return l.rollover()
}

// decodeLines takes the complete lines out of l.line and decodes their text.
func (l *ledgerConn) decodeLines() error {
	key := []byte(`"msg":"`)
	switch {
	case l.client && l.watch:
		key = []byte(`"value":"`)
	case l.client:
		key = []byte(`"detail":"`)
	}
	rest := l.line
	for {
		end := bytes.IndexByte(rest, '\n')
		if end < 0 {
			break
		}
		line := rest[:end]
		at := bytes.Index(line, key)
		if at < 0 || !bytes.HasSuffix(line, []byte(`"}`)) {
			return errors.New("ledger: not a log line")
		}
		var err error
		if l.pending, err = l.dec.decode(l.pending, line[at+len(key):len(line)-2]); err != nil {
			return err
		}
		rest = rest[end+1:]
	}
	if len(rest) > 4*ledgerLine+512 {
		return errors.New("ledger: a log line too long")
	}
	l.line = l.line[:copy(l.line, rest)]
	return nil
}
