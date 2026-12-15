package authtest

import (
	"context"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/plain/client"
	"github.com/backpack/backpack/internal/plain/core"
	"github.com/backpack/backpack/internal/plain/server"
	"github.com/backpack/backpack/internal/utils/network"
)

// A proved session works under every layer a pooled connection can be opened
// through: each carries the tag its own way.
func TestStrictEndsUnderEveryLayer(t *testing.T) {
	type layering struct {
		enc    string
		stripe bool
		tcp    bool // plain tcp rather than tcpmux
	}
	for name, l := range map[string]layering{
		"stealth":   {enc: config.EncStealth},
		"sudoku":    {enc: config.EncSudoku},
		"ledger":    {enc: config.EncLedger},
		"tide":      {enc: config.EncTide},
		"chameleon": {enc: config.EncChameleon},
		"stripe":    {stripe: true},
		"tcp+scrap": {enc: config.EncScrap, tcp: true},
	} {
		t.Run(name, func(t *testing.T) {
			enc := config.EncryptionConfig{Encryption: l.enc}
			// Chameleon on the one port, so the path in the middle carries it all.
			if l.enc == config.EncChameleon {
				enc.Chameleon = []string{config.CoverSudoku, config.CoverLedger, config.CoverStealth, config.CoverEntropy}
			}
			layer := func() *core.Layer {
				ly := core.NewLayer(enc, token)
				if l.stripe {
					ly = ly.WithStripe(config.SpeedConfig{Speed: config.SpeedStripe})
				}
				return ly
			}
			start := func(ctx context.Context, bind, entry, target, remote string, sg, cg *network.PeerGuard) {
				ports := []string{entry + "=" + target}
				if l.tcp {
					s := server.NewTCPServer(ctx, &server.TcpConfig{BindAddr: bind, Token: token, Ports: ports, Layer: layer(),
						Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Guard: sg}, quiet())
					go s.Start()
					c := client.NewTCPClient(ctx, &client.TcpConfig{RemoteAddr: remote, Token: token, ConnPoolSize: 2, Layer: layer(),
						KeepAlive: time.Minute, RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Guard: cg}, quiet())
					go c.Start()
					return
				}
				s := server.NewTcpMuxServer(ctx, &server.TcpMuxConfig{BindAddr: bind, Token: token, Ports: ports, Layer: layer(),
					Heartbeat: 20 * time.Second, ChannelSize: 64, KeepAlive: time.Minute, Nodelay: true, Guard: sg,
					MuxCon: 4, MuxVersion: 1, MaxFrameSize: 32 << 10, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 64 << 10}, quiet())
				go s.Start()
				c := client.NewMuxClient(ctx, &client.TcpMuxConfig{RemoteAddr: remote, Token: token, ConnPoolSize: 2, Layer: layer(),
					KeepAlive: time.Minute, RetryInterval: 100 * time.Millisecond, DialTimeOut: 2 * time.Second, Nodelay: true, Guard: cg,
					MuxVersion: 1, MaxFrameSize: 32 << 10, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 64 << 10}, quiet())
				go c.Start()
			}
			entry, p, _, _ := tunnel(t, start, guard(true), guard(true), nil)
			if !carries(entry, 20*time.Second) {
				t.Fatal("no traffic")
			}
			if p.sawToken() {
				t.Fatal("the token crossed the wire")
			}
		})
	}
}
