package webui

import (
	"encoding/json"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/manage"
)

// What a tunnel had to send again.
//
// A tunnel's TCP connections are ordinary sockets, and the kernel counts, per
// socket, the segments it sent and the ones it had to retransmit. That is the
// closest thing a server can read to "packets lost on this path": a segment is
// resent when its acknowledgement did not come back, because the segment or the
// answer was lost, or because it was so late that the sender gave up waiting.
// It is not a count of packets the path dropped, and the card says "resent" so
// it does not claim one.
//
// Counters live in the socket and go with it, so a total over a tunnel's life
// is built here: every few seconds each socket's counters are read, what grew
// since the last read is added to the tunnel's running total, and a socket that
// has closed has already been counted. The total is kept in a file so a restart
// of the panel does not start it over.

// sockCounters is one socket's cumulative counters, as `ss -ti` prints them.
type sockCounters struct {
	SegsOut      uint64
	Retrans      uint64
	BytesSent    uint64
	BytesRetrans uint64
	HasBytes     bool
}

// RetransTotal is what one tunnel has had to send again since it was first
// watched.
type RetransTotal struct {
	SegsOut      uint64 `json:"segsOut"`
	Retrans      uint64 `json:"retrans"`
	BytesSent    uint64 `json:"bytesSent"`
	BytesRetrans uint64 `json:"bytesRetrans"`
	// ByteCounts is false until a socket reported bytes: an older kernel gives
	// segments only, and a byte total built from none would read as zero.
	ByteCounts bool  `json:"byteCounts"`
	Since      int64 `json:"since"`
}

// Percent is the share of sent segments that were sent again.
func (r RetransTotal) Percent() float64 {
	if r.SegsOut == 0 {
		return 0
	}
	return 100 * float64(r.Retrans) / float64(r.SegsOut)
}

// retransEnough is how many segments a tunnel must have sent before its
// percentage means anything: one resend in ten segments is not a loss rate.
const retransEnough = 2000

// parseSockCounters reads the counters out of one `ss -ti` info line.
func parseSockCounters(line string) sockCounters {
	var c sockCounters
	for _, f := range strings.Fields(line) {
		k, v, ok := strings.Cut(f, ":")
		if !ok {
			continue
		}
		switch k {
		case "segs_out":
			c.SegsOut, _ = strconv.ParseUint(v, 10, 64)
		case "retrans":
			// "retrans:in-flight/total": the total is the second number.
			if _, tot, ok := strings.Cut(v, "/"); ok {
				c.Retrans, _ = strconv.ParseUint(tot, 10, 64)
			}
		case "bytes_sent":
			c.BytesSent, _ = strconv.ParseUint(v, 10, 64)
			c.HasBytes = true
		case "bytes_retrans":
			c.BytesRetrans, _ = strconv.ParseUint(v, 10, 64)
			c.HasBytes = true
		}
	}
	return c
}

// parseSockets reads every socket in `ss -Htin` output into a map keyed by its
// local and remote address.
func parseSockets(out string) map[string]sockCounters {
	socks := map[string]sockCounters{}
	key := ""
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if key != "" {
				socks[key] = parseSockCounters(line)
			}
			continue
		}
		f := strings.Fields(line)
		key = ""
		if len(f) >= 2 {
			key = f[len(f)-2] + ">" + f[len(f)-1]
		}
	}
	return socks
}

type retransTracker struct {
	mu     sync.Mutex
	totals map[string]*RetransTotal
	last   map[string]map[string]sockCounters
	dirty  bool
	saved  time.Time
	path   string
}

func newRetransTracker(path string) *retransTracker {
	t := &retransTracker{totals: map[string]*RetransTotal{}, last: map[string]map[string]sockCounters{}, path: path}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &t.totals); err != nil {
			// Read as empty, and said: the totals start over from now, which is
			// all a damaged file costs, but it should not look like a new install.
			log.Printf("retrans: %s is damaged and its totals start over: %v", path, err)
			t.totals = nil
		}
	}
	if t.totals == nil {
		t.totals = map[string]*RetransTotal{}
	}
	return t
}

