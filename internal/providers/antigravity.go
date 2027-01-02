package providers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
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

type ACPSelection struct {
	Model        string
	Effort       string
	ResumeID     string
	ResumePrompt string
	BinaryPath   string
	Env          []string
	OnSession    func(string)
	OnActivity   func(string)
	OnThinking   func(string)
}

// RunAntigravity uses the official local agy runtime and ACP v1 over stdio.
func RunAntigravity(ctx context.Context, dir, prompt string, onText func(string), permission func(PermissionRequest) string, selection ACPSelection) error {
	binary := ""
	if selection.BinaryPath != "" {
		if _, err := os.Stat(selection.BinaryPath); err == nil {
			binary = selection.BinaryPath
		}
	}
	if binary == "" {
		var err error
		binary, err = exec.LookPath("agy")
		if err != nil {
			binary = fallbackBinaryPath("antigravity")
		}
		if binary == "" {
			return errors.New("Antigravity ACP runtime (agy) is missing from PATH")
		}
	}
	cmd := exec.CommandContext(ctx, binary, "acp")
	cmd.Dir = dir
	if len(selection.Env) > 0 {
		cmd.Env = selection.Env
	}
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
	return runACP(ctx, out, in, dir, prompt, onText, permission, selection)
}

func runACP(ctx context.Context, out io.Reader, in io.Writer, dir, prompt string, onText func(string), permission func(PermissionRequest) string, selections ...ACPSelection) error {
	var selection ACPSelection
	if len(selections) > 0 {
		selection = selections[0]
	}
	forward := false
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
						Title         string
						Kind          string
						Status        string
						Content       struct{ Type, Text string }
					}
				}
				if forward && json.Unmarshal(msg.Params, &event) == nil {
					if event.Update.SessionUpdate == "agent_message_chunk" && event.Update.Content.Type == "text" {
						onText(event.Update.Content.Text)
					} else if selection.OnThinking != nil && event.Update.SessionUpdate == "agent_thought_chunk" && event.Update.Content.Type == "text" {
						selection.OnThinking(event.Update.Content.Text)
					} else if selection.OnActivity != nil && (event.Update.SessionUpdate == "tool_call" || event.Update.SessionUpdate == "tool_call_update") {
						title := strings.TrimSpace(event.Update.Title)
						if title != "" && (event.Update.SessionUpdate == "tool_call" || event.Update.Status == "completed" || event.Update.Status == "failed") {
							prefix := ""
							if event.Update.Status == "failed" {
								prefix = "Failed: "
							} else if event.Update.Kind != "" {
								prefix = strings.ToUpper(event.Update.Kind[:1]) + event.Update.Kind[1:] + " "
							}
							selection.OnActivity(prefix + title)
						}
					}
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
	var init struct {
		ProtocolVersion   int
		AgentCapabilities struct {
			LoadSession         bool
			SessionCapabilities struct{ Resume json.RawMessage }
		}
	}
	if err := request(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, &init); err != nil {
		return err
	}
	if init.ProtocolVersion != 1 {
		return fmt.Errorf("unsupported Antigravity ACP protocol version %d", init.ProtocolVersion)
	}
	type configOption struct{ ID, Category string }
	var session struct {
		SessionID     string
		ConfigOptions []configOption
	}
	id := 2
	resumed := false
	if selection.ResumeID != "" {
		method := ""
		resume := init.AgentCapabilities.SessionCapabilities.Resume
		if len(resume) > 0 && string(resume) != "null" && string(resume) != "false" {
			method = "session/resume"
		} else if init.AgentCapabilities.LoadSession {
			method = "session/load"
		}
		if method != "" {
			err := request(id, method, map[string]any{"sessionId": selection.ResumeID, "cwd": dir, "mcpServers": []any{}}, &session)
			id++
			if err == nil {
				session.SessionID = selection.ResumeID
				prompt = selection.ResumePrompt
				resumed = true
			}
		}
	}
	if !resumed {
		if err := request(id, "session/new", map[string]any{"cwd": dir, "mcpServers": []any{}}, &session); err != nil {
			return err
		}
		id++
	}

	if session.SessionID == "" {
		return errors.New("Antigravity returned no session ID")
	}
	for i, category := range []string{"model", "thought_level"} {
		value := []string{selection.Model, selection.Effort}[i]
		if value == "" {
			continue
		}
		configID := ""
		for _, option := range session.ConfigOptions {
			if option.Category == category {
				configID = option.ID
				break
			}
		}
		if configID == "" {
			return fmt.Errorf("Antigravity did not expose %s configuration for this session", category)
		}
		var result struct{ ConfigOptions []configOption }
		if err := request(id, "session/set_config_option", map[string]string{
			"sessionId": session.SessionID, "configId": configID, "value": value,
		}, &result); err != nil {
			return err
		}
		if len(result.ConfigOptions) != 0 {
			session.ConfigOptions = result.ConfigOptions
		}
		id++
	}
	var result struct{ StopReason string }
	forward = true
	err := request(id, "session/prompt", map[string]any{"sessionId": session.SessionID, "prompt": []map[string]string{{"type": "text", "text": prompt}}}, &result)
	if err == nil && result.StopReason != "cancelled" && selection.OnSession != nil {
		selection.OnSession(session.SessionID)
	}
	return err
}
