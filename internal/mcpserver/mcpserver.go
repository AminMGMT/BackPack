// Package mcpserver speaks just enough of the Model Context Protocol over a
// pair of streams to offer a list of tools to an AI assistant.
//
// The transport is standard input and output, one JSON message per line: the
// assistant starts `backpack --mcp` itself — on this machine, or on another one
// through ssh — and that is the whole of the access control. There is no
// listener, no token and no port.
package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

// Tool is one thing the assistant may ask for.
type Tool struct {
	Name        string
	Description string
	// Properties is the JSON Schema of the tool's arguments, by name.
	Properties map[string]any
	Required   []string
	// Run does the work. Its text is what the assistant reads; an error is
	// reported to it as the tool's failure, not as a protocol error.
	Run func(ctx context.Context, args map[string]any) (string, error)
}

// Info names the server to the client.
type Info struct{ Name, Version string }

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// supported are the revisions that open with a handshake, newest first. The
// client's own is answered when it is one of them, else the newest.
var supported = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// modern is the revision with no handshake: every request says in _meta which
// version it speaks, and every result says that it is complete. Both kinds of
// client are answered, each in its own way.
const (
	modern      = "2026-07-28"
	metaVersion = "io.modelcontextprotocol/protocolVersion"
	metaClient  = "io.modelcontextprotocol/clientCapabilities"
	metaServer  = "io.modelcontextprotocol/serverInfo"
	// The tool list only changes with the binary.
	listTTLMs = 5 * 60 * 1000
)

// Serve reads requests from r and writes answers to w until r ends or ctx is
// cancelled.
func Serve(ctx context.Context, r io.Reader, w io.Writer, info Info, tools []Tool) error {
	byName := map[string]Tool{}
	for _, t := range tools {
		byName[t.Name] = t
	}
	var mu sync.Mutex
	send := func(resp response) {
		resp.JSONRPC = "2.0"
		b, err := json.Marshal(resp)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write(append(b, '\n'))
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() && ctx.Err() == nil {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			send(response{ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if len(req.ID) == 0 { // a notification: no answer is owed
			continue
		}
		var env struct {
			Meta map[string]json.RawMessage `json:"_meta"`
		}
		if err := json.Unmarshal(req.Params, &env); err != nil {
			env.Meta = nil // no parameters, or none that carry _meta
		}
		stateless := env.Meta[metaVersion] != nil
		if stateless {
			var asked string
			if err := json.Unmarshal(env.Meta[metaVersion], &asked); err != nil || asked != modern {
				send(response{ID: req.ID, Error: &rpcError{Code: -32022, Message: "unsupported protocol version",
					Data: map[string]any{"supported": []string{modern}, "requested": asked}}})
				continue
			}
			if env.Meta[metaClient] == nil {
				send(response{ID: req.ID, Error: &rpcError{Code: -32602, Message: "missing " + metaClient}})
				continue
			}
		}
		reply := func(res map[string]any, cacheable bool) {
			if stateless {
				res["resultType"] = "complete"
				res["_meta"] = map[string]any{metaServer: map[string]any{"name": info.Name, "version": info.Version}}
				if cacheable {
					res["ttlMs"], res["cacheScope"] = listTTLMs, "private"
				}
			}
			send(response{ID: req.ID, Result: res})
		}
		switch req.Method {
		case "server/discover":
			if !stateless {
				send(response{ID: req.ID, Error: &rpcError{Code: -32602, Message: "missing " + metaVersion}})
				continue
			}
			reply(map[string]any{"supportedVersions": []string{modern}, "capabilities": map[string]any{"tools": map[string]any{}}}, true)
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			ver := supported[0]
			// A client that names no version, or one that cannot be read, is
			// answered with the newest: the handshake does not fail for it.
			if json.Unmarshal(req.Params, &p) == nil {
				for _, s := range supported {
					if s == p.ProtocolVersion {
						ver = s
					}
				}
			}
			reply(map[string]any{
				"protocolVersion": ver,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": info.Name, "version": info.Version},
			}, false)
		case "ping":
			reply(map[string]any{}, false)
		case "tools/list":
			list := make([]map[string]any, 0, len(tools))
			for _, t := range tools {
				schema := map[string]any{"type": "object", "properties": orEmpty(t.Properties)}
				if len(t.Required) > 0 {
					schema["required"] = t.Required
				}
				list = append(list, map[string]any{
					"name": t.Name, "description": t.Description, "inputSchema": schema,
					"annotations": map[string]any{"readOnlyHint": true},
				})
			}
			reply(map[string]any{"tools": list}, true)
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &p); err != nil {
				send(response{ID: req.ID, Error: &rpcError{Code: -32602, Message: "bad parameters"}})
				continue
			}
			t, ok := byName[p.Name]
			if !ok {
				send(response{ID: req.ID, Error: &rpcError{Code: -32602, Message: fmt.Sprintf("unknown tool %q", p.Name)}})
				continue
			}
			text, err := t.Run(ctx, p.Arguments)
			res := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
			if err != nil {
				res["isError"] = true
				res["content"] = []map[string]any{{"type": "text", "text": err.Error()}}
			}
			reply(res, false)
		default:
			send(response{ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}})
		}
	}
	return sc.Err()
}

func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}
