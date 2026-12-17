package manage

import (
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/testhistory"
)

func TestConnTestHistoryKeepsMeasurementsOnly(t *testing.T) {
	old := ConnTestHistoryRoot
	ConnTestHistoryRoot = t.TempDir()
	t.Cleanup(func() { ConnTestHistoryRoot = old })

	paths := []ConnTestPath{{Host: "203.0.113.5", Family: "IPv4", State: "done", Kharej: "198.51.100.7",
		Error: "secret error text",
		Rows: []ConnTestResult{
			{Kind: "reverse", Transport: "tcpmux", Status: ctOK, Tried: 10, OK: 10, RTTms: 90, Mbps: 120, UploadMbps: 80, Detail: "secret detail"},
			{Kind: "direct", Transport: "gre+fec", Status: ctDown, Tried: 10},
		}}}
	for range 2 {
		if err := SaveConnTestHistory("iran", "turbo", paths, true); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := LoadConnTestHistory()
	if err != nil || len(runs) != 2 || len(runs[0].Paths[0].Rows) != 2 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	table := ConnTestHistoryTable(runs, true)
	for _, want := range []string{"steady 2/2 runs", "down 120.0 / up 80.0", "steady 0/2 runs", "loss 100.00%"} {
		if !strings.Contains(table, want) {
			t.Errorf("the comparison lacks %q:\n%s", want, table)
		}
	}
	if strings.Contains(table+ConnTestHistoryTable(runs, false), "secret") {
		t.Error("error text reached the history")
	}
}

// A gaming test and a full test of the same preset are different questions, so
// they must not land in the same comparison group.
func TestSavedGamingTestIsKeptApartFromFullTests(t *testing.T) {
	old := ConnTestHistoryRoot
	ConnTestHistoryRoot = t.TempDir()
	defer func() { ConnTestHistoryRoot = old }()

	row := func(gaming bool) ConnTestPath {
		return ConnTestPath{Host: "192.0.2.1", Family: "IPv4", State: "done",
			Rows: []ConnTestResult{{Kind: "reverse", Transport: "tcp", Status: "ok", Tried: 60, OK: 60, RTTms: 20, Gaming: gaming}}}
	}
	if err := SaveConnTestHistory("iran", "balanced", []ConnTestPath{row(false)}, true); err != nil {
		t.Fatal(err)
	}
	if err := SaveConnTestHistory("iran", "balanced", []ConnTestPath{row(true)}, true); err != nil {
		t.Fatal(err)
	}
	runs, err := LoadConnTestHistory()
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %d, err = %v", len(runs), err)
	}
	got := testhistory.Compare(runs)
	if len(got) != 2 {
		t.Fatalf("a gaming and a full test were grouped together: %+v", got)
	}
	presets := map[string]bool{got[0].Preset: true, got[1].Preset: true}
	if !presets["balanced"] || !presets["balanced"+ctGamingSuffix] {
		t.Errorf("presets = %v", presets)
	}
}
