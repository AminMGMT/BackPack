package manage

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/backpack/backpack/internal/tui"
)

// Choosing which of this server's addresses a Connection Test leaves by.
//
// A kharej with several addresses sends the test out of whichever the route
// picks, which is not always the one the operator wants measured. The tunnels
// in a test are built from text the Iran side sends, so the choice is applied to
// that text: each reverse tunnel's [client] gets a local_addr. The direct
// carriers pick their own path and are left alone.

// ConnTestSourceEnv names the address a test leaves by when no one is asked:
// `backpack link apply --source IP '<test link>'` sets it, and so can a script.
const ConnTestSourceEnv = "BACKPACK_TEST_SOURCE"

type ctSourceKey struct{}

// WithConnTestSource returns ctx carrying the address the kharej's test tunnels
// leave by.
func WithConnTestSource(ctx context.Context, addr string) context.Context {
	return context.WithValue(ctx, ctSourceKey{}, addr)
}

func connTestSource(ctx context.Context) string {
	s, _ := ctx.Value(ctSourceKey{}).(string)
	return s
}

// ctPinSource adds local_addr to a reverse client's [client] table. A body with
// no [client] table (a direct carrier) or one that already names a source is
// returned as it was.
func ctPinSource(body, addr string) string {
	if addr == "" || !strings.Contains(body, "[client]\n") || strings.Contains(body, "\nlocal_addr") {
		return body
	}
	return strings.Replace(body, "[client]\n", "[client]\nlocal_addr = "+fmt.Sprintf("%q", addr)+"\n", 1)
}

// ownGlobalAddresses lists this machine's own addresses a test could leave by:
// not loopback, not link-local.
func ownGlobalAddresses() []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || !ipn.IP.IsGlobalUnicast() {
			continue
		}
		out = append(out, ipn.IP.String())
	}
	return out
}

// checkTestSource refuses an address that is not on this machine: binding to it
// would make every test tunnel fail to connect, which reads as a blocked path.
func checkTestSource(addr string) error {
	addr = strings.Trim(strings.TrimSpace(addr), "[]")
	if addr == "" {
		return nil
	}
	if net.ParseIP(addr) == nil || !localAddrExists(addr) {
		return fmt.Errorf("%s is not an address on this server", addr)
	}
	return nil
}

// chooseTestSource is the address the test leaves by: the environment's when it
// is set, else asked — but only on a machine with more than one address to
// choose from, so a single-address server sees no new question.
func chooseTestSource(interactive bool) (string, error) {
	if v := strings.Trim(strings.TrimSpace(os.Getenv(ConnTestSourceEnv)), "[]"); v != "" {
		return v, checkTestSource(v)
	}
	own := ownGlobalAddresses()
	if !interactive || len(own) < 2 {
		return "", nil
	}
	fmt.Println()
	tui.Info("This Server's Addresses: " + strings.Join(own, ", "))
	for {
		raw := strings.Trim(strings.TrimSpace(tui.PromptDefault("Test Leaves By This IP (Blank = Automatic)", "")), "[]")
		if err := checkTestSource(raw); err != nil {
			tui.Error(err.Error())
			continue
		}
		return raw, nil
	}
}
