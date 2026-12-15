package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func check(t *testing.T, body string) []string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "t.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return ValidateConfigFile(p)
}

// A [kernel] file is one tunnel, and its own checks run without root.
func TestKernelFileIsOneTunnelAndIsChecked(t *testing.T) {
	good := `[kernel]
method = "ipip"
role = "iran"
local_addr = "192.0.2.1"
remote_addr = "198.51.100.2"
local_ip = "10.9.0.1/30"
peer_ip = "10.9.0.2"
token = "0123456789abcdef0123456789abcdef"
`
	if got := check(t, good); len(got) != 0 {
		t.Fatalf("a good [kernel] file is refused: %v", got)
	}
	bad := strings.Replace(good, `method = "ipip"`, `method = "gre"`, 1)
	if got := check(t, bad); len(got) == 0 || !strings.Contains(strings.Join(got, "|"), "unknown method") {
		t.Fatalf("an unknown method is not named: %v", got)
	}
	both := good + "\n[l3]\nmode = \"dial\"\naddr = \"203.0.113.9:9000\"\ncarrier = \"pck\"\n"
	if got := check(t, both); len(got) == 0 || !strings.Contains(strings.Join(got, "|"), "2 tunnels") {
		t.Fatalf("two engines in one file are not refused: %v", got)
	}
}

func TestAWGFileCountsAsATunnel(t *testing.T) {
	got := strings.Join(check(t, "[awg]\nlisten_port = 51820\n"), "|")
	if strings.Contains(got, "describes no tunnel") {
		t.Fatalf("an [awg] file is read as no tunnel: %s", got)
	}
}
