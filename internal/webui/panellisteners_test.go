package webui

import (
	"io/fs"
	"strings"
	"testing"
)

// #view outlives every page drawn into it, so a listener a page leaves on it is
// still there on the next visit and one click runs twice. Pages bind with
// delegate(), which hands back what takes it off again.
func TestNoPageLeavesAListenerOnThePageHost(t *testing.T) {
	files, err := fs.Glob(panelFS, "panel/js/views/*.js")
	if err != nil || len(files) == 0 {
		t.Fatalf("no panel views found: %v", err)
	}
	for _, f := range files {
		b, err := fs.ReadFile(panelFS, f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "view.addEventListener(") {
			t.Errorf("%s adds a listener to #view directly; use delegate() and call what it returns in the teardown", f)
		}
	}
}
