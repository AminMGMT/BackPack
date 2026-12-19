package webui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/assist"
	"github.com/backpack/backpack/internal/diag"
	"github.com/backpack/backpack/internal/manage"
	"github.com/backpack/backpack/internal/mcpserver"
	"github.com/backpack/backpack/internal/pathdiag"
)

// ServeMCP answers an AI assistant over r and w until r ends. It is what
// `backpack --mcp` runs. The assistant starts it itself — here, or on another
// server through ssh — so reaching it is already having shell access, and there
// is nothing to listen on.
//
// Every tool only reads. The one that measures (analyse_path) opens a few dozen
// short connections to one of this server's own tunnels' far ends and nothing
// else. With mask set — the default — names and host parts of addresses are
// hidden from the assistant, because what it reads goes to whoever runs it.
func ServeMCP(ctx context.Context, r io.Reader, w io.Writer, mask bool) error {
	tools := mcpTools(mask)
	// On the kharej server set up for it, the Iran server's agent connects here
	// through the tunnel, and every tool gains a "server" argument that sends
	// the same question across to it.
	if cfg, err := assist.Load(); err == nil && cfg.Listen != "" && cfg.Agent == "" {
		hub, err := assist.Listen(cfg.Listen, cfg.Secret)
		if err != nil {
			fmt.Fprintf(os.Stderr, "backpack --mcp: could not wait for the Iran server on %s (%v); only this server's tools are offered\n", cfg.Listen, err)
		} else {
			defer hub.Close()
			tools = withPeer(tools, hub, mask)
		}
	}
	return mcpserver.Serve(ctx, r, w, mcpserver.Info{Name: "backpack", Version: app.Version}, tools)
}

// withPeer lets every tool run on the Iran server instead, and adds a tool that
// says whether its agent is connected.
func withPeer(tools []mcpserver.Tool, hub *assist.Hub, mask bool) []mcpserver.Tool {
	server := map[string]any{"type": "string", "enum": []string{"this", "iran"},
		"description": "\"this\" (default) answers from this server; \"iran\" asks the Iran server through the tunnel."}
	out := make([]mcpserver.Tool, 0, len(tools)+1)
	for _, t := range tools {
		t := t
		local := t.Run
		props := map[string]any{"server": server}
		for k, v := range t.Properties {
			props[k] = v
		}
		t.Properties = props
		t.Run = func(ctx context.Context, a map[string]any) (string, error) {
			if strArg(a, "server") != "iran" {
				return local(ctx, a)
			}
			rest := map[string]any{}
			for k, v := range a {
				if k != "server" {
					rest[k] = v
				}
			}
			return hub.Call(ctx, t.Name, rest, mask)
		}
		out = append(out, t)
	}
	return append(out, mcpserver.Tool{
		Name:        "iran_link",
		Description: "Whether the Iran server's agent is connected to this one through the tunnel. If it is not, tools with server=iran fail; it connects by itself within a minute or so of this session starting.",
		Run: func(context.Context, map[string]any) (string, error) {
			if name, ok := hub.Connected(); ok {
				return "connected: " + name, nil
			}
			return "not connected yet", nil
		},
	})
}

// RunTool runs one of the read-only tools here and returns its text. It is what
// the Iran server's agent answers the kharej server's assistant with.
func RunTool(ctx context.Context, tool string, args map[string]any, mask bool) (string, error) {
	for _, t := range mcpTools(mask) {
		if t.Name == tool {
			return t.Run(ctx, args)
		}
	}
	return "", fmt.Errorf("this server has no tool named %q", tool)
}

// aliasTable maps what the assistant is shown to the real tunnel.
func aliasTable(tunnels []TunnelInfo, mask bool) map[string]TunnelInfo {
	m := map[string]TunnelInfo{}
	for i, t := range tunnels {
		m[t.Name] = t
		if mask {
			m[fmt.Sprintf("tunnel-%d", i+1)] = t
		}
	}
	return m
}

func (t TunnelInfo) farEnd() (host, port string) {
	host = t.KharejIP
	if !manage.HoldsPorts(manage.Tunnel{Role: t.Role}) {
		host = t.IranIP
	}
	port = t.TunnelPort
	if port == "" {
		_, port = splitHostPort(t.Addr)
	}
	return host, port
}

