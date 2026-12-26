package network

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// A server that writes right behind its upgrade response must be heard: the
// bytes arrive with the response and the dialer reads them into its buffer.
func TestUnderWebSocketKeepsWhatCameWithTheUpgrade(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		req, err := http.ReadRequest(bufio.NewReader(c))
		if err != nil {
			return
		}
		sum := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		// One write, so the two cannot arrive apart.
		_, _ = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\nfirst"))
		time.Sleep(200 * time.Millisecond)
		_, _ = c.Write([]byte(" then"))
	}()

	ws, _, err := websocket.DefaultDialer.Dial("ws://"+ln.Addr().String()+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	c := UnderWebSocket(ws)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	got := make([]byte, len("first then"))
	if _, err := io.ReadFull(c, got); err != nil || string(got) != "first then" {
		t.Fatalf("read %q, %v; want %q", got, err, "first then")
	}
}
