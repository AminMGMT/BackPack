package webui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// A card is rebuilt when its signature changes, so the signature holds no
// figure that moves on every poll (#129).
func TestCardSignatureHoldsNoRunningFigures(t *testing.T) {
	js, err := fs.ReadFile(panelRoot, "js/views/dashboard.js")
	if err != nil {
		t.Fatal(err)
	}
	sig := regexp.MustCompile(`(?s)function cardSig\(t\) \{.*?\n\}`).FindString(string(js))
	if sig == "" {
		t.Fatal("cardSig is gone")
	}
	for _, moving := range []string{"t.uptime", "t.bytesIn", "t.bytesOut", "t.bytesTotal", "t.totalBytes", "t.inBytes", "t.outBytes", "t.rates", "t.pool"} {
		if strings.Contains(sig, moving) {
			t.Errorf("cardSig holds %s, so every poll rebuilds the card", moving)
		}
	}
	if !strings.Contains(string(js), "updateFigures(h.el, t)") {
		t.Error("the figures are no longer written into the card in place")
	}
}
