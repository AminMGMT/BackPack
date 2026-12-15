package cmd

import (
	"testing"

	"github.com/backpack/backpack/config"
)

func TestSecureWebsocketRefusesThePublicToken(t *testing.T) {
	for _, c := range []struct {
		tr      config.TransportType
		token   string
		refused bool
	}{
		{config.WSS, "", true},
		{config.WSS, defaultToken, true},
		{config.WSSMUX, defaultToken, true},
		{config.WSS, "a-private-token-of-some-length", false},
		// Plain transports keep starting, with the warning they always had.
		{config.TCP, defaultToken, false},
		{config.WS, "", false},
	} {
		server := &config.Config{}
		server.Server.BindAddr, server.Server.Transport, server.Server.Token = "0.0.0.0:443", c.tr, c.token
		client := &config.Config{}
		client.Client.RemoteAddr, client.Client.Transport, client.Client.Token = "203.0.113.5:443", c.tr, c.token
		for side, cfg := range map[string]*config.Config{"server": server, "client": client} {
			if err := checkDefaultToken(cfg); (err != nil) != c.refused {
				t.Errorf("%s %s token %q: %v, want refused=%v", side, c.tr, c.token, err, c.refused)
			}
		}
	}
}
