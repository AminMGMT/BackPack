package manage

import (
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/testhistory"
	"github.com/backpack/backpack/internal/tui"
)

// ConnTestHistoryRoot is where finished Connection Tests are kept. A variable
// so tests do not touch live state.
var ConnTestHistoryRoot = filepath.Join(app.ConfigDir, "connection-tests")

// ctGamingSuffix is added to the preset of a saved gaming test, which keeps it
// out of the comparison with full tests. "+" is allowed in a stored preset.
const ctGamingSuffix = "+gaming"

// LoadConnTestHistory returns the saved runs, newest first.
func LoadConnTestHistory() ([]testhistory.Run, error) {
	return (testhistory.Store{Dir: ConnTestHistoryRoot}).Load()
}

// ctSaveHistory saves from the terminal. A failure to save says so and leaves
// the test's own result alone.
func ctSaveHistory(side, preset string, paths []ConnTestPath, complete bool) {
	if err := SaveConnTestHistory(side, preset, paths, complete); err != nil {
		tui.Warn("Could not save the test history: " + err.Error())
	}
}

// ctHistoryPreset is the preset the far side reported its winner under; the
// kharej is not told it otherwise.
func ctHistoryPreset(paths []ConnTestPath) string {
	for _, p := range paths {
		if p.Best.Preset != "" {
			return p.Best.Preset
		}
	}
	return ""
}

// SaveConnTestHistory is shared by the panel and the terminal. Only
// measurements are kept: no links, tokens or error text.
func SaveConnTestHistory(side, preset string, paths []ConnTestPath, complete bool) error {
	if preset == "" {
		preset = "unknown"
	}
	// A gaming test judges a row on other terms (99% of 300 echoes a tenth of
	// a second apart, no speed test) than the full test (every echo of 60, a
	// second apart). Counted in one group, "steady 3/4 runs" would mix two
	// different questions, so a gaming run is kept under its own preset.
	if ctAnyGaming(paths) {
		preset += ctGamingSuffix
	}
	r := testhistory.Run{At: time.Now().UTC(), Side: side, Preset: preset, Complete: complete}
	for _, p := range paths {
		if net.ParseIP(p.Host) == nil || len(p.Rows) == 0 {
			continue
		}
		path := testhistory.Path{Host: p.Host, Family: p.Family, State: p.State}
		if net.ParseIP(p.Kharej) != nil {
			path.Peer = p.Kharej
		}
		for _, m := range p.Rows {
			if m.Transport == "" {
				continue
			}
			path.Rows = append(path.Rows, testhistory.Measurement{Kind: m.Kind, Transport: m.Transport,
				Status: m.Status, Sent: m.Tried, Received: m.OK, RTTms: float64(m.RTTms),
				Download: m.Mbps, Upload: m.UploadMbps})
		}
		r.Paths = append(r.Paths, path)
	}
	if len(r.Paths) == 0 {
		return nil
	}
	return (testhistory.Store{Dir: ConnTestHistoryRoot}).Save(r)
}

