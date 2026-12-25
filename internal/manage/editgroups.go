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
		"Fallback Transports", "Backup Addresses", "Load Balancing", "This Server's Address", "Interface"}},
	{"Ports", []string{"Forwarded Ports", "Forwarded Ports Carry", "Real Client IP"}},
	{"Security", []string{"Encryption", "Strict Peer Authentication", "Certificate"}},
	{"Performance", []string{"Preset", "Speed", "Limits", "TCP MSS Clamp", "TCP Flags"}},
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

// groupEdits puts an edit screen's entries under their headings and in the
// layout's order, each still beside what it does.
func groupEdits(opts []tui.Option, actions []func()) ([]tui.Option, []func()) {
	outOpts := make([]tui.Option, 0, len(opts))
	outActions := make([]func(), 0, len(actions))
	for _, g := range editLayout {
		for _, e := range g.entries {
			for i, o := range opts {
				if o.Title == e {
					o.Group = g.group
					outOpts = append(outOpts, o)
					outActions = append(outActions, actions[i])
				}
			}
		}
	}
	return outOpts, outActions
}
