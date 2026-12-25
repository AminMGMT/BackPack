package webui

import (
	"io/fs"
	"net/http"
	"strings"
)

// seasonFiles is what the sign-in page needs to dress for a holiday as the panel
// does. They are served before login, so the list is exact: nothing else of the
// panel is reachable through this door.
var seasonFiles = map[string]string{
	"css/components/season.css": "text/css; charset=utf-8",
	"js/lib/season.js":          "text/javascript; charset=utf-8",
	"js/ui/season.js":           "text/javascript; charset=utf-8",
	"js/ui/season-art.js":       "text/javascript; charset=utf-8",
	"js/ui/season-sky.js":       "text/javascript; charset=utf-8",
}

func handleSeason(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/season/")
	kind, ok := seasonFiles[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	body, err := fs.ReadFile(panelFS, "panel/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(body)
}
