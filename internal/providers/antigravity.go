package providers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/N1N4U/AIDE/internal/proc"
)

type PermissionOption struct {
	ID   string `json:"optionId"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type PermissionRequest struct {
	Title    string
	Question bool
	Options  []PermissionOption
}

type acpEnvelope struct {
	ID     json.RawMessage
	Method string
	Params json.RawMessage
	Result json.RawMessage
	Error  *struct {
		Code    int
		Message string
	}
}

// RunAntigravity uses the official local agy runtime and ACP v1 over stdio.
func RunAntigravity(ctx context.Context, dir, prompt string, onText func(string), permission func(PermissionRequest) string) error {
	binary, err := exec.LookPath("agy")
	if err != nil {
		return errors.New("Antigravity CLI (agy) is missing from PATH")
	}
	cmd := exec.CommandContext(ctx, binary, "acp")
	cmd.Dir = dir
	cmd.Stderr = io.Discard
	proc.HideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = in.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	return runACP(ctx, out, in, dir, prompt, onText, permission)
}

func runACP(ctx context.Context, out io.Reader, in io.Writer, dir, prompt string, onText func(string), permission func(PermissionRequest) string) error {
	enc := json.NewEncoder(in)
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 65536), 8*1024*1024)
	read := func(id int, target any) error {
		for scan.Scan() {
			var msg acpEnvelope
			if err := json.Unmarshal(scan.Bytes(), &msg); err != nil {
				return fmt.Errorf("invalid Antigravity ACP message: %w", err)
			}
			switch {
			case msg.Method == "session/update":
				var event struct {
					Update struct {
						SessionUpdate string
						Content       struct{ Type, Text string }
					}
				}
				if json.Unmarshal(msg.Params, &event) == nil && event.Update.SessionUpdate == "agent_message_chunk" && event.Update.Content.Type == "text" {
					onText(event.Update.Content.Text)
				}
			case msg.Method == "session/request_permission" && len(msg.ID) > 0:
				var params struct {
					ToolCall struct{ Title, ToolCallID string }
					Options  []PermissionOption
				}
				decision := ""
				if json.Unmarshal(msg.Params, &params) == nil && len(params.Options) > 0 {
					question := strings.HasPrefix(params.ToolCall.ToolCallID, "interaction_")
					options := make([]PermissionOption, 0, len(params.Options))
					for _, option := range params.Options {
						if option.ID != "" && (question || option.Kind == "allow_once" || option.Kind == "reject_once") {
							options = append(options, option)
						}
					}
					if len(options) > 0 {
						decision = permission(PermissionRequest{Title: params.ToolCall.Title, Question: question, Options: options})
					}
				}
				outcome := map[string]string{"outcome": "cancelled"}
				for _, option := range params.Options {
					if decision != "" && option.ID == decision {
						outcome = map[string]string{"outcome": "selected", "optionId": decision}
						break
					}
				}
				if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"outcome": outcome}}); err != nil {
					return err
				}
			case msg.Method != "" && len(msg.ID) > 0:
				if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "error": map[string]any{"code": -32601, "message": "Client method is unsupported"}}); err != nil {
					return err
				}
			case msg.Method == "" && string(msg.ID) == fmt.Sprint(id):
				if msg.Error != nil {
					return fmt.Errorf("Antigravity ACP (%d): %s", msg.Error.Code, strings.TrimSpace(msg.Error.Message))
				}
				return json.Unmarshal(msg.Result, target)
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := scan.Err(); err != nil {
			return err
		}
		return errors.New("Antigravity ACP closed the connection")
	}
	request := func(id int, method string, params, target any) error {
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
			return err
		}
		return read(id, target)
	}
	var init struct{ ProtocolVersion int }
	if err := request(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, &init); err != nil {
		return err
	}
	if init.ProtocolVersion != 1 {
		return fmt.Errorf("unsupported Antigravity ACP protocol version %d", init.ProtocolVersion)
	}
	var session struct{ SessionID string }
	if err := request(2, "session/new", map[string]any{"cwd": dir, "mcpServers": []any{}}, &session); err != nil {
		return err
	}
	if session.SessionID == "" {
		return errors.New("Antigravity returned no session ID")
	}
	var result struct{ StopReason string }
	return request(3, "session/prompt", map[string]any{"sessionId": session.SessionID, "prompt": []map[string]string{{"type": "text", "text": prompt}}}, &result)
}
