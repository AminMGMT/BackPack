package cli

import (
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"

	"github.com/backpack/backpack/internal/assist"
	"github.com/backpack/backpack/internal/manage"
)

// The assistant's link to the Iran server, through a tunnel.
//
//	assistant enable --tunnel NAME   on the Iran server: forwards a loopback
//	                                 port through that tunnel and prints a code
//	assistant join CODE              on the kharej server: accepts it
//	assistant status | disable
//
// What it is for is in internal/assist; what the assistant can then ask is in
// the panel's Assistant page.
var (
	ensureAssistantPort = manage.EnsureAssistantPort
	removeAssistantPort = manage.RemoveAssistantPort
)

func runAssistant(args []string) Result {
	if len(args) == 0 {
		return fail(CodeUsage, "assistant needs a subcommand: enable, join, status or disable\n")
	}
	switch args[0] {
	case "status":
		return assistantStatus()
	case "disable":
		if !isRoot() {
			return fail(CodeFailed, "assistant disable edits a tunnel: run it as root (sudo)\n")
		}
		c, err := assist.Load()
		if err != nil {
			return fail(CodeFailed, "%v\n", err)
		}
		if c.Tunnel != "" && c.Hub != 0 {
			if err := removeAssistantPort(c.Tunnel, c.Hub); err != nil {
				return fail(CodeFailed, "could not take the port out of %s: %v\n", c.Tunnel, err)
			}
		}
		if err := assist.Remove(); err != nil {
			return fail(CodeFailed, "%v\n", err)
		}
		return ok("✓ The assistant's link is removed on this server. Run the same on the other one.\n")
	case "enable":
		return assistantEnable(args[1:])
	case "join":
		if len(args) != 2 {
			return fail(CodeUsage, "usage: assistant join <code>\n")
		}
		if !isRoot() {
			return fail(CodeFailed, "assistant join writes the link's secret: run it as root (sudo)\n")
		}
		c, err := assist.ParseJoinCode(args[1])
		if err != nil {
			return fail(CodeUsage, "%v\n", err)
		}
		if err := assist.Save(c); err != nil {
			return fail(CodeFailed, "could not save it: %v\n", err)
		}
		return ok(fmt.Sprintf("✓ This server will accept the Iran server's agent on %s whenever the assistant is connected here.\n", c.Listen))
	}
	return fail(CodeUsage, "unknown assistant subcommand %q\n", args[0])
}

func assistantStatus() Result {
	c, err := assist.Load()
	if err != nil {
		return fail(CodeFailed, "%v\n", err)
	}
	switch {
	case c.Secret == "":
		return ok("assistant link: not set up\n")
	case c.Agent != "":
		return ok(fmt.Sprintf("assistant link: this is the Iran end — the monitor dials %s (tunnel %s) and answers the assistant\n", c.Agent, c.Tunnel))
	default:
		return ok(fmt.Sprintf("assistant link: this is the kharej end — waiting on %s while an assistant is connected\n", c.Listen))
	}
}

func assistantEnable(args []string) Result {
	tunnel := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--tunnel" && i+1 < len(args) {
			tunnel = args[i+1]
			i++
			continue
		}
		return fail(CodeUsage, "usage: assistant enable --tunnel <name>\n")
	}
	if tunnel == "" {
		return fail(CodeUsage, "assistant enable needs --tunnel <name>: the tunnel that will carry the link\n")
	}
	if !isRoot() {
		return fail(CodeFailed, "assistant enable adds a forwarded port to a tunnel: run it as root (sudo)\n")
	}
	secret, err := assist.NewSecret()
	if err != nil {
		return fail(CodeFailed, "%v\n", err)
	}
	hub := assistantHubPort()
	port, err := ensureAssistantPort(tunnel, hub)
	if err != nil {
		return fail(CodeFailed, "%v\n", err)
	}
	cfg := assist.Config{Secret: secret, Agent: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Tunnel: tunnel, Hub: hub}
	if err := assist.Save(cfg); err != nil {
		return fail(CodeFailed, "could not save it: %v\n", err)
	}
	code := assist.JoinCode(secret, net.JoinHostPort("127.0.0.1", strconv.Itoa(hub)))
	return ok(fmt.Sprintf("✓ Tunnel %s now carries the assistant's link (loopback port %d here).\n\nOn the kharej server run:\n\n  sudo backpack assistant join '%s'\n", tunnel, port, code))
}

// assistantHubPort is a variable so tests get a fixed one.
var assistantHubPort = func() int { return 20000 + rand.IntN(40000) }
