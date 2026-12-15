package core

import (
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/backpack/backpack/config"
)

// A [kernel] or [awg] tunnel runs, so it has to be listed: a service no
// management screen shows can be neither stopped nor deleted from one.
func TestKernelAndAWGTunnelsAreListed(t *testing.T) {
	for _, tc := range []struct{ name, body, transport, role, addr string }{
		{"k1", `[kernel]
method = "fou-gre"
role = "iran"
remote_addr = "198.51.100.2"
ports = ["443"]
`, "kernel/fou-gre", "iran", "198.51.100.2"},
		{"k2", `[kernel]
method = "SIT"
role = "kharej"
remote_addr = "198.51.100.2"
`, "kernel/sit", "kharej", "198.51.100.2"},
		{"a1", `[awg]
listen_port = 51820
`, "awg", "server", ":51820"},
		{"a2", `[awg]
listen_port = 51820
endpoint = "203.0.113.9:51820"
`, "awg", "client", "203.0.113.9:51820"},
	} {
		var cfg config.Config
		if _, err := toml.Decode(tc.body, &cfg); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got, ok := tunnelOf(tc.name, cfg)
		if !ok {
			t.Fatalf("%s: not listed", tc.name)
		}
		if got.Transport != tc.transport || got.Role != tc.role || got.Addr != tc.addr || got.Unrunnable != "" {
			t.Errorf("%s: listed as %+v", tc.name, got)
		}
	}
}
