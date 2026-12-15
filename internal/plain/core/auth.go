package core

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/backpack/backpack/internal/utils"
	"github.com/backpack/backpack/internal/utils/network"
)

// Proving both ends on the plain engine (ADR 0007).
//
// The plain wire sends the token as it is, and stays the default so that this
// engine keeps talking to the one it was ported from. A tunnel end that is
// strict — peer_auth = "required", which a Setup Link writes, or a peer it has
// seen prove itself before — uses the handshake of ADR 0006 instead: the token
// never crosses the wire, every destination the server names is sealed, and a
// pooled connection is admitted by a tag only the two ends can derive.

// SG_PlainAuth carries that handshake. It is its own signal: v2.0.0's claims
// (7 and 10) mean "serve this kharej on the v2.0.0 engine".
const SG_PlainAuth = utils.SG_PlainAuth

// authTimeout bounds each message of the handshake and a pool connection's tag.
const authTimeout = 5 * time.Second

// ErrNotAnswered is a server that did not take up the handshake: an older one,
// or a path that dropped the connection.
var ErrNotAnswered = errors.New("the server did not answer the handshake")

// ErrNotProven is an answer only something without the token would give.
var ErrNotProven = errors.New("the server could not prove it holds the token; " +
	"something on the path may be posing as the Iran server")

const authAccepted = "ok"

func sendAuth(c net.Conn, message string) error {
	_ = c.SetDeadline(time.Now().Add(authTimeout))
	return SendBinaryTransportString(c, message, SG_PlainAuth)
}

func readAuth(c net.Conn) (string, error) {
	_ = c.SetDeadline(time.Now().Add(authTimeout))
	message, signal, err := ReceiveBinaryTransportString(c)
	if err != nil {
		return "", err
	}
	if signal != SG_PlainAuth {
		return "", fmt.Errorf("unexpected signal %d during the handshake", signal)
	}
	return message, nil
}

// ClientProve is the kharej's half, on a new control connection. label names
// the transport.
func ClientProve(c net.Conn, key network.PeerKey, label string) (*network.PeerSession, error) {
	defer c.SetDeadline(time.Time{})
	hello, err := key.NewPeerHello(label)
	if err != nil {
		return nil, err
	}
	if err := sendAuth(c, hello.Encode()); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotAnswered, err)
	}
	message, err := readAuth(c)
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
	if err := sendAuth(c, session.Confirm()); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotAnswered, err)
	}
	if message, err = readAuth(c); err != nil || message != authAccepted {
		return nil, fmt.Errorf("%w: the claim was not accepted (%v)", ErrNotAnswered, err)
	}
	return session, nil
}

// ServerProve is the Iran server's half: hello is the message that arrived
// under SG_PlainAuth.
func ServerProve(c net.Conn, key network.PeerKey, label, hello string) (*network.PeerSession, error) {
	defer c.SetDeadline(time.Time{})
	h, ok := network.DecodePeerHello(hello)
	if !ok || !key.VerifyHello(h, label) {
		return nil, errors.New("the claim was not made with this tunnel's token")
	}
	reply, session, err := key.Reply(h, label)
	if err != nil {
		return nil, err
	}
	if err := sendAuth(c, reply.Encode()); err != nil {
		return nil, err
	}
	confirm, err := readAuth(c)
	if err != nil {
		return nil, err
	}
	if !session.CheckConfirm(confirm) {
		return nil, errors.New("the client did not prove it holds the token")
	}
	return session, sendAuth(c, authAccepted)
}

// SendPoolTag opens a pooled connection under session; nil sends nothing,
// which is the plain wire.
func SendPoolTag(c net.Conn, session *network.PeerSession) error {
	if session == nil {
		return nil
	}
	_ = c.SetWriteDeadline(time.Now().Add(authTimeout))
	defer c.SetWriteDeadline(time.Time{})
	return SendBinaryString(c, session.PoolTag())
}

// CheckPoolTag reads what SendPoolTag sent, giving up when ctx ends.
func CheckPoolTag(ctx context.Context, c net.Conn, session *network.PeerSession) bool {
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	_ = c.SetReadDeadline(time.Now().Add(authTimeout))
	defer c.SetReadDeadline(time.Time{})
	// Read by length, never more than a tag: an unproven peer does not choose
	// how much is buffered for it.
	want := session.PoolTag()
	buf := make([]byte, 2+len(want))
	if _, err := io.ReadFull(c, buf); err != nil {
		return false
	}
	return int(binary.BigEndian.Uint16(buf)) == len(want) &&
		subtle.ConstantTimeCompare(buf[2:], []byte(want)) == 1
}
