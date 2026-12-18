package webui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The endpoint refuses what it does not know before it touches the host, and
// answers a request it cannot carry out with the reason rather than a success.
func TestTuneEndpointRefusesWhatItDoesNotKnow(t *testing.T) {
	s := &server{}
	post := func(method, action string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		body := url.Values{"action": {action}}.Encode()
		r := httptest.NewRequest(method, "/api/manage/tune", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		s.handleTune(w, r)
		return w
	}
	if w := post(http.MethodGet, "optimize"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", w.Code)
	}
	if w := post(http.MethodPost, "reboot"); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown action = %d", w.Code)
	}
}
