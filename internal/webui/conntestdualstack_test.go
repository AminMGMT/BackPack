package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/manage"
)

func TestConnectionTestPanelAdvertisesAddressCandidatesWithoutStartingATest(t *testing.T) {
	s := &server{}
	w := httptest.NewRecorder()
	s.handleConnTest(w, httptest.NewRequest(http.MethodGet, "/api/conntest", nil))
	var v conntestView
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.State != ctIdle || v.Addresses == nil {
		t.Fatalf("bad discovery response: %d %s", w.Code, w.Body)
	}
	if s.conntest.busy() {
		t.Fatal("reading address candidates started a test")
	}
}

func TestConnectionTestPanelRejectsWrongFamiliesBeforePreparingTunnels(t *testing.T) {
	for _, fields := range []url.Values{
		{"action": {"start"}, "path": {"both"}, "ipv4": {"127.0.0.1"}},
		{"action": {"start"}, "path": {"ipv6"}, "ipv6": {"127.0.0.1"}},
		{"action": {"start"}, "path": {"ipv4"}, "ipv4": {"::1"}},
		{"action": {"start"}, "path": {"wrong"}},
	} {
		s := &server{}
		r := httptest.NewRequest(http.MethodPost, "/api/conntest", strings.NewReader(fields.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		s.handleConnTest(w, r)
		if w.Code != http.StatusBadRequest || s.conntest.busy() {
			t.Fatalf("invalid request %v: %d %s", fields, w.Code, w.Body)
		}
	}
}

func TestConnectionTestSnapshotsOwnTheirPerPathRows(t *testing.T) {
	c := &conntestRunner{v: conntestView{Paths: []conntestPath{{Host: "::1", Rows: []conntestRow{{Status: "testing"}}}}}}
	v := c.view()
	v.Paths[0].Rows[0].Status = "changed"
	v.Paths[0].Host = "changed"
	if got := c.view().Paths[0]; got.Host != "::1" || got.Rows[0].Status != "testing" {
		t.Fatalf("snapshot modified a live path: %+v", got)
	}
}

// The page does not carry its own list of transports: the form is built from
// what the panel serves, so a transport added to the test appears in it.
func TestConnectionTestPanelServesTheTransportsATestCanBeLimitedTo(t *testing.T) {
	s := &server{}
	w := httptest.NewRecorder()
	s.handleConnTest(w, httptest.NewRequest(http.MethodGet, "/api/conntest", nil))
	var v conntestView
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	have := map[string]string{}
	for _, c := range v.Transports {
		have[c.ID] = c.Name
	}
	for _, want := range []string{"reverse/tcp", "reverse/wsmux", "reverse/kcp"} {
		if have[want] == "" {
			t.Errorf("%s is not offered, or has no name: %v", want, have)
		}
	}
}

// A name that is not a transport is refused before any tunnel is prepared, with
// the choices in the answer, instead of starting a test of nothing.
func TestConnectionTestPanelRefusesAnUnknownTransport(t *testing.T) {
	s := &server{}
	form := url.Values{"action": {"start"}, "path": {"manual"}, "host": {"127.0.0.1"}, "only": {"tcp,quicc"}}
	r := httptest.NewRequest(http.MethodPost, "/api/conntest", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.handleConnTest(w, r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "quicc") || s.conntest.busy() {
		t.Fatalf("an unknown transport was not refused: %d %s", w.Code, w.Body)
	}
}

// A gaming row's figures reach the page, which draws them in place of a speed.
func TestConnectionTestRowCarriesWhatAGamingRowIsJudgedOn(t *testing.T) {
	row := rowOf(manage.ConnTestResult{Kind: "reverse", Transport: "kcp", Status: "ok", Gaming: true, JitterMs: 3, WorstMs: 60, LossPct: 0.3})
	b, _ := json.Marshal(row)
	for _, want := range []string{`"gaming":true`, `"jitterMs":3`, `"worstMs":60`, `"lossPct":0.3`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("row %s lacks %s", b, want)
		}
	}
	plain, _ := json.Marshal(rowOf(manage.ConnTestResult{Kind: "reverse", Transport: "tcp", Status: "ok"}))
	if strings.Contains(string(plain), "gaming") || strings.Contains(string(plain), "jitter") {
		t.Errorf("an ordinary row carries gaming fields: %s", plain)
	}
}

func TestConnectionTestPanelRefusesAnUnknownMode(t *testing.T) {
	s := &server{}
	form := url.Values{"action": {"start"}, "path": {"manual"}, "host": {"127.0.0.1"}, "mode": {"turbo"}}
	r := httptest.NewRequest(http.MethodPost, "/api/conntest", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.handleConnTest(w, r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "full or gaming") || s.conntest.busy() {
		t.Fatalf("an unknown mode was not refused: %d %s", w.Code, w.Body)
	}
}
