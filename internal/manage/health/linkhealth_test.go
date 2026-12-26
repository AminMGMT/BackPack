package health

import (
	"testing"

	"github.com/backpack/backpack/internal/manage/core"
)

func TestALinkTunnelIsJudgedByItsEngine(t *testing.T) {
	for _, tr := range []string{"awg", "kernel/ipip", "kernel/fou-gre", "l3/xdi"} {
		if !engineJudged(core.Tunnel{Transport: tr}) {
			t.Errorf("%s is left to the socket table", tr)
		}
	}
	if engineJudged(core.Tunnel{Transport: "tcp"}) {
		t.Error("tcp has a socket the table can see")
	}
	if got := directStateDetail(core.Tunnel{Transport: "awg", Role: "client"}, false, true); got != "running, but the Iran server has not connected yet" {
		t.Errorf("an AmneziaWG kharej says %q", got)
	}
}
