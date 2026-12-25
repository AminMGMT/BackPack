package manage

import (
	"bytes"
	"strings"
	"testing"
)

func TestTheBarIsFilledByTheRealShare(t *testing.T) {
	for _, c := range []struct {
		share float64
		want  string
	}{
		{0, "▱▱▱▱▱▱▱▱   0%"},
		{30.0 / 60, "▰▰▰▰▱▱▱▱  50%"},
		{22.0 / 60, "▰▰▰▱▱▱▱▱  37%"},
		{45.0 / 60, "▰▰▰▰▰▰▱▱  75%"},
		{1, "▰▰▰▰▰▰▰▰ 100%"},
	} {
		if got := ctBar(c.share); got != c.want {
			t.Errorf("share %.2f: %q, want %q", c.share, got, c.want)
		}
	}
}

// While a tunnel runs, its row counts the echoes sent — progress; once it has
// a verdict, the echoes that came back, and after the speed test the most it
// carried each way.
func TestARowShowsProgressWhileTestingAndTheVerdictAfter(t *testing.T) {
	running := ConnTestResult{Kind: "reverse", Transport: "stealth", Status: ctTesting, Tried: 30, OK: 20, Total: 60}
	if row := ctRow(running); !strings.Contains(row, "30/60") ||
		!strings.Contains(row, "▰▰▰▰▱▱▱▱  50%") || !strings.HasPrefix(row, "🟡") {
		t.Errorf("running row: %q", row)
	}
	done := ConnTestResult{Kind: "reverse", Transport: "stealth", Status: ctUnstable, Tried: 60, OK: 52, Total: 60}
	if row := ctRow(done); !strings.Contains(row, "UNSTABLE") || !strings.Contains(row, "52/60") ||
		!strings.Contains(row, "Stealth") {
		t.Errorf("unstable row: %q", row)
	}
	down := ConnTestResult{Kind: "direct", Transport: "sni", Status: ctDown, Total: 60}
	if row := ctRow(down); !strings.HasPrefix(row, "🔴") || !strings.Contains(row, "0/60") ||
		!strings.Contains(row, "DOWN") || !strings.Contains(row, "Direct") {
		t.Errorf("down row: %q", row)
	}
	ok := ConnTestResult{Kind: "direct", Transport: "xdi", Status: ctOK, Tried: 60, OK: 60, Total: 60,
		Mbps: 90, UploadMbps: 40, PeakMbps: 120.4, UploadPeakMbps: 51.2}
	if row := ctRow(ok); !strings.HasPrefix(row, "🟢") || !strings.Contains(row, "60/60") || !strings.Contains(row, "xDi") ||
		!strings.Contains(row, "120.4") || !strings.Contains(row, "51.2") {
		t.Errorf("ok row: %q", row)
	}
}

func TestTheVerdictIsGroupedFastestFirst(t *testing.T) {
	table := ConnTestTable([]ConnTestResult{
		{Kind: "reverse", Transport: "kcp", Status: ctDown, Total: 60},
		{Kind: "direct", Transport: "udp", Status: ctOK, OK: 60, Tried: 60, Total: 60, RTTms: 73, Mbps: 28},
		{Kind: "reverse", Transport: "tcp", Status: ctUnstable, OK: 29, Tried: 60, Total: 60},
		{Kind: "direct", Transport: "pck", Status: ctOK, OK: 60, Tried: 60, Total: 60, RTTms: 69, Mbps: 29.9, PeakMbps: 35.5, UploadMbps: 12, UploadPeakMbps: 14.2},
		{Kind: "direct", Transport: "quic", Status: ctDown, Total: 60},
	})
	order := []string{"2 steady · 1 unstable · 2 down", "MAX (Mbps)", "STEADY", "Direct PCK", "35.5", "14.2", "29.9", "12.0",
		"Direct UDP", "28.0", "UNSTABLE", "Reverse TCP", "DOWN", "Reverse KCP FEC", "Direct QUIC"}
	at := 0
	for _, want := range order {
		i := strings.Index(table[at:], want)
		if i < 0 {
			t.Fatalf("%q missing or out of order in\n%s", want, table)
		}
		at += i + len(want)
	}
	for _, line := range strings.Split(table, "\n") {
		if n := columns(line); n > 79 {
			t.Errorf("%d columns: %q", n, line)
		}
	}
}

// columns is how wide a line is on a terminal: the status emoji take two.
func columns(line string) int {
	n := 0
	for _, r := range line {
		n++
		switch r {
		case '🟢', '🟡', '🔴', '⚪':
			n++
		}
	}
	return n
}

