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