// ConnTestHistoryTable is shared by the menu and `backpack test`.
func ConnTestHistoryTable(runs []testhistory.Run, compare bool) string {
	var b strings.Builder
	if len(runs) == 0 {
		return "No saved Connection Tests yet. Tests run from the menu or the panel are saved.\n"
	}
	if !compare {
		fmt.Fprintln(&b, "Saved Connection Tests (newest first, UTC):")
		for _, r := range runs {
			state := "complete"
			if !r.Complete {
				state = "partial"
			}
			fmt.Fprintf(&b, "%s  %s  %s  %s\n", r.At.UTC().Format(time.RFC3339), r.Side, r.Preset, state)
			for _, p := range r.Paths {
				fmt.Fprintf(&b, "  %s %s peer=%s  %s  %d tunnels\n", p.Family, p.Host, p.Peer, p.State, len(p.Rows))
			}
		}
		return b.String()
	}
	fmt.Fprintln(&b, "Observed samples only: steady runs are not an uptime percentage.")
	fmt.Fprintln(&b, "Partial tests and skipped rows are left out. Speeds are medians of healthy runs.")
	summaries := testhistory.Compare(runs)
	if len(summaries) == 0 {
		fmt.Fprintln(&b, "No completed measurements to compare.")
	}
	for _, s := range summaries {
		fmt.Fprintf(&b, "%s %s %s %s peer=%s %s %s\n  steady %d/%d runs", s.Side, s.Preset, s.Family, s.Host, s.Peer,
			ctKind(s.Kind), ctNameOf(s.Kind, s.Transport), s.Steady, s.Runs)
		if s.Sent > 0 {
			fmt.Fprintf(&b, " · loss %.2f%% (%d/%d probes)", s.Loss, s.Received, s.Sent)
		}
		if s.RTTEchoes > 0 {
			fmt.Fprintf(&b, " · RTT %.0f ms", s.RTTms)
		}
		if s.SpeedSamples > 0 {
			fmt.Fprintf(&b, " · down %.1f / up %.1f Mbps (%d samples)", s.Download, s.Upload, s.SpeedSamples)
		}
		fmt.Fprintln(&b)
	}
	return b.String()
}

func connTestHistoryMenu() {
	runs, err := LoadConnTestHistory()
	if err != nil {
		tui.Warn(err.Error())
	}
	fmt.Print(ConnTestHistoryTable(runs, false))
	fmt.Println()
	fmt.Print(ConnTestHistoryTable(runs, true))
	tui.PressEnter()
}

func ctAnyGaming(paths []ConnTestPath) bool {
	for _, p := range paths {
		for _, m := range p.Rows {
			if m.Gaming {
				return true
			}
		}
	}
	return false
}

// ConnTestHistoryRun is one saved test as the panel lists it.
type ConnTestHistoryRun struct {
	At       time.Time `json:"at"`
	Side     string    `json:"side"`
	Preset   string    `json:"preset"`
	Complete bool      `json:"complete"`
	Paths    int       `json:"paths"`
	Rows     int       `json:"rows"`
}

// ConnTestHistoryGroup is one transport across every saved test, the panel's
// version of the menu's Compare. Name is what the menu would print.
type ConnTestHistoryGroup struct {
	testhistory.Summary
	Name   string `json:"name"`
	Gaming bool   `json:"gaming,omitempty"`
}

// ConnTestHistoryView is what the panel shows under the Connection Test: the
// recent runs, and the comparison. Both are the saved measurements only.
type ConnTestHistoryView struct {
	Runs    []ConnTestHistoryRun   `json:"runs"`
	Compare []ConnTestHistoryGroup `json:"compare"`
}

// connTestHistoryRuns is how many runs the panel lists; the comparison always
// covers every saved run.
const connTestHistoryRuns = 20

// ConnTestHistory reads the saved tests for the panel.
func ConnTestHistory() (ConnTestHistoryView, error) {
	runs, err := LoadConnTestHistory()
	v := ConnTestHistoryView{Runs: []ConnTestHistoryRun{}, Compare: []ConnTestHistoryGroup{}}
	for i, r := range runs {
		if i == connTestHistoryRuns {
			break
		}
		n := 0
		for _, p := range r.Paths {
			n += len(p.Rows)
		}
		v.Runs = append(v.Runs, ConnTestHistoryRun{At: r.At, Side: r.Side, Preset: r.Preset,
			Complete: r.Complete, Paths: len(r.Paths), Rows: n})
	}
	for _, g := range testhistory.Compare(runs) {
		v.Compare = append(v.Compare, ConnTestHistoryGroup{Summary: g, Name: ctNameOf(g.Kind, g.Transport),
			Gaming: strings.HasSuffix(g.Preset, ctGamingSuffix)})
	}
	return v, err
}
