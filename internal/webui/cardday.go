package webui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/diag"
	"github.com/backpack/backpack/internal/tunhist"
)

// Day is what a card says about the last twenty-four hours, read from the
// history the monitor writes every five minutes.
type Day struct {
	// Marks is one letter a half hour, oldest first: u up at every reading, p
	// at some of them, d at none, - not read at all.
	Marks string `json:"marks"`
	// Up24 and Up7 are the share of readings that found the tunnel up.
	Up24 *float64 `json:"up24,omitempty"`
	Up7  *float64 `json:"up7,omitempty"`
	// Drops is how many times it went from up to down.
	Drops int `json:"drops"`
	// Today is what it has carried since local midnight, in bytes.
	Today uint64 `json:"today"`
}

// Finding is the newest thing the diagnosis recorded about a tunnel.
type Finding struct {
	Time     int64  `json:"t"` // unix seconds
	Severity string `json:"severity"`
	Summary  string `json:"summary"`
	Reason   string `json:"reason,omitempty"`
}

const (
	dayMarks = 48
	markSecs = 24 * 60 * 60 / dayMarks
	// How far back a finding is still worth a line on the card.
	findingAge = 7 * 24 * time.Hour
)

// dayOf reads one tunnel's last day. total is what the tunnel has carried as
// of now, or 0 when there is no snapshot to say. Nil means nothing has been
// sampled, which is not the same as a day spent down.
func dayOf(h *tunhist.History, total uint64, now time.Time) *Day {
	if h == nil || len(h.Recent) == 0 {
		return nil
	}
	from := now.Add(-24 * time.Hour).Unix()
	var up, all [dayMarks]int
	d := &Day{}
	wasUp := false
	for _, s := range h.Recent {
		if s.T <= from || s.T > now.Unix() {
			wasUp = s.Up
			continue
		}
		i := min(int((s.T-from-1)/markSecs), dayMarks-1)
		all[i]++
		if s.Up {
			up[i]++
		} else if wasUp {
			d.Drops++
		}
		wasUp = s.Up
	}
	var marks strings.Builder
	for i := range all {
		switch {
		case all[i] == 0:
			marks.WriteByte('-')
		case up[i] == all[i]:
			marks.WriteByte('u')
		case up[i] == 0:
			marks.WriteByte('d')
		default:
			marks.WriteByte('p')
		}
	}
	d.Marks = marks.String()
	if pct, _, ok := h.Uptime(now, 24*time.Hour); ok {
		d.Up24 = &pct
	}
	if pct, _, ok := h.Uptime(now, 7*24*time.Hour); ok {
		d.Up7 = &pct
	}
	d.Today = carriedSince(h, total, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()))
	return d
}

// carriedSince is the traffic since a moment: the counter now, less what it
// read at the last sample before that moment, or at the first one after it. A
// counter that went backwards was reset, and gives no figure rather than a
// wrong one.
func carriedSince(h *tunhist.History, total uint64, since time.Time) uint64 {
	base, found := uint64(0), false
	for _, s := range h.Recent {
		if s.T > since.Unix() && found {
			break
		}
		base, found = s.In+s.Out, true
		if s.T > since.Unix() {
			break
		}
	}
	if last := h.Recent[len(h.Recent)-1]; total == 0 {
		total = last.In + last.Out
	}
	if !found || total < base {
		return 0
	}
	return total - base
}

// The history file holds a month for every tunnel and changes every five
// minutes, while the tunnel list is read every few seconds: it is parsed again
// only when it has changed.
var histSeen struct {
	sync.Mutex
	path string
	mod  time.Time
	size int64
	file tunhist.File
}

func recentHistory() tunhist.File {
	path := filepath.Join(tunhist.Dir, "history.json")
	st, err := os.Stat(path)
	if err != nil {
		return tunhist.File{}
	}
	histSeen.Lock()
	defer histSeen.Unlock()
	if path != histSeen.path || !st.ModTime().Equal(histSeen.mod) || st.Size() != histSeen.size {
		histSeen.path, histSeen.mod, histSeen.size = path, st.ModTime(), st.Size()
		histSeen.file = tunhist.Load()
	}
	return histSeen.file
}

// latestFindings is each tunnel's newest finding within findingAge.
func latestFindings(now time.Time) map[string]*Finding {
	out := map[string]*Finding{}
	for _, e := range diag.Recent(0, "", now.Add(-findingAge)) {
		if e.Tunnel == "" || out[e.Tunnel] != nil {
			continue
		}
		out[e.Tunnel] = &Finding{Time: e.Time.Unix(), Severity: e.Severity, Summary: e.Summary, Reason: e.Reason}
	}
	return out
}

// addDays puts the last day on every card.
func addDays(cards []TunnelInfo, now time.Time) {
	hist := recentHistory()
	findings := latestFindings(now)
	for i := range cards {
		c := &cards[i]
		c.Day = dayOf(hist.Tunnels[c.Name], c.TotalBytes, now)
		c.Last = findings[c.Name]
	}
}
