package manage

import (
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// The Connection Test's table, drawn while the test runs.
//
// Each tunnel is one row, and a row changes as its echoes come back: STATUS is
// a bar filled by the echoes sent so far — progress from the test itself, not
// an animation — then the speed test, then the verdict with the most the
// tunnel carried each way. Only lines that changed are rewritten, in place, so
// the screen does not flicker with seventeen tunnels reporting at once, and the
// region is kept inside the terminal: a line that has scrolled off, or one that
// wrapped, cannot be rewritten where it was.
//
// When the test ends the table is set out once more as the verdict: the rows
// grouped STEADY, UNSTABLE, DOWN and NOT RUN, the steady ones fastest first.

// ctBarSegments is how many segments a bar has.
const ctBarSegments = 8

// ctTransportNames are the names the menus use.
var ctTransportNames = map[string]string{
	"tcp": "TCP", "tcpmux": "TCP MUX", "stealth": "Stealth", "pck": "PCK",
	"ws": "WS", "wss": "WSS", "wsmux": "WS MUX", "wssmux": "WSS MUX",
	"kcp": "KCP FEC", "quic": "QUIC", "udp": "UDP", "xdi": "xDi", ctXdiFEC: "xDi + FEC", "sni": "SNI", "gre": "GRE",
	"awg": "AmneziaWG", "kernel-fou-gre": "Kernel FOU-GRE", "kernel-gue-ipip": "Kernel GUE-IPIP", "kernel-ipip": "Kernel IPIP", "kernel-sit": "Kernel SIT", "kernel-xgre": "Kernel xGRE",
	"naive": "Native", "xhttp": "XHTTP", "vision": "Vision", "sudoku": "Sudoku", "ledger": "Ledger", "tide": "Tide", "chameleon": "Chameleon", ctStripe: "TCP MUX + Stripe",
	ctSpoofToKharej: "Iran→Kharej", ctSpoofToIran: "Kharej→Iran",
}

// ctNameOf is ctName for a row of the given kind: the reverse xdi is xDiRvs,
// as the setup menu calls it, and the direct carrier stays xDi.
func ctNameOf(kind, tr string) string {
	if kind == "reverse" && tr == "xdi" {
		return "xDiRvs"
	}
	return ctName(tr)
}

func ctName(tr string) string {
	if n, ok := ctTransportNames[tr]; ok {
		return n
	}
	return strings.ToUpper(tr)
}

func ctKind(kind string) string {
	if kind == "" {
		return ""
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}

// ctBar is a bar filled to share (0–1), with the percentage beside it.
func ctBar(share float64) string {
	share = math.Max(0, math.Min(1, share))
	filled := int(math.Round(share * ctBarSegments))
	return fmt.Sprintf("%s%s %3d%%", strings.Repeat("▰", filled),
		strings.Repeat("▱", ctBarSegments-filled), int(math.Round(share*100)))
}

func ctEmoji(status string) string {
	switch status {
	case ctOK:
		return "🟢"
	case ctDown:
		return "🔴"
	case ctSkipped:
		return "⚪"
	default: // testing, unstable
		return "🟡"
	}
}

// ctRowName is a row's tunnel as the tables print it: "Reverse TCP MUX".
func ctRowName(r ConnTestResult) string {
	return ctKind(r.Kind) + " " + ctNameOf(r.Kind, r.Transport)
}

// ctRTT is a row's round trip, or a dash where there is none to show: the
// spoofing probes carry no reply.
func ctRTT(r ConnTestResult) string {
	switch {
	case r.Kind == "spoof":
		return "—"
	case r.RTTms > 0:
		return fmt.Sprintf("%dms", r.RTTms)
	case r.OK > 0:
		return "<1ms"
	}
	return "—"
}

// ctRate is a speed in Mb/s, or a dash where none was measured.
func ctRate(mbps float64) string {
	if mbps <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f", mbps)
}

// ctMaxRates is the most a tunnel carried each way. A sustained figure above
// the best second (an older Iran server sends no peak) is the maximum then.
func ctMaxRates(r ConnTestResult) (down, up float64) {
	return max(r.PeakMbps, r.Mbps), max(r.UploadPeakMbps, r.UploadMbps)
}

// ctEchoCount is the echoes of a row out of all it is sent: those sent so far
// while it is being checked, those that came back after.
func ctEchoCount(r ConnTestResult) (done, total int) {
	total = r.Total
	if total <= 0 {
		total = connTestSoak
	}
	if r.Status == ctTesting {
		return r.Tried, total
	}
	return r.OK, total
}

// The live table: mark, tunnel, round trip, echoes, status, and the last two
// columns — maximum speeds, or jitter and loss in gaming mode. Every emoji here
// takes two columns.
const ctLiveFormat = "%s %-24s %6s %7s  %-13s %7s %7s"

func ctLiveHeader(gaming bool) string {
	a, b := "MAX ↓", "MAX ↑"
	if gaming {
		a, b = "JITTER", "LOSS"
	}
	return fmt.Sprintf(ctLiveFormat, "  ", "TRANSPORT", "PING", "ECHOES", "STATUS", a, b)
}

// ctLiveStatus is the bar while a row's echoes are going, and a word after.
func ctLiveStatus(r ConnTestResult) string {
	switch {
	case r.Phase == "speed":
		return "SPEED TEST"
	case r.Phase == "speed-queued":
		return "QUEUED"
	case r.Status == ctTesting:
		done, total := ctEchoCount(r)
		return ctBar(float64(done) / float64(total))
	}
	return strings.ToUpper(r.Status)
}

// ctRow is one tunnel's line in the live table.
func ctRow(r ConnTestResult) string {
	if r.Status == ctSkipped {
		return strings.TrimRight(fmt.Sprintf(ctLiveFormat, ctEmoji(r.Status), ctRowName(r), "", "", "SKIPPED", "", ""), " ")
	}
	done, total := ctEchoCount(r)
	rtt, a, b := "", "", ""
	if r.RTTms > 0 {
		rtt = ctRTT(r)
	}
	switch {
	case r.Gaming && r.Status != ctTesting && r.OK > 0:
		a, b = fmt.Sprintf("±%dms", r.JitterMs), fmt.Sprintf("%.1f%%", r.LossPct)
	case !r.Gaming && r.Mbps > 0:
		down, up := ctMaxRates(r)
		a, b = ctRate(down), ctRate(up)
	}
	return strings.TrimRight(fmt.Sprintf(ctLiveFormat, ctEmoji(r.Status), ctRowName(r), rtt,
		fmt.Sprintf("%d/%d", done, total), ctLiveStatus(r), a, b), " ")
}

// ctProgress is the line over the live table: which part of the test is
// running, and for how long it has been.
func ctProgress(rows []ConnTestResult, elapsed time.Duration) string {
	checking, total, queued, running := 0, 0, 0, ""
	for _, r := range rows {
		if r.Status == ctSkipped {
			continue
		}
		total++
		switch {
		case r.Phase == "speed":
			running = ctRowName(r)
		case r.Phase == "speed-queued":
			queued++
		case r.Status == ctTesting:
			checking++
		}
	}
	s := "Finishing…"
	switch {
	case checking > 0:
		s = fmt.Sprintf("Checking stability · %d of %d done", total-checking, total)
	case running != "":
		s = fmt.Sprintf("Speed test · %s · %d waiting", running, queued)
	case queued > 0:
		s = fmt.Sprintf("Speed test · %d waiting", queued)
	}
	if elapsed > 0 {
		s += fmt.Sprintf(" · %d:%02d", int(elapsed.Minutes()), int(elapsed.Seconds())%60)
	}
	return s
}

// ctFit keeps the live rows inside room lines. What is left out is what there
// is least to watch in, and it is counted on the last line. The rows kept stay
// in their own order.
func ctFit(rows []ConnTestResult, room int) (shown []ConnTestResult, more string) {
	if len(rows) <= room {
		return rows, ""
	}
	keep := max(room-1, 1)
	labels := []string{"in speed test", "checking", "done", "queued", "unstable", "down", "skipped"}
	rank := func(r ConnTestResult) int {
		switch {
		case r.Phase == "speed":
			return 0
		case r.Phase == "speed-queued":
			return 3
		}
		switch r.Status {
		case ctTesting:
			return 1
		case ctOK:
			return 2
		case ctDown:
			return 5
		case ctSkipped:
			return 6
		}
		return 4
	}
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return rank(rows[order[a]]) < rank(rows[order[b]]) })
	kept := append([]int(nil), order[:keep]...)
	sort.Ints(kept)
	for _, i := range kept {
		shown = append(shown, rows[i])
	}
	left := make([]int, len(labels))
	for _, i := range order[keep:] {
		left[rank(rows[i])]++
	}
	var parts []string
	for i, n := range left {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, labels[i]))
		}
	}
	return shown, fmt.Sprintf("   + %d more: %s", len(rows)-keep, strings.Join(parts, ", "))
}

