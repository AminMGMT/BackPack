package manage

import (
	"strings"
	"testing"
	"time"
)

func TestPingAllTableGivesEachTunnelItsLine(t *testing.T) {
	rows := []PingRow{
		{Name: "one", Target: "10.0.0.1:443", Quality: PathQuality{Sent: 4, Received: 4, Avg: 40 * time.Millisecond}},
		{Name: "second", Target: "10.0.0.2:443", Quality: PathQuality{Sent: 4}},
		{Name: "srv"},
	}
	out := PingAllTable(rows)
	for _, want := range []string{"one     40 ms · loss 0%", "second  no reply (10.0.0.2:443)", "srv     not connected"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if PingAllTable(nil) != "No tunnels configured.\n" {
		t.Error("an empty list is not said")
	}
}
