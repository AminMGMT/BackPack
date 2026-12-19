// Package diag keeps the record of what went wrong on this server, when, and
// why: a tunnel that went down, one that restarted, a stretch of heavy
// resending, a change to the firewall.
//
// It is a different thing from the alert history. That is the list of messages
// the bot sent, one line each, to be read by a person at a glance. This is the
// list of findings, each with the evidence behind it and the cause the panel
// could work out, kept longer, and shaped so it can be filtered, exported for a
// bug report and read by a tool.
package diag

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/app"
)

// Severity of a finding.
const (
	Info = "info" // something happened that was normal or expected
	Warn = "warn" // something degraded
	Bad  = "bad"  // something stopped working
	Good = "good" // something came back
)

// Event is one finding.
type Event struct {
	Time     time.Time `json:"time"`
	Tunnel   string    `json:"tunnel,omitempty"` // empty: about the server
	Kind     string    `json:"kind"`             // down, up, restart, resend, firewall…
	Severity string    `json:"severity"`
	Summary  string    `json:"summary"`
	// Reason is the cause the panel could work out, in a sentence; empty when
	// it could not tell, which is said rather than guessed.
	Reason string `json:"reason,omitempty"`
	// Evidence is what the finding rests on, one fact per line.
	Evidence []string `json:"evidence,omitempty"`
}

// Dir is where the file lives; a variable so tests can point it elsewhere.
var Dir = app.ConfigDir

const (
	file = "diagnosis.jsonl"
	// keep and trimAt bound the file: it is rewritten down to keep lines when
	// it grows to trimAt.
	keep   = 500
	trimAt = 700
)

var (
	mu    sync.Mutex
	lines int // lines in the file, counted on first use
	known bool
	seen  = map[string]time.Time{}
	// Now is the clock; a variable for tests.
	Now = time.Now
)

func path() string { return filepath.Join(Dir, file) }

// Record appends an event, unless the same kind of finding for the same tunnel
// was recorded less than cooldown ago: a link that flaps every minute is one
// finding, not sixty. Reports whether it was written.
func Record(e Event, cooldown time.Duration) bool {
	mu.Lock()
	defer mu.Unlock()
	if e.Time.IsZero() {
		e.Time = Now()
	}
	key := e.Tunnel + "\x00" + e.Kind
	if at, ok := seen[key]; ok && cooldown > 0 && e.Time.Sub(at) < cooldown {
		return false
	}
	data, err := json.Marshal(e)
	if err != nil {
		return false
	}
	f, err := os.OpenFile(path(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	_, werr := f.Write(append(data, '\n'))
	f.Close()
	if werr != nil {
		return false
	}
	seen[key] = e.Time
	if !known {
		lines, known = len(readAll()), true
	} else {
		lines++
	}
	if lines >= trimAt {
		trim()
	}
	return true
}

func readAll() []Event {
	f, err := os.Open(path())
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Kind != "" {
			out = append(out, e)
		}
	}
	return out
}

func trim() {
	all := readAll()
	if len(all) > keep {
		all = all[len(all)-keep:]
	}
	tmp := path() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	w := bufio.NewWriter(f)
	for _, e := range all {
		if b, err := json.Marshal(e); err == nil {
			w.Write(append(b, '\n'))
		}
	}
	w.Flush()
	f.Close()
	if os.Rename(tmp, path()) == nil {
		lines = len(all)
	}
}

// Recent returns the newest findings first: at most limit of them, for one
// tunnel when tunnel is set, and none older than since when that is set.
func Recent(limit int, tunnel string, since time.Time) []Event {
	mu.Lock()
	defer mu.Unlock()
	all := readAll()
	var out []Event
	for i := len(all) - 1; i >= 0; i-- {
		e := all[i]
		if tunnel != "" && e.Tunnel != tunnel {
			continue
		}
		if !since.IsZero() && e.Time.Before(since) {
			break
		}
		out = append(out, e)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// Clear forgets every finding.
func Clear() error {
	mu.Lock()
	defer mu.Unlock()
	seen = map[string]time.Time{}
	lines, known = 0, true
	err := os.Remove(path())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
