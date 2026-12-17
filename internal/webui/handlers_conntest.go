package webui

// The Connection Test, from the browser.
//
// The menu's Connection Test (main menu → 0) is the one tool that says which
// transports survive the path between two particular servers, and it only
// existed in a terminal. The panel runs on the Iran server, which is the side
// that starts a test and judges it, so this is that side: start the test
// tunnels, hand the operator the one line to paste on the kharej, wait for it
// to check in, and show the rows filling as each tunnel is tried.
//
// It is the menu's own sequence — StartConnTestIran, Joined, Run, Fetched,
// Close — run in the background and read back by polling, because a test
// takes minutes and a request must not.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/backpack/backpack/internal/manage"
	"github.com/backpack/backpack/internal/utils"
)

// conntestState is where a test is.
const (
	ctIdle     = "idle"
	ctStarting = "starting"
	ctWaiting  = "waiting" // for the kharej to check in
	ctRunning  = "running"
	ctFinished = "done"
	ctFailed   = "failed"
	ctStopped  = "stopped"
)

// conntestRow is one tunnel under test, as the browser draws it.
type conntestRow struct {
	Kind       string  `json:"kind"`
	Tr         string  `json:"tr"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Detail     string  `json:"detail,omitempty"`
	OK         int     `json:"ok"`
	Tried      int     `json:"tried"`
	Total      int     `json:"total"`
	RTTms      int     `json:"rtt,omitempty"`
	Mbps       float64 `json:"mbps,omitempty"`
	UploadMbps float64 `json:"uploadMbps,omitempty"`
	// The best second of either direction; see manage.ConnTestResult.
	PeakMbps       float64 `json:"peakMbps,omitempty"`
	UploadPeakMbps float64 `json:"uploadPeakMbps,omitempty"`
	Phase          string  `json:"phase,omitempty"`
	Connect        float64 `json:"connect,omitempty"`
	// What a gaming row is judged on; see manage.ConnTestResult.
	Gaming   bool    `json:"gaming,omitempty"`
	JitterMs int     `json:"jitterMs,omitempty"`
	WorstMs  int     `json:"worstMs,omitempty"`
	LossPct  float64 `json:"lossPct,omitempty"`
}

// conntestView is the whole state, as GET /api/conntest answers it.
type conntestPath struct {
	Host    string              `json:"host"`
	Family  string              `json:"family"`
	State   string              `json:"state"`
	Error   string              `json:"error,omitempty"`
	Kharej  string              `json:"kharej,omitempty"`
	Rows    []conntestRow       `json:"rows,omitempty"`
	Best    manage.ConnTestBest `json:"best"`
	Started int64               `json:"started,omitempty"`
}

type conntestView struct {
	Addresses []manage.ConnTestAddress `json:"addresses"`
	Paths     []conntestPath           `json:"paths,omitempty"`
	State     string                   `json:"state"`
	Host      string                   `json:"host,omitempty"`
	Preset    string                   `json:"preset,omitempty"`
	Link      string                   `json:"link,omitempty"`
	Command   string                   `json:"command,omitempty"`
	Install   string                   `json:"install,omitempty"`
	Kharej    string                   `json:"kharej,omitempty"`
	Error     string                   `json:"error,omitempty"`
	Started   int64                    `json:"started,omitempty"`
	Deadline  int64                    `json:"deadline,omitempty"` // unix: when waiting gives up
	Ran       int64                    `json:"ran,omitempty"`      // unix: when the kharej joined and the test began
	Ends      int64                    `json:"ends,omitempty"`     // unix: about when the running test is judged
	Finished  int64                    `json:"finished,omitempty"`
	Rows      []conntestRow            `json:"rows,omitempty"`
	Best      *manage.ConnTestBest     `json:"best,omitempty"`
	// What the form starts from.
	DefaultHost string `json:"defaultHost,omitempty"`
	Root        bool   `json:"root"`
	// Transports are what a test can be limited to, as the form offers them;
	// served so the page does not carry a second copy of the list. Only is what
	// the running test was limited to, if it was.
	Transports []conntestChoice `json:"transports,omitempty"`
	Only       []string         `json:"only,omitempty"`
	// Gaming is a run judged on latency, with no speed test.
	Gaming bool `json:"gaming,omitempty"`
}

type conntestChoice struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Direct bool   `json:"direct,omitempty"`
}

// conntestRunner holds the one test this panel can run at a time. Two at once
// would measure each other, which is the reason the menu runs one too.
type conntestRunner struct {
	mu     sync.Mutex
	v      conntestView
	cancel context.CancelFunc
}

func (c *conntestRunner) view() conntestView {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.v
	v.Rows = append([]conntestRow(nil), c.v.Rows...)
	v.Paths = append([]conntestPath(nil), c.v.Paths...)
	for i := range v.Paths {
		v.Paths[i].Rows = append([]conntestRow(nil), v.Paths[i].Rows...)
	}
	if v.State == "" {
		v.State = ctIdle
	}
	v.Root = os.Geteuid() == 0
	return v
}

func (c *conntestRunner) update(f func(v *conntestView)) {
	c.mu.Lock()
	f(&c.v)
	c.mu.Unlock()
}

func (c *conntestRunner) busy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.v.State {
	case ctStarting, ctWaiting, ctRunning:
		return true
	}
	return false
}

func (c *conntestRunner) stop() {
	c.mu.Lock()
	cancel := c.cancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func rowOf(r manage.ConnTestResult) conntestRow {
	return conntestRow{
		Kind: r.Kind, Tr: r.Transport, Name: manage.ConnTestNameOf(r.Kind, r.Transport),
		Status: r.Status, Detail: r.Detail, OK: r.OK, Tried: r.Tried, Total: r.Total,
		RTTms: r.RTTms, Mbps: r.Mbps, Connect: r.Connect,
		UploadMbps: r.UploadMbps, Phase: r.Phase,
		PeakMbps: r.PeakMbps, UploadPeakMbps: r.UploadPeakMbps,
		Gaming: r.Gaming, JitterMs: r.JitterMs, WorstMs: r.WorstMs, LossPct: r.LossPct,
	}
}

// start begins a test in the background and returns once the test tunnels are
// up and the link exists, or they could not be started.
func (c *conntestRunner) start(parent context.Context, hosts []string, preset string, only []string, gaming bool) error {
	ctx, cancel := context.WithCancel(parent)
	c.mu.Lock()
	if c.v.State == ctStarting || c.v.State == ctWaiting || c.v.State == ctRunning {
		c.mu.Unlock()
		cancel()
		return fmt.Errorf("a connection test is already running — stop it first")
	}
	c.cancel = cancel
	c.v = conntestView{State: ctStarting, Host: hosts[0], Preset: preset, Only: only, Gaming: gaming, Started: time.Now().Unix()}
	c.mu.Unlock()
	suite, link, err := manage.StartConnTestSuite(manage.ConnTestOptions{
		Context: ctx, Preset: preset, Direct: os.Geteuid() == 0, SpoofSrc: manage.ConnTestSpoofSource,
		Only: only, Gaming: gaming,
	}, hosts)
	if err != nil {
		cancel()
		c.update(func(v *conntestView) { v.State, v.Error, v.Finished = ctFailed, err.Error(), time.Now().Unix() })
		return err
	}
	c.update(func(v *conntestView) {
		v.State, v.Link = ctWaiting, link
		v.Command = "sudo backpack link apply '" + link + "'"
		v.Install = manage.InstallCommand(link)
		v.Deadline = time.Now().Add(manage.ConnTestJoinWait()).Unix()
	})
	go func() {
		defer cancel()
		defer suite.Close()
		paths := suite.Run(ctx, func(paths []manage.ConnTestPath) {
			c.update(func(v *conntestView) {
				v.Paths = nil
				active := -1
				for i, p := range paths {
					item := conntestPath{Host: p.Host, Family: p.Family, State: p.State, Error: p.Error, Kharej: p.Kharej, Best: p.Best, Started: p.Started}
					for _, r := range p.Rows {
						item.Rows = append(item.Rows, rowOf(r))
					}
					v.Paths = append(v.Paths, item)
					if p.State == "running" {
						active = i
					}
				}
				if active >= 0 {
					p := v.Paths[active]
					v.State, v.Host, v.Kharej, v.Rows = ctRunning, p.Host, p.Kharej, append([]conntestRow(nil), p.Rows...)
					v.Ran = p.Started
					run := manage.ConnTestRunTime()
					if v.Gaming {
						run = manage.ConnTestGamingRunTime()
					}
					v.Ends = time.Unix(p.Started, 0).Add(run).Unix()
					phases := make([]string, len(p.Rows))
					for i, r := range p.Rows {
						phases[i] = r.Phase
					}
					if left := manage.ConnTestSpeedLeft(phases); left > 0 {
						v.Ends = time.Now().Add(left + 15*time.Second).Unix()
					}
				} else {
					v.State = ctWaiting
					v.Deadline = time.Now().Add(manage.ConnTestJoinWait()).Unix()
				}
			})
		})
		if err := manage.SaveConnTestHistory("iran", preset, paths, ctx.Err() == nil); err != nil {
			utils.NewLogger("info").Warnf("could not save the connection test history: %v", err)
		}
		best := manage.ConnTestSuiteBest(paths)
		c.update(func(v *conntestView) {
			v.State, v.Finished = ctFinished, time.Now().Unix()
			completed := false
			for _, p := range paths {
				if p.State == "done" {
					completed = true
				}
			}
			if !completed {
				v.State, v.Error = ctFailed, "No selected path completed; inspect each path's coordinator or preparation error. Tunnel protocols were not measured on unavailable paths."
			}
			if ctx.Err() != nil {
				v.State, v.Error = ctStopped, ""
			}
			if best.Transport != "" {
				v.Best = &best
			}
		})
	}()
	return nil
}

// handleConnTest is GET for the state, POST action=start|stop.
func (s *server) handleConnTest(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		v := s.conntest.view()
		v.Addresses = manage.ConnTestAddresses()
		for _, c := range manage.ConnTestTransports(os.Geteuid() == 0) {
			v.Transports = append(v.Transports, conntestChoice{ID: c.ID, Name: c.Name, Direct: c.Direct})
		}
		if len(v.Addresses) > 0 {
			v.DefaultHost = v.Addresses[0].Host
		}
		writeJSON(w, v)
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "could not read the request", http.StatusBadRequest)
			return
		}
		switch r.FormValue("action") {
		case "start":
			if s.conntest.busy() {
				http.Error(w, "a connection test is already running — stop it first", http.StatusConflict)
				return
			}
			host := strings.TrimSpace(r.FormValue("host"))
			mode := r.FormValue("path")
			v4, v6 := r.FormValue("ipv4"), r.FormValue("ipv6")
			resolveCtx := r.Context()
			hosts, err := manage.ConnTestHosts(resolveCtx, mode, host, v4, v6)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			preset := strings.ToLower(strings.TrimSpace(r.FormValue("preset")))
			ctx := s.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			var only []string
			for _, n := range strings.Split(r.FormValue("only"), ",") {
				if n = strings.TrimSpace(n); n != "" {
					only = append(only, n)
				}
			}
			gaming := false
			switch r.FormValue("mode") {
			case "full", "":
			case "gaming":
				gaming = true
			default:
				http.Error(w, "mode must be full or gaming", http.StatusBadRequest)
				return
			}
			if err := s.conntest.start(ctx, hosts, preset, only, gaming); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, s.conntest.view())
		case "stop":
			s.conntest.stop()
			writeJSON(w, s.conntest.view())
		default:
			http.Error(w, "action must be start or stop", http.StatusBadRequest)
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleConnTestHistory serves the saved tests: the recent runs and each
// transport compared across them, as the menu's "Test history" prints them.
// A history that cannot be read in full still answers with what could be.
func (s *server) handleConnTestHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	v, err := manage.ConnTestHistory()
	out := struct {
		manage.ConnTestHistoryView
		Warning string `json:"warning,omitempty"`
	}{ConnTestHistoryView: v}
	if err != nil {
		out.Warning = err.Error()
	}
	writeJSON(w, out)
}
