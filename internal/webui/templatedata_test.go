package webui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// The screen templates were lifted from design previews, sample data included:
// versions that were never released, another server's tunnels, a log, a token.
// A screen only replaces them when its reads succeed, so a slow or failed read
// put them in front of the operator as facts about this server. The templates
// hold no data at all now.
func TestTheScreenTemplatesHoldNoSampleData(t *testing.T) {
	loadPanel()
	samples := []string{
		"fr-relay", "de-edge", "de-frankfurt", "nl-ws", "tr-kcp", "tr-istanbul",
		"uk-mux", "ir-gate", "l3-kharej", "ubuntu-4gb", "Hetzner", "Leaseweb",
		"my_backpack_bot", "panel.example.ir", "51.89.", "78.46.",
		"7f3c9a2e4b1d8065af22", "4d8f1c07be93a25e",
	}
	// A release number, and not the first three parts of an address.
	version := regexp.MustCompile(`(^|[^.0-9])v?[12]\.[0-9]\.[0-9]($|[^.0-9])`)
	drawing := regexp.MustCompile(`(?s)<svg.*?</svg>`)

	names, err := fs.Glob(panelFS, "panel/views/*.html")
	if err != nil || len(names) == 0 {
		t.Fatalf("no screen templates found: %v", err)
	}
	for _, name := range names {
		raw, err := fs.ReadFile(panelFS, name)
		if err != nil {
			t.Fatal(err)
		}
		text := drawing.ReplaceAllString(string(raw), "")
		for _, s := range samples {
			if strings.Contains(text, s) {
				t.Errorf("%s still carries the preview's %q", name, s)
			}
		}
		// v2.0.0 is named as the oldest peer a feature works with, which is a fact.
		if v := version.FindString(strings.ReplaceAll(text, "v2.0.0", "")); v != "" {
			t.Errorf("%s still names a version of its own: %s", name, v)
		}
	}
}