// delta is how much a counter grew. A counter that went down belongs to a
// socket that was replaced under the same address; what it holds is all new.
func delta(cur, prev uint64) uint64 {
	if cur >= prev {
		return cur - prev
	}
	return cur
}

// note adds what grew in a tunnel's sockets since the last read to its total.
func (t *retransTracker) note(name string, socks map[string]sockCounters, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tot := t.totals[name]
	if tot == nil {
		tot = &RetransTotal{Since: now.Unix()}
		t.totals[name] = tot
	}
	prev := t.last[name]
	for k, c := range socks {
		p := prev[k] // a socket not seen before starts from zero: it is all new
		tot.SegsOut += delta(c.SegsOut, p.SegsOut)
		tot.Retrans += delta(c.Retrans, p.Retrans)
		if c.HasBytes {
			tot.BytesSent += delta(c.BytesSent, p.BytesSent)
			tot.BytesRetrans += delta(c.BytesRetrans, p.BytesRetrans)
			tot.ByteCounts = true
		}
	}
	t.last[name] = socks
	t.dirty = true
}

func (t *retransTracker) get(name string) (RetransTotal, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r := t.totals[name]; r != nil {
		return *r, true
	}
	return RetransTotal{}, false
}

// forget drops tunnels that no longer exist.
func (t *retransTracker) forget(keep map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for n := range t.totals {
		if !keep[n] {
			delete(t.totals, n)
			delete(t.last, n)
			t.dirty = true
		}
	}
}

// flush writes the totals when they changed and a minute has passed.
func (t *retransTracker) flush(now time.Time, force bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.dirty || t.path == "" || (!force && now.Sub(t.saved) < time.Minute) {
		return
	}
	b, err := json.Marshal(t.totals)
	if err != nil {
		return
	}
	tmp := t.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, t.path) == nil {
		t.dirty, t.saved = false, now
	}
}

var (
	retransOnce sync.Once
	retrans     *retransTracker
)

func retransTotals() *retransTracker {
	retransOnce.Do(func() { retrans = newRetransTracker(filepath.Join(app.ConfigDir, "retrans.json")) })
	return retrans
}

// socketsOf reads the TCP sockets that carry tunnel t: those it listens on, or
// those it dialled. ok is false for a tunnel with no TCP socket to read.
func socketsOf(t manage.Tunnel) (map[string]sockCounters, bool) {
	if manage.IsDatagram(t.Transport) || manage.IsDirectKind(t) {
		return nil, false
	}
	host, port := splitHostPort(t.Addr)
	if port == "" {
		return nil, false
	}
	args := []string{"-Htin", "state", "established"}
	if manage.DialsOut(t) {
		ip := resolveIPCached(host)
		if ip == "" {
			return nil, false
		}
		args = append(args, "dst", net.JoinHostPort(ip, port))
	} else {
		args = append(args, "( sport = :"+port+" )")
	}
	out, err := exec.Command("ss", args...).Output()
	if err != nil {
		return nil, false
	}
	return parseSockets(string(out)), true
}

// sampleRetrans reads every tunnel's sockets once.
func sampleRetrans(tr *retransTracker, list func() []manage.Tunnel, read func(manage.Tunnel) (map[string]sockCounters, bool)) {
	now := time.Now()
	keep := map[string]bool{}
	for _, t := range list() {
		keep[t.Name] = true
		if socks, ok := read(t); ok {
			tr.note(t.Name, socks, now)
		}
	}
	tr.forget(keep)
	tr.flush(now, false)
}

// runRetransSampler keeps the totals filling until stop closes, whether or not
// a browser is polling.
func runRetransSampler(stop <-chan struct{}) {
	tr := retransTotals()
	sampleRetrans(tr, manage.List, socketsOf)
	tick := time.NewTicker(rateSampleEvery)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			tr.flush(time.Now(), true)
			return
		case <-tick.C:
			sampleRetrans(tr, manage.List, socketsOf)
		}
	}
}
