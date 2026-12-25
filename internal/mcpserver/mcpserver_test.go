package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func run(t *testing.T, in string, tools []Tool) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := Serve(context.Background(), strings.NewReader(in), &out, Info{"backpack", "v0"}, tools); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not JSON: %q", l)
		}
		got = append(got, m)
	}
	return got
}

var echo = Tool{Name: "echo", Description: "says back", Properties: map[string]any{"text": map[string]any{"type": "string"}},
	Run: func(_ context.Context, a map[string]any) (string, error) { return "heard " + a["text"].(string), nil }}
var boom = Tool{Name: "boom", Run: func(context.Context, map[string]any) (string, error) { return "", errors.New("it broke") }}

func TestTheHandshakeAndTheToolList(t *testing.T) {
	got := run(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
`, []Tool{echo})
	if len(got) != 2 {
		t.Fatalf("a notification was answered, or a request was not: %v", got)
	}
	res := got[0]["result"].(map[string]any)
	if res["protocolVersion"] != "2025-03-26" {
		t.Errorf("the client's version was not answered: %v", res["protocolVersion"])
	}
	tools := got[1]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "echo" {
		t.Errorf("tools = %v", tools)
	}
	if tools[0].(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Error("a tool is not marked read-only")
	}
}

func TestACallReturnsTextAndAFailureIsTheToolsNotTheProtocols(t *testing.T) {
	got := run(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"boom"}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"nope"}}
{"jsonrpc":"2.0","id":4,"method":"resources/list"}
not json
`, []Tool{echo, boom})
	if len(got) != 5 {
		t.Fatalf("answers = %d: %v", len(got), got)
	}
	text := func(m map[string]any) string {
		return m["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	if text(got[0]) != "heard hi" {
		t.Errorf("echo = %q", text(got[0]))
	}
	if got[1]["result"].(map[string]any)["isError"] != true || text(got[1]) != "it broke" {
		t.Errorf("a failing tool = %v", got[1])
	}
	if got[2]["error"] == nil || got[3]["error"] == nil || got[4]["error"] == nil {
		t.Error("an unknown tool, method or garbage was not refused")
	}
}

// Clients on the 2026-07-28 revision send no handshake; each request carries the
// version, and the results have fields the older ones never had.
func TestAClientWithoutAHandshakeIsAnswered(t *testing.T) {
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	got := run(t, `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+meta+`}}
{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{`+meta+`}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"},`+meta+`}}
{"jsonrpc":"2.0","id":4,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}
{"jsonrpc":"2.0","id":5,"method":"tools/list"}
`, []Tool{echo})
	if len(got) != 5 {
		t.Fatalf("answers = %d: %v", len(got), got)
	}
	for i := range 3 {
		res := got[i]["result"].(map[string]any)
		if res["resultType"] != "complete" {
			t.Errorf("answer %d has no resultType: %v", i+1, res)
		}
	}
	found := got[0]["result"].(map[string]any)
	if v := found["supportedVersions"].([]any); len(v) != 1 || v[0] != "2026-07-28" || found["ttlMs"] == nil || found["cacheScope"] != "private" {
		t.Errorf("discover = %v", found)
	}
	if got[1]["result"].(map[string]any)["ttlMs"] == nil {
		t.Error("the tool list carries no caching hint")
	}
	if e := got[3]["error"].(map[string]any); e["code"] != float64(-32022) {
		t.Errorf("an unknown version = %v", e)
	}
	// An older client's answers are as they were.
	if _, ok := got[4]["result"].(map[string]any)["resultType"]; ok {
		t.Error("a handshake client was given the newer fields")
	}
}
