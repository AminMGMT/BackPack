// Package pathdiag measures the path from this server to one far end and says
// what kind of interference the measurements look like.
//
// It is the step beyond the Connection Test. That one asks which transports
// survive; this one asks why one that does not, does not: is the address
// blackholed, is one port singled out, is the answer a reset rather than
// silence, is the path's packet size too small, is DNS being rewritten. Each
// check is a plain measurement from this machine alone, and each verdict is
// worded as what the measurements look like, never as a certainty — a filter
// cannot be seen from outside, only its effects.
package pathdiag

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Status of one check.
const (
	OK   = "ok"
	Warn = "warn"
	Bad  = "bad"
	Info = "info"
	Skip = "skip"
)

// Check is one measurement and what it showed.
type Check struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Summary  string   `json:"summary"`
	Evidence []string `json:"evidence,omitempty"`
}

// Finding is a conclusion drawn from the checks together.
type Finding struct {
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Advice   string `json:"advice,omitempty"`
}

// Report is the whole analysis.
type Report struct {
	Host     string    `json:"host"`
	Port     string    `json:"port"`
	IP       string    `json:"ip"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished"`
	Checks   []Check   `json:"checks"`
	Findings []Finding `json:"findings"`
}

// Probes are the measurements; a struct so tests can replace them.
type Probes struct {
	Dial    func(ctx context.Context, addr string, timeout time.Duration) (time.Duration, error)
	Ping    func(ctx context.Context, ip string, count int) (PingResult, error)
	PingDF  func(ctx context.Context, ip string, size int) bool
	Resolve func(ctx context.Context, server, name string) ([]string, error)
	Sleep   func(time.Duration)
}

// PingResult is what a series of echo requests showed.
type PingResult struct {
	Sent, Received int
	AvgMs, JitMs   float64
}

// Defaults are the real probes.
func Defaults() Probes {
	return Probes{Dial: dialTime, Ping: pingSeries, PingDF: pingDF, Resolve: resolveVia, Sleep: time.Sleep}
}

func dialTime(ctx context.Context, addr string, timeout time.Duration) (time.Duration, error) {
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	c.Close()
	return time.Since(start), nil
}

var (
	reLoss = regexp.MustCompile(`(\d+) packets transmitted, (\d+) (?:packets )?received`)
	reRTT  = regexp.MustCompile(`= ([\d.]+)/([\d.]+)/([\d.]+)/([\d.]+) ms`)
)

func pingSeries(ctx context.Context, ip string, count int) (PingResult, error) {
	args := []string{"-c", strconv.Itoa(count), "-i", "0.3", "-W", "1", ip}
	if runtime.GOOS == "darwin" {
		args = []string{"-c", strconv.Itoa(count), "-i", "0.3", "-W", "1000", ip}
	}
	out, _ := exec.CommandContext(ctx, "ping", args...).CombinedOutput() // exit status is non-zero on loss
	return parsePing(string(out))
}

func parsePing(out string) (PingResult, error) {
	var r PingResult
	m := reLoss.FindStringSubmatch(out)
	if m == nil {
		return r, errors.New("ping gave no summary")
	}
	r.Sent, _ = strconv.Atoi(m[1])
	r.Received, _ = strconv.Atoi(m[2])
	if t := reRTT.FindStringSubmatch(out); t != nil {
		r.AvgMs, _ = strconv.ParseFloat(t[2], 64)
		r.JitMs, _ = strconv.ParseFloat(t[4], 64)
	}
	return r, nil
}

// pingDF reports whether an echo with payload size and the don't-fragment bit
// got an answer. Linux only; elsewhere it reports false and the check skips.
func pingDF(ctx context.Context, ip string, size int) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "ping", "-c", "1", "-W", "1", "-M", "do", "-s", strconv.Itoa(size), ip).Run() == nil
}

func resolveVia(ctx context.Context, server, name string) ([]string, error) {
	r := &net.Resolver{PreferGo: true}
	if server != "" {
		r.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 2 * time.Second}
			return d.DialContext(ctx, "udp", net.JoinHostPort(server, "53"))
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return r.LookupHost(ctx, name)
}

// Outcome of one TCP connection attempt.
func outcome(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "reset"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "unreachable"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	return "error"
}

