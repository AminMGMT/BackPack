package manage

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// A shortened gaming plan, so a test does not take thirty seconds.
func withQuickGaming(t *testing.T, n int) {
	t.Helper()
	prev := ctGamingSoak
	ctGamingSoak = ctSoakPlan{n, 5 * time.Millisecond}
	t.Cleanup(func() { ctGamingSoak = prev })
}

func startTCPEcho(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	echoes := &ctEchoes{}
	echoes.add(l)
	t.Cleanup(echoes.close)
	go ctServeTCPEcho(l, echoes)
	return l.Addr().(*net.TCPAddr).Port
}

// A gaming row over a clean path is done as soon as its echoes are: no speed
// test is queued, and the figures a game feels are on the row.
func TestAGamingProbeNeedsNoSpeedTestAndReportsWhatAGameFeels(t *testing.T) {
	withQuickGaming(t, 30)
	c := &connTestCase{kind: "reverse", tr: "tcp", entry: startTCPEcho(t), gaming: true}
	r := ctProbe(context.Background(), c, 0, nil)
	if r.Status != ctOK || r.Phase != "" {
		t.Fatalf("a clean gaming row is %q in phase %q, want ok with no speed phase", r.Status, r.Phase)
	}
	if !r.Gaming || r.Total != 30 || r.Tried != 30 || r.OK != 30 {
		t.Fatalf("row = %+v", r)
	}
	if r.LossPct != 0 {
		t.Errorf("loss = %v on a clean path", r.LossPct)
	}
	if len(c.rtts) != 30 {
		t.Errorf("%d round trips kept, want 30", len(c.rtts))
	}
}

// The ordinary test is unchanged: a clean TCP row still waits for its speed
// test, and no gaming figures appear on it.
func TestTheOrdinaryProbeStillQueuesASpeedTest(t *testing.T) {
	prev := connTestSoak
	connTestSoak = 10
	t.Cleanup(func() { connTestSoak = prev })
	c := &connTestCase{kind: "reverse", tr: "tcp", entry: startTCPEcho(t)}
	r := ctProbe(context.Background(), c, 0, nil)
	if r.Phase != "speed-queued" || r.Gaming || r.JitterMs != 0 || r.WorstMs != 0 {
		t.Fatalf("the ordinary row changed: %+v", r)
	}
	if r.Total != 10 || r.OK != 10 {
		t.Fatalf("row = %+v", r)
	}
}

func TestTheSoakPlansAreWhatTheDocsSay(t *testing.T) {
	if p := ctSteadySoak(); p.n != connTestSoak || p.every != time.Second {
		t.Errorf("the ordinary plan changed: %+v", p)
	}
	// A test that shortens the soak must still shorten the plan.
	prev := connTestSoak
	connTestSoak = 3
	defer func() { connTestSoak = prev }()
	if ctSteadySoak().n != 3 {
		t.Error("the ordinary plan does not follow connTestSoak")
	}
	if ctGamingSoak.n != 300 || ctGamingSoak.every != 100*time.Millisecond {
		t.Errorf("the gaming plan is %+v, want 300 echoes 100ms apart (ten a second for thirty seconds)", ctGamingSoak)
	}
	if (&connTestCase{}).soak() != ctSteadySoak() || (&connTestCase{gaming: true}).soak() != ctGamingSoak {
		t.Error("a case does not pick its plan by its mode")
	}
}

// Gaming rows are ranked by latency, not speed: a slower tunnel with a lower
// round trip and steadier jitter wins, and lost echoes cost.
func TestGamingRowsAreRankedByLatencyNotSpeed(t *testing.T) {
	fast := ConnTestResult{Kind: "reverse", Transport: "tcp", Status: ctOK, Gaming: true, RTTms: 80, JitterMs: 12, Mbps: 900}
	steady := ConnTestResult{Kind: "reverse", Transport: "kcp", Status: ctOK, Gaming: true, RTTms: 45, JitterMs: 3}
	lossy := ConnTestResult{Kind: "reverse", Transport: "udp", Status: ctOK, Gaming: true, RTTms: 40, JitterMs: 3, LossPct: 0.9}
	if !ctFaster(steady, fast) || ctFaster(fast, steady) {
		t.Error("the steadier, lower-latency row must rank above the higher-throughput one")
	}
	if !ctFaster(steady, lossy) {
		t.Errorf("a 0.9%% loss costs nine ms: scores %v vs %v", ctLatencyScore(steady), ctLatencyScore(lossy))
	}
	// Ordinary rows still go by speed.
	a := ConnTestResult{Status: ctOK, Mbps: 50, RTTms: 200}
	b := ConnTestResult{Status: ctOK, Mbps: 20, RTTms: 10}
	if !ctFaster(a, b) {
		t.Error("an ordinary row lost on speed to one that is slower")
	}
	got := ctByPreference([]ConnTestResult{fast, lossy, steady})
	if got[0] != 2 || got[1] != 1 || got[2] != 0 {
		t.Errorf("order = %v, want steady, lossy, fast", got)
	}
}

func TestTheGamingVerdictRecommendsTheLowestLatencyAndShowsNoSpeed(t *testing.T) {
	results := []ConnTestResult{
		{Kind: "reverse", Transport: "tcp", Status: ctOK, Gaming: true, Tried: 300, OK: 300, RTTms: 80, JitterMs: 12, WorstMs: 140},
		{Kind: "reverse", Transport: "kcp", Status: ctOK, Gaming: true, Tried: 300, OK: 300, RTTms: 45, JitterMs: 3, WorstMs: 60},
	}
	cases := []*connTestCase{{rtts: []time.Duration{80 * time.Millisecond}}, {rtts: []time.Duration{45 * time.Millisecond}}}
	best := ctComputeBest(results, cases, 0, t.TempDir())
	if best.Transport != "reverse kcp" || best.Mbps != 0 {
		t.Fatalf("recommended %q at %v Mbps, want reverse kcp with no speed", best.Transport, best.Mbps)
	}
	table := ConnTestTable(results)
	if !strings.Contains(table, "JITTER") || strings.Contains(table, "Mbps") ||
		!strings.Contains(strings.Join(strings.Fields(table), " "), "±3ms 60ms 0.0%") {
		t.Errorf("the table does not show what a game feels:\n%s", table)
	}
	if strings.Contains(ConnTestBestTable(best), "0.0 Mbps") {
		t.Errorf("the recommendation shows a speed that was never measured:\n%s", ConnTestBestTable(best))
	}
}

func TestAGamingRunIsShorterThanTheFullTest(t *testing.T) {
	if g, f := ConnTestGamingRunTime(), ConnTestRunTime(); g >= f {
		t.Errorf("gaming run %v is not shorter than the full test %v", g, f)
	}
}
