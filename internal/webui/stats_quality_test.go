package webui

import "testing"

func TestQualityNeedsEnoughAnswers(t *testing.T) {
	if _, _, ok := qualityOf([]int{10, 11, 10}); ok {
		t.Error("three answers were enough to call a loss rate")
	}
}

func TestQualityReadsJitterAndLoss(t *testing.T) {
	// 10→20 is 10, 20→10 is 10, 10→10 is 0 and the failed one breaks the run.
	j, l, ok := qualityOf([]int{10, 20, 10, 10, -1, 30, 30, 30})
	if !ok {
		t.Fatal("eight answers were not enough")
	}
	if want := (10.0 + 10 + 0 + 0 + 0) / 5; j != want {
		t.Errorf("jitter = %v, want %v", j, want)
	}
	if l != 12.5 {
		t.Errorf("loss = %v, want 12.5", l)
	}
	if j, l, ok := qualityOf([]int{-1, -1, -1, -1, -1, -1}); !ok || j != 0 || l != 100 {
		t.Errorf("all failed = %v %v %v", j, l, ok)
	}
}

func TestProbeHistoryIsKeptPerTarget(t *testing.T) {
	probeMu.Lock()
	delete(probes, "q-test")
	probeMu.Unlock()
	n := 0
	for i := 0; i < 8; i++ {
		// Each call is the first for its key only once; later ones are cached,
		// so feed the history the way a renewal does.
		cachedProbe("q-test", func() int { n++; return 5 })
		probeMu.Lock()
		probes["q-test"].note(5)
		probeMu.Unlock()
	}
	if _, loss, ok := probeQuality("q-test"); !ok || loss != 0 {
		t.Errorf("quality = %v %v", loss, ok)
	}
	if _, _, ok := probeQuality("never-probed"); ok {
		t.Error("a target nobody probed has a quality")
	}
}

func TestKernelRTTVariationIsRead(t *testing.T) {
	if v := parseRTTVar("\t cubic wscale:7,7 rto:204 rtt:12.5/3.25 ato:40"); v != 3.25 {
		t.Errorf("rttvar = %v", v)
	}
	if parseRTTVar("no rtt here") != -1 {
		t.Error("absent rttvar was not -1")
	}
}

func TestLeaveAddrIgnoresWhatIsNotAnAddress(t *testing.T) {
	for _, s := range []string{"", "0.0.0.0", "example.invalid"} {
		if got := leaveAddrFor(s); got != "" {
			t.Errorf("leaveAddrFor(%q) = %q", s, got)
		}
	}
	if leaveAddrFor("127.0.0.1") == "" {
		t.Error("loopback has a route")
	}
}
