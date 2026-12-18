package manage

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/backpack/backpack/internal/tui"
	"github.com/backpack/backpack/internal/utils/network"
)

// ConnectionTest is main-menu option 0, Connection Test: which transports work between
// this server and another. See conntest.go.
func ConnectionTest() {
	tui.Clear()
	tui.Title("Connection Test")
	fmt.Println()
	switch tui.ChooseOpt("This Server Is", []tui.Option{
		{Title: "Iran", Desc: "start here, get the link"},
		{Title: "Kharej", Desc: "paste the Iran server's link"},
		{Title: "History", Desc: "saved tests, compared"},
	}) {
	case 0:
		connTestIranMenu()
	case 1:
		raw := strings.TrimSpace(tui.Prompt("Test Link: "))
		if raw == "" {
			return
		}
		outbound := promptConnTestOutbound()
		RunConnTestKharejTUIWithOutbound(raw, outbound)
		tui.PressEnter()
	case 2:
		connTestHistoryMenu()
	}
}

// connTestContext ends on Ctrl+C, so a test can be stopped and still clean up.
func connTestContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func connTestIranMenu() {
	root := os.Geteuid() == 0
	hosts := ctChooseHosts()
	if len(hosts) == 0 {
		return
	}
	presets := []string{PresetBalance, PresetTurbo, PresetAggressive}
	pick := tui.ChooseOpt("Preset", []tui.Option{
		{Title: "Balance", Desc: "least memory"},
		{Title: "Turbo", Desc: "default"},
		{Title: "Aggressive", Desc: "fast links"},
	})
	if pick < 0 {
		return
	}
	preset := presets[pick]
	tui.StopIfInputGone()

	// Every transport is tested; what needs root is left out only without it.
	// IP spoofing is checked as the IP Spoofing Tester checks it, both ways,
	// from the one forged source.
	// The sni carrier announces its default domain; nothing is asked.
	direct, spoof := root, ConnTestSpoofSource
	if !root {
		tui.Warn("Not Root — Direct, PCK And IP Spoofing Are Left Out.")
	}

	gaming := false
	switch tui.ChooseOpt("Measure", []tui.Option{
		{Title: "Full Test", Desc: "speed and stability — the default"},
		{Title: "Gaming", Desc: "latency, jitter and loss — about two minutes, no speed test"},
	}) {
	case 0:
	case 1:
		gaming = true
	default:
		return
	}
	only, ok := ctChooseTransports(direct)
	if !ok {
		return
	}

	ctx, stop := connTestContext()
	defer stop()
	ctMenuStage(os.Stdout, "1", "Preparing test tunnels", "Checking listeners, helpers and Vision cover compatibility.")
	suite, link, err := StartConnTestSuite(ConnTestOptions{Context: ctx, Direct: direct, Preset: preset, SpoofSrc: spoof, Only: only, Gaming: gaming}, hosts)
	if err != nil {
		tui.Error(err.Error())
		tui.PressEnter()
		return
	}
	defer suite.Close()
	for _, test := range suite.tests {
		if test != nil {
			ctMenuStartup(os.Stdout, test)
		}
	}
	fmt.Println()
	ctMenuStage(os.Stdout, "2", "Connect the Kharej", "Paste this one link on Kharej. Selected IP paths run one after another.")
	fmt.Println(tui.Color(tui.Bold+tui.White, link))
	tui.Warn("Leave this test open while connecting the other server. Ctrl+C stops all paths.")
	board := &ctPathBoard{}
	paths := suite.Run(ctx, func(paths []ConnTestPath) {
		for i, p := range paths {
			board.update(i, p)
		}
	})
	board.abandon()
	ctSuiteSummary(os.Stdout, paths)
	ctSaveHistory("iran", preset, paths, ctx.Err() == nil)
	if ctx.Err() != nil {
		tui.Warn("Stopped.")
	}
	suite.Close()
	tui.PressEnter()

}

