package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Asking for a review of a tunnel that does not exist fails the way an edit
// would, and never reaches the write.
func TestEditReviewRefusesAnUnknownTunnel(t *testing.T) {
	s := &server{}
	w := httptest.NewRecorder()
	s.handleTunnelEdit(w, httptest.NewRequest(http.MethodPost, "/api/tunnel/edit",
		strings.NewReader(`{"name":"no-such-tunnel","review":true,"serverAddr":"203.0.113.9"}`)))
	if w.Code != http.StatusBadRequest {
		t.Errorf("review of a missing tunnel = %d %s", w.Code, w.Body)
	}
}
