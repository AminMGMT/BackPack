package webui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/manage"
)

const ssSample = `ESTAB 0 0 10.0.0.1:443 95.1.2.3:50000
	 cubic wscale:7,7 rto:204 rtt:12.5/3.25 bytes_sent:1000000 bytes_retrans:20000 segs_out:1000 retrans:0/20
ESTAB 0 0 10.0.0.1:443 95.1.2.3:50001
	 cubic rtt:9/1 segs_out:500 retrans:1/5
`

func TestSocketCountersAreRead(t *testing.T) {
	socks := parseSockets(ssSample)
	if len(socks) != 2 {
		t.Fatalf("sockets = %d: %v", len(socks), socks)
	}
	a := socks["10.0.0.1:443>95.1.2.3:50000"]
	if a.SegsOut != 1000 || a.Retrans != 20 || a.BytesSent != 1000000 || a.BytesRetrans != 20000 || !a.HasBytes {
		t.Errorf("first socket = %+v", a)
	}
	b := socks["10.0.0.1:443>95.1.2.3:50001"]
	if b.SegsOut != 500 || b.Retrans != 5 || b.HasBytes {
		t.Errorf("an older kernel's socket = %+v", b)
	}
}

func TestResendsAreAddedUpAcrossSockets(t *testing.T) {
	tr := newRetransTracker("")
	now := time.Now()
	tr.note("t", map[string]sockCounters{"a": {SegsOut: 1000, Retrans: 10}}, now)
	// The same socket grew, and a second one opened.
	tr.note("t", map[string]sockCounters{"a": {SegsOut: 1500, Retrans: 15}, "b": {SegsOut: 100, Retrans: 1}}, now)
	// The first closed; what it had was already counted.
	tr.note("t", map[string]sockCounters{"b": {SegsOut: 300, Retrans: 3}}, now)
	got, _ := tr.get("t")
	if got.SegsOut != 1800 || got.Retrans != 18 {
		t.Errorf("total = %+v, want 1800 sent and 18 resent", got)
	}
	if got.ByteCounts {
		t.Error("a total with no byte counters claims to have them")
	}
	if p := got.Percent(); p != 1 {
		t.Errorf("percent = %v", p)
	}
}

func TestACounterThatFallsMeansANewSocket(t *testing.T) {
	if delta(5, 100) != 5 || delta(105, 100) != 5 {
		t.Error("delta")
	}
}

func TestResendTotalsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "retrans.json")
	tr := newRetransTracker(path)
	tr.note("t", map[string]sockCounters{"a": {SegsOut: 4000, Retrans: 40, BytesRetrans: 9000, HasBytes: true}}, time.Now())
	tr.flush(time.Now(), true)
	again := newRetransTracker(path)
	got, ok := again.get("t")
	if !ok || got.Retrans != 40 || got.BytesRetrans != 9000 || !got.ByteCounts {
		t.Errorf("reloaded = %+v %v", got, ok)
	}
	again.forget(map[string]bool{})
	if _, ok := again.get("t"); ok {
		t.Error("a deleted tunnel kept its total")
	}
}

func TestSamplingReadsEachTunnel(t *testing.T) {
	tr := newRetransTracker("")
	list := func() []manage.Tunnel { return []manage.Tunnel{{Name: "x"}, {Name: "udp"}} }
	read := func(tn manage.Tunnel) (map[string]sockCounters, bool) {
		if tn.Name == "udp" {
			return nil, false
		}
		return map[string]sockCounters{"a": {SegsOut: 10, Retrans: 1}}, true
	}
	sampleRetrans(tr, list, read)
	if got, ok := tr.get("x"); !ok || got.SegsOut != 10 {
		t.Errorf("x = %+v %v", got, ok)
	}
	if _, ok := tr.get("udp"); ok {
		t.Error("a tunnel with no TCP socket got a total")
	}
}
