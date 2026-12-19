package pathdiag

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

var (
	reV4 = regexp.MustCompile(`\b(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}\b`)
	reV6 = regexp.MustCompile(`\b([0-9a-fA-F]{1,4}):([0-9a-fA-F]{0,4}):[0-9a-fA-F:]+\b`)
)

// Mask hides the host part of every address in s, keeping the network that
// identifies the provider: 95.216.4.7 becomes 95.216.x.x. A report sent to
// someone else needs the ISP's range, not the server.
func Mask(s string) string {
	s = reV4.ReplaceAllString(s, "$1.$2.x.x")
	return reV6.ReplaceAllStringFunc(s, func(m string) string {
		if net.ParseIP(m) == nil {
			return m
		}
		parts := strings.Split(m, ":")
		return strings.Join(parts[:2], ":") + "::x"
	})
}

// Text is the report as plain text. mask hides host addresses; isp and country
// describe the far end, when they are known.
func (r Report) Text(mask bool, isp, country string) string {
	var b strings.Builder
	target := r.Host
	if r.IP != "" && r.IP != r.Host {
		target += " (" + r.IP + ")"
	}
	fmt.Fprintf(&b, "Path analysis — %s port %s\n", target, r.Port)
	fmt.Fprintf(&b, "Taken %s from this server\n", r.Started.UTC().Format("2006-01-02 15:04 UTC"))
	if isp != "" || country != "" {
		fmt.Fprintf(&b, "Far end: %s\n", strings.Trim(strings.Join([]string{isp, country}, " · "), " ·"))
	}
	b.WriteString("\nFindings\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "  [%s] %s\n      %s\n", f.Severity, f.Title, f.Detail)
		if f.Advice != "" {
			fmt.Fprintf(&b, "      What to do: %s\n", f.Advice)
		}
	}
	b.WriteString("\nMeasurements\n")
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "  [%s] %s — %s\n", c.Status, c.Title, c.Summary)
		for _, e := range c.Evidence {
			fmt.Fprintf(&b, "        %s\n", e)
		}
	}
	out := b.String()
	if mask {
		out = Mask(out)
	}
	return out
}
