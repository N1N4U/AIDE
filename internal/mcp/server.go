package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
	"github.com/N1N4U/AIDE/internal/lean"
	"github.com/N1N4U/AIDE/internal/rules"
)

const protocolVersion = "2024-11-05"

// Server implements a minimal JSON-RPC 2.0 MCP server over stdio.
type Server struct {
	root    string
	version string
}

// NewServer creates an MCP server scoped to a codespace root directory.
func NewServer(root, version string) *Server {
	if version == "" {
		version = "0.1.0"
	}
	return &Server{root: root, version: version}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads newline-delimited JSON-RPC messages from in and writes responses to out.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(out)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "invalid JSON"},
			})
			continue
		}
		// Notifications have no id and expect no reply.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		res, rpcErr := s.handle(req.Method, req.Params)
		resp := rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res, Error: rpcErr}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (s *Server) handle(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{
				"name":    "aide-mcp",
				"version": s.version,
			},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolDefinitions()}, nil
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(params, &call); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid tool call params"}
		}
		out, isErr := s.callTool(call.Name, call.Arguments)
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": out}},
			"isError": isErr,
		}, nil
	default:
		return nil, &rpcError{Code: -32601, Message: fmt.Sprintf("method %q not found", method)}
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		tool("aide_status", "Return codespace metadata, drift report, graph nodes, and effective rules summary.", map[string]any{}),
		tool("aide_get_snapshot", "Rebuild and return the prefix-stable .ai/snapshot.md context doc.", map[string]any{
			"stage": prop("string", "Optional active workflow stage"),
		}),
		tool("aide_index_graph", "Auto-scan workspace source files and populate .ai/graph/ nodes and dependency edges without overwriting notes.", map[string]any{}),
		tool("aide_get_node", "Read a Context Graph node (.md + .toon) and include git diff if stale.", map[string]any{
			"id": prop("string", "Node ID (e.g., auth, db)"),
		}, "id"),
		tool("aide_save_node", "Create or update a Context Graph node in .ai/graph/nodes/<id>.md.", map[string]any{
			"id":        prop("string", "Node ID"),
			"body":      prop("string", "Concise Markdown intent, invariants, and decisions"),
			"files":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Relative file paths owned by this node"},
			"edges_out": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Dependent node IDs"},
		}, "id", "body"),
		tool("aide_checkpoint", "Run a deterministic Context Git checkpoint (SHA-256 hashes + optional git HEAD).", map[string]any{
			"message":        prop("string", "Short checkpoint summary"),
			"verified_nodes": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Node IDs verified fresh in this turn"},
		}),
		tool("aide_rules", "Return merged global and per-codespace rules and workflow pipeline.", map[string]any{}),
		tool("aide_verify_gate", "Verify a workflow stage gate (warns by default; fails strictly when strict: true).", map[string]any{
			"stage":         prop("string", "Stage name (e.g., research, plan, code, fix, commit, build, list_changes, list_tests)"),
			"summary":       prop("string", "Text evidence for research/plan/list_tests"),
			"changed_files": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Changed relative file paths"},
			"exit_code":     prop("integer", "Command exit code for fix/build"),
			"checkpoint_id": prop("string", "Checkpoint ID for commit"),
		}, "stage"),
		tool("aide_write_handoff", "Save a structured provider-switching handoff packet for a thread.", map[string]any{
			"thread_id": prop("string", "Thread ID"),
			"content":   prop("string", "Compact Markdown handoff packet"),
		}, "thread_id", "content"),
		tool("lean_store_output", "Store bulky CLI/build/test output in SQLite FTS5 and return a compact preview + ref.", map[string]any{
			"label":         prop("string", "Label for the output (e.g., go-test)"),
			"exit_code":     prop("integer", "Command exit code"),
			"content":       prop("string", "Full raw output text"),
			"preview_lines": prop("integer", "Max preview lines (default 15)"),
		}, "label", "content"),
		tool("lean_search", "Search sandboxed outputs in .ai/cache/outputs.db via SQLite FTS5.", map[string]any{
			"ref":   prop("string", "Optional output ref to scope search"),
			"query": prop("string", "FTS5 search query"),
			"limit": prop("integer", "Max snippets (default 5)"),
		}, "query"),
	}
}

func tool(name, desc string, props map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return map[string]any{"name": name, "description": desc, "inputSchema": schema}
}

func prop(typ, desc string) map[string]any {
	return map[string]any{"type": typ, "description": desc}
}

