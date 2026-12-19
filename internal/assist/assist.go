// Package assist lets the kharej server's assistant reach the Iran server
// through a tunnel that already exists.
//
// An Iran server can usually be reached from outside only badly, and ssh to it
// is the first thing to stop working. What does work is what the tunnel itself
// does: the kharej end holds a connection to the Iran end. So the connection is
// made the other way round. The Iran server's agent dials a port on its own
// loopback that the tunnel forwards to a loopback port on the kharej server, and
// there it finds the assistant's server waiting. The tunnel carries it like any
// other traffic; no new port is opened to the internet on either side.
//
// Once connected the roles flip: the kharej side asks, the Iran side answers
// with the same read-only tools it would answer an assistant with directly.
// Both ends hold one secret and prove it to each other, because the forwarded
// port is on the Iran machine's loopback and any local process could reach it.
//
// The wire is one JSON object per line.
package assist

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/app"
)

// Config is what one server knows about the link. The Iran server has Agent (the
// loopback address the tunnel forwards to the kharej); the kharej server has
// Listen (the loopback address the tunnel's far end arrives at). Both have the
// secret.
type Config struct {
	Secret string `json:"secret"`
	Agent  string `json:"agent,omitempty"`
	Tunnel string `json:"tunnel,omitempty"` // Iran: the tunnel carrying the link
	Hub    int    `json:"hub,omitempty"`    // Iran: the kharej loopback port it reaches
	Listen string `json:"listen,omitempty"`
}

// Path is where the configuration lives; a variable so tests can move it.
var Dir = app.ConfigDir

func path() string { return filepath.Join(Dir, "assistant.json") }

// Load reads the configuration. A missing file is the empty configuration.
func Load() (Config, error) {
	var c Config
	b, err := os.ReadFile(path())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("%s is damaged: %w", path(), err)
	}
	return c, nil
}

// Save writes the configuration, readable by root only: it holds a secret.
func Save(c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return app.WriteFileAtomic(path(), b, 0o600)
}

