package core

import (
	"testing"

	"github.com/backpack/backpack/config"
)

// An HTTPS tunnel runs its helper over a loopback tcp transport. It is listed
// by its carrier and by the address the helper really listens on or dials,
// so a card names it and finds, pings and locates its far end.
func TestAnHTTPSTunnelIsListedByItsCarrierAndPublicAddress(t *testing.T) {
	for _, tc := range []struct {
		name         string
		cfg          config.Config
		helper, addr string
	}{
		{"naive-iran", config.Config{Server: config.ServerConfig{BindAddr: "127.0.0.1:3080", Transport: config.TCP,
			Naive: config.NaiveServerConfig{Listen: "0.0.0.0:443"}}}, "naive", "0.0.0.0:443"},
		{"vision-iran", config.Config{Server: config.ServerConfig{BindAddr: "127.0.0.1:3080", Transport: config.TCP,
			Xray: config.XrayServerConfig{Mode: "reality", Listen: "0.0.0.0:8443"}}}, "vision", "0.0.0.0:8443"},
		{"xhttp-kharej", config.Config{Client: config.ClientConfig{RemoteAddr: "127.0.0.1:3080", Transport: config.TCP,
			Xray: config.XrayClientConfig{Mode: "xhttp", Server: "203.0.113.7:443"}}}, "xhttp", "203.0.113.7:443"},
		{"plain", config.Config{Server: config.ServerConfig{BindAddr: "0.0.0.0:3080", Transport: config.TCP}}, "", ""},
	} {
		got, ok := tunnelOf(tc.name, tc.cfg)
		if !ok || got.Helper != tc.helper || got.Public != tc.addr || got.Transport != "tcp" {
			t.Errorf("%s: helper %q public %q transport %q", tc.name, got.Helper, got.Public, got.Transport)
		}
	}
}
