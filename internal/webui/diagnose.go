package webui

import (
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/alerthist"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/diag"
	"github.com/backpack/backpack/internal/manage"
	"github.com/backpack/backpack/internal/metrics"
)

// The diagnosis: watching for what goes wrong, and writing down when and why.
//
// A background loop looks at every tunnel and at the firewall every few
// seconds and records a finding when something changes: a tunnel goes down or
// comes back, restarts, spends a stretch resending far more than it should, or
// the firewall rules change. Each finding carries the evidence it rests on and
// the cause the loop could work out — or says it could not, rather than
// guessing.

const (
	diagEvery = 15 * time.Second
	// fwLink is how long after a firewall change a tunnel going down is
	// blamed on it in the finding's reason.
	fwLink = 3 * time.Minute
	// resendWindow and resendHigh: more than resendHigh percent of what a
	// tunnel sent over the window had to be sent again.
	resendWindow = 5 * time.Minute
	resendHigh   = 5.0
	resendFloor  = 1000 // segments in the window before the share means anything
)

// diagObs is what the loop saw of one tunnel on one pass.
type diagObs struct {
	Name    string
	State   string // online | offline | stopped
	Detail  string
	Started time.Time // when its service last started; zero if unknown
	Port    string
	KCPLoss float64
	KCPOut  uint64
}

type tunnelMemory struct {
	state   string
	since   time.Time
	started time.Time
	// ring of cumulative (time, sent, resent), kept for resendWindow
	samples []resendSample
}

type resendSample struct {
	at           time.Time
	sent, resent uint64
}

type diagnoser struct {
	tunnels   map[string]*tunnelMemory
	fw        map[string]bool
	fwKnown   bool
	fwChanged time.Time
	fwSummary string
	record    func(diag.Event, time.Duration) bool
}

func newDiagnoser() *diagnoser {
	return &diagnoser{tunnels: map[string]*tunnelMemory{}, record: diag.Record}
}

// step takes one pass. rules is the normalised firewall ruleset, nil when it
// could not be read; alerts are the recent messages of the watchdog, used to
// say who restarted a tunnel; resent reads a tunnel's cumulative counters.
func (d *diagnoser) step(now time.Time, obs []diagObs, rules map[string]bool, alerts []alerthist.Event, resent func(string) (sent, again uint64, ok bool)) {
	d.firewall(now, obs, rules)
	keep := map[string]bool{}
	for _, o := range obs {
		keep[o.Name] = true
		m := d.tunnels[o.Name]
		if m == nil {
			// First sight: a baseline, not a finding.
			d.tunnels[o.Name] = &tunnelMemory{state: o.State, since: now, started: o.Started}
			m = d.tunnels[o.Name]
		} else {
			d.stateChange(now, o, m)
			d.restart(now, o, m, alerts)
		}
		d.resend(now, o, m, resent)
	}
	for n := range d.tunnels {
		if !keep[n] {
			delete(d.tunnels, n)
		}
	}
}

func (d *diagnoser) stateChange(now time.Time, o diagObs, m *tunnelMemory) {
	if o.State == m.state {
		return
	}
	prev, was := m.state, m.since
	m.state, m.since = o.State, now
	switch {
	case o.State == "online":
		d.record(diag.Event{Time: now, Tunnel: o.Name, Kind: "up", Severity: diag.Good,
			Summary:  fmt.Sprintf("%s is back after %s", o.Name, span(now.Sub(was))),
			Evidence: []string{"was " + prev + " for " + span(now.Sub(was))}}, 0)
	case o.State == "stopped":
		d.record(diag.Event{Time: now, Tunnel: o.Name, Kind: "stopped", Severity: diag.Info,
			Summary:  o.Name + " was stopped",
			Reason:   "its service is not running — stopped by hand, or it exited and was not restarted",
			Evidence: nonEmpty("state: "+o.State, o.Detail)}, 0)
	default:
		reason := "its service is running but the other end is not answering"
		if o.Detail != "" {
			reason = o.Detail
		}
		ev := nonEmpty("state: online → "+o.State, o.Detail)
		if !d.fwChanged.IsZero() && now.Sub(d.fwChanged) < fwLink {
			reason += fmt.Sprintf(" — the firewall rules changed %s earlier, which may be the cause (%s)",
				span(now.Sub(d.fwChanged)), d.fwSummary)
			ev = append(ev, "firewall changed "+span(now.Sub(d.fwChanged))+" before")
		}
		d.record(diag.Event{Time: now, Tunnel: o.Name, Kind: "down", Severity: diag.Bad,
			Summary: o.Name + " went " + o.State, Reason: reason, Evidence: ev}, 5*time.Minute)
	}
}