// ctClipColumns cuts a line to fit a terminal width columns wide.
func ctClipColumns(s string, width int) string {
	if width <= 0 {
		return s
	}
	used := 0
	for i, r := range s {
		n := 1
		switch r {
		case '🟢', '🟡', '🔴', '⚪':
			n = 2
		}
		if used+n > width-1 {
			return s[:i]
		}
		used += n
	}
	return s
}

func ctRule() string { return strings.Repeat("─", 76) }

// The verdict's columns: mark, tunnel, round trip, echoes, then maximum and
// average speed each way.
const (
	ctVerdictFormat = "%s %-24s %6s %7s %8s %7s %8s %7s"
	ctGamingFormat  = "%s %-24s %6s %7s %8s %7s %7s"
)

// ConnTestTable is the verdict as text.
func ConnTestTable(results []ConnTestResult) string {
	var b strings.Builder
	gaming := false
	count := map[string]int{}
	for _, r := range results {
		gaming = gaming || r.Gaming
		switch r.Status {
		case ctOK, ctDown, ctSkipped:
			count[r.Status]++
		default:
			count[ctUnstable]++
		}
	}
	parts := []string{fmt.Sprintf("%d steady", count[ctOK])}
	for _, s := range [][2]string{{ctUnstable, "unstable"}, {ctDown, "down"}, {ctSkipped, "not run"}} {
		if n := count[s[0]]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, s[1]))
		}
	}
	b.WriteString(strings.Join(parts, " · ") + "\n\n")

	line := func(format string, cells ...any) {
		b.WriteString(strings.TrimRight(fmt.Sprintf(format, cells...), " ") + "\n")
	}
	steadyTitle := "STEADY — fastest first, by average speed"
	if gaming {
		steadyTitle = "STEADY — lowest latency first"
		line(ctGamingFormat, "  ", "TRANSPORT", "PING", "ECHOES", "JITTER", "WORST", "LOSS")
	} else {
		line("%-42s %16s %16s", "", "MAX (Mbps)", "AVERAGE (Mbps)")
		line(ctVerdictFormat, "  ", "TRANSPORT", "PING", "ECHOES", "DOWN", "UP", "DOWN", "UP")
	}
	heading, unmeasured := "", false
	for _, group := range ctGroups(results) {
		title := "UNSTABLE"
		switch group[0].Status {
		case ctOK:
			title = steadyTitle
		case ctDown:
			title = "DOWN"
		case ctSkipped:
			title = "NOT RUN"
		}
		if title != heading {
			heading = title
			b.WriteString("\n" + title + "\n")
		}
		for _, r := range group {
			done, total := ctEchoCount(r)
			echoes := fmt.Sprintf("%d/%d", done, total)
			switch {
			case r.Status == ctSkipped:
				line("%s %s", ctEmoji(r.Status), ctRowName(r))
			case gaming && r.OK > 0:
				line(ctGamingFormat, ctEmoji(r.Status), ctRowName(r), ctRTT(r), echoes,
					fmt.Sprintf("±%dms", r.JitterMs), fmt.Sprintf("%dms", r.WorstMs), fmt.Sprintf("%.1f%%", r.LossPct))
			case !gaming && r.Status == ctOK:
				down, up := ctMaxRates(r)
				unmeasured = unmeasured || r.Mbps <= 0
				line(ctVerdictFormat, ctEmoji(r.Status), ctRowName(r), ctRTT(r), echoes,
					ctRate(down), ctRate(up), ctRate(r.Mbps), ctRate(r.UploadMbps))
			default:
				line("%s %-24s %6s %7s", ctEmoji(r.Status), ctRowName(r), ctRTT(r), echoes)
			}
		}
	}
	if count[ctOK] == 0 {
		b.WriteString("\nNothing carried traffic steadily between these two servers. See the\n" +
			"statuses and notes for setup errors, interruption or path failures.\n")
	}
	if unmeasured {
		b.WriteString("\n— : no speed figure; UDP tunnels and spoofing checks are not speed tested.\n")
	}
	// Why, where the table alone cannot say: a spoofing check that failed, and
	// anything that was not run.
	var notes []string
	for _, r := range results {
		if r.Detail != "" && r.Status != ctOK {
			notes = append(notes, fmt.Sprintf("%s %s: %s", ctEmoji(r.Status), ctRowName(r), r.Detail))
		}
	}
	if len(notes) > 0 {
		b.WriteString("\nNOTES\n" + strings.Join(notes, "\n") + "\n")
	}
	ctHTTPSNotes(&b, results)
	return b.String()
}

