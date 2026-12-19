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
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// supported are the protocol revisions this understands, newest first. The
// client's own is answered when it is one of them, else the newest.
var supported = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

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
			send(response{ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if len(req.ID) == 0 { // a notification: no answer is owed
			continue
		}
		switch req.Method {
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
			send(response{ID: req.ID, Result: map[string]any{
				"protocolVersion": ver,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": info.Name, "version": info.Version},
			}})
		case "ping":
			send(response{ID: req.ID, Result: map[string]any{}})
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
			send(response{ID: req.ID, Result: map[string]any{"tools": list}})
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &p); err != nil {
				send(response{ID: req.ID, Error: &rpcError{-32602, "bad parameters"}})
				continue
			}
			t, ok := byName[p.Name]
			if !ok {
				send(response{ID: req.ID, Error: &rpcError{-32602, fmt.Sprintf("unknown tool %q", p.Name)}})
				continue
			}
			text, err := t.Run(ctx, p.Arguments)
			res := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
			if err != nil {
				res["isError"] = true
				res["content"] = []map[string]any{{"type": "text", "text": err.Error()}}
			}
			send(response{ID: req.ID, Result: res})
		default:
			send(response{ID: req.ID, Error: &rpcError{-32601, "method not found: " + req.Method}})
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