func strArg(a map[string]any, k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

func intArg(a map[string]any, k string, def, lo, hi int) int {
	n := def
	switch v := a[k].(type) {
	case float64:
		n = int(v)
	case string:
		if x, err := strconv.Atoi(v); err == nil {
			n = x
		}
	}
	return min(max(n, lo), hi)
}

func mcpTools(mask bool) []mcpserver.Tool {
	tunnel := map[string]any{"type": "string", "description": "A tunnel's name as the report shows it."}
	return []mcpserver.Tool{
		{
			Name:        "report",
			Description: "The state of this server's tunnels (ping, jitter, probe loss, retransmissions, both ends' addresses), what went wrong and when, and the last path analysis, as one text. Start here.",
			Run: func(context.Context, map[string]any) (string, error) {
				return buildReport(time.Now(), gatherTunnels(nil), diag.Recent(40, "", time.Time{}), paths.view(), mask), nil
			},
		},
		{
			Name:        "diagnosis",
			Description: "The recorded findings — a tunnel going down or restarting, heavy resending, a firewall change — newest first, each with the evidence and the cause the server could work out. Optionally for one tunnel or for the last N hours.",
			Properties: map[string]any{
				"tunnel": tunnel,
				"hours":  map[string]any{"type": "integer", "description": "Only findings from the last this many hours."},
				"limit":  map[string]any{"type": "integer", "description": "At most this many (default 40, up to 200)."},
			},
			Run: func(_ context.Context, a map[string]any) (string, error) {
				tunnels := gatherTunnels(nil)
				real := ""
				if n := strArg(a, "tunnel"); n != "" {
					t, ok := aliasTable(tunnels, mask)[n]
					if !ok {
						return "", fmt.Errorf("no tunnel named %q", n)
					}
					real = t.Name
				}
				var since time.Time
				if h := intArg(a, "hours", 0, 0, 24*30); h > 0 {
					since = time.Now().Add(-time.Duration(h) * time.Hour)
				}
				events := diag.Recent(intArg(a, "limit", 40, 1, 200), real, since)
				full := buildReport(time.Now(), tunnels, events, pathView{}, mask)
				i := strings.Index(full, "\nWhat went wrong")
				j := strings.Index(full, "\nLast path analysis")
				if i < 0 || j < i {
					return "", errors.New("the findings could not be read")
				}
				return strings.TrimSpace(full[i:j]), nil
			},
		},
		{
			Name:        "analyse_path",
			Description: "Measures the route from this server to the far end of one of its tunnels — echo series, TCP connections to the tunnel port, other ports on the same address, packet size, DNS — and says what kind of interference the measurements look like. Takes about half a minute. Opens a few dozen short connections to that one address and nothing else.",
			Properties:  map[string]any{"tunnel": tunnel},
			Required:    []string{"tunnel"},
			Run: func(ctx context.Context, a map[string]any) (string, error) {
				t, ok := aliasTable(gatherTunnels(nil), mask)[strArg(a, "tunnel")]
				if !ok {
					return "", fmt.Errorf("no tunnel named %q", strArg(a, "tunnel"))
				}
				host, port := t.farEnd()
				if host == "" || port == "" {
					return "", errors.New("this tunnel's far end is not known yet, so there is nothing to measure")
				}
				ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				defer cancel()
				rep := pathdiag.Run(ctx, host, port, pathdiag.Defaults(), nil)
				return rep.Text(mask, t.PeerISP, t.PeerLocation), nil
			},
		},
		{
			Name:        "logs",
			Description: "The last lines of one tunnel's journal on this server.",
			Properties: map[string]any{
				"tunnel": tunnel,
				"lines":  map[string]any{"type": "integer", "description": "How many lines (default 100, up to 300)."},
			},
			Required: []string{"tunnel"},
			Run: func(_ context.Context, a map[string]any) (string, error) {
				t, ok := aliasTable(gatherTunnels(nil), mask)[strArg(a, "tunnel")]
				if !ok {
					return "", fmt.Errorf("no tunnel named %q", strArg(a, "tunnel"))
				}
				text := manage.Logs(t.Name, intArg(a, "lines", 100, 1, 300))
				if mask {
					text = pathdiag.Mask(strings.ReplaceAll(text, t.Name, "tunnel"))
				}
				return text, nil
			},
		},
	}
}
