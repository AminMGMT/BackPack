package cli

import (
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/manage"
)

func TestTestHistoryCommand(t *testing.T) {
	old := manage.ConnTestHistoryRoot
	manage.ConnTestHistoryRoot = t.TempDir()
	t.Cleanup(func() { manage.ConnTestHistoryRoot = old })

	if !IsCommand("test") {
		t.Fatal("main cannot dispatch test")
	}
	for _, args := range [][]string{{"test", "history"}, {"test", "compare"}} {
		if r := Run(args); r.Code != CodeOK || !strings.Contains(r.Out, "No saved") {
			t.Fatal(args, r)
		}
	}
	if r := Run([]string{"test", "history", "--json"}); r.Code != CodeOK {
		t.Fatal(r)
	}
	for _, args := range [][]string{{"test"}, {"test", "other"}} {
		if r := Run(args); r.Code != CodeUsage {
			t.Fatal(args, r)
		}
	}
}
