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
	loadPanel()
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

// An animation that never ends may only move or fade. Anything else, a shadow
// most of all, is painted again on every frame for as long as the page is open:
// the glow on each online tunnel's dot kept a phone's browser busy with that
// and nothing else (#129).
func TestEndlessAnimationsDoNotRepaint(t *testing.T) {
	loadPanel()
	// Up only while something is being waited for.
	brief := map[string]bool{"pk-run": true, "probe": true}

	var css strings.Builder
	err := fs.WalkDir(panelRoot, "css", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(panelRoot, path)
		css.Write(b)
		css.WriteString("\n")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	all := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css.String(), "")

	frames := map[string]string{}
	block := regexp.MustCompile(`@keyframes\s+([\w-]+)\s*\{((?:[^{}]*\{[^{}]*\})*)[^{}]*\}`)
	for _, m := range block.FindAllStringSubmatch(all, -1) {
		frames[m[1]] += m[2]
	}
	property := regexp.MustCompile(`[{;]\s*([a-z-]+)\s*:`)

	endless := 0
	for _, m := range regexp.MustCompile(`animation\s*:([^;}]*)`).FindAllStringSubmatch(all, -1) {
		for _, one := range strings.Split(m[1], ",") {
			if !strings.Contains(one, "infinite") {
				continue
			}
			for _, name := range strings.Fields(one) {
				body, ok := frames[name]
				if !ok || brief[name] {
					continue
				}
				endless++
				for _, p := range property.FindAllStringSubmatch(body, -1) {
					if p[1] != "transform" && p[1] != "opacity" {
						t.Errorf("@keyframes %s runs for ever and changes %s", name, p[1])
					}
				}
			}
		}
	}
	if endless == 0 {
		t.Fatal("found no endless animation, so this checks nothing")
	}
}
