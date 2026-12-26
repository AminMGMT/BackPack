package metrics

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// netClassDir is where Linux keeps an interface's counters. A variable so a
// test can stand somewhere else.
var netClassDir = "/sys/class/net"

// LinkCounters are the byte sources of a tunnel whose traffic the engine never
// sees — a kernel link, or AmneziaWG's interface: what iface has received is
// what came in from the other end, what it has sent is what went out. A link
// that is torn down and made again starts from zero; what it had carried is
// kept, so the figure only goes up.
func LinkCounters(iface string) (in, out func() uint64) {
	return linkCounter(iface, "rx_bytes"), linkCounter(iface, "tx_bytes")
}

func linkCounter(iface, file string) func() uint64 {
	var (
		mu           sync.Mutex
		before, last uint64
	)
	path := filepath.Join(netClassDir, iface, "statistics", file)
	return func() uint64 {
		mu.Lock()
		defer mu.Unlock()
		raw, err := os.ReadFile(path)
		if err != nil {
			return before + last // the link is gone for now
		}
		now, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
		if err != nil {
			return before + last
		}
		if now < last {
			before += last
		}
		last = now
		return before + last
	}
}
