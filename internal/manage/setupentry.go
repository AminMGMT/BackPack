package manage

import (
	"fmt"

	"github.com/backpack/backpack/internal/tui"
)

// The two ways into setup.
//
// The menu used to offer "Setup Server" and "Setup Client". Those names were
// already a little confusing — in a reverse tunnel the Iran machine is the
// server — and with a direct tunnel they become actively wrong, because there
// the Iran machine is the one that dials. A name that means the opposite of
// what it says is worse than a name nobody recognises.
//
// So the entries are geographic, which is the thing that does not change with
// the direction: Iran exposes the ports either way, kharej holds the real
// service either way. Only who reaches out first differs, and that is asked
// rather than encoded in the name.
//
// The order is deliberate. An operator always knows which machine they are
// sitting on; they may not yet know which direction they need. Asking the
// certain question first means the uncertain one arrives with the two options
// described side by side, at the moment it can be answered.
//
// # What this does not do
//
// It dispatches. SetupServer and SetupClient are called unchanged, so a
// reverse tunnel is built by exactly the code that has always built one — this
// adds a question in front of them and nothing else.

// SetupIran is the entry point for the Iran server: the machine users connect
// to, which exposes the forwarded ports in both directions.
func SetupIran() {
	switch askDirection("Iran") {
	case directionReverse:
		// The Iran side of a reverse tunnel is, in the config, the server.
		SetupServer()
	case directionDirect:
		setupDirectFor(sideIran)
	case directionKernel:
		setupKernel(sideIran)
	case directionAWG:
		setupAWG(sideIran)
	}
}

// SetupKharej is the entry point for the server abroad: the machine that holds
// the real service.
func SetupKharej() {
	switch askDirection("Kharej") {
	case directionReverse:
		// The kharej side of a reverse tunnel is, in the config, the client.
		SetupClient()
	case directionDirect:
		setupDirectFor(sideKharej)
	case directionKernel:
		setupKernel(sideKharej)
	case directionAWG:
		setupAWG(sideKharej)
	}
}

type tunnelDirection int

const (
	directionCancelled tunnelDirection = iota
	directionReverse
	directionDirect
	directionAWG
	directionKernel
)

// askDirection is the one question that decides which engine builds the
// tunnel. Both options are described by the situation that calls for them,
// because "reverse" and "direct" mean nothing to somebody setting up their
// first tunnel.
func askDirection(machine string) tunnelDirection {
	tui.Clear()
	tui.Title("Setup " + machine)
	fmt.Println()

	switch tui.ChooseOpt("Direction", []tui.Option{
		{
			Title: "Reverse",
			Desc:  "kharej dials Iran — try this first",
		},
		{
			Title: "Direct",
			Desc:  "Iran dials kharej — when inbound to Iran is blocked",
		},
		{Title: "AmneziaWG", Desc: "independent native IP tunnel — UDP, Linux and TUN required"},
		{Title: "Kernel Tunnel", Desc: "FOU-GRE, GUE-IPIP, IPIP and SIT, built by the Linux kernel"},
	}) {
	case 0:
		return directionReverse
	case 1:
		return directionDirect
	case 2:
		return directionAWG
	case 3:
		return directionKernel
	}
	return directionCancelled
}

// setupDirectFor runs the direct wizard for a machine already chosen, so the
// question the menu just answered is not asked a second time.
func setupDirectFor(side directSide) {
	tui.Clear()
	tui.Title("Direct Tunnel — " + sideName(side))
	fmt.Println()

	// Straight to how it travels. There is no kind to choose any more: a direct
	// tunnel is a full IP tunnel wrapped in Backpack's own GRE, and the only
	// open question is which carrier gets it across.
	setupL3(side)
}

func sideName(s directSide) string {
	if s == sideIran {
		return "Iran"
	}
	return "Kharej"
}
