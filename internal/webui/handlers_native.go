package webui

import (
	"net/http"

	"github.com/backpack/backpack/internal/manage"
)

// handleNativeOptions serves what the AmneziaWG and kernel form is built from:
// the methods, and for one of them the values a blank form starts with.
func (s *server) handleNativeOptions(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"methods": manage.NativeMethods()}
	if kind := r.URL.Query().Get("kind"); kind != "" {
		out["defaults"] = manage.SuggestNative(kind, knownPublicIPv4())
	}
	writeJSON(w, out)
}

// handleNativeCreate makes the Iran side of an AmneziaWG or kernel tunnel and
// returns the setup link for the kharej. It is the same install the menu does.
func (s *server) handleNativeCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var n manage.NewNativeTunnel
	if err := decodeJSON(w, r, &n); err != nil {
		http.Error(w, "could not read the form: "+err.Error(), http.StatusBadRequest)
		return
	}
	made, err := manage.CreateNativeTunnel(n)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "name": made.Name, "active": made.Active, "link": made.Link})
}
