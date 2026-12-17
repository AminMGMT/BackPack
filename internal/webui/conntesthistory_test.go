package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/backpack/backpack/internal/manage"
)

// The panel shows the tests the menu saved: the same store, the same
// comparison, and a gaming test kept in a group of its own.
func TestConnectionTestPanelListsTheSavedTests(t *testing.T) {
	old := manage.ConnTestHistoryRoot
	manage.ConnTestHistoryRoot = t.TempDir()
	defer func() { manage.ConnTestHistoryRoot = old }()
	s := &server{}

	get := func() (int, struct {
		Runs    []manage.ConnTestHistoryRun   `json:"runs"`
		Compare []manage.ConnTestHistoryGroup `json:"compare"`
		Warning string                        `json:"warning"`
	}) {
		w := httptest.NewRecorder()
		s.handleConnTestHistory(w, httptest.NewRequest(http.MethodGet, "/api/conntest/history", nil))
		var out struct {
			Runs    []manage.ConnTestHistoryRun   `json:"runs"`
			Compare []manage.ConnTestHistoryGroup `json:"compare"`
			Warning string                        `json:"warning"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("not JSON: %v: %s", err, w.Body)
		}
		return w.Code, out
	}

	// Nothing saved: arrays, not null, so the panel can map over them.
	code, out := get()
	if code != http.StatusOK || out.Runs == nil || out.Compare == nil || len(out.Runs) != 0 {
		t.Fatalf("empty history = %d %+v", code, out)
	}

	row := func(g bool) []manage.ConnTestPath {
		return []manage.ConnTestPath{{Host: "192.0.2.1", Family: "IPv4", State: "done",
			Rows: []manage.ConnTestResult{{Kind: "reverse", Transport: "tcp", Status: "ok", Tried: 60, OK: 60, RTTms: 20, Gaming: g}}}}
	}
	for _, g := range []bool{false, true} {
		if err := manage.SaveConnTestHistory("iran", "turbo", row(g), true); err != nil {
			t.Fatal(err)
		}
	}
	code, out = get()
	if code != http.StatusOK || len(out.Runs) != 2 || len(out.Compare) != 2 {
		t.Fatalf("history = %d runs %d compare", len(out.Runs), len(out.Compare))
	}
	var gaming int
	for _, g := range out.Compare {
		if g.Name == "" {
			t.Errorf("a group has no name: %+v", g)
		}
		if g.Gaming {
			gaming++
		}
	}
	if gaming != 1 {
		t.Errorf("%d gaming groups, want 1", gaming)
	}

	w := httptest.NewRecorder()
	s.handleConnTestHistory(w, httptest.NewRequest(http.MethodPost, "/api/conntest/history", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d, want 405", w.Code)
	}
}
