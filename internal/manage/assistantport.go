package manage

import (
	"fmt"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/app"
)

// The assistant's link rides an existing tunnel as one more forwarded port: a
// loopback port on this (Iran) server whose target is a loopback port on the
// kharej server. See internal/assist.
//
// Both ends are loopback. Nothing authenticates a forwarded connection, so the
// link proves a shared secret itself, but binding loopback on both sides means
// it is also not reachable from the internet in the first place.

func assistantMapping(agentPort, hubPort int) string {
	return fmt.Sprintf("127.0.0.1:%d=127.0.0.1:%d", agentPort, hubPort)
}

// EnsureAssistantPort makes the tunnel forward a loopback port here to
// 127.0.0.1:hubPort on its far server, and returns the local port. Asking again
// for the same hub port reuses the mapping.
func EnsureAssistantPort(name string, hubPort int) (int, error) {
	spec, err := loadServerSpec(name)
	if err != nil {
		return 0, fmt.Errorf("%q is not a tunnel that listens on this server: %w", name, err)
	}
	suffix := fmt.Sprintf("=127.0.0.1:%d", hubPort)
	for _, p := range spec.Ports {
		if strings.HasPrefix(p, "127.0.0.1:") && strings.HasSuffix(p, suffix) {
			var port int
			if _, err := fmt.Sscanf(strings.TrimPrefix(strings.SplitN(p, "=", 2)[0], "127.0.0.1:"), "%d", &port); err == nil && port > 0 {
				return port, nil
			}
		}
	}
	port := randomHighPort()
	spec.Ports = append(spec.Ports, assistantMapping(port, hubPort))
	if _, err := spec.Save(); err != nil {
		return 0, err
	}
	RestartService(app.ServiceName(name))
	if !waitPortAccepting(port, 15*time.Second) {
		return port, fmt.Errorf("added the assistant's port (%d) to tunnel %q but it did not start listening — "+
			"check: journalctl -u %s -n 30", port, name, app.ServiceName(name))
	}
	return port, nil
}

// RemoveAssistantPort takes the forward back out of the tunnel.
func RemoveAssistantPort(name string, hubPort int) error {
	spec, err := loadServerSpec(name)
	if err != nil {
		return err
	}
	suffix := fmt.Sprintf("=127.0.0.1:%d", hubPort)
	kept := spec.Ports[:0:0]
	for _, p := range spec.Ports {
		if strings.HasPrefix(p, "127.0.0.1:") && strings.HasSuffix(p, suffix) {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == len(spec.Ports) {
		return nil
	}
	spec.Ports = kept
	if _, err := spec.Save(); err != nil {
		return err
	}
	RestartService(app.ServiceName(name))
	return nil
}