func ctHTTPSNotes(out io.Writer, results []ConnTestResult) {
	shown := false
	for _, r := range results {
		if r.Kind != "reverse" || !managedTransport(r.Transport) || r.Status == ctSkipped || r.TestPort < 1 || r.TestPort > 65535 {
			continue
		}
		if !shown {
			fmt.Fprint(out, "\nHTTPS path checks (separate connections):\n\n")
			shown = true
		}
		fmt.Fprintf(out, "  %-16s :%-5d %s\n", ctName(r.Transport), r.TestPort, ctHTTPSProbeLabel(r.HTTPSProbe))
	}
	if shown {
		fmt.Fprintln(out, "  Tunnel status above requires real authenticated, sustained traffic.")
		fmt.Fprintln(out, "  Temporary ports/private test certificates differ from a real HTTPS site.")
		fmt.Fprintln(out, "  Changing SNI alone cannot fix a route that drops established flows.")
	}
}

// ctGroups orders the verdict as the table shows it: what worked, fastest
// first; what dropped, most echoes first; then what never came up, reverse and
// direct apart; then what was not run.
func ctGroups(results []ConnTestResult) [][]ConnTestResult {
	var ok, unstable, downReverse, downDirect, downSpoof, skipped []ConnTestResult
	for _, r := range results {
		switch r.Status {
		case ctOK:
			ok = append(ok, r)
		case ctDown:
			switch r.Kind {
			case "direct":
				downDirect = append(downDirect, r)
			case "spoof":
				downSpoof = append(downSpoof, r)
			default:
				downReverse = append(downReverse, r)
			}
		case ctSkipped:
			skipped = append(skipped, r)
		default:
			unstable = append(unstable, r)
		}
	}
	sort.SliceStable(ok, func(i, j int) bool { return ctFaster(ok[i], ok[j]) })
	sort.SliceStable(unstable, func(i, j int) bool { return unstable[i].OK > unstable[j].OK })
	var out [][]ConnTestResult
	for _, g := range [][]ConnTestResult{ok, unstable, downReverse, downDirect, downSpoof, skipped} {
		if len(g) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// ctBoard draws the live table and keeps it current.
type ctBoard struct {
	out   io.Writer
	title string
	tty   bool

	// started is when the board went up, for the clock over the table.
	started time.Time

	mu    sync.Mutex
	rows  []ConnTestResult
	shown []string // what each line of the drawn region reads now
	stop  chan struct{}
	done  chan struct{}
}

// newCTBoard starts a board under title. On a terminal it redraws changed
// rows in place a few times a second; anywhere else it prints only the
// verdict.
func newCTBoard(out io.Writer, title string) *ctBoard {
	b := &ctBoard{out: out, title: title, tty: ctIsTerminal(out), started: time.Now(),
		stop: make(chan struct{}), done: make(chan struct{})}
	go b.loop()
	return b
}

func ctIsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// setAll replaces every row, for the kharej, which is sent them together.
func (b *ctBoard) setAll(rows []ConnTestResult) {
	b.mu.Lock()
	b.rows = append([]ConnTestResult(nil), rows...)
	b.mu.Unlock()
}

func (b *ctBoard) loop() {
	defer close(b.done)
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-t.C:
			if b.tty {
				b.draw()
			}
		}
	}
}