// Run takes the measurements. say reports what it is doing.
func Run(ctx context.Context, host, port string, p Probes, say func(string)) Report {
	if say == nil {
		say = func(string) {}
	}
	rep := Report{Host: host, Port: port, Started: time.Now()}
	ip := host
	if net.ParseIP(host) == nil {
		if ips, err := p.Resolve(ctx, "", host); err == nil && len(ips) > 0 {
			ip = ips[0]
		}
	}
	rep.IP = ip

	say("Resolving names")
	rep.Checks = append(rep.Checks, checkDNS(ctx, p))
	say("Pinging " + ip)
	rep.Checks = append(rep.Checks, checkPing(ctx, p, ip))
	say("Opening connections to port " + port)
	tcp := checkTCP(ctx, p, ip, port, 15)
	rep.Checks = append(rep.Checks, tcp)
	say("Trying other ports")
	ports := checkPorts(ctx, p, ip, port)
	rep.Checks = append(rep.Checks, ports)
	say("Measuring the packet size the path carries")
	rep.Checks = append(rep.Checks, checkMTU(ctx, p, ip))

	rep.Findings = conclude(rep.Checks)
	rep.Finished = time.Now()
	return rep
}

func checkDNS(ctx context.Context, p Probes) Check {
	c := Check{ID: "dns", Title: "Name resolution", Status: OK}
	names := []string{"www.google.com", "github.com", "www.wikipedia.org"}
	bad, unanswered := 0, 0
	for _, n := range names {
		sys, e1 := p.Resolve(ctx, "", n)
		pub, e2 := p.Resolve(ctx, "8.8.8.8", n)
		switch {
		case e1 != nil && e2 == nil:
			bad++
			c.Evidence = append(c.Evidence, fmt.Sprintf("%s: this server's resolver failed, a public resolver answered %s", n, strings.Join(first(pub, 2), ", ")))
		case e1 == nil && anyPrivate(sys):
			bad++
			c.Evidence = append(c.Evidence, fmt.Sprintf("%s: this server's resolver answered %s — a private or reserved address", n, strings.Join(first(sys, 2), ", ")))
		case e1 == nil && e2 == nil:
			c.Evidence = append(c.Evidence, fmt.Sprintf("%s: %s (system) · %s (8.8.8.8)", n, strings.Join(first(sys, 1), ""), strings.Join(first(pub, 1), "")))
		case e1 != nil && e2 != nil:
			unanswered++
			c.Evidence = append(c.Evidence, n+": no resolver answered")
		}
	}
	switch {
	case bad > 0:
		c.Status, c.Summary = Bad, fmt.Sprintf("%d of %d names were answered wrongly or not at all by this server's resolver", bad, len(names))
	case unanswered == len(names):
		c.Status, c.Summary = Warn, "no resolver answered"
	default:
		c.Summary = "names resolve normally"
	}
	return c
}

func anyPrivate(ips []string) bool {
	for _, s := range ips {
		ip := net.ParseIP(s)
		if ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast()) {
			return true
		}
	}
	return false
}

func first(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func checkPing(ctx context.Context, p Probes, ip string) Check {
	c := Check{ID: "icmp", Title: "ICMP echo"}
	r, err := p.Ping(ctx, ip, 10)
	if err != nil {
		c.Status, c.Summary = Skip, "ping could not be run here"
		return c
	}
	loss := 0.0
	if r.Sent > 0 {
		loss = 100 * float64(r.Sent-r.Received) / float64(r.Sent)
	}
	c.Evidence = []string{fmt.Sprintf("%d sent, %d answered", r.Sent, r.Received)}
	if r.Received > 0 {
		c.Evidence = append(c.Evidence, fmt.Sprintf("round trip %.0f ms, jitter %.1f ms", r.AvgMs, r.JitMs))
	}
	switch {
	case r.Received == 0:
		c.Status, c.Summary = Bad, "no echo came back"
	case loss > 10:
		c.Status, c.Summary = Warn, fmt.Sprintf("%.0f%% of the echoes were lost", loss)
	default:
		c.Status, c.Summary = OK, fmt.Sprintf("%.0f ms, %.0f%% lost", r.AvgMs, loss)
	}
	return c
}

// tcpTally counts connection outcomes.
type tcpTally struct {
	counts map[string]int
	times  []float64
	n      int
}

func tally(ctx context.Context, p Probes, addr string, n int, gap time.Duration) tcpTally {
	t := tcpTally{counts: map[string]int{}}
	for i := 0; i < n && ctx.Err() == nil; i++ {
		d, err := p.Dial(ctx, addr, 2*time.Second)
		o := outcome(err)
		t.counts[o]++
		t.n++
		if err == nil {
			t.times = append(t.times, float64(d.Microseconds())/1000)
		}
		if i < n-1 && gap > 0 {
			p.Sleep(gap)
		}
	}
	return t
}

func (t tcpTally) describe() string {
	var parts []string
	keys := make([]string, 0, len(t.counts))
	for k := range t.counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%d %s", t.counts[k], k))
	}
	return strings.Join(parts, ", ")
}

