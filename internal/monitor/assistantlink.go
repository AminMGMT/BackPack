package monitor

import (
	"context"
	"time"

	"github.com/backpack/backpack/internal/assist"
	"github.com/backpack/backpack/internal/webui"
)

// runAssistantLink is the Iran server's end of the assistant's link: while an
// agent address is configured it keeps a connection open to the kharej server
// through the tunnel and answers the read-only tools it is asked for.
//
// The configuration is read again every half minute, so enabling or removing
// the link with the CLI takes effect without restarting the monitor.
func runAssistantLink(ctx context.Context) {
	var running assist.Config
	var stop func() = func() {}
	defer func() { stop() }()
	for {
		cfg, err := assist.Load()
		if err != nil || cfg.Agent == "" || cfg.Secret == "" {
			cfg = assist.Config{}
		}
		if cfg != running {
			stop()
			running, stop = cfg, func() {}
			if cfg.Agent != "" {
				stop = startAgent(ctx, cfg)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

func startAgent(ctx context.Context, cfg assist.Config) func() {
	c, cancel := context.WithCancel(ctx)
	go assist.ServeAgent(c, cfg.Agent, cfg.Secret, "iran", webui.RunTool)
	return cancel
}
