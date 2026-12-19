package webui

import (
	"net/http"
	"strconv"
	"time"

	"github.com/backpack/backpack/internal/diag"
)

// handleDiagnosis returns the recorded findings, newest first. ?limit= bounds
// them (default 100), ?tunnel= narrows to one tunnel, ?hours= to a recent span.
func (s *server) handleDiagnosis(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var since time.Time
	if h, _ := strconv.Atoi(r.URL.Query().Get("hours")); h > 0 {
		since = time.Now().Add(-time.Duration(h) * time.Hour)
	}
	events := diag.Recent(limit, r.URL.Query().Get("tunnel"), since)
	if events == nil {
		events = []diag.Event{}
	}
	writeJSON(w, map[string]any{"events": events, "firewall": readFirewall() != nil})
}

// handleDiagnosisClear forgets every finding.
func (s *server) handleDiagnosisClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := diag.Clear(); err != nil {
		http.Error(w, "could not clear: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}
