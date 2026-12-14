package manage

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/manage/backup"
	"github.com/backpack/backpack/internal/updatehealth"
)

func TestUpdateHealthRequiresTheNamedTunnelsLocalForwardedEntry(t *testing.T) {
	check := updatehealth.Check{Tunnel: "edge", URL: "http://127.0.0.1:18080/health", ExpectedBody: "ok"}
	for _, test := range []struct {
		name, transport, role, mapping string
		want                           bool
	}{
		{"reverse", "tcp", "server", "18080=8080", true},
		{"raw-udp-has-no-tcp-entry", "udp", "server", "18080=8080", false},
		{"kcp-has-stream-entry", "kcp", "server", "18080=8080", true},
		{"reverse-client", "tcp", "client", "18080=8080", false},
		{"direct-edge", "direct/tcp", "iran", "127.0.0.1:18080=8080", true},
		{"direct-origin", "direct/tcp", "kharej", "18080=8080", false},
		{"l3-dial", "l3/udp", "iran", "18080=8080", true},
		{"l3-listen", "l3/quic", "kharej", "18080=8080", true},
		{"wrong-port", "tcp", "server", "18081=8080", false},
		{"non-loopback-bind", "tcp", "server", "192.0.2.1:18080=8080", false},
		{"different-loopback", "tcp", "server", "127.0.0.2:18080=8080", false},
		{"range", "tcp", "server", "18079-18081=8080-8082", true},
		{"invalid-mapping", "tcp", "server", "not-a-port", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			tunnel := Tunnel{Name: "edge", Transport: test.transport, Role: test.role, Ports: []string{test.mapping}}
			err := validateUpdateHealthRoutes(updatehealth.Policy{Checks: []updatehealth.Check{check}}, []Tunnel{tunnel})
			if (err == nil) != test.want {
				t.Fatalf("validation = %v, want accepted=%v", err, test.want)
			}
		})
	}
	if validateUpdateHealthRoutes(updatehealth.Policy{Checks: []updatehealth.Check{check}}, nil) == nil {
		t.Fatal("a stale policy naming a removed tunnel was accepted")
	}
}

func TestUpdateHealthServiceFailureAndRollbackFailureRemainVisible(t *testing.T) {
	sentinel := errors.New("restore disk failure")
	called := false
	err := finishUpdateHealthWith(backup.Snapshot{Dir: "/test/snapshot"}, updatehealth.Policy{}, nil, func(string) {}, updateHealthOps{
		services: func([]string) []string { return []string{"monitor"} },
		restore: func(backup.Snapshot, func(string)) error {
			called = true
			return sentinel
		},
	})
	if !called || !errors.Is(err, sentinel) || !strings.Contains(err.Error(), "/test/snapshot") || !strings.Contains(err.Error(), "monitor") {
		t.Fatalf("rollback failure hidden: %v", err)
	}
}

func TestUpdateHealthBaselineFailureStopsInstallationAndUnconfiguredTrafficIsNotClaimed(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "existing backend fault") }))
	defer s.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	tunnels := []Tunnel{{Name: "edge", Transport: "tcp", Role: "server", Ports: []string{port + "=8080"}}}
	policy := updatehealth.Policy{Checks: []updatehealth.Check{{Tunnel: "edge", URL: s.URL, ExpectedBody: "healthy"}}}
	var logs []string
	logf := func(s string) { logs = append(logs, s) }
	if _, err := prepareUpdateHealthWith(policy, tunnels, logf); err == nil || !strings.Contains(err.Error(), "update not installed") {
		t.Fatalf("pre-existing outage was not rejected before installation: %v", err)
	}
	logs = nil
	if _, err := prepareUpdateHealthWith(updatehealth.Policy{}, tunnels, logf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "no payload check configured") {
		t.Fatal("unconfigured tunnel was not identified as unverified")
	}
}
