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

// handleAssistant describes what an AI assistant can be given: the tools
// `backpack --mcp` offers, taken from the same list that serves them.
func (s *server) handleAssistant(w http.ResponseWriter, r *http.Request) {
	type tool struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	var tools []tool
	for _, t := range mcpTools(true) {
		tools = append(tools, tool{t.Name, t.Description})
	}
	writeJSON(w, map[string]any{"tools": tools, "command": "backpack --mcp"})
}
