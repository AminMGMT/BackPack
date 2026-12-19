package webui

import (
	"strings"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/diag"
)

func sampleReport(mask bool) string {
	j, l := 3.2, 0.5
	tunnels := []TunnelInfo{{
		Name: "my-secret-tunnel", Direction: "reverse", Carrier: "tcpmux", State: "online", Ping: 42,
		JitterMs: &j, LossPct: &l, Resent: &Resent{Percent: 1.25, Bytes: 4096},
		IranIP: "185.10.20.30", KharejIP: "95.216.1.2", PeerISP: "Hetzner", PeerLocation: "Falkenstein, Germany",
	}}
	events := []diag.Event{{
		Time: time.Date(2026, 12, 19, 14, 2, 11, 0, time.UTC), Tunnel: "my-secret-tunnel", Kind: "down",
		Summary: "my-secret-tunnel went offline", Reason: "no connection from 95.216.1.2", Evidence: []string{"state: online → offline"},
	}}
	return buildReport(time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC), tunnels, events, pathView{Phase: "idle"}, mask)
}

func TestTheReportSaysWhatIsRunningAndWhatWentWrong(t *testing.T) {
	r := sampleReport(false)
	for _, want := range []string{"my-secret-tunnel", "ping 42 ms", "jitter 3.2 ms", "resent 1.25% (4096 bytes)",
		"Iran 185.10.20.30 · Kharej 95.216.1.2", "Hetzner", "went offline", "none taken since the panel started"} {
		if !strings.Contains(r, want) {
			t.Errorf("report lacks %q:\n%s", want, r)
		}
	}
}

func TestAMaskedReportHidesNamesAndHostsButKeepsTheNetwork(t *testing.T) {
	r := sampleReport(true)
	for _, leak := range []string{"my-secret-tunnel", "185.10.20.30", "95.216.1.2"} {
		if strings.Contains(r, leak) {
			t.Errorf("masked report leaks %q:\n%s", leak, r)
		}
	}
	for _, keep := range []string{"tunnel-1", "185.10.x.x", "95.216.x.x", "Hetzner"} {
		if !strings.Contains(r, keep) {
			t.Errorf("masked report lost %q:\n%s", keep, r)
		}
	}
}