func checkTCP(ctx context.Context, p Probes, ip, port string, n int) Check {
	c := Check{ID: "tcp", Title: "TCP connections to port " + port}
	t := tally(ctx, p, net.JoinHostPort(ip, port), n, 300*time.Millisecond)
	ok := t.counts["ok"]
	c.Evidence = []string{fmt.Sprintf("%d attempts: %s", t.n, t.describe())}
	if len(t.times) > 0 {
		sort.Float64s(t.times)
		c.Evidence = append(c.Evidence, fmt.Sprintf("connect time median %.0f ms, slowest %.0f ms", t.times[len(t.times)/2], t.times[len(t.times)-1]))
	}
	switch {
	case t.n == 0:
		c.Status, c.Summary = Skip, "cancelled"
	case ok == t.n:
		c.Status, c.Summary = OK, "every connection opened"
	case ok == 0:
		c.Status, c.Summary = Bad, "no connection opened: "+t.describe()
	default:
		c.Status, c.Summary = Warn, fmt.Sprintf("%d of %d opened", ok, t.n)
	}
	return c
}

func checkPorts(ctx context.Context, p Probes, ip, tunnelPort string) Check {
	c := Check{ID: "ports", Title: "Other ports on the same address"}
	ports := []string{"22", "80", "443", "8443", "2053", "43217"}
	seen := map[string]bool{tunnelPort: true}
	open, closed, silent := 0, 0, 0
	for _, port := range ports {
		if seen[port] {
			continue
		}
		seen[port] = true
		d, err := p.Dial(ctx, net.JoinHostPort(ip, port), 2*time.Second)
		o := outcome(err)
		line := port + ": " + o
		if err == nil {
			line += fmt.Sprintf(" (%.0f ms)", float64(d.Microseconds())/1000)
		}
		c.Evidence = append(c.Evidence, line)
		switch o {
		case "ok":
			open++
		case "refused", "reset":
			closed++
		default:
			silent++
		}
	}
	c.Status = Info
	c.Summary = fmt.Sprintf("%d open, %d refused, %d silent", open, closed, silent)
	return c
}

