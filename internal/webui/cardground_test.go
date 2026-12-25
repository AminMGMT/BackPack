package webui

import (
	"io/fs"
	"strings"
	"testing"
)

// The chart has a box of its own. It used to sit behind the card's text, and
// the figures and addresses were read through it.
func TestTheChartNeverRunsUnderTheCardsText(t *testing.T) {
	loadPanel()

	css, err := fs.ReadFile(panelRoot, "css/components/card.css")
	if err != nil {
		t.Fatalf("card.css: %v", err)
	}
	box := ruleOf(t, string(css), ".c7 .chart{")
	if !strings.Contains(box, "position:relative") || strings.Contains(box, "position:absolute") {
		t.Error("the chart's box is not in the column's flow, so it can cover what is around it")
	}
	if !strings.Contains(ruleOf(t, string(css), ".c7 .mchart{position"), "inset:0") {
		t.Error("the chart is not held inside its box")
	}
}

// Nothing in the chart is stroked on its own account.
//
// tokens.css sets svg{stroke:currentColor} for the icon set, and fill and
// stroke both inherit in SVG. The area path asks only for a fill, so it was
// inheriting that stroke and outlining itself in the card's text colour —
// drawing a white line down the right of the chart, across the bottom and back
// up the left, which is the closing edge of the filled shape. It read as an
// axis and was a mistake; the bars had the same outline for the same reason.
func TestOnlyTheLineAndBarsAreStroked(t *testing.T) {
	loadPanel()

	css, err := fs.ReadFile(panelRoot, "css/components/card.css")
	if err != nil {
		t.Fatalf("card.css: %v", err)
	}

	if !strings.Contains(string(css), ".c7 .mchart{stroke:none}") {
		t.Error("the chart does not clear the inherited stroke, so the filled area " +
			"outlines itself in the card's text colour")
	}
	// And the two elements that are meant to carry one still do.
	if !strings.Contains(string(css), ".c7 .mchart path[stroke]{stroke:var(--mc)}") {
		t.Error("the line no longer takes the metric's colour")
	}
}

// ruleOf returns the body of the first CSS rule opening with head. It fails
// rather than returning empty: a guard that silently passes because it could
// not find what it was checking is worse than no guard.
func ruleOf(t *testing.T, css, head string) string {
	t.Helper()
	i := strings.Index(css, head)
	if i < 0 {
		t.Fatalf("no %q rule in card.css", head)
	}
	rest := css[i+len(head):]
	j := strings.Index(rest, "}")
	if j < 0 {
		t.Fatalf("the %q rule is never closed", head)
	}
	return rest[:j]
}
