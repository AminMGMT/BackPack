package webui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The sign-in page reaches the holiday files without a login, and nothing else.
func TestSeasonFilesAreTheOnlyOnesServed(t *testing.T) {
	get := func(path string) int {
		w := httptest.NewRecorder()
		handleSeason(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code
	}
	for name := range seasonFiles {
		if code := get("/season/" + name); code != http.StatusOK {
			t.Errorf("/season/%s: %d, want 200", name, code)
		}
	}
	for _, name := range []string{"js/api.js", "js/main.js", "index.html", "", "js/ui/../api.js"} {
		if code := get("/season/" + name); code != http.StatusNotFound {
			t.Errorf("/season/%s: %d, want 404", name, code)
		}
	}
}

// Opening the panel again must never show what the browser kept from before: a
// page is not stored at all, and a file that names its own rule keeps it.
func TestPagesAreNotKeptAndFilesAreAskedForAgain(t *testing.T) {
	served := func(h http.HandlerFunc, path string) string {
		w := httptest.NewRecorder()
		withPanelSecurity(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Header().Get("Cache-Control")
	}
	page := func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<!doctype html>")) }
	for _, path := range []string{"/", "/login"} {
		if got := served(page, path); got != "no-store" {
			t.Errorf("%s: Cache-Control %q, want no-store", path, got)
		}
	}
	for name := range seasonFiles {
		if got := served(handleSeason, "/season/"+name); got != "no-cache" {
			t.Errorf("/season/%s: Cache-Control %q, want no-cache", name, got)
		}
		if got := served(servePanelAsset, "/"+name); got != "no-cache" {
			t.Errorf("/%s: Cache-Control %q, want no-cache", name, got)
		}
	}
}
