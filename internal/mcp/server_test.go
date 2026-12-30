package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/N1N4U/AIDE/internal/codespace"
)

func TestMCPInitializeAndTools(t *testing.T) {
	t.Setenv("AIDE_HOME", t.TempDir())
	root := t.TempDir()
	if _, err := codespace.Init(root, "TestSpace", nil); err != nil {
		t.Fatal(err)
	}

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"aide_status","arguments":{}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := NewServer(root, "0.1.0-test").Serve(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC responses (notification ignored), got %d: %s", len(lines), out.String())
	}
	for _, line := range lines {
		var resp map[string]any
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("invalid JSON response %q: %v", line, err)
		}
		if resp["error"] != nil {
			t.Fatalf("unexpected RPC error: %v", resp["error"])
		}
	}
}