func (s *Server) callTool(name string, rawArgs json.RawMessage) (string, bool) {
	switch name {
	case "aide_status":
		meta, err := codespace.ReadMeta(s.root)
		if err != nil {
			return err.Error(), true
		}
		drift, err := contextgit.DetectDrift(s.root)
		if err != nil {
			return err.Error(), true
		}
		nodes, err := contextgit.ListNodes(s.root)
		if err != nil {
			return err.Error(), true
		}
		eff, err := rules.Load(s.root)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(map[string]any{
			"codespace": meta,
			"drift":     drift,
			"nodes":     len(nodes),
			"index":     lean.EncodeIndexTOON(nodes),
			"rules": map[string]any{
				"workflow": eff.Workflow,
				"strict":   eff.Strict,
				"pipeline": eff.Pipeline,
			},
		}), false

	case "aide_get_snapshot":
		var a struct {
			Stage string `json:"stage"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		meta, err := codespace.ReadMeta(s.root)
		if err != nil {
			return err.Error(), true
		}
		nodes, err := contextgit.ListNodes(s.root)
		if err != nil {
			return err.Error(), true
		}
		eff, err := rules.Load(s.root)
		if err != nil {
			return err.Error(), true
		}
		snap, err := lean.BuildSnapshot(s.root, meta, eff.Body, a.Stage, nodes)
		if err != nil {
			return err.Error(), true
		}
		return snap, false

	case "aide_index_graph":
		rep, err := contextgit.AutoIndex(s.root)
		if err != nil {
			return err.Error(), true
		}
		nodes, _ := contextgit.ListNodes(s.root)
		_, _ = lean.WriteIndexAndNodes(s.root, nodes)
		if meta, merr := codespace.ReadMeta(s.root); merr == nil {
			eff, _ := rules.Load(s.root)
			_, _ = lean.BuildSnapshot(s.root, meta, eff.Body, "", nodes)
		}
		return toJSON(rep), false

	case "aide_get_node":
		var a struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.ID == "" {
			return "missing node id", true
		}
		n, err := contextgit.GetNode(s.root, a.ID)
		if err != nil {
			return err.Error(), true
		}
		var b strings.Builder
		b.WriteString(lean.EncodeNodeTOON(n))
		b.WriteString("\n")
		b.WriteString(n.Body)
		if n.Status == contextgit.NodeStale && n.VerifiedGitSHA != "" && len(n.Files) > 0 && contextgit.HasGit(s.root) {
			if diff, err := contextgit.GitDiffSince(s.root, n.VerifiedGitSHA, n.Files); err == nil && strings.TrimSpace(diff) != "" {
				b.WriteString("\n\n## Git Diff Since Verified SHA\n```diff\n")
				b.WriteString(diff)
				b.WriteString("\n```\n")
			}
		}
		return b.String(), false

	case "aide_save_node":
		var a struct {
			ID       string   `json:"id"`
			Body     string   `json:"body"`
			Files    []string `json:"files"`
			EdgesOut []string `json:"edges_out"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.ID == "" {
			return "invalid node arguments", true
		}
		n := contextgit.Node{
			NodeFrontmatter: contextgit.NodeFrontmatter{
				ID:             a.ID,
				Status:         contextgit.NodeFresh,
				VerifiedGitSHA: contextgit.GitHEAD(s.root),
				Files:          a.Files,
				EdgesOut:       a.EdgesOut,
			},
			Body: a.Body,
		}
		if err := contextgit.SaveNode(s.root, n); err != nil {
			return err.Error(), true
		}
		nodes, _ := contextgit.ListNodes(s.root)
		_, _ = lean.WriteIndexAndNodes(s.root, nodes)
		return toJSON(n), false

	case "aide_checkpoint":
		var a struct {
			Message       string   `json:"message"`
			VerifiedNodes []string `json:"verified_nodes"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		cp, err := contextgit.Checkpoint(s.root, a.Message, a.VerifiedNodes)
		if err != nil {
			return err.Error(), true
		}
		nodes, _ := contextgit.ListNodes(s.root)
		_, _ = lean.WriteIndexAndNodes(s.root, nodes)
		if meta, merr := codespace.ReadMeta(s.root); merr == nil {
			eff, _ := rules.Load(s.root)
			_, _ = lean.BuildSnapshot(s.root, meta, eff.Body, "", nodes)
		}
		return toJSON(cp), false

	case "aide_rules":
		eff, err := rules.Load(s.root)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(eff), false

	case "aide_verify_gate":
		var a struct {
			Stage        string   `json:"stage"`
			Summary      string   `json:"summary"`
			ChangedFiles []string `json:"changed_files"`
			ExitCode     *int     `json:"exit_code"`
			CheckpointID string   `json:"checkpoint_id"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Stage == "" {
			return "stage is required", true
		}
		eff, err := rules.Load(s.root)
		if err != nil {
			return err.Error(), true
		}
		res := rules.VerifyGate(eff, a.Stage, rules.GateEvidence{
			Summary:      a.Summary,
			ChangedFiles: a.ChangedFiles,
			ExitCode:     a.ExitCode,
			CheckpointID: a.CheckpointID,
		})
		return toJSON(res), !res.Passed

	case "aide_write_handoff":
		var a struct {
			ThreadID string `json:"thread_id"`
			Content  string `json:"content"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.ThreadID == "" {
			return "thread_id and content are required", true
		}
		p, err := contextgit.WriteHandoff(s.root, a.ThreadID, a.Content)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(map[string]string{"path": p}), false

	case "lean_store_output":
		var a struct {
			Label        string `json:"label"`
			ExitCode     int    `json:"exit_code"`
			Content      string `json:"content"`
			PreviewLines int    `json:"preview_lines"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Label == "" {
			return "label and content are required", true
		}
		store, err := lean.OpenOutputStore(s.root)
		if err != nil {
			return err.Error(), true
		}
		defer store.Close()
		sum, err := store.Store(a.Label, a.ExitCode, a.Content, a.PreviewLines)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(sum), false

	case "lean_search":
		var a struct {
			Ref   string `json:"ref"`
			Query string `json:"query"`
			Limit int    `json:"limit"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Query == "" {
			return "query is required", true
		}
		store, err := lean.OpenOutputStore(s.root)
		if err != nil {
			return err.Error(), true
		}
		defer store.Close()
		snips, err := store.Search(a.Ref, a.Query, a.Limit)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(map[string]any{"matches": snips}), false

	default:
		return fmt.Sprintf("unknown tool %q", name), true
	}
}

func toJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(b)
}
