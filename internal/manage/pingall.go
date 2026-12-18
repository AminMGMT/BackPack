package manage

import (
	"fmt"
	"strings"
	"sync"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/metrics"
	"github.com/backpack/backpack/internal/tui"
)

// PingAllParallel bounds the probes in flight. Each is a handful of short TCP
// dials, so this keeps a long list from opening a burst of sockets at once.
const PingAllParallel = 6

// PingTarget is the address worth measuring for a tunnel: the server a client
// dials, or the peer currently connected to a server. Empty when a server has
// no peer to measure.
func PingTarget(t Tunnel) string {
	if t.Role == "client" {
		return t.Addr
	}
	snap, err := metrics.Read(app.ConfigDir, t.Name)
	if err != nil || snap.Peer == "" {
		return ""
	}
	return snap.Peer
}

// PingRow is one tunnel's answer. Target is empty when there was nothing to
// measure (a server with no peer connected), which is not the same as no reply.
type PingRow struct {
	Name    string
	Target  string
	Quality PathQuality
}

// Answered says the path replied at all.
func (r PingRow) Answered() bool { return r.Target != "" && r.Quality.Usable() }

// PingAll measures the path to every tunnel's far end. Tunnels that share a
// target are measured once. probe is a parameter so a test can answer without
// dialling; ProbePath is what a caller wants.
func PingAll(tunnels []Tunnel, probe func(string) PathQuality) []PingRow {
	rows := make([]PingRow, len(tunnels))
	var distinct []string
	seen := map[string]bool{}
	for i, t := range tunnels {
		rows[i] = PingRow{Name: t.Name, Target: PingTarget(t)}
		if tg := rows[i].Target; tg != "" && !seen[tg] {
			seen[tg] = true
			distinct = append(distinct, tg)
		}
	}
	// The probes write into results while others are still running, so the
	// list being walked is a slice of its own and only the map is shared.
	results := make(map[string]PathQuality, len(distinct))
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, PingAllParallel)
	for _, target := range distinct {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			q := probe(target)
			mu.Lock()
			results[target] = q
			mu.Unlock()
		}()
	}
	wg.Wait()
	for i := range rows {
		rows[i].Quality = results[rows[i].Target]
	}
	return rows
}

// PingAllTable is the menu's version of the list: one line a tunnel.
func PingAllTable(rows []PingRow) string {
	if len(rows) == 0 {
		return "No tunnels configured.\n"
	}
	w := 0
	for _, r := range rows {
		w = max(w, len(r.Name))
	}
	var b strings.Builder
	for _, r := range rows {
		switch {
		case r.Target == "":
			fmt.Fprintf(&b, "  %-*s  not connected\n", w, r.Name)
		case !r.Quality.Usable():
			fmt.Fprintf(&b, "  %-*s  no reply (%s)\n", w, r.Name, r.Target)
		default:
			fmt.Fprintf(&b, "  %-*s  %d ms · loss %.0f%% (%s)\n", w, r.Name,
				r.Quality.Avg.Milliseconds(), r.Quality.LossPercent(), r.Target)
		}
	}
	return b.String()
}

// PingAllMenu measures every tunnel's far end and prints the list.
func PingAllMenu() {
	tui.Clear()
	tui.Title("Ping All Tunnels")
	tui.Warn("Latency And Loss To The Far End Of Every Tunnel — About 10s Per Distinct Server.")
	fmt.Println()
	tunnels := List()
	if len(tunnels) == 0 {
		tui.Info("No Tunnels Configured.")
		tui.PressEnter()
		return
	}
	fmt.Print(PingAllTable(PingAll(tunnels, ProbePath)))
	fmt.Println()
	tui.PressEnter()
}
