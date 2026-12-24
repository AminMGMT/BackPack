package manage

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// An echo server that answers the first echo and then says nothing again,
// which is a path that cuts a flow after a few packets.
func silentAfterFirst(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		first := true
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			answer := first
			first = false
			go func() {
				defer c.Close()
				if answer {
					_, _ = io.CopyN(c, c, 512)
				}
				_, _ = io.Copy(io.Discard, c)
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// A tunnel that stops answering is given up on: sixty echoes at four seconds
// each held every other row, and the speed tests, for four minutes.
func TestADeadTunnelIsGivenUpOn(t *testing.T) {
	soak, echo := connTestSoak, ctEchoTimeout
	connTestSoak, ctEchoTimeout = 4, 2*time.Second
	t.Cleanup(func() { connTestSoak, ctEchoTimeout = soak, echo })

	c := &connTestCase{kind: "reverse", tr: "tcp", entry: silentAfterFirst(t)}
	start := time.Now()
	r := ctProbe(context.Background(), c, 0, nil)
	if took := time.Since(start); took > 7*time.Second {
		t.Errorf("took %s", took)
	}
	if r.Status != ctDown || r.Tried >= r.Total {
		t.Errorf("status %s after %d of %d echoes", r.Status, r.Tried, r.Total)
	}
	if !strings.Contains(r.Detail, "given up after") {
		t.Errorf("detail %q does not say it was given up on", r.Detail)
	}
}

func TestOnlyTheFastestAreMeasuredAgain(t *testing.T) {
	if got := ctContenders(map[int]ctSpeedResult{3: {download: 10}}); len(got) != 0 {
		t.Errorf("one row has nothing to be compared with: %v", got)
	}
	speeds := map[int]ctSpeedResult{}
	for i := range ctSpeedContenders + 3 {
		speeds[i] = ctSpeedResult{download: float64(i + 1)}
	}
	got := ctContenders(speeds)
	if len(got) != ctSpeedContenders {
		t.Fatalf("%d contenders", len(got))
	}
	for i := range speeds {
		if got[i] != (i >= 3) {
			t.Errorf("row %d with %v Mb/s: again=%v", i, speeds[i].download, got[i])
		}
	}
}

// The verdict of a whole test with long details is well past 8 KB.
func TestALongVerdictArrivesWhole(t *testing.T) {
	port := ctPickPort(map[int]bool{}, true)
	c, err := startCTCoordinator(port, "tok")
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	verdict := strings.Repeat("abcdefgh", 4<<10)
	c.mu.Lock()
	c.verdict = verdict
	c.mu.Unlock()
	got, err := ctAskContext(context.Background(), "127.0.0.1", port, "result tok")
	if err != nil {
		t.Fatal(err)
	}
	if got != "done "+verdict {
		t.Fatalf("got %d bytes of %d", len(got), len(verdict)+5)
	}
}

// Six transports share the xray helper; a server that cannot download it
// tries once, not once for each.
func TestAHelperIsTriedOnce(t *testing.T) {
	was := connTestHelperBinary
	tries := map[string]int{}
	connTestHelperBinary = func(tool string) (string, error) {
		tries[tool]++
		return "", errors.New("GitHub is blocked here")
	}
	t.Cleanup(func() { connTestHelperBinary = was })

	port := ctPickPort(map[int]bool{}, true)
	coord, err := startCTCoordinator(port, ctNewSecret())
	if err != nil {
		t.Fatal(err)
	}
	defer coord.close()
	s := &ConnTestIran{coord: coord, helperFailed: map[string]error{}, dir: t.TempDir(),
		link: ConnTestLink{ID: "abcd1234", Host: "127.0.0.1", Tok: ctNewSecret(), Preset: PresetTurbo, TCP: 20000}}
	used := map[int]bool{}
	for _, tr := range connTestReverse {
		if managedTransport(tr) {
			s.startManagedCase(&connTestCase{kind: "reverse", tr: tr, name: "ct-" + tr}, used, ConnTestOptions{})
		}
	}
	for tool, n := range tries {
		if n != 1 {
			t.Errorf("%s was tried %d times", tool, n)
		}
	}
	if len(tries) == 0 {
		t.Fatal("no managed transport asked for a helper")
	}
}