func (d *diagnoser) restart(now time.Time, o diagObs, m *tunnelMemory, alerts []alerthist.Event) {
	if o.Started.IsZero() || m.started.IsZero() || !o.Started.After(m.started.Add(time.Second)) {
		m.started = o.Started
		return
	}
	m.started = o.Started
	reason := "restarted by hand, by an edit, or by the service manager — the watchdog has no record of it"
	ev := []string{"service started " + o.Started.Format("15:04:05")}
	for i := len(alerts) - 1; i >= 0; i-- {
		a := alerts[i]
		if now.Sub(a.Time) > 3*time.Minute || !strings.Contains(a.Message, o.Name) {
			continue
		}
		reason = "the watchdog restarted it"
		ev = append(ev, a.Message)
		break
	}
	d.record(diag.Event{Time: now, Tunnel: o.Name, Kind: "restart", Severity: diag.Warn,
		Summary: o.Name + " restarted", Reason: reason, Evidence: ev}, time.Minute)
}

func (d *diagnoser) resend(now time.Time, o diagObs, m *tunnelMemory, resent func(string) (uint64, uint64, bool)) {
	sent, again, ok := resent(o.Name)
	if o.KCPOut > 0 {
		sent, again, ok = o.KCPOut, uint64(o.KCPLoss*float64(o.KCPOut)/100), true
	}
	if !ok {
		return
	}
	m.samples = append(m.samples, resendSample{now, sent, again})
	cut := 0
	for cut < len(m.samples)-1 && now.Sub(m.samples[cut].at) > resendWindow {
		cut++
	}
	m.samples = m.samples[cut:]
	first := m.samples[0]
	if sent < first.sent || again < first.resent {
		m.samples = m.samples[len(m.samples)-1:] // a counter went back: a restart
		return
	}
	ds, dr := sent-first.sent, again-first.resent
	if ds < resendFloor {
		return
	}
	pct := 100 * float64(dr) / float64(ds)
	if pct < resendHigh {
		return
	}
	d.record(diag.Event{Time: now, Tunnel: o.Name, Kind: "resend", Severity: diag.Warn,
		Summary: fmt.Sprintf("%s is resending %.1f%% of what it sends", o.Name, pct),
		Reason:  "segments are not being acknowledged in time: the path is dropping or badly delaying packets, which is what throttling, a congested route or a filter that drops selectively look like from here",
		Evidence: []string{
			fmt.Sprintf("last %s: %d segments sent, %d sent again", span(now.Sub(first.at)), ds, dr),
		}}, 30*time.Minute)
}

// firewall compares the ruleset with the last one seen.
func (d *diagnoser) firewall(now time.Time, obs []diagObs, rules map[string]bool) {
	if rules == nil {
		return
	}
	if !d.fwKnown {
		d.fw, d.fwKnown = rules, true
		return
	}
	var added, removed []string
	for r := range rules {
		if !d.fw[r] {
			added = append(added, r)
		}
	}
	for r := range d.fw {
		if !rules[r] {
			removed = append(removed, r)
		}
	}
	d.fw = rules
	if len(added)+len(removed) == 0 {
		return
	}
	sort.Strings(added)
	sort.Strings(removed)
	var ports []string
	for _, o := range obs {
		if o.Port != "" {
			ports = append(ports, o.Port)
		}
	}
	summary, reason := classifyRules(added, removed, ports)
	d.fwChanged, d.fwSummary = now, summary
	ev := []string{fmt.Sprintf("%d rule(s) added, %d removed", len(added), len(removed))}
	for i, r := range added {
		if i == 6 {
			ev = append(ev, fmt.Sprintf("… and %d more added", len(added)-6))
			break
		}
		ev = append(ev, "+ "+clip(r, 160))
	}
	for i, r := range removed {
		if i == 4 {
			ev = append(ev, fmt.Sprintf("… and %d more removed", len(removed)-4))
			break
		}
		ev = append(ev, "- "+clip(r, 160))
	}
	sev := diag.Info
	if strings.Contains(reason, "may block") || strings.Contains(reason, "may limit") {
		sev = diag.Warn
	}
	d.record(diag.Event{Time: now, Kind: "firewall", Severity: sev,
		Summary: "The firewall rules changed — " + summary, Reason: reason, Evidence: ev}, 0)
}

var (
	reDrop  = regexp.MustCompile(`(?i)\b(drop|reject)\b`)
	reLimit = regexp.MustCompile(`(?i)\b(limit|hashlimit|connlimit|recent)\b`)
)

