package server_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/plain/client"
	"github.com/backpack/backpack/internal/plain/server"
	"github.com/sirupsen/logrus"
)

// A tcpmux session with a lifetime (Chameleon's) retires when it is up: the
// kharej opens new ones to replace it, new streams keep working, and a
// stream already on it is not cut.
func TestTcpMuxSessionsRetireWithoutCuttingStreams(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	backend := listen(t)
	go func() {
		for {
			c, err := backend.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()

	// The kharej reaches the server through a relay that counts its sockets.
	tunnel, relay := listen(t), listen(t)
	var sockets atomic.Int32
	go func() {
		for {
			c, err := relay.Accept()
			if err != nil {
				return
			}
			sockets.Add(1)
			s, err := net.Dial("tcp", tunnel.Addr().String())
			if err != nil {
				c.Close()
				continue
			}
			go func() { _, _ = io.Copy(s, c); s.Close() }()
			go func() { _, _ = io.Copy(c, s); c.Close() }()
		}
	}()
	tunnelAddr := tunnel.Addr().String()
	tunnel.Close() // the server listens there itself
	entry := listen(t)
	entryAddr := entry.Addr().String()
	entry.Close()

	srv := server.NewTcpMuxServer(ctx, &server.TcpMuxConfig{
		BindAddr: tunnelAddr, Token: "lifetime-token", Ports: []string{entryAddr + "=" + backend.Addr().String()},
		Nodelay: true, ChannelSize: 64, MuxCon: 8, MuxVersion: 1, MaxFrameSize: 32768,
		MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 1 << 20, KeepAlive: 30 * time.Second, Heartbeat: 10 * time.Second,
		Lifetime: func() time.Duration { return 300 * time.Millisecond },
	}, logger)
	go srv.Start()
	time.Sleep(200 * time.Millisecond)
	cli := client.NewMuxClient(ctx, &client.TcpMuxConfig{
		RemoteAddr: relay.Addr().String(), Token: "lifetime-token", Nodelay: true,
		KeepAlive: 30 * time.Second, RetryInterval: time.Second, DialTimeOut: 5 * time.Second,
		MuxVersion: 1, MaxFrameSize: 32768, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 1 << 20, ConnPoolSize: 2,
	}, logger)
	go cli.Start()

	echo := func(c net.Conn, n int) error {
		want := bytes.Repeat([]byte{byte(n)}, n)
		if _, err := c.Write(want); err != nil {
			return err
		}
		got := make([]byte, n)
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.ReadFull(c, got); err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			return fmt.Errorf("echo came back changed")
		}
		return nil
	}
	var long net.Conn
	deadline := time.Now().Add(15 * time.Second)
	for {
		c, err := net.Dial("tcp", entryAddr)
		if err == nil {
			if err = echo(c, 100); err == nil {
				long = c
				break
			}
			c.Close()
		}
		if time.Now().After(deadline) {
			t.Fatalf("the tunnel never carried traffic: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	defer long.Close()

	start := sockets.Load()
	for i := range 20 {
		time.Sleep(100 * time.Millisecond)
		if err := echo(long, 1000+i); err != nil {
			t.Fatalf("a stream was cut when its session retired: %v", err)
		}
		c, err := net.Dial("tcp", entryAddr)
		if err != nil {
			t.Fatal(err)
		}
		err = echo(c, 2000+i)
		c.Close()
		if err != nil {
			t.Fatalf("a new connection after sessions retired: %v", err)
		}
	}
	if opened := sockets.Load() - start; opened < 3 {
		t.Fatalf("the kharej opened %d sockets in 2s of 300ms lifetimes", opened)
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}
