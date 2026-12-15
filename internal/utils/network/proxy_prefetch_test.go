package network

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// speakingProxy answers one CONNECT with answer, written in one piece, then
// echoes. It returns the proxy's address.
func speakingProxy(t *testing.T, answer string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		if _, err := io.WriteString(conn, answer); err != nil {
			return
		}
		_, _ = io.Copy(conn, conn)
	}()
	return ln.Addr().String()
}

func dialSpeakingProxy(t *testing.T, answer string) (net.Conn, error) {
	t.Helper()
	out := &Outbound{Proxy: &ProxyConfig{Scheme: "http", Address: speakingProxy(t, answer)}}
	conn, err := TcpDialerVia(context.Background(), out, "tunnel.example:9000", time.Second, time.Second, true, 1, 0, 0, 0)
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	return conn, nil
}

func TestHTTPConnectKeepsBytesSentWithTheAnswer(t *testing.T) {
	const greeting = "SSH-2.0-BackpackTest\r\n"
	for name, answer := range map[string]string{
		"200":             "HTTP/1.1 200 Connected\r\n\r\n",
		"201":             "HTTP/1.1 201 Created\r\n\r\n",
		"content length":  "HTTP/1.1 200 Connected\r\nContent-Length: 999999\r\n\r\n",
		"informational":   "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 Connected\r\n\r\n",
		"bare line feeds": "HTTP/1.1 200 Connected\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			conn, err := dialSpeakingProxy(t, answer+greeting)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]byte, len(greeting))
			if _, err := io.ReadFull(conn, got); err != nil || string(got) != greeting {
				t.Fatalf("the first bytes were lost: %q, %v", got, err)
			}
			if _, err := conn.Write([]byte("ping")); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadFull(conn, got[:4]); err != nil || string(got[:4]) != "ping" {
				t.Fatalf("the tunnel after them: %q, %v", got[:4], err)
			}
		})
	}
}

func TestHTTPConnectRefusesBadAnswers(t *testing.T) {
	for name, answer := range map[string]string{
		"refused":   "HTTP/1.1 403 Forbidden\r\n\r\n",
		"endless":   "HTTP/1.1 200 Connected\r\nX-Pad: " + strings.Repeat("a", maxConnectResponse) + "\r\n\r\n",
		"all 1xx":   strings.Repeat(fmt.Sprintf("HTTP/1.1 %d Early\r\n\r\n", http.StatusEarlyHints), maxConnectResponse/20),
		"switching": "HTTP/1.1 101 Switching Protocols\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			if conn, err := dialSpeakingProxy(t, answer); err == nil {
				conn.Close()
				t.Fatal("the tunnel was accepted")
			}
		})
	}
}
