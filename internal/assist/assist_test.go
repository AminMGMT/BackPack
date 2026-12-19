package assist

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) {
	t.Helper()
	Dir = t.TempDir()
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func echo(_ context.Context, tool string, args map[string]any, mask bool) (string, error) {
	if tool == "boom" {
		return "", errors.New("it broke on iran")
	}
	if mask {
		return "masked " + tool, nil
	}
	return "open " + tool + " " + args["x"].(string), nil
}

func TestTheHubAsksTheAgentThroughTheLink(t *testing.T) {
	hub, err := Listen("127.0.0.1:0", "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := hub.Call(ctx, "report", nil, true); err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Errorf("a call with no agent = %v", err)
	}
	go ServeAgent(ctx, hub.Addr(), "s3cret", "iran-1", echo)
	waitFor(t, "the agent", func() bool { _, ok := hub.Connected(); return ok })
	if n, _ := hub.Connected(); n != "iran-1" {
		t.Errorf("agent name = %q", n)
	}
	if got, err := hub.Call(ctx, "report", nil, true); err != nil || got != "masked report" {
		t.Errorf("masked call = %q %v", got, err)
	}
	if got, err := hub.Call(ctx, "logs", map[string]any{"x": "y"}, false); err != nil || got != "open logs y" {
		t.Errorf("arguments and the mask did not travel: %q %v", got, err)
	}
	if _, err := hub.Call(ctx, "boom", nil, true); err == nil || err.Error() != "it broke on iran" {
		t.Errorf("the agent's failure = %v", err)
	}
}

func TestAnAgentWithTheWrongSecretIsNeverAdmitted(t *testing.T) {
	hub, err := Listen("127.0.0.1:0", "right")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go ServeAgent(ctx, hub.Addr(), "wrong", "intruder", echo)
	time.Sleep(400 * time.Millisecond)
	if _, ok := hub.Connected(); ok {
		t.Fatal("an agent with the wrong secret was admitted")
	}
	// Garbage from a local process is dropped without an answer that helps it.
	c, err := net.Dial("tcp", hub.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("{\"name\":\"x\",\"proof\":\"00\"}\n"))
	time.Sleep(100 * time.Millisecond)
	if _, ok := hub.Connected(); ok {
		t.Fatal("a forged proof was admitted")
	}
}

func TestTheAgentComesBackAfterTheLinkDrops(t *testing.T) {
	hub, err := Listen("127.0.0.1:0", "k")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go serveAgent(ctx, hub.Addr(), "k", "iran", echo, 20*time.Millisecond)
	waitFor(t, "the first connection", func() bool { _, ok := hub.Connected(); return ok })
	hub.mu.Lock()
	hub.conn.Close()
	hub.mu.Unlock()
	if _, err := hub.Call(ctx, "report", nil, true); err == nil {
		t.Error("a call on a dropped link succeeded")
	}
	waitFor(t, "the agent to return", func() bool {
		_, ok := hub.Connected()
		return ok
	})
	if got, err := hub.Call(ctx, "report", nil, true); err != nil || got != "masked report" {
		t.Errorf("after reconnecting = %q %v", got, err)
	}
}

func TestJoinCodesRoundTripAndRefuseDamage(t *testing.T) {
	code := JoinCode("abc", "127.0.0.1:28641")
	c, err := ParseJoinCode(code)
	if err != nil || c.Secret != "abc" || c.Listen != "127.0.0.1:28641" {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{"", "nope", "bpa1.", "bpa1.!!!", JoinCode("", "127.0.0.1:1"), JoinCode("s", "no-port")} {
		if _, err := ParseJoinCode(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestTheConfigIsKeptPrivateAndRemovable(t *testing.T) {
	setup(t)
	if c, err := Load(); err != nil || c.Secret != "" {
		t.Fatalf("empty load = %+v %v", c, err)
	}
	if err := Save(Config{Secret: "s", Agent: "127.0.0.1:1"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := Load(); c.Secret != "s" || c.Agent != "127.0.0.1:1" {
		t.Errorf("loaded %+v", c)
	}
	if err := Remove(); err != nil {
		t.Fatal(err)
	}
	if c, _ := Load(); c.Secret != "" {
		t.Error("the link survived Remove")
	}
}
