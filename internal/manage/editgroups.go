package manage

import "github.com/backpack/backpack/internal/tui"

// The tunnel edit screens can list seventeen entries, some only for some
// transports. They stand under the same headings, in the same order, on every
// transport and both sides, so an entry is found in the same place each time.
var editLayout = []struct {
	group   string
	entries []string
}{
	{"Connection", []string{"Tunnel Port", "Transport", "HTTPS Settings", "Iran Address", "Kharej Address",
		"Fallback Transports", "Backup Addresses", "Load Balancing", "This Server's Address", "Interface",
		"Iran Real IP", "Iran Address (Setup Link)", "Carrier", "IP Spoofing"}},
	{"Ports", []string{"Forwarded Ports", "Forwarded Ports Carry", "Real Client IP"}},
	{"Security", []string{"Encryption", "Strict Peer Authentication", "Certificate", "Show Token", "Show GRE Key"}},
	{"Performance", []string{"Preset", "Fine-Tune", "Speed", "Limits", "MTU", "TCP MSS Clamp", "TCP Flags"}},
	{"History", []string{"Undo A Change"}},
}

// editGroupOf is the heading an entry stands under, or "" for a name the layout
// does not list.
func editGroupOf(title string) string {
	for _, g := range editLayout {
		for _, e := range g.entries {
			if e == title {
				return g.group
			}
		}
	}
	return ""
}

// groupEditOptions puts an edit screen's entries under their headings and in
// the layout's order. at[i] is where the i-th entry shown stood in opts, so a
// screen that reads its choice by position still can. An entry the layout does
// not name is kept, after the rest.
func groupEditOptions(opts []tui.Option) (shown []tui.Option, at []int) {
	placed := make([]bool, len(opts))
	add := func(i int, group string) {
		o := opts[i]
		o.Group = group
		shown, at, placed[i] = append(shown, o), append(at, i), true
	}
	for _, g := range editLayout {
		for _, e := range g.entries {
			for i, o := range opts {
				if o.Title == e && !placed[i] {
					add(i, g.group)
				}
			}
		}
	}
	for i := range opts {
		if !placed[i] {
			add(i, "")
		}
	}
	return shown, at
}

// groupEdits is groupEditOptions for a screen that keeps an action per entry.
func groupEdits(opts []tui.Option, actions []func()) ([]tui.Option, []func()) {
	shown, at := groupEditOptions(opts)
	ordered := make([]func(), len(at))
	for i, from := range at {
		ordered[i] = actions[from]
	}
	return shown, ordered
}
