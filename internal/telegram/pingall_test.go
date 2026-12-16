package telegram

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/manage"
)

func TestPingAllListsEveryTunnelAndProbesEachTargetOnce(t *testing.T) {
	tunnels := []manage.Tunnel{
		{Name: "de1", Role: "client", Addr: "203.0.113.5:8443"},
		{Name: "de2", Role: "client", Addr: "203.0.113.5:8443"}, // same far end as de1
		{Name: "nl1", Role: "client", Addr: "198.51.100.9:8443"},
		{Name: "fr1", Role: "client", Addr: "192.0.2.7:8443"},
		{Name: "idle", Role: "server"}, // no peer connected: nothing to measure
	}
	var calls atomic.Int32
	probe := func(target string) manage.PathQuality {
		calls.Add(1)
		switch target {
		case "203.0.113.5:8443":
			return manage.PathQuality{Sent: 4, Received: 4, Avg: 42 * time.Millisecond}
		case "198.51.100.9:8443":
			return manage.PathQuality{Sent: 4, Received: 3, Avg: 90 * time.Millisecond}
		}
		return manage.PathQuality{Sent: 4}
	}

	r := pingAllResult(LangEN, tunnels, probe)

	if got := calls.Load(); got != 3 {
		t.Errorf("probed %d times, want 3 (one per distinct reachable target)", got)
	}
	for _, want := range []string{
		"🟢 de1 — 42 ms", "🟢 de2 — 42 ms", // shared target, same numbers
		"🟡 nl1 — 90 ms", // a lossy path is not drawn as healthy
		"🔴 fr1",          // nothing came back
		"⚪ idle",          // not connected, never dialled
	} {
		if !strings.Contains(r.text, want) {
			t.Errorf("missing %q in:\n%s", want, r.text)
		}
	}
	if !r.edit {
		t.Error("the result must edit the placeholder message")
	}
}

func TestPingAllCapsALongList(t *testing.T) {
	var tunnels []manage.Tunnel
	for i := 0; i < pingAllLimit+5; i++ {
		tunnels = append(tunnels, manage.Tunnel{Name: "t" + strings.Repeat("x", i%3), Role: "server"})
	}
	r := pingAllResult(LangEN, tunnels, func(string) manage.PathQuality { return manage.PathQuality{} })
	if !strings.Contains(r.text, "+5 more") {
		t.Errorf("the overflow is not reported:\n%s", r.text)
	}
	if len(r.text) > 4000 {
		t.Errorf("message is %d characters; Telegram refuses past 4096", len(r.text))
	}
}

func TestPingAllIsReachedFromTheTunnelList(t *testing.T) {
	r := tunnelRoute(LangEN, "all:ping")
	if !strings.Contains(r.text, "Ping all") || !strings.Contains(r.text, "Measuring") {
		t.Errorf("t:all:ping did not draw the placeholder: %q", r.text)
	}
	if r.after == nil {
		t.Error("the measurement must run after the placeholder is shown")
	}
}
