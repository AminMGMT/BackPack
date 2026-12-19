package webui

import (
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/diag"
	"github.com/backpack/backpack/internal/pathdiag"
)

// A report for whoever looks after this software or the other end of a tunnel:
// what is running, how it is doing, what went wrong and when, and the last path
// analysis. It is built here and handed to the browser to copy or save. Nothing
// is sent anywhere by the panel: a report carries addresses and provider names,
// and where it goes is the operator's decision, made after reading it.
//
// With mask set, tunnel names become tunnel-1, tunnel-2… and the host part of
// every address is hidden, which leaves the network — the provider's range —
// that a report about filtering is for.

func buildReport(now time.Time, tunnels []TunnelInfo, events []diag.Event, path pathView, mask bool) string {
	names := map[string]string{}
	name := func(n string) string {
		if !mask {
			return n
		}
		if _, ok := names[n]; !ok {
			names[n] = fmt.Sprintf("tunnel-%d", len(names)+1)
		}
		return names[n]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Backpack report — %s\n", now.UTC().Format("2006-01-02 15:04 UTC"))
	fmt.Fprintf(&b, "Version %s · %s/%s\n", app.Version, runtime.GOOS, runtime.GOARCH)
	if mask {
		b.WriteString("Names and host parts of addresses are hidden.\n")
	}

	fmt.Fprintf(&b, "\nTunnels (%d)\n", len(tunnels))
	for _, t := range tunnels {
		fmt.Fprintf(&b, "  %s — %s %s, %s\n", name(t.Name), t.Direction, t.Carrier, t.State)
		var bits []string
		if t.Ping >= 0 {
			bits = append(bits, fmt.Sprintf("ping %d ms", t.Ping))
		}
		if t.JitterMs != nil {
			bits = append(bits, fmt.Sprintf("jitter %.1f ms", *t.JitterMs))
		}
		if t.LossPct != nil {
			bits = append(bits, fmt.Sprintf("probe loss %.1f%%", *t.LossPct))
		}
		if t.Resent != nil {
			s := fmt.Sprintf("resent %.2f%%", t.Resent.Percent)
			if t.Resent.Bytes > 0 {
				s += fmt.Sprintf(" (%d bytes)", t.Resent.Bytes)
			}
			bits = append(bits, s)
		}
		if len(bits) > 0 {
			fmt.Fprintf(&b, "      %s\n", strings.Join(bits, " · "))
		}
		if t.IranIP != "" || t.KharejIP != "" {
			fmt.Fprintf(&b, "      Iran %s · Kharej %s\n", orDash(t.IranIP), orDash(t.KharejIP))
		}
		if t.PeerISP != "" || t.PeerLocation != "" {
			fmt.Fprintf(&b, "      far end: %s\n", strings.Trim(strings.Join([]string{t.PeerISP, t.PeerLocation}, " · "), " ·"))
		}
		if t.Unrunnable != "" {
			fmt.Fprintf(&b, "      cannot start: %s\n", t.Unrunnable)
		}
	}

	fmt.Fprintf(&b, "\nWhat went wrong (%d findings, newest first)\n", len(events))
	if len(events) == 0 {
		b.WriteString("  nothing recorded\n")
	}
	for _, e := range events {
		who := ""
		if e.Tunnel != "" {
			who = "[" + name(e.Tunnel) + "] "
		}
		fmt.Fprintf(&b, "  %s  %s%s\n", e.Time.UTC().Format("2006-01-02 15:04:05"), who, strings.ReplaceAll(e.Summary, e.Tunnel, name(e.Tunnel)))
		if e.Reason != "" {
			fmt.Fprintf(&b, "      cause: %s\n", e.Reason)
		}
		for _, ev := range e.Evidence {
			fmt.Fprintf(&b, "      %s\n", ev)
		}
	}

	b.WriteString("\nLast path analysis\n")
	if path.Phase == "done" && path.Text != "" {
		for _, l := range strings.Split(strings.TrimRight(path.Text, "\n"), "\n") {
			b.WriteString("  " + l + "\n")
		}
	} else {
		b.WriteString("  none taken since the panel started\n")
	}

	out := b.String()
	if mask {
		out = pathdiag.Mask(out)
	}
	return out
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// handleReport returns the report as {"text": …}. ?mask=0 leaves names and
// addresses in; the default hides them.
func (s *server) handleReport(w http.ResponseWriter, r *http.Request) {
	mask := r.URL.Query().Get("mask") != "0"
	tunnels := s.tunnelsNow.do(func() []TunnelInfo { return gatherTunnels(s.nodes.Runner()) })
	events := diag.Recent(40, "", time.Time{})
	pv := paths.view()
	writeJSON(w, map[string]string{"text": buildReport(time.Now(), tunnels, events, pv, mask)})
}