// A live table taller than the terminal, or wider than it, cannot be redrawn
// in place: the cursor does not reach a line that has scrolled off.
func TestTheLiveTableStaysInsideTheTerminal(t *testing.T) {
	b := &ctBoard{title: "IPv4 · 203.0.113.5"}
	for i := range 30 {
		r := ConnTestResult{Kind: "reverse", Transport: "tcp", Status: ctDown, Total: 60}
		if i == 25 {
			r = ConnTestResult{Kind: "direct", Transport: "kernel-gue-ipip", Status: ctTesting, Phase: "speed", Tried: 60, OK: 60, Total: 60, RTTms: 71}
		}
		b.set(i, r)
	}
	for _, size := range [][2]int{{80, 24}, {60, 15}, {40, 12}} {
		lines := b.lines(size[0], size[1])
		if len(lines) > size[1]-1 {
			t.Errorf("%dx%d: %d lines", size[0], size[1], len(lines))
		}
		all := strings.Join(lines, "\n")
		if !strings.Contains(all, "more:") || !strings.Contains(all, "Speed test · Direct Kernel GUE-IPIP") {
			t.Errorf("%dx%d:\n%s", size[0], size[1], all)
		}
		for _, line := range lines {
			if columns(line) >= size[0] {
				t.Errorf("%dx%d: line wraps: %q", size[0], size[1], line)
			}
		}
	}
	// The row being measured is one of those kept.
	if all := strings.Join(b.lines(80, 12), "\n"); !strings.Contains(all, "SPEED TEST") {
		t.Errorf("the row in its speed test was left out:\n%s", all)
	}
	if got := len(b.lines(0, 0)); got != 36 {
		t.Errorf("with no terminal size every row is drawn: %d lines", got)
	}
}

func TestConnTestTableExplainsLocalFailuresWithoutClaimingFiltering(t *testing.T) {
	table := ConnTestTable([]ConnTestResult{
		{Kind: "reverse", Transport: "naive", Status: ctSkipped, Detail: "helper unavailable"},
		{Kind: "reverse", Transport: "xhttp", Status: ctDown, Detail: "test stopped"},
		{Kind: "reverse", Transport: "vision", Status: ctUnstable, Detail: "bulk transfer failed"},
	})
	for _, want := range []string{"Native", "XHTTP", "Vision", "helper unavailable", "test stopped", "bulk transfer failed"} {
		if !strings.Contains(table, want) {
			t.Errorf("table is missing %q", want)
		}
	}
	if strings.Contains(table, "filtered for every transport") {
		t.Fatal("local failures were reported as route filtering")
	}
}

// Only the rows that changed are written again.
func TestTheLiveTableRewritesOnlyWhatChanged(t *testing.T) {
	var out bytes.Buffer
	b := &ctBoard{out: &out, title: "1.2.3.4", tty: true}
	b.set(0, ConnTestResult{Kind: "reverse", Transport: "tcp", Status: ctTesting, Total: 60})
	b.set(1, ConnTestResult{Kind: "direct", Transport: "pck", Status: ctTesting, Total: 60})
	b.draw()
	if !strings.Contains(out.String(), "CONNECTION TEST — 1.2.3.4") {
		t.Fatalf("first draw: %q", out.String())
	}
	out.Reset()
	b.draw()
	if out.Len() != 0 {
		t.Errorf("nothing changed, yet %q was written", out.String())
	}
	b.set(1, ConnTestResult{Kind: "direct", Transport: "pck", Status: ctTesting, Tried: 1, OK: 1, Total: 60})
	b.draw()
	if n := strings.Count(out.String(), "\033[2K"); n != 1 || !strings.Contains(out.String(), "1/60") {
		t.Errorf("one row changed; %d lines rewritten: %q", n, out.String())
	}
}

func TestConnTestManagedNamesKeepColumnsAligned(t *testing.T) {
	rows := []ConnTestResult{}
	for _, tr := range []string{"tcp", "naive", "xhttp", "vision"} {
		rows = append(rows, ConnTestResult{Kind: "reverse", Transport: tr, Status: ctOK, RTTms: 26, Mbps: 60.3})
	}
	table := ConnTestTable(rows)
	steady := strings.Split(table, "STEADY")[1]
	column := -1
	for _, line := range strings.Split(steady, "\n") {
		if !strings.Contains(line, "26ms") {
			continue
		}
		at := strings.Index(line, "26ms")
		if column < 0 {
			column = at
		}
		if at != column {
			t.Fatalf("RTT column moved: %q", line)
		}
		if !strings.Contains(line, "  26ms") {
			t.Fatalf("name touches RTT: %q", line)
		}
	}
	for _, r := range rows {
		line := strings.Replace(ctRow(r), "🟢", "  ", 1)
		header := ctLiveHeader(false)
		if strings.Index(line, "OK") != strings.Index(header, "STATUS") {
			t.Fatalf("header drifted: %q / %q", header, line)
		}
	}
	measured := -1
	for _, tr := range []string{"tcp", "naive", "xhttp", "vision"} {
		table := ConnTestBestTable(ConnTestBest{Transport: "reverse " + tr, Mbps: 60.3})
		for _, line := range strings.Split(table, "\n") {
			if !strings.HasPrefix(line, "Transport") {
				continue
			}
			at := strings.Index(line, "60.3 Mbps")
			if measured < 0 {
				measured = at
			}
			if measured != at {
				t.Fatalf("best settings column moved: %q", line)
			}
		}
	}
}

// set records one tunnel's state.
func (b *ctBoard) set(i int, r ConnTestResult) {
	b.mu.Lock()
	for len(b.rows) <= i {
		b.rows = append(b.rows, ConnTestResult{})
	}
	b.rows[i] = r
	b.mu.Unlock()
}