// lines is the live region: title, rule, progress, header, one line per
// tunnel, rule. In a terminal height lines tall it is kept one short of that,
// for the cursor under it, and each line one column short of width.
func (b *ctBoard) lines(width, height int) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.rows) == 0 {
		return nil
	}
	var elapsed time.Duration
	gaming := false
	if !b.started.IsZero() {
		elapsed = time.Since(b.started)
	}
	for _, r := range b.rows {
		gaming = gaming || r.Gaming
	}
	out := []string{"CONNECTION TEST — " + b.title, ctRule(), ctProgress(b.rows, elapsed), "", ctLiveHeader(gaming)}
	rows, more := b.rows, ""
	if height > 0 {
		rows, more = ctFit(b.rows, max(height-len(out)-2, 2))
	}
	for _, r := range rows {
		out = append(out, ctRow(r))
	}
	if more != "" {
		out = append(out, more)
	}
	out = append(out, ctRule())
	for i := range out {
		out[i] = ctClipColumns(out[i], width)
	}
	return out
}

// draw rewrites the lines that changed since the last draw, and nothing else.
func (b *ctBoard) draw() {
	lines := b.lines(ctTermSize(b.out))
	if len(lines) == 0 {
		return
	}
	var w strings.Builder
	if len(b.shown) != len(lines) {
		// First draw, or the row count changed: the region is written out.
		if n := len(b.shown); n > 0 {
			fmt.Fprintf(&w, "\033[%dF\033[J", n)
		}
		for _, l := range lines {
			w.WriteString(l + "\n")
		}
	} else {
		// The cursor sits under the region; each changed line is reached from
		// there, rewritten, and left.
		for i, l := range lines {
			if l == b.shown[i] {
				continue
			}
			up := len(lines) - i
			fmt.Fprintf(&w, "\033[%dF\033[2K%s\033[%dE", up, l, up)
		}
	}
	b.shown = lines
	if w.Len() > 0 {
		_, _ = io.WriteString(b.out, w.String())
	}
}

// finish stops the live drawing and sets the verdict out in its place, and
// the recommendation under it.
func (b *ctBoard) finish(results []ConnTestResult, best ConnTestBest) {
	close(b.stop)
	<-b.done
	var w strings.Builder
	if b.tty && len(b.shown) > 0 {
		fmt.Fprintf(&w, "\033[%dF\033[J", len(b.shown))
	}
	w.WriteString("CONNECTION TEST — " + b.title + "\n" + ctRule() + "\n\n")
	w.WriteString(ConnTestTable(results))
	w.WriteString("\n" + ConnTestBestTable(best))
	_, _ = io.WriteString(b.out, w.String())
}

// abandon stops the live drawing and leaves what is on the screen.
func (b *ctBoard) abandon() {
	close(b.stop)
	<-b.done
}
