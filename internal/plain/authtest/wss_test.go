package authtest

import (
	"context"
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
