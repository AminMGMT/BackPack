package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/manage"
)

func clientTunnel(name, addr string) manage.Tunnel {
	return manage.Tunnel{Name: name, Role: "client", Addr: addr}
}

func waitDone(t *testing.T, p *pingAllRunner) pingAllView {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if v := p.view(); v.Done {
			return v
		}
	}
	t.Fatal("the measurement never finished")
	return pingAllView{}
}

// Each tunnel gets the line it earned: a reply, a reply with loss, none, and a
// server with no peer is "not connected" rather than "down".
func TestPingAllReportsEachTunnelItsOwnState(t *testing.T) {
	var p pingAllRunner
	probe := func(target string) manage.PathQuality {
		switch target {
		case "10.0.0.1:443":
			return manage.PathQuality{Target: target, Sent: 4, Received: 4, Avg: 40 * time.Millisecond}
		case "10.0.0.2:443":
			return manage.PathQuality{Target: target, Sent: 4, Received: 3, Avg: 90 * time.Millisecond}
		}
		return manage.PathQuality{Target: target, Sent: 4}
	}
	if !p.start([]manage.Tunnel{
		clientTunnel("a", "10.0.0.1:443"), clientTunnel("b", "10.0.0.2:443"), clientTunnel("c", "10.0.0.3:443"),
		{Name: "srv", Role: "server", Addr: "0.0.0.0:443"},
	}, probe) {
		t.Fatal("could not start")
	}
	v := waitDone(t, &p)
	want := map[string]string{"a": "good", "b": "lossy", "c": "silent", "srv": "none"}
	if len(v.Rows) != 4 {
		t.Fatalf("rows = %+v", v.Rows)
	}
	for _, r := range v.Rows {
		if r.Result != want[r.Name] {
			t.Errorf("%s = %q, want %q", r.Name, r.Result, want[r.Name])
		}
	}
	if v.Rows[0].MS != 40 {
		t.Errorf("a's latency = %d ms", v.Rows[0].MS)
	}
}

// Two tunnels to one server are measured once, and a second measurement does
// not start while the first is running.
func TestPingAllMeasuresASharedServerOnceAndRunsOneAtATime(t *testing.T) {
	var p pingAllRunner
	release := make(chan struct{})
	calls := make(chan string, 8)
	probe := func(target string) manage.PathQuality {
		calls <- target
		<-release
		return manage.PathQuality{Target: target, Sent: 4, Received: 4, Avg: time.Millisecond}
	}
	p.start([]manage.Tunnel{clientTunnel("a", "10.0.0.1:443"), clientTunnel("b", "10.0.0.1:443")}, probe)
	<-calls
	if p.start(nil, probe) {
		t.Error("a second measurement started while one was running")
	}
	if !p.view().Busy {
		t.Error("not busy while running")
	}
	close(release)
	waitDone(t, &p)
	if len(calls) != 0 {
		t.Errorf("the shared server was probed %d extra times", len(calls))
	}
}

func TestPingAllEndpointAnswersIdleThenRefusesTheWrongMethod(t *testing.T) {
	s := &server{}
	w := httptest.NewRecorder()
	s.handlePingAll(w, httptest.NewRequest(http.MethodGet, "/api/pingall", nil))
	var v pingAllView
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Busy || v.Done {
		t.Fatalf("GET = %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	s.handlePingAll(w, httptest.NewRequest(http.MethodPost, "/api/pingall", strings.NewReader("action=nope")))
	if w.Code != http.StatusBadRequest {
		t.Errorf("an unknown action = %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handlePingAll(w, httptest.NewRequest(http.MethodDelete, "/api/pingall", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE = %d", w.Code)
	}
}
