package manage

import (
	"fmt"

	"github.com/backpack/backpack/internal/manage/tunnelspec"
	"github.com/backpack/backpack/internal/tui"
)

// reviewEdits shows every change the Edit menu is about to write and asks
// first. The returned function ends it.
func reviewEdits() func() {
	tunnelspec.Review = confirmChanges
	return func() { tunnelspec.Review = nil }
}

func confirmChanges(changes []tunnelspec.Change) bool {
	fmt.Println()
	tui.Title("Review Changes")
	for _, c := range changes {
		fmt.Printf("  %s%s%s  %s -> %s\n", tui.Gray, c.Field, tui.Reset, c.Before, c.After)
	}
	fmt.Println()
	tui.Warn("The Tunnel Restarts. If It Does Not Come Up, The Old Settings Are Put Back.")
	return tui.Confirm("Apply These Changes", true)
}
