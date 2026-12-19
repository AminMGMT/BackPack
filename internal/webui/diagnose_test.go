package webui

import (
	"strings"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/alerthist"
	"github.com/backpack/backpack/internal/diag"
)

type rec struct{ got []diag.Event }

func (r *rec) record(e diag.Event, _ time.Duration) bool { r.got = append(r.got, e); return true }

func newTest() (*diagnoser, *rec) {
	r := &rec{}
	d := newDiagnoser()
	d.record = r.record
	return d, r
}

func noResend(string) (uint64, uint64, bool) { return 0, 0, false }

func TestFirstSightIsABaselineNotAFinding(t *testing.T) {
	d, r := newTest()
	d.step(time.Now(), []diagObs{{Name: "a", State: "offline"}}, nil, nil, noResend)
	if len(r.got) != 0 {
		t.Errorf("recorded on first sight: %+v", r.got)
	}
}

func TestATunnelGoingDownAndComingBack(t *testing.T) {
	d, r := newTest()
	now := time.Now()
	d.step(now, []diagObs{{Name: "a", State: "online"}}, nil, nil, noResend)
	d.step(now.Add(time.Minute), []diagObs{{Name: "a", State: "offline", Detail: "no connection from the kharej"}}, nil, nil, noResend)
	d.step(now.Add(5*time.Minute), []diagObs{{Name: "a", State: "online"}}, nil, nil, noResend)
	if len(r.got) != 2 || r.got[0].Kind != "down" || r.got[1].Kind != "up" {
		t.Fatalf("events = %+v", r.got)
	}
	if r.got[0].Reason != "no connection from the kharej" {
		t.Errorf("reason = %q", r.got[0].Reason)
	}
	if !strings.Contains(r.got[1].Summary, "4m00s") {
		t.Errorf("recovery = %q", r.got[1].Summary)
	}
}

func TestARestartNamesTheWatchdogWhenItWasTheWatchdog(t *testing.T) {
	d, r := newTest()
	now := time.Now()
	d.step(now, []diagObs{{Name: "a", State: "online", Started: now.Add(-time.Hour)}}, nil, nil, noResend)
	alerts := []alerthist.Event{{Time: now.Add(-20 * time.Second), Message: "🔁 Watchdog restarted tunnel a"}}
	d.step(now.Add(30*time.Second), []diagObs{{Name: "a", State: "online", Started: now.Add(-10 * time.Second)}}, nil, alerts, noResend)
	if len(r.got) != 1 || r.got[0].Kind != "restart" || r.got[0].Reason != "the watchdog restarted it" {
		t.Fatalf("events = %+v", r.got)
	}
	d.step(now.Add(time.Minute), []diagObs{{Name: "a", State: "online", Started: now.Add(40 * time.Second)}}, nil, nil, noResend)
	if len(r.got) != 2 || !strings.Contains(r.got[1].Reason, "no record") {
		t.Errorf("an unexplained restart claimed a cause: %+v", r.got)
	}
}

func TestAFirewallChangeIsBlamedForATunnelThatFallsRightAfter(t *testing.T) {
	d, r := newTest()
	now := time.Now()
	obs := func(state string) []diagObs { return []diagObs{{Name: "a", State: state, Port: "443"}} }
	d.step(now, obs("online"), normaliseRules("table inet f {\n chain input {\n tcp dport 22 accept\n }\n}\n"), nil, noResend)
	d.step(now.Add(10*time.Second), obs("online"),
		normaliseRules("table inet f {\n chain input {\n tcp dport 22 accept\n tcp dport 443 drop\n }\n}\n"), nil, noResend)
	d.step(now.Add(40*time.Second), obs("offline"), normaliseRules("table inet f {\n chain input {\n tcp dport 22 accept\n tcp dport 443 drop\n }\n}\n"), nil, noResend)
	if len(r.got) != 2 || r.got[0].Kind != "firewall" || r.got[1].Kind != "down" {
		t.Fatalf("events = %+v", r.got)
	}
	if !strings.Contains(r.got[0].Summary, "443") || r.got[0].Severity != diag.Warn {
		t.Errorf("firewall finding = %+v", r.got[0])
	}
	if !strings.Contains(r.got[1].Reason, "firewall rules changed") {
		t.Errorf("the fall was not linked to the change: %q", r.got[1].Reason)
	}
}

func TestTrafficCountersAreNotAFirewallChange(t *testing.T) {
	a := normaliseRules("-A INPUT -p tcp --dport 443 -j ACCEPT\n:INPUT ACCEPT [10:200]\n")
	b := normaliseRules("-A INPUT -p tcp --dport 443 -j ACCEPT\n:INPUT ACCEPT [99:5000]\n")
	if len(a) != len(b) {
		t.Fatal("size differs")
	}
	for k := range a {
		if !b[k] {
			t.Errorf("%q changed with the counters", k)
		}
	}
	n := normaliseRules("tcp dport 443 counter packets 5 bytes 300 accept\n")
	if !n["tcp dport 443 accept"] {
		t.Errorf("nft counters were kept: %v", n)
	}
}

func TestHeavyResendingIsAFindingOnlyWithEnoughTraffic(t *testing.T) {
	d, r := newTest()
	now := time.Now()
	sent, again := uint64(0), uint64(0)
	feed := func(string) (uint64, uint64, bool) { return sent, again, true }
	obs := []diagObs{{Name: "a", State: "online"}}
	d.step(now, obs, nil, nil, feed)
	sent, again = 500, 100 // a lot of resending, but too little traffic to mean it
	d.step(now.Add(time.Minute), obs, nil, nil, feed)
	if len(r.got) != 0 {
		t.Fatalf("a thin sample was reported: %+v", r.got)
	}
	sent, again = 5000, 400 // 8% of 5000
	d.step(now.Add(2*time.Minute), obs, nil, nil, feed)
	if len(r.got) != 1 || r.got[0].Kind != "resend" {
		t.Fatalf("events = %+v", r.got)
	}
	sent, again = 9000, 420 // the window now holds mostly clean traffic
	d.step(now.Add(9*time.Minute), obs, nil, nil, feed)
	if len(r.got) != 1 {
		t.Errorf("a recovered tunnel was reported again: %+v", r.got)
	}
}

func TestRulesAreClassifiedByWhatTheyDo(t *testing.T) {
	sum, _ := classifyRules([]string{"-A INPUT -p tcp --dport 8443 -j DROP"}, nil, []string{"8443"})
	if !strings.Contains(sum, "drop rule on tunnel port 8443") {
		t.Errorf("drop on a tunnel port = %q", sum)
	}
	sum, _ = classifyRules([]string{"-A INPUT -m hashlimit --hashlimit-above 10/s -j DROP"}, nil, []string{"8443"})
	if !strings.Contains(sum, "drop") {
		t.Errorf("an unrelated drop = %q", sum)
	}
	sum, _ = classifyRules([]string{"-A INPUT -p tcp --dport 80 -j ACCEPT"}, nil, []string{"8443"})
	if strings.Contains(sum, "8443") {
		t.Errorf("an accept on another port was tied to the tunnel: %q", sum)
	}
}
