package manage

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/tui"
)

// An entry with no heading would be dropped from the edit screen altogether, so
// every entry those screens build has to have one.
func TestEveryTunnelEditEntryHasAHeading(t *testing.T) {
	b, err := os.ReadFile("menu.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	found := 0
	for _, fn := range []string{"func editPortsMenu(", "func editManagedTunnelMenu("} {
		i := strings.Index(src, fn)
		if i < 0 {
			t.Fatalf("%s is gone", fn)
		}
		body := src[i:]
		body = body[:strings.Index(body, "\n}\n")]
		for _, m := range regexp.MustCompile(`Title:\s+"([^"]*)"`).FindAllStringSubmatch(body, -1) {
			found++
			if editGroupOf(m[1]) == "" {
				t.Errorf("%q has no heading, so it would not be listed", m[1])
			}
		}
	}
	if found < 25 {
		t.Fatalf("only %d entries found; the pattern has stopped matching", found)
	}
}

func TestGroupingKeepsEachEntryWithItsAction(t *testing.T) {
	ran := ""
	opts := []tui.Option{{Title: "Preset"}, {Title: "Forwarded Ports"}, {Title: "Tunnel Port"}}
	actions := []func(){
		func() { ran = "Preset" },
		func() { ran = "Forwarded Ports" },
		func() { ran = "Tunnel Port" },
	}
	opts, actions = groupEdits(opts, actions)
	want := []string{"Tunnel Port", "Forwarded Ports", "Preset"}
	for i, o := range opts {
		actions[i]()
		if o.Title != want[i] || ran != want[i] {
			t.Errorf("entry %d is %q and runs %q, want %q", i, o.Title, ran, want[i])
		}
	}
}
