package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/manage"
)

// A setup link pasted into the panel builds this end, as `backpack link
// apply` does; a link it cannot apply says why.
func TestThePanelAppliesASetupLink(t *testing.T) {
	prev := linkApply
	defer func() { linkApply = prev }()
	var got string
	var gotOpts manage.LinkApplyOptions
	linkApply = func(raw string, o manage.LinkApplyOptions) (manage.LinkApplied, error) {
		got = raw
		gotOpts = o
		if raw == "bad" {
			return manage.LinkApplied{}, errors.New("not a setup link")
		}
		return manage.LinkApplied{Name: "vision-kharej", Transport: "vision", Active: true}, nil
	}
	s := &server{sessions: newSessionStore()}

	w := httptest.NewRecorder()
	s.handleTunnelLinkApply(w, httptest.NewRequest(http.MethodPost, "/api/tunnel/link/apply",
		strings.NewReader(`{"link":"backpack://abc","conn":{"localAddr":"192.0.2.2","interface":"eth1"}}`)))
	var out manage.LinkApplied
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Name != "vision-kharej" || !out.Active || got != "backpack://abc" || gotOpts.LocalAddr != "192.0.2.2" || gotOpts.Interface != "eth1" {
		t.Fatalf("%d %s (applied %q)", w.Code, w.Body.String(), got)
	}

	w = httptest.NewRecorder()
	s.handleTunnelLinkApply(w, httptest.NewRequest(http.MethodPost, "/api/tunnel/link/apply", strings.NewReader(`{"link":"bad"}`)))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "not a setup link") {
		t.Fatalf("a bad link: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	s.handleTunnelLinkApply(w, httptest.NewRequest(http.MethodGet, "/api/tunnel/link/apply", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", w.Code)
	}
}