// ctChooseTransports asks whether to test every transport or only some, and
// which. It returns the names for ConnTestOptions.Only (none: all of them), and
// false when the operator backed out.
//
// Limiting a test shortens it from the better part of an hour to minutes, and
// lets someone who only runs a UDP game tunnel, say, skip the rest.
func ctChooseTransports(direct bool) ([]string, bool) {
	switch tui.ChooseOpt("Transports", []tui.Option{
		{Title: "All", Desc: "every transport — the full test"},
		{Title: "Only Some", Desc: "type the ones to test"},
	}) {
	case 0:
		return nil, true
	case 1:
	default:
		return nil, false
	}
	choices := ConnTestTransports(direct)
	fmt.Println()
	for _, c := range choices {
		fmt.Printf("  %s%-24s%s %s\n", tui.Bold, c.ID, tui.Reset, c.Name)
	}
	fmt.Println()
	tui.Info("Separate with commas. A name two kinds share (pck, xdi) means both; direct/pck means one.")
	for {
		raw := strings.TrimSpace(tui.Prompt("Transports: "))
		if raw == "" {
			return nil, false
		}
		names := strings.Split(raw, ",")
		if _, err := ctOnlySet(names, direct); err != nil {
			tui.Error(err.Error())
			continue
		}
		return names, true
	}
}

// promptConnTestOutbound optionally gathers the source address and device on
// the Kharej. It is intentionally not offered on the Iran side, which listens
// rather than creating the tunnel sockets under test.
func promptConnTestOutbound() *network.Outbound {
	if !tui.Confirm("Choose Source IP / Interface For This Test", false) {
		return nil
	}
	var out network.Outbound
	if names := routableInterfaces(); len(names) > 0 {
		tui.Info("Interfaces: " + strings.Join(names, ", "))
	}
	for {
		iface := strings.TrimSpace(tui.PromptDefault("Outbound Interface (Blank = Automatic)", ""))
		if iface == "" {
			break
		}
		if _, err := net.InterfaceByName(iface); err != nil {
			tui.Error("No such interface: " + err.Error())
			continue
		}
		out.Interface = iface
		break
	}
	for {
		local := strings.TrimSpace(tui.PromptDefault("Source IP (Blank = Automatic)", ""))
		if local == "" {
			break
		}
		if net.ParseIP(local) == nil {
			tui.Error("Enter a literal IPv4 or IPv6 address.")
			continue
		}
		if !LocalAddrExists(local) {
			tui.Error("That IP is not assigned to this server. Add it to the interface first, or leave it blank.")
			continue
		}
		out.LocalAddr = local
		break
	}
	if !out.IsSet() {
		return nil
	}
	return &out
}

// RunConnTestKharejTUI runs the kharej side and prints the verdict.
func RunConnTestKharejTUI(raw string) bool {
	return RunConnTestKharejTUIWithOutbound(raw, nil)
}

// RunConnTestKharejTUIWithOutbound is the interactive test runner with an
// optional temporary source binding.
func RunConnTestKharejTUIWithOutbound(raw string, outbound *network.Outbound) bool {
	if a, err := parseConnTestLink(raw); err == nil && len(a.Routes) > 0 {
		ctx, stop := connTestContext()
		defer stop()
		board := &ctPathBoard{}
		paths, err := runConnTestSuiteKharejWithOutbound(ctx, a.Routes, os.Stdout, board.update, outbound)
		board.abandon()
		ctSuiteSummary(os.Stdout, paths)
		ctSaveHistory("kharej", ctHistoryPreset(paths), paths, err == nil && ctx.Err() == nil)
		if err != nil {
			tui.Error(err.Error())
			return false
		}
		return true
	}

	ctx, stop := connTestContext()
	defer stop()
	fmt.Println()
	title := ""
	if a, err := parseConnTestLink(raw); err == nil {
		title = a.Host
	}
	ctMenuStage(os.Stdout, "1", "Connecting to Iran", "Fetching the test settings and starting this side's tunnels.")
	var board *ctBoard
	results, best, err := RunConnTestKharejWithOutbound(ctx, raw, os.Stdout, func(rows []ConnTestResult) {
		if board == nil {
			fmt.Println()
			board = newCTBoard(os.Stdout, title)
		}
		board.setAll(rows)
	}, outbound)
	if err != nil {
		if board != nil {
			board.abandon()
		}
		tui.Error(err.Error())
		return false
	}
	if board == nil {
		board = newCTBoard(os.Stdout, title)
	}
	board.finish(results, best)
	if a, err := parseConnTestLink(raw); err == nil {
		family := "IPv4"
		if strings.Contains(a.Host, ":") {
			family = "IPv6"
		}
		ctSaveHistory("kharej", best.Preset, []ConnTestPath{{Host: a.Host, Family: family, State: "done", Rows: results}}, ctx.Err() == nil)
	}
	return true
}
