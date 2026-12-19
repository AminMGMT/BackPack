package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/backpack/backpack/internal/assist"
	"github.com/backpack/backpack/internal/mcpserver"
)

func mcpAsk(t *testing.T, mask bool, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := ServeMCP(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out, mask); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not JSON: %q", l)
		}
		got = append(got, m)
	}
	return got
}

func TestTheAssistantSeesOnlyReadingTools(t *testing.T) {
	got := mcpAsk(t, true, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := got[0]["result"].(map[string]any)["tools"].([]any)
	want := map[string]bool{"report": true, "diagnosis": true, "analyse_path": true, "logs": true}
	if len(tools) != len(want) {
		t.Fatalf("tools = %d", len(tools))
	}
	for _, x := range tools {
		m := x.(map[string]any)
		if !want[m["name"].(string)] {
			t.Errorf("unexpected tool %v", m["name"])
		}
		if m["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Errorf("%v is not marked read-only", m["name"])
		}
	}
}

func TestTheReportToolAnswersAndAnUnknownTunnelIsRefused(t *testing.T) {
	got := mcpAsk(t, true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"report"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"analyse_path","arguments":{"tunnel":"nope"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"logs","arguments":{"tunnel":"nope"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"diagnosis"}}`)
	text := func(m map[string]any) string {
		return m["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	if !strings.Contains(text(got[0]), "Backpack report") {
		t.Errorf("report = %q", text(got[0]))
	}
	for _, i := range []int{1, 2} {
		if got[i]["result"].(map[string]any)["isError"] != true {
			t.Errorf("call %d for an unknown tunnel was not refused: %v", i, got[i])
		}
	}
	if !strings.Contains(text(got[3]), "What went wrong") {
		t.Errorf("diagnosis = %q", text(got[3]))
	}
}

func TestAliasesResolveOnlyWhenMasked(t *testing.T) {
	ts := []TunnelInfo{{Name: "alpha"}, {Name: "beta"}}
	if _, ok := aliasTable(ts, true)["tunnel-2"]; !ok {
		t.Error("tunnel-2 does not resolve under a mask")
	}
	if _, ok := aliasTable(ts, false)["tunnel-2"]; ok {
		t.Error("an alias resolves with no mask")
	}
	h, p := TunnelInfo{Role: "server", KharejIP: "1.2.3.4", TunnelPort: "443"}.farEnd()
	if h != "1.2.3.4" || p != "443" {
		t.Errorf("far end of an Iran tunnel = %s:%s", h, p)
	}
	h, _ = TunnelInfo{Role: "client", IranIP: "5.6.7.8", Addr: "5.6.7.8:443"}.farEnd()
	if h != "5.6.7.8" {
		t.Errorf("far end of a kharej tunnel = %s", h)
	}
}

func TestEveryToolCanBeAskedOfTheIranServerAndTheLinkIsReported(t *testing.T) {
	hub, err := assist.Listen("127.0.0.1:0", "k")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go assist.ServeAgent(ctx, hub.Addr(), "k", "iran", RunTool)

	tools := withPeer(mcpTools(true), hub, true)
	byName := map[string]mcpserver.Tool{}
	for _, tl := range tools {
		byName[tl.Name] = tl
	}
	for _, n := range []string{"report", "diagnosis", "analyse_path", "logs"} {
		tl, ok := byName[n]
		if !ok || tl.Properties["server"] == nil {
			t.Errorf("%s has no server argument", n)
		}
	}
	link, ok := byName["iran_link"]
	if !ok {
		t.Fatal("no iran_link tool")
	}
	for i := 0; i < 300; i++ {
		if _, up := hub.Connected(); up {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got, _ := link.Run(ctx, nil); !strings.HasPrefix(got, "connected") {
		t.Fatalf("iran_link = %q", got)
	}
	here, err1 := byName["report"].Run(ctx, map[string]any{})
	there, err2 := byName["report"].Run(ctx, map[string]any{"server": "iran"})
	if err1 != nil || err2 != nil || here == "" || there == "" {
		t.Fatalf("report here=%v there=%v", err1, err2)
	}
	if _, err := RunTool(ctx, "nope", nil, true); err == nil {
		t.Error("an unknown tool ran")
	}
	if _, err := byName["logs"].Run(ctx, map[string]any{"server": "iran", "tunnel": "ghost"}); err == nil || !strings.Contains(err.Error(), "no tunnel") {
		t.Errorf("an error on the Iran side should come back as one: %v", err)
	}
}
