package pathdiag

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fake struct {
	dial   func(addr string) error
	pingOK int
	dns    func(server, name string) ([]string, error)
}

func (f fake) probes() Probes {
	return Probes{
		Dial: func(_ context.Context, addr string, _ time.Duration) (time.Duration, error) {
			return 20 * time.Millisecond, f.dial(addr)
		},
		Ping: func(context.Context, string, int) (PingResult, error) {
			return PingResult{Sent: 10, Received: f.pingOK, AvgMs: 40, JitMs: 2}, nil
		},
		PingDF: func(_ context.Context, _ string, size int) bool { return size <= 1472 },
		Resolve: func(_ context.Context, server, name string) ([]string, error) {
			if f.dns != nil {
				return f.dns(server, name)
			}
			return []string{"142.250.1.1"}, nil
		},
		Sleep: func(time.Duration) {},
	}
}

func findingTitles(r Report) string {
	var t []string
	for _, f := range r.Findings {
		t = append(t, f.Title)
	}
	return strings.Join(t, " | ")
}

func timeout() error { return &net.OpError{Err: timeoutErr{}} }

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestAHealthyPathShowsNoInterference(t *testing.T) {
	r := Run(context.Background(), "203.0.113.5", "443", fake{dial: func(string) error { return nil }, pingOK: 10}.probes(), nil)
	if !strings.Contains(findingTitles(r), "Nothing here looks like interference") {
		t.Errorf("findings = %s", findingTitles(r))
	}
}

func TestOnlyTheTunnelPortSilentIsAPortDrop(t *testing.T) {
	f := fake{pingOK: 10, dial: func(addr string) error {
		if strings.HasSuffix(addr, ":8443") {
			return timeout()
		}
		return nil
	}}
	r := Run(context.Background(), "203.0.113.5", "8443", f.probes(), nil)
	if !strings.Contains(findingTitles(r), "Only the tunnel's port is silent") {
		t.Errorf("findings = %s", findingTitles(r))
	}
}

func TestSilenceEverywhereIsABlackhole(t *testing.T) {
	f := fake{pingOK: 0, dial: func(string) error { return timeout() }}
	r := Run(context.Background(), "203.0.113.5", "443", f.probes(), nil)
	if !strings.Contains(findingTitles(r), "blackholed") {
		t.Errorf("findings = %s", findingTitles(r))
	}
}

func TestARefusalIsNamedAsOneNotAsSilence(t *testing.T) {
	f := fake{pingOK: 10, dial: func(addr string) error {
		if strings.HasSuffix(addr, ":443") {
			return &net.OpError{Err: syscall.ECONNREFUSED}
		}
		return nil
	}}
	r := Run(context.Background(), "203.0.113.5", "443", f.probes(), nil)
	if !strings.Contains(findingTitles(r), "refusal") {
		t.Errorf("findings = %s", findingTitles(r))
	}
}

func TestSomeConnectionsFailingIsIntermittent(t *testing.T) {
	n := 0
	f := fake{pingOK: 10, dial: func(addr string) error {
		if strings.HasSuffix(addr, ":443") {
			n++
			if n%2 == 0 {
				return timeout()
			}
		}
		return nil
	}}
	r := Run(context.Background(), "203.0.113.5", "443", f.probes(), nil)
	if !strings.Contains(findingTitles(r), "only some of the time") {
		t.Errorf("findings = %s", findingTitles(r))
	}
}

func TestDroppedPingWithWorkingTCPIsNotAFault(t *testing.T) {
	f := fake{pingOK: 0, dial: func(string) error { return nil }}
	r := Run(context.Background(), "203.0.113.5", "443", f.probes(), nil)
	if !strings.Contains(findingTitles(r), "ICMP is dropped or limited") {
		t.Errorf("findings = %s", findingTitles(r))
	}
}

func TestDNSAnswersInPrivateSpaceAreTampering(t *testing.T) {
	f := fake{pingOK: 10, dial: func(string) error { return nil }, dns: func(server, name string) ([]string, error) {
		if server == "" {
			return []string{"10.10.34.34"}, nil
		}
		return []string{"142.250.1.1"}, nil
	}}
	r := Run(context.Background(), "203.0.113.5", "443", f.probes(), nil)
	if !strings.Contains(findingTitles(r), "DNS is being rewritten") {
		t.Errorf("findings = %s", findingTitles(r))
	}
	f.dns = func(server, name string) ([]string, error) {
		if server == "" {
			return nil, errors.New("servfail")
		}
		return []string{"142.250.1.1"}, nil
	}
	if r := Run(context.Background(), "203.0.113.5", "443", f.probes(), nil); !strings.Contains(findingTitles(r), "DNS") {
		t.Errorf("a failing resolver was not noticed: %s", findingTitles(r))
	}
}

// Found running the panel on a machine without DNS: every name read "no
// resolver answered" and the verdict still said that names resolve.
func TestNoResolverAnsweringIsNotAHealthyDNS(t *testing.T) {
	f := fake{pingOK: 10, dial: func(string) error { return nil }, dns: func(string, string) ([]string, error) {
		return nil, errors.New("timeout")
	}}
	r := Run(context.Background(), "203.0.113.5", "443", f.probes(), nil)
	if got := findingTitles(r); !strings.Contains(got, "Names do not resolve") || strings.Contains(got, "Nothing here") {
		t.Errorf("findings = %s", got)
	}
}

func TestReportMasksHostAddressesButKeepsTheNetwork(t *testing.T) {
	if got := Mask("far end 95.216.4.7 and 2a01:4f8:1c1e::1"); got != "far end 95.216.x.x and 2a01:4f8::x" {
		t.Errorf("mask = %q", got)
	}
	r := Run(context.Background(), "95.216.4.7", "443", fake{dial: func(string) error { return nil }, pingOK: 10}.probes(), nil)
	plain, masked := r.Text(false, "Hetzner", "DE"), r.Text(true, "Hetzner", "DE")
	if !strings.Contains(plain, "95.216.4.7") || strings.Contains(masked, "95.216.4.7") || !strings.Contains(masked, "95.216.x.x") {
		t.Errorf("masking failed:\n%s", masked)
	}
	if !strings.Contains(masked, "Hetzner") {
		t.Error("the ISP was lost")
	}
}

func TestPingSummaryIsParsed(t *testing.T) {
	out := "10 packets transmitted, 8 received, 20% packet loss, time 2700ms\nrtt min/avg/max/mdev = 30.1/41.2/80.3/5.5 ms\n"
	r, err := parsePing(out)
	if err != nil || r.Sent != 10 || r.Received != 8 || r.AvgMs != 41.2 || r.JitMs != 5.5 {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := parsePing("ping: unknown host"); err == nil {
		t.Error("garbage parsed")
	}
}