// Remove forgets the link.
func Remove() error {
	if err := os.Remove(path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// NewSecret is a fresh random secret.
func NewSecret() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// JoinCode is what the kharej server is given: its secret and the loopback
// address to wait on, in one pasteable piece.
func JoinCode(secret, listen string) string {
	b, _ := json.Marshal(Config{Secret: secret, Listen: listen})
	return "bpa1." + base64.RawURLEncoding.EncodeToString(b)
}

// ParseJoinCode reads a code made by JoinCode.
func ParseJoinCode(code string) (Config, error) {
	var c Config
	const prefix = "bpa1."
	if len(code) <= len(prefix) || code[:len(prefix)] != prefix {
		return c, errors.New("that is not an assistant join code")
	}
	b, err := base64.RawURLEncoding.DecodeString(code[len(prefix):])
	if err != nil {
		return c, errors.New("the join code is damaged")
	}
	if err := json.Unmarshal(b, &c); err != nil || c.Secret == "" || c.Listen == "" {
		return Config{}, errors.New("the join code is damaged")
	}
	if _, _, err := net.SplitHostPort(c.Listen); err != nil {
		return Config{}, errors.New("the join code names no usable address")
	}
	return c, nil
}

func proof(secret, nonce, name string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(nonce))
	m.Write([]byte{0})
	m.Write([]byte(name))
	return hex.EncodeToString(m.Sum(nil))
}

type hello struct {
	Nonce string `json:"nonce,omitempty"`
	Name  string `json:"name,omitempty"`
	Proof string `json:"proof,omitempty"`
	OK    bool   `json:"ok,omitempty"`
}

// Request is one question from the hub to the agent.
type Request struct {
	ID   int            `json:"id"`
	Tool string         `json:"tool"`
	Args map[string]any `json:"args,omitempty"`
	Mask bool           `json:"mask"`
}

// Reply is the agent's answer.
type Reply struct {
	ID    int    `json:"id"`
	Text  string `json:"text,omitempty"`
	Error string `json:"error,omitempty"`
}

// Hub waits for the Iran server's agent and asks it things.
type Hub struct {
	secret string
	ln     net.Listener

	mu    sync.Mutex
	conn  net.Conn
	name  string
	r     *bufio.Reader
	next  int
	inUse sync.Mutex // one question at a time on the one connection
}

// Listen starts waiting on addr.
func Listen(addr, secret string) (*Hub, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	h := &Hub{secret: secret, ln: ln}
	go h.accept()
	return h, nil
}

// Addr is the address being listened on.
func (h *Hub) Addr() string { return h.ln.Addr().String() }

// Close stops listening and drops the agent.
func (h *Hub) Close() {
	h.ln.Close()
	h.mu.Lock()
	if h.conn != nil {
		h.conn.Close()
	}
	h.mu.Unlock()
}

// Connected reports the name of the agent on the other end, if one is.
func (h *Hub) Connected() (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.name, h.conn != nil
}

func (h *Hub) accept() {
	for {
		c, err := h.ln.Accept()
		if err != nil {
			return
		}
		go h.admit(c)
	}
}

func (h *Hub) admit(c net.Conn) {
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	nb := make([]byte, 16)
	if _, err := rand.Read(nb); err != nil {
		c.Close()
		return
	}
	nonce := hex.EncodeToString(nb)
	enc := json.NewEncoder(c)
	if enc.Encode(hello{Nonce: nonce}) != nil {
		c.Close()
		return
	}
	r := bufio.NewReader(c)
	line, err := r.ReadBytes('\n')
	var got hello
	if err != nil || json.Unmarshal(line, &got) != nil ||
		!hmac.Equal([]byte(got.Proof), []byte(proof(h.secret, nonce, got.Name))) {
		c.Close() // said nothing about why: this is a port anyone local can reach
		return
	}
	if enc.Encode(hello{OK: true}) != nil {
		c.Close()
		return
	}
	_ = c.SetDeadline(time.Time{})
	h.mu.Lock()
	if h.conn != nil {
		h.conn.Close() // a newer connection replaces a stale one
	}
	h.conn, h.name, h.r = c, got.Name, r
	h.mu.Unlock()
}

// Call asks the connected agent to run a tool and returns its answer.
func (h *Hub) Call(ctx context.Context, tool string, args map[string]any, mask bool) (string, error) {
	h.inUse.Lock()
	defer h.inUse.Unlock()
	h.mu.Lock()
	c, r := h.conn, h.r
	h.next++
	id := h.next
	h.mu.Unlock()
	if c == nil {
		return "", errors.New("the Iran server's agent is not connected — it connects through the tunnel as soon as it can, usually within a few seconds; check that `backpack assistant status` there says it is set up")
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	} else {
		_ = c.SetDeadline(time.Now().Add(3 * time.Minute))
	}
	defer c.SetDeadline(time.Time{})
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if err := json.NewEncoder(c).Encode(Request{ID: id, Tool: tool, Args: args, Mask: mask}); err != nil {
		h.drop(c)
		return "", fmt.Errorf("the connection to the Iran server's agent was lost: %w", err)
	}
	line, err := r.ReadBytes('\n')
	if err != nil {
		h.drop(c)
		return "", fmt.Errorf("the connection to the Iran server's agent was lost: %w", err)
	}
	var rep Reply
	if err := json.Unmarshal(line, &rep); err != nil || rep.ID != id {
		h.drop(c)
		return "", errors.New("the Iran server's agent answered something unreadable")
	}
	if rep.Error != "" {
		return "", errors.New(rep.Error)
	}
	return rep.Text, nil
}

func (h *Hub) drop(c net.Conn) {
	h.mu.Lock()
	if h.conn == c {
		h.conn, h.name, h.r = nil, "", nil
	}
	h.mu.Unlock()
	c.Close()
}

// Run is the tool the agent answers with: it runs one tool here.
type Run func(ctx context.Context, tool string, args map[string]any, mask bool) (string, error)

// ServeAgent dials the hub at dial, proves the secret and answers its questions
// until ctx ends, reconnecting after any loss. It returns only when ctx does.
func ServeAgent(ctx context.Context, dial, secret, name string, run Run) {
	serveAgent(ctx, dial, secret, name, run, 3*time.Second)
}

// serveAgent is ServeAgent with the first retry wait given, so a test can run
// at test speed.
func serveAgent(ctx context.Context, dial, secret, name string, run Run, first time.Duration) {
	delay := first
	for ctx.Err() == nil {
		served := agentOnce(ctx, dial, secret, name, run)
		if served {
			delay = first
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if delay < time.Minute {
			delay *= 2
		}
	}
}

func agentOnce(ctx context.Context, dial, secret, name string, run Run) (served bool) {
	d := net.Dialer{Timeout: 10 * time.Second}
	c, err := d.DialContext(ctx, "tcp", dial)
	if err != nil {
		return false
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(c)
	line, err := r.ReadBytes('\n')
	var h hello
	if err != nil || json.Unmarshal(line, &h) != nil || h.Nonce == "" {
		return false
	}
	enc := json.NewEncoder(c)
	if enc.Encode(hello{Name: name, Proof: proof(secret, h.Nonce, name)}) != nil {
		return false
	}
	line, err = r.ReadBytes('\n')
	if err != nil || json.Unmarshal(line, &h) != nil || !h.OK {
		return false
	}
	_ = c.SetDeadline(time.Time{})
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return true
		}
		var req Request
		if json.Unmarshal(line, &req) != nil {
			return true
		}
		rep := Reply{ID: req.ID}
		if text, err := run(ctx, req.Tool, req.Args, req.Mask); err != nil {
			rep.Error = err.Error()
		} else {
			rep.Text = text
		}
		if enc.Encode(rep) != nil {
			return true
		}
	}
}
