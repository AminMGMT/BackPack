package webui

import (
	"context"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/geo"
	"github.com/backpack/backpack/internal/pathdiag"
)

// One path analysis runs at a time: it opens a few dozen short connections and
// pings, and two at once would measure each other.
type pathRunner struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	v      pathView
}

type pathView struct {
	Phase      string           `json:"phase"` // idle | running | done
	Step       string           `json:"step,omitempty"`
	At         int              `json:"at,omitempty"` // measurements begun, 1 to 5
	Host       string           `json:"host,omitempty"`
	Port       string           `json:"port,omitempty"`
	Report     *pathdiag.Report `json:"report,omitempty"`
	Text       string           `json:"text,omitempty"`
	TextMasked string           `json:"textMasked,omitempty"`
	ISP        string           `json:"isp,omitempty"`
	Country    string           `json:"country,omitempty"`
}

var paths = &pathRunner{v: pathView{Phase: "idle"}}

var reHostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func validTarget(host, port string) bool {
	if net.ParseIP(host) == nil && !reHostName.MatchString(host) {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n > 0 && n < 65536
}

func (p *pathRunner) start(host, port string) bool {
	p.mu.Lock()
	if p.v.Phase == "running" {
		p.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	p.cancel = cancel
	p.v = pathView{Phase: "running", Step: "Starting", Host: host, Port: port}
	p.mu.Unlock()
	go func() {
		defer cancel()
		rep := pathdiag.Run(ctx, host, port, pathdiag.Defaults(), func(step string) {
			p.mu.Lock()
			p.v.Step = step
			p.v.At++
			p.mu.Unlock()
		})
		isp, country := "", ""
		if g := geo.Lookup(rep.IP); g != nil {
			isp, country = g.ISP, g.Country
		}
		p.mu.Lock()
		p.v = pathView{Phase: "done", Host: host, Port: port, Report: &rep,
			Text: rep.Text(false, isp, country), TextMasked: rep.Text(true, isp, country), ISP: isp, Country: country}
		p.mu.Unlock()
	}()
	return true
}

func (p *pathRunner) view() pathView {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.v
}

// handlePathdiag returns the state of the analysis and, once it is done, the
// report.
func (s *server) handlePathdiag(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, paths.view())
}

// handlePathdiagStart begins an analysis of one far end.
func (s *server) handlePathdiagStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Host string `json:"host"`
		Port string `json:"port"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !validTarget(req.Host, req.Port) {
		http.Error(w, "give a host name or IP address and a port from 1 to 65535", http.StatusBadRequest)
		return
	}
	if !paths.start(req.Host, req.Port) {
		http.Error(w, "an analysis is already running", http.StatusConflict)
		return
	}
	writeJSON(w, paths.view())
}
