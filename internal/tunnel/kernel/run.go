package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/backpack/backpack/config"
)

// Command runs one external program. It is a parameter so tests can record
// the commands instead of running them.
type Command func(context.Context, string, []string, io.Reader) ([]byte, error)

func command(ctx context.Context, name string, args []string, input io.Reader) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = input
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("kernel: %s %s failed: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// execute applies a plan. If a step fails everything already created is
// removed. A leftover interface of the same name is replaced only when it is
// tagged as this tunnel's own, so an operator's interface is never deleted.
func execute(ctx context.Context, p Plan, run Command) (cleanup func() error, err error) {
	var undo [][]string
	cleanup = func() error {
		clean, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		var failures []error
		for i := len(undo) - 1; i >= 0; i-- {
			if _, e := run(clean, "ip", undo[i], nil); e != nil {
				failures = append(failures, e)
			}
		}
		undo = nil
		return errors.Join(failures...)
	}
	for _, name := range p.Interfaces {
		out, e := run(ctx, "ip", []string{"-j", "link", "show", "dev", name}, nil)
		if e != nil {
			continue
		}
		var links []struct {
			Alias string `json:"ifalias"`
		}
		if json.Unmarshal(out, &links) != nil || len(links) != 1 || links[0].Alias != owner(p.Config) {
			return cleanup, fmt.Errorf("kernel: interface %s already exists and is not owned by this tunnel", name)
		}
		if _, e = run(ctx, "ip", []string{"link", "del", name}, nil); e != nil {
			return cleanup, e
		}
	}
	for _, step := range p.Steps {
		if _, err = run(ctx, "ip", step.Args, nil); err != nil {
			return cleanup, errors.Join(err, cleanup())
		}
		if len(step.Undo) > 0 {
			undo = append(undo, step.Undo)
		}
	}
	return cleanup, nil
}

// Run owns one tunnel until ctx ends. Its lock outlives teardown, so a second
// process cannot delete a running generation.
func Run(ctx context.Context, input config.KernelConfig) error {
	return RunManaged(ctx, input, nil)
}

// RunManaged is Run with a callback that reports whether the local data plane
// is up. Readiness does not claim that the remote end is reachable.
func RunManaged(ctx context.Context, input config.KernelConfig, ready func(bool)) (err error) {
	if ready != nil {
		ready(false)
		defer ready(false)
	}
	p, err := Build(input)
	if err != nil {
		return err
	}
	c := p.Config
	release, err := lock(c.Interface)
	if err != nil {
		return err
	}
	defer release()
	// FOU/GUE is a generic-netlink family that ip does not reliably autoload.
	// If the module is built in, modprobe fails harmlessly and the real
	// command below stays the authority.
	if c.Method == "fou-gre" || c.Method == "gue-ipip" {
		_, _ = command(ctx, "modprobe", []string{"fou"}, nil)
	}
	clean, err := execute(ctx, p, command)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, clean()) }()
	if c.Method == "xgre" {
		// Confined to the interface this tunnel owns, which takes them away
		// with it. The host's own forwarding and firewall policy stay as they are.
		if _, err = command(ctx, "sysctl", []string{"-w", "net.ipv4.conf." + c.Interface + ".rp_filter=2", "net.ipv4.conf." + c.Interface + ".forwarding=1"}, nil); err != nil {
			return err
		}
	}
	forwarder, err := Forwarder(c)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := make(chan error, 1)
	if forwarder != nil {
		go func() { failed <- forwarder.Run(runCtx) }()
	}
	if ready != nil {
		ready(true)
	}
	select {
	case <-ctx.Done():
		return nil
	case e := <-failed:
		if ctx.Err() != nil {
			return nil
		}
		return e
	}
}
