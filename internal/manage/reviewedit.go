package manage

import (
	"os"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/manage/tunnelspec"
)

// The panel's side of the menu's "Review Changes": what an edit would change,
// worked out without writing it. The menu shows the same list through the
// tunnelspec.Review hook while it applies; the panel cannot use a process-wide
// hook for one request, so it asks here first and then applies.

// ReviewTunnelEdit lists what EditTunnelSettings would change on a reverse
// tunnel. An edit that changes nothing is the error EditTunnelSettings gives.
func ReviewTunnelEdit(name string, e TunnelEdit) ([]tunnelspec.Change, error) {
	s, err := editedSpec(name, e)
	if err != nil {
		return nil, err
	}
	prev, err := os.ReadFile(app.ConfigPath(name))
	if err != nil {
		return nil, err
	}
	return tunnelspec.Changes(prev, []byte(s.Render()))
}

// ReviewDirectEdit is the same for a direct, AmneziaWG or kernel tunnel.
func ReviewDirectEdit(name string, e DirectEdit) ([]tunnelspec.Change, error) {
	before, after, err := directEditFiles(name, e)
	if err != nil {
		return nil, err
	}
	return tunnelspec.Changes([]byte(before), []byte(after))
}
