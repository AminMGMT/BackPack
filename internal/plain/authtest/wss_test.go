package authtest

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/plain/client"
	"github.com/backpack/backpack/internal/plain/server"
	"github.com/backpack/backpack/internal/utils/network"
)

// wss takes the same handshake inside its TLS.
func TestStrictEndsOverWSS(t *testing.T) {
	start := func(ctx context.Context, bind, entry, target, remote string, sg, cg *network.PeerGuard) {
		s := server.NewWSServer(ctx, &server.WsConfig{BindAddr: bind, Token: token, Ports: []string{entry + "=" + target},
			Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Mode: config.WSS, Guard: sg}, quiet())
		go s.Start()
		c := client.NewWSClient(ctx, &client.WsConfig{RemoteAddr: remote, Token: token, ConnPoolSize: 2, KeepAlive: time.Minute,
			RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Mode: config.WSS, Guard: cg}, quiet())
		go c.Start()
	}
	sg := guard(true)
	entry, _, _, _ := tunnel(t, start, sg, guard(true), nil)
	if !carries(entry, 20*time.Second) {
		t.Fatal("no traffic")
	}
}

// terminate ends the kharej's TLS with its own certificate and opens its own
// session to the server, as something in the middle of a wss tunnel would.
func terminate(t *testing.T, to string) string {
	t.Helper()
	cfg, err := network.ServerTLSConfig(network.TLSSettings{}, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				out, err := tls.Dial("tcp", to, &tls.Config{InsecureSkipVerify: true})
				if err != nil {
					in.Close()
					return
				}
				go func() { _, _ = io.Copy(out, in); out.Close() }()
				_, _ = io.Copy(in, out)
				in.Close()
			}()
		}
	}()
	return ln.Addr().String()
}

func TestStrictWSSAndSomethingEndingTheTLS(t *testing.T) {
	for name, c := range map[string]struct{ simpleAuth, carries bool }{
		"the proof is bound, so it is found out":  {simpleAuth: false, carries: false},
		"simple_auth trusts whoever ends the TLS": {simpleAuth: true, carries: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(func() { cancel(); time.Sleep(300 * time.Millisecond) })
			target, _ := backend(t)
			bind, entry := freeAddr(t), freeAddr(t)
			_, port, _ := net.SplitHostPort(entry)
			s := server.NewWSServer(ctx, &server.WsConfig{BindAddr: bind, Token: token, Ports: []string{port + "=" + target}, SimpleAuth: c.simpleAuth,
				Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Mode: config.WSS, Guard: guard(true)}, quiet())
			go s.Start()
			kharej := client.NewWSClient(ctx, &client.WsConfig{RemoteAddr: terminate(t, bind), Token: token, ConnPoolSize: 2, SimpleAuth: c.simpleAuth,
				KeepAlive: time.Minute, RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Mode: config.WSS, Guard: guard(true)}, quiet())
			go kharej.Start()
			wait := 20 * time.Second
			if !c.carries {
				wait = 5 * time.Second
			}
			if got := carries(entry, wait); got != c.carries {
				t.Fatalf("carried = %v, want %v", got, c.carries)
			}
		})
	}
}