// classifyRules says, from the lines that were added, what kind of change it
// was and whether it touches the tunnels' ports.
func classifyRules(added, removed, ports []string) (summary, reason string) {
	var touches []string
	drops, limits := 0, 0
	for _, r := range added {
		for _, p := range ports {
			if regexp.MustCompile(`(?:dport|sport|dports|port)[ =]+(?:\{[^}]*)?\b` + regexp.QuoteMeta(p) + `\b`).MatchString(r) {
				touches = appendUnique(touches, p)
			}
		}
		if reDrop.MatchString(r) {
			drops++
		}
		if reLimit.MatchString(r) {
			limits++
		}
	}
	switch {
	case len(touches) > 0 && drops > 0:
		return fmt.Sprintf("a drop rule on tunnel port %s", strings.Join(touches, ", ")),
			"a rule that drops or rejects traffic on a tunnel's own port was added; it may block that tunnel"
	case len(touches) > 0 && limits > 0:
		return fmt.Sprintf("a rate limit on tunnel port %s", strings.Join(touches, ", ")),
			"a rate or connection limit on a tunnel's own port was added; it may limit that tunnel and show up as resending and falling speed"
	case len(touches) > 0:
		return fmt.Sprintf("rules naming tunnel port %s", strings.Join(touches, ", ")),
			"the new rules mention a tunnel's port; check that they accept it"
	case drops > 0:
		return "drop rules were added", "drop or reject rules were added that do not name a tunnel port; they may block traffic the tunnels depend on, such as established connections or ICMP for path MTU"
	case limits > 0:
		return "rate limits were added", "rate limits were added that do not name a tunnel port; they may limit it if the tunnel's traffic matches"
	case len(removed) > 0 && len(added) == 0:
		return "rules were removed", "rules were removed; a rule that allowed a tunnel's traffic may be gone"
	}
	return "rules were added or changed", "the change does not name a tunnel port or drop anything by its text; if a tunnel fails after it, read the added rules"
}

func appendUnique(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, v := range s {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func span(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

var (
	reCounters = regexp.MustCompile(`\[\d+:\d+\]|counter packets \d+ bytes \d+|packets \d+ bytes \d+`)
	reSpaces   = regexp.MustCompile(`\s+`)
)

// normaliseRules turns a ruleset dump into a set of lines with the counters
// taken out, so that traffic does not read as a change.
func normaliseRules(dump string) map[string]bool {
	out := map[string]bool{}
	for _, l := range strings.Split(dump, "\n") {
		l = strings.TrimSpace(reCounters.ReplaceAllString(l, ""))
		l = reSpaces.ReplaceAllString(l, " ")
		if l == "" || strings.HasPrefix(l, "#") || l == "}" || l == "COMMIT" {
			continue
		}
		out[l] = true
	}
	return out
}

// readFirewall reads the ruleset from nftables, else iptables; nil when
// neither can be read here (not root, or neither installed).
func readFirewall() map[string]bool {
	for _, c := range [][]string{{"nft", "list", "ruleset"}, {"iptables-save"}, {"ip6tables-save"}} {
		if out, err := exec.Command(c[0], c[1:]...).Output(); err == nil && len(out) > 0 {
			return normaliseRules(string(out))
		}
	}
	return nil
}

func observeForDiagnosis() []diagObs {
	tunnels := manage.List()
	health := manage.AllHealth()
	units := make([]string, 0, len(tunnels))
	for _, t := range tunnels {
		units = append(units, t.Service)
	}
	since := serviceSince(units)
	var out []diagObs
	for _, t := range tunnels {
		h := health[t.Name]
		o := diagObs{Name: t.Name, State: h.State, Detail: h.Detail, Started: since[t.Service]}
		if !manage.DialsOut(t) {
			_, o.Port = splitHostPort(t.Addr)
		}
		if snap, err := metrics.Read(app.ConfigDir, t.Name); err == nil && snap.KCP != nil {
			o.KCPOut, o.KCPLoss = snap.KCP.PacketsOut, snap.KCP.LossPercent()
		}
		out = append(out, o)
	}
	return out
}

// runDiagnosis keeps watching until stop closes.
func runDiagnosis(stop <-chan struct{}) {
	d := newDiagnoser()
	resent := func(name string) (uint64, uint64, bool) {
		r, ok := retransTotals().get(name)
		return r.SegsOut, r.Retrans, ok && r.SegsOut > 0
	}
	pass := func() {
		d.step(time.Now(), observeForDiagnosis(), readFirewall(), alerthist.Load().Events, resent)
	}
	pass()
	tick := time.NewTicker(diagEvery)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			pass()
		}
	}
}
