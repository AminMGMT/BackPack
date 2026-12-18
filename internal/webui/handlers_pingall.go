package webui

import (
	"net/http"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/manage"
)

// pingAllLimit is how many tunnels one measurement covers, the same bound the
// Telegram bot's list has. A request to measure every tunnel can take a while
// (about ten seconds per distinct server), so it runs in the background and
// the panel asks how it is going, as it does for the Connection Test.
const pingAllLimit = 60

type pingAllRow struct {
	Name   string  `json:"name"`
	Target string  `json:"target,omitempty"`
	Result string  `json:"result"` // good, lossy, silent or none
	MS     int64   `json:"ms,omitempty"`
	Loss   float64 `json:"loss,omitempty"`
}

type pingAllView struct {
	Busy bool         `json:"busy"` // a measurement is running
	Done bool         `json:"done"` // there is a measurement to show
	At   int64        `json:"at,omitempty"`
	Rows []pingAllRow `json:"rows,omitempty"`
	More int          `json:"more,omitempty"`
}

// pingAllRunner holds the latest measurement. Its zero value is ready.
type pingAllRunner struct {
	mu sync.Mutex
	v  pingAllView
}

func (p *pingAllRunner) view() pingAllView {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.v
}

// start begins a measurement and reports false when one is already running.
// probe is a parameter so a test can answer without dialling.
func (p *pingAllRunner) start(tunnels []manage.Tunnel, probe func(string) manage.PathQuality) bool {
	p.mu.Lock()
	if p.v.Busy {
		p.mu.Unlock()
		return false
	}
	p.v = pingAllView{Busy: true}
	p.mu.Unlock()

	go func() {
		shown := tunnels
		more := 0
		if len(shown) > pingAllLimit {
			more = len(shown) - pingAllLimit
			shown = shown[:pingAllLimit]
		}
		out := make([]pingAllRow, 0, len(shown))
		for _, r := range manage.PingAll(shown, probe) {
			row := pingAllRow{Name: r.Name, Target: r.Target, Result: "none"}
			switch {
			case r.Target == "":
			case !r.Quality.Usable():
				row.Result = "silent"
			default:
				row.Result, row.MS, row.Loss = "good", r.Quality.Avg.Milliseconds(), r.Quality.LossPercent()
				if row.Loss > 0 {
					row.Result = "lossy"
				}
			}
			out = append(out, row)
		}
		p.mu.Lock()
		p.v = pingAllView{Done: true, At: time.Now().Unix(), Rows: out, More: more}
		p.mu.Unlock()
	}()
	return true
}

// handlePingAll measures the path to every tunnel's far end: POST starts a
// measurement, GET reads the latest one.
func (s *server) handlePingAll(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.pingall.view())
	case http.MethodPost:
		if r.FormValue("action") != "start" {
			http.Error(w, "action must be start", http.StatusBadRequest)
			return
		}
		if !s.pingall.start(manage.List(), manage.ProbePath) {
			http.Error(w, "a measurement is already running", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, pingAllView{Busy: true})
	default:
		http.Error(w, "GET or POST only", http.StatusMethodNotAllowed)
	}
}
