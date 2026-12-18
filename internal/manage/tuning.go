package manage

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/backpack/backpack/internal/optimize"
)

// The host tuning the menu's Optimize screen, the panel's Server tuning card and
// `backpack tune` all offer. The three differ in where the question is asked,
// not in what is done, so what is done lives here once.

// The seams a test replaces so nothing touches the machine running it.
var (
	tuningApply   = optimize.Apply
	tuningEnable  = optimize.EnableHighConcurrency
	tuningRestore = optimize.RestoreHighConcurrency
	tuningOn      = optimize.HighConcurrencyEnabled
	tuningRoot    = func() bool { return os.Geteuid() == 0 }
	tuningLinux   = func() bool { return runtime.GOOS == "linux" }
)

// TuningState is what the Optimize screen and the panel's card show.
type TuningState struct {
	Linux bool `json:"linux"`
	Root  bool `json:"root"`
	// HighConcurrency is the opt-in profile that widens the source ports to
	// HighConcurrencyRange; it is separate from the ordinary optimizer.
	HighConcurrency      bool   `json:"highConcurrency"`
	HighConcurrencyRange string `json:"highConcurrencyRange"`
}

// CurrentTuning reads the state without changing anything.
func CurrentTuning() TuningState {
	return TuningState{
		Linux: tuningLinux(), Root: tuningRoot(),
		HighConcurrency:      tuningOn(),
		HighConcurrencyRange: optimize.HighConcurrencyRange,
	}
}

func tuningAllowed() error {
	if !tuningLinux() {
		return errors.New("host tuning is only supported on Linux")
	}
	if !tuningRoot() {
		return errors.New("host tuning requires root")
	}
	return nil
}

// ApplyOptimizations runs the ordinary optimizer (BBR + fq, socket buffers,
// file limits, the tunnels' ports reserved) and returns what it did, a line at
// a time.
func ApplyOptimizations() ([]string, error) {
	if err := tuningAllowed(); err != nil {
		return nil, err
	}
	var lines []string
	tuningApply(func(l string) { lines = append(lines, l) }, ReservedPorts())
	return lines, nil
}

// EnableHighConcurrency widens the source-port range for a server carrying
// very many connections, keeping every port a tunnel listens on reserved. It
// returns the ports it reserved.
func EnableHighConcurrency() (string, error) {
	if err := tuningAllowed(); err != nil {
		return "", err
	}
	reserved, err := tuningEnable(ReservedPorts())
	if err != nil {
		return "", fmt.Errorf("high-concurrency tuning failed: %w", err)
	}
	return reserved, nil
}

// RestoreHighConcurrency puts the original port range and reservations back.
func RestoreHighConcurrency() error {
	if err := tuningAllowed(); err != nil {
		return err
	}
	if err := tuningRestore(); err != nil {
		return fmt.Errorf("restore failed: %w", err)
	}
	return nil
}
