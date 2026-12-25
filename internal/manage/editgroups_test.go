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

// The Direct screens read their choice by position, so grouping hands the
// position back, and each of their entries has a heading of its own.
func TestDirectEditEntriesHaveHeadingsAndKeepTheirPlace(t *testing.T) {
	for file, fn := range map[string]string{"directedit.go": "func editL3Ports(", "directpck.go": "func editPck("} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		body := string(b)[strings.Index(string(b), fn):]
		body = body[:strings.Index(body, "\n}\n")]
		found := 0
		for _, m := range regexp.MustCompile(`(?:Title:\s+|add\()"([^"]*)"`).FindAllStringSubmatch(body, -1) {
			found++
			if editGroupOf(m[1]) == "" {
				t.Errorf("%s: %q has no heading", file, m[1])
			}
		}
		if found < 7 {
			t.Fatalf("%s: only %d entries found; the pattern has stopped matching", file, found)
		}
	}

	opts := []tui.Option{{Title: "MTU"}, {Title: "Unlisted"}, {Title: "Carrier"}, {Title: "Forwarded Ports"}}
	shown, at := groupEditOptions(opts)
	want := []string{"Carrier", "Forwarded Ports", "MTU", "Unlisted"}
	for i, o := range shown {
		if o.Title != want[i] || opts[at[i]].Title != o.Title {
			t.Errorf("entry %d is %q from place %d, want %q", i, o.Title, at[i], want[i])
		}
	}
}
