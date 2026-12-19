package cli

import (
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/assist"
)

func TestAssistantEnableForwardsAPortAndPrintsAJoinCode(t *testing.T) {
	assist.Dir = t.TempDir()
	prevE, prevR, prevRoot, prevHub := ensureAssistantPort, removeAssistantPort, isRoot, assistantHubPort
	defer func() {
		ensureAssistantPort, removeAssistantPort, isRoot, assistantHubPort = prevE, prevR, prevRoot, prevHub
	}()
	isRoot = func() bool { return true }
	assistantHubPort = func() int { return 28641 }
	var gotTunnel string
	var gotHub int
	ensureAssistantPort = func(name string, hub int) (int, error) { gotTunnel, gotHub = name, hub; return 31337, nil }
	removed := ""
	removeAssistantPort = func(name string, hub int) error { removed = name; return nil }

	r := runAssistant([]string{"enable", "--tunnel", "iran-a"})
	if r.Code != 0 || gotTunnel != "iran-a" || gotHub != 28641 {
		t.Fatalf("enable: %+v tunnel=%q hub=%d", r, gotTunnel, gotHub)
	}
	cfg, _ := assist.Load()
	if cfg.Agent != "127.0.0.1:31337" || cfg.Secret == "" || cfg.Tunnel != "iran-a" {
		t.Errorf("saved %+v", cfg)
	}
	i := strings.Index(r.Out, "bpa1.")
	if i < 0 {
		t.Fatalf("no join code in %q", r.Out)
	}
	code := r.Out[i:]
	code = code[:strings.IndexAny(code, "'\n")]
	got, err := assist.ParseJoinCode(code)
	if err != nil || got.Secret != cfg.Secret || got.Listen != "127.0.0.1:28641" {
		t.Errorf("the code does not match the saved secret: %+v %v", got, err)
	}
	if strings.Contains(r.Out, cfg.Secret) && !strings.Contains(code, "bpa1.") {
		t.Error("the bare secret was printed")
	}
	if s := runAssistant([]string{"status"}); !strings.Contains(s.Out, "Iran end") {
		t.Errorf("status = %q", s.Out)
	}
	if d := runAssistant([]string{"disable"}); d.Code != 0 || removed != "iran-a" {
		t.Errorf("disable: %+v removed=%q", d, removed)
	}
	if c, _ := assist.Load(); c.Secret != "" {
		t.Error("the link survived disable")
	}
}

func TestAssistantJoinAcceptsACodeAndRefusesJunkAndNonRoot(t *testing.T) {
	assist.Dir = t.TempDir()
	prevRoot := isRoot
	defer func() { isRoot = prevRoot }()
	code := assist.JoinCode("s3", "127.0.0.1:28641")
	isRoot = func() bool { return false }
	if r := runAssistant([]string{"join", code}); r.Code == 0 {
		t.Error("join worked without root")
	}
	isRoot = func() bool { return true }
	if r := runAssistant([]string{"join", "nonsense"}); r.Code != CodeUsage {
		t.Errorf("junk code = %+v", r)
	}
	if r := runAssistant([]string{"join", code}); r.Code != 0 {
		t.Fatalf("join = %+v", r)
	}
	if c, _ := assist.Load(); c.Listen != "127.0.0.1:28641" || c.Agent != "" {
		t.Errorf("saved %+v", c)
	}
	if r := runAssistant([]string{"status"}); !strings.Contains(r.Out, "kharej end") {
		t.Errorf("status = %q", r.Out)
	}
}

func TestAssistantNeedsATunnelToEnable(t *testing.T) {
	prev := isRoot
	defer func() { isRoot = prev }()
	isRoot = func() bool { return true }
	if r := runAssistant([]string{"enable"}); r.Code != CodeUsage {
		t.Errorf("no tunnel = %+v", r)
	}
	if r := runAssistant(nil); r.Code != CodeUsage {
		t.Errorf("no subcommand = %+v", r)
	}
}