func checkMTU(ctx context.Context, p Probes, ip string) Check {
	c := Check{ID: "mtu", Title: "Packet size the path carries"}
	if runtime.GOOS != "linux" || p.PingDF == nil {
		c.Status, c.Summary = Skip, "measured on Linux only"
		return c
	}
	if !p.PingDF(ctx, ip, 56) {
		c.Status, c.Summary = Skip, "no answer to a small echo, so a size cannot be measured"
		return c
	}
	lo, hi := 56, 1472
	for lo < hi && ctx.Err() == nil {
		mid := (lo + hi + 1) / 2
		if p.PingDF(ctx, ip, mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	mtu := lo + 28
	c.Evidence = []string{fmt.Sprintf("largest echo that crossed whole: %d bytes of payload", lo)}
	switch {
	case mtu >= 1480:
		c.Status, c.Summary = OK, fmt.Sprintf("path MTU about %d", mtu)
	case mtu >= 1400:
		c.Status, c.Summary = Info, fmt.Sprintf("path MTU about %d, a little under Ethernet's 1500", mtu)
	default:
		c.Status, c.Summary = Warn, fmt.Sprintf("path MTU about %d — small", mtu)
	}
	return c
}

func get(cs []Check, id string) *Check {
	for i := range cs {
		if cs[i].ID == id {
			return &cs[i]
		}
	}
	return nil
}

// conclude reads the checks together.
func conclude(cs []Check) []Finding {
	var out []Finding
	tcp, icmp, ports, mtu, dns := get(cs, "tcp"), get(cs, "icmp"), get(cs, "ports"), get(cs, "mtu"), get(cs, "dns")
	pingDead := icmp != nil && icmp.Status == Bad
	portsOpen := ports != nil && !strings.HasPrefix(ports.Summary, "0 open")
	switch {
	case tcp != nil && tcp.Status == Bad && strings.Contains(tcp.Summary, "refused") && !strings.Contains(tcp.Summary, "timeout"):
		out = append(out, Finding{Bad, "The port answers with a refusal",
			"Every connection to the tunnel port was refused immediately. That is what a closed port looks like, and also what a filter that injects resets looks like: both answer at once, neither stays silent.",
			"Check on the far end that the tunnel is listening on this port. If it is, and other ports connect, a middlebox is answering for it — move the tunnel to another port or another transport."})
	case tcp != nil && tcp.Status == Bad && pingDead && !portsOpen:
		out = append(out, Finding{Bad, "The address looks blackholed",
			"Nothing answers on this address — no echo, no port. The silence is the same from every probe, which is how an address blocked at this server's ISP, or a host that is down, appears.",
			"Check the far server is up from another network. If it is, this address is blocked from here: use another address (a second IP of the same server), or route through an intermediate server."})
	case tcp != nil && tcp.Status == Bad && portsOpen:
		out = append(out, Finding{Bad, "Only the tunnel's port is silent",
			"Other ports on the same address connect, but this one gets no answer at all. A host that is up and a path that is open, with one port singled out, is the signature of a port-based drop.",
			"Move the tunnel to a port that connected in the check above (443 is the most common to be left alone), or to a transport that looks like ordinary web traffic."})
	case tcp != nil && tcp.Status == Warn:
		out = append(out, Finding{Warn, "Connections succeed only some of the time",
			"The tunnel port opens for some attempts and not others while the address stays reachable. Congestion does this, and so does a filter that drops a share of new connections, or one that throttles after a threshold.",
			"Run the Connection Test at a quieter hour and compare. If the share is steady at any hour, treat it as filtering and prefer a transport that keeps one long connection (multiplexed) over many short ones."})
	}
	if icmp != nil && (icmp.Status == Bad || icmp.Status == Warn) && tcp != nil && tcp.Status == OK {
		out = append(out, Finding{Info, "ICMP is dropped or limited, TCP is fine",
			"Echo requests were lost while every TCP connection opened. Many networks drop or rate-limit ICMP without touching anything else.",
			"Do not read the ping loss as the tunnel's loss; the TCP result is the one that matters here."})
	}
	if mtu != nil && mtu.Status == Warn {
		out = append(out, Finding{Warn, "The path carries small packets only",
			mtu.Summary + ". Tunnels add a header to every packet; on a path this narrow, full-size packets are dropped or fragmented, which shows up as stalls on large transfers while small ones work.",
			"Lower the tunnel's MSS / MTU, and make sure ICMP \"fragmentation needed\" is not filtered on either end."})
	}
	if dns != nil && dns.Status == Bad {
		out = append(out, Finding{Bad, "This server's DNS is being rewritten or blocked",
			dns.Summary + ". Answers that are private addresses, or that fail where a public resolver succeeds, are what DNS filtering looks like.",
			"Point the server at a resolver reached over an encrypted channel, or connect to the far end by IP address instead of by name."})
	}
	if dns != nil && dns.Status == Warn {
		out = append(out, Finding{Warn, "Names do not resolve here",
			"No resolver answered, so DNS could not be checked.",
			"Check this server's DNS, or connect by IP address."})
	}
	if len(out) == 0 {
		out = append(out, Finding{OK, "Nothing here looks like interference",
			"The address answers, the tunnel port connects, names resolve and packets of a normal size cross. If a tunnel still fails, the cause is not at the packet or port level — look at the transport itself: the Connection Test shows which transports survive.", ""})
	}
	return out
}
