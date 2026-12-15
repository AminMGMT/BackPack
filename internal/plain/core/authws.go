package core

import (
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/utils/network"
	"github.com/gorilla/websocket"
)

// The handshake over WebSocket (ADR 0007). The claim travels as the upgrade's
// bearer, so a server can refuse a stranger before upgrading; the rest is two
// messages each way. A pooled connection's bearer is the session's tag.

const (
	claimPrefix = "bp4."
	poolPrefix  = "bp4p."
)

// WSClaim is the bearer of a proving kharej's control upgrade.
func WSClaim(h network.PeerHello) string { return claimPrefix + h.Encode() }

// WSPoolBearer is the bearer of a pooled upgrade: the tag under session, or
// the plain engine's own credential where there is none.
func WSPoolBearer(session *network.PeerSession, plain string) string {
	if session == nil {
		return plain
	}
	return poolPrefix + session.PoolTag()
}

// ReadWSClaim is the hello in an Authorization header that claims a control
// channel with proof, if it is one made with key.
func ReadWSClaim(authorization string, key network.PeerKey, label string) (network.PeerHello, bool, bool) {
	s, claimed := strings.CutPrefix(authorization, "Bearer "+claimPrefix)
	if !claimed {
		return network.PeerHello{}, false, false
	}
	h, ok := network.DecodePeerHello(s)
	return h, true, ok && key.VerifyHello(h, label)
}

// CheckWSPoolBearer reports whether authorization carries session's tag.
func CheckWSPoolBearer(authorization string, session *network.PeerSession) bool {
	return session != nil &&
		subtle.ConstantTimeCompare([]byte(authorization), []byte("Bearer "+poolPrefix+session.PoolTag())) == 1
}

func writeAuthMessage(c *websocket.Conn, message string) error {
	_ = c.SetWriteDeadline(time.Now().Add(authTimeout))
	return c.WriteMessage(websocket.TextMessage, []byte(message))
}

func readAuthMessage(c *websocket.Conn) (string, error) {
	_ = c.SetReadDeadline(time.Now().Add(authTimeout))
	kind, message, err := c.ReadMessage()
	if err != nil {
		return "", err
	}
	if kind != websocket.TextMessage {
		return "", errors.New("unexpected message during the handshake")
	}
	return string(message), nil
}

func clearDeadlines(c *websocket.Conn) {
	_ = c.SetReadDeadline(time.Time{})
	_ = c.SetWriteDeadline(time.Time{})
}

// BoundLabel is label tied to the TLS session under c: a server's answer and a
// kharej's confirm made under it only check out on that very session, so
// something that ends the TLS itself and opens its own to the Iran server is
// found out. state is nil without TLS, or with simple_auth, where a trusted
// proxy is what ends it.
func BoundLabel(label string, state *tls.ConnectionState) (string, error) {
	if state == nil {
		return label, nil
	}
	material, err := state.ExportKeyingMaterial(network.WSSBindingLabel, nil, 32)
	if err != nil {
		return "", fmt.Errorf("could not bind the proof to the TLS session: %w", err)
	}
	return label + "|" + hex.EncodeToString(material), nil
}

// TLSState is the TLS session under a dialled websocket, or nil.
func TLSState(c *websocket.Conn) *tls.ConnectionState {
	t, ok := c.NetConn().(*tls.Conn)
	if !ok {
		return nil
	}
	s := t.ConnectionState()
	return &s
}

// ClientProveWS finishes the handshake on a control connection upgraded with
// WSClaim(hello).
func ClientProveWS(c *websocket.Conn, key network.PeerKey, hello network.PeerHello, label string) (*network.PeerSession, error) {
	defer clearDeadlines(c)
	message, err := readAuthMessage(c)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotAnswered, err)
	}
	reply, ok := network.DecodePeerReply(message)
	if !ok {
		return nil, ErrNotProven
	}
	session, ok := key.CheckReply(hello, reply, label)
	if !ok {
		return nil, ErrNotProven
	}
	if err := writeAuthMessage(c, session.Confirm()); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotAnswered, err)
	}
	if message, err = readAuthMessage(c); err != nil || message != authAccepted {
		return nil, fmt.Errorf("%w: the claim was not accepted (%v)", ErrNotAnswered, err)
	}
	return session, nil
}

// ServerProveWS is the Iran server's half, after upgrading a claim whose hello
// verified.
func ServerProveWS(c *websocket.Conn, key network.PeerKey, hello network.PeerHello, label string) (*network.PeerSession, error) {
	defer clearDeadlines(c)
	reply, session, err := key.Reply(hello, label)
	if err != nil {
		return nil, err
	}
	if err := writeAuthMessage(c, reply.Encode()); err != nil {
		return nil, err
	}
	confirm, err := readAuthMessage(c)
	if err != nil {
		return nil, err
	}
	if !session.CheckConfirm(confirm) {
		return nil, errors.New("the client did not prove it holds the token")
	}
	return session, writeAuthMessage(c, authAccepted)
}
