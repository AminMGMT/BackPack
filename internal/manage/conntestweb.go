package manage

import "time"

// What the web panel's Connection Test section needs from the test that the
// menu runs. The panel drives the same StartConnTestIran → Joined → Run →
// Fetched sequence connTestIranMenu does; these are the few facts it would
// otherwise have to copy.

// ConnTestJoinWait is how long the Iran side waits for the kharej to check in.
func ConnTestJoinWait() time.Duration { return connTestJoinWait }

// ConnTestRunTime is about how long the tunnels take to be judged once the
// kharej has joined: they are tried side by side, each given its connect wait
// and its one-second echoes, and then the speed runs and the path MTU arrives.
// It is what the panel counts down from, so it errs a little long rather than
// reaching zero with rows still filling.
func ConnTestRunTime() time.Duration {
	return ctStabilityTime() + ConnTestSpeedTime(ctSpeedTunnels())
}

// ConnTestGamingRunTime is the same estimate for a gaming run: the connect wait
// and the thirty seconds of echoes, with time to spare, and no speed phase.
func ConnTestGamingRunTime() time.Duration {
	return connTestConnectWait + time.Duration(ctGamingSoak.n)*ctGamingSoak.every + 45*time.Second
}

// connTestRunLimit is the longest the tunnels can take to be judged: every
// one of them using the whole of its speed budget. It is what
// the kharej keeps its tunnels up for, where ConnTestRunTime is what a test
// usually takes and the panel counts down from.
//
// The kharej used to be held to ConnTestRunTime plus connTestSlack. Once the
// speed test climbed to sixty-four connections, a fast path took longer than
// that estimate, the kharej stopped its tunnels while the Iran side was still
// measuring, and the rows measured last — the direct tunnels, after every
// reverse one — failed their speed test.
func connTestRunLimit() time.Duration {
	return ctStabilityTime() + time.Duration(ctSpeedTunnels())*ctSpeedTunnelLimit()
}

// ctStabilityTime is the stability phase: the connect wait, the echoes, and
// time to spare for the rows to settle.
func ctStabilityTime() time.Duration {
	return connTestConnectWait + time.Duration(connTestSoak)*time.Second + 45*time.Second
}

// ctSpeedTunnels is how many tunnels the speed phase is counted for.
func ctSpeedTunnels() int { return len(connTestReverse) - 1 + len(connTestDirect) + ctNativeCases() }

// ctSpeedTunnelLimit is the most one tunnel's speed test takes, cut off at
// ctSpeedBudget, with room on top: an older Iran server measures some tunnels
// a second time, and the kharej must not stop its tunnels before it is done.
func ctSpeedTunnelLimit() time.Duration { return ctSpeedBudget + 25*time.Second }

// ConnTestSpeedTime estimates the serial speed phase for healthy tunnels:
// both directions at every connection count, once each.
func ConnTestSpeedTime(tunnels int) time.Duration {
	return time.Duration(tunnels) * ctSpeedOneTunnel()
}

// ConnTestSpeedLeft estimates what is left of the speed phase from the rows'
// phases, or 0 when it has not started.
func ConnTestSpeedLeft(phases []string) time.Duration {
	left := 0
	started := false
	for _, p := range phases {
		switch p {
		case "speed-queued":
			left++
		case "speed":
			started = true
			left++
		}
	}
	if !started {
		return 0
	}
	return ConnTestSpeedTime(left)
}

// ctSpeedOneTunnel is what one healthy tunnel's speed test takes.
//
// It is counted at one stage past the ones that always run: a healthy tunnel
// climbs past sixteen connections on a fast path and stops there or at the
// next. Counting all of ctSpeedStages would put most tests minutes behind
// their countdown.
func ctSpeedOneTunnel() time.Duration {
	return time.Duration(2*(ctSpeedAlways+1))*(ctSpeedWarmup+ctSpeedMaximum) + time.Second
}

// ConnTestName is a tested transport's name as the menus print it: "TCP MUX",
// "KCP FEC", "Iran→Kharej".
func ConnTestName(tr string) string { return ctName(tr) }

// ConnTestNameOf is ConnTestName for a row of the given kind: "xDiRvs" for
// the reverse xdi, "xDi" for the direct one.
func ConnTestNameOf(kind, tr string) string { return ctNameOf(kind, tr) }
