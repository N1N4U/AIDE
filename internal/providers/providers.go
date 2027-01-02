package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/proc"
)

// Info describes a detected official local AI CLI on PATH (clean-room BYOS pattern).
type Info struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Binary              string `json:"binary"`
	Installed           bool   `json:"installed"`
	Path                string `json:"path,omitempty"`
	Version             string `json:"version,omitempty"`
	Protocol            string `json:"protocol"` // cli | acp
	SupportsResume      bool   `json:"supports_resume"`
	SupportsApprovals   bool   `json:"supports_approvals"`
	SupportsCatalog     bool   `json:"supports_catalog"`
	SupportsEffort      bool   `json:"supports_effort"`
	SupportsPermissions bool   `json:"supports_permissions"`
}

// CanonicalEvent is AIDE's provider-agnostic event format.
// Foreign thinking signatures and vendor tool IDs are never stored here.
type CanonicalEvent struct {
	Type      string `json:"type"` // turn_started | text_delta | error | turn_completed
	Provider  string `json:"provider"`
	Role      string `json:"role,omitempty"`
	Text      string `json:"text,omitempty"`
	Timestamp string `json:"timestamp"`
}

// KnownProviders defines official unmodified CLIs AIDE can spawn locally.
var KnownProviders = []Info{
	{ID: "antigravity", Name: "Antigravity", Binary: "agy", Protocol: "acp", SupportsResume: true, SupportsApprovals: true, SupportsCatalog: true, SupportsEffort: true, SupportsPermissions: true},
	{ID: "claude", Name: "Claude Code", Binary: "claude", Protocol: "cli", SupportsCatalog: true, SupportsEffort: true, SupportsPermissions: true},
	{ID: "codex", Name: "OpenAI Codex CLI", Binary: "codex", Protocol: "cli", SupportsCatalog: true, SupportsEffort: true, SupportsPermissions: true},
	{ID: "opencode", Name: "OpenCode", Binary: "opencode", Protocol: "cli", SupportsCatalog: true, SupportsEffort: false, SupportsPermissions: false},
	{ID: "gemini", Name: "Gemini CLI", Binary: "gemini", Protocol: "cli", SupportsCatalog: true, SupportsEffort: true, SupportsPermissions: true},
}

// DetectAll checks which official unmodified CLIs are installed on PATH
// (with safe well-known Windows install path fallbacks if PATH is stale).
func DetectAll() []Info {
	out := make([]Info, 0, len(KnownProviders))
	for _, p := range KnownProviders {
		info := p
		lp, err := exec.LookPath(p.Binary)
		if err != nil {
			lp = fallbackBinaryPath(p.ID)
		}
		if lp != "" {
			info.Installed = true
			info.Path = lp
			info.Version = probeVersion(lp)
		}
		out = append(out, info)
	}
	return out
}

func fallbackBinaryPath(id string) string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	candidates := map[string][]string{
		"codex":       {filepath.Join(local, "Programs", "OpenAI", "Codex", "bin", "codex.exe")},
		"antigravity": {filepath.Join(local, "agy", "bin", "agy.exe")},
	}[id]
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func probeVersion(binary string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--version")
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(out))
	if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
		line = line[:idx]
	}
	return line
}

// BuildArgs returns safe non-interactive prompt invocation arguments for a known CLI.
func BuildArgs(providerID, prompt string) ([]string, error) {
	switch providerID {
	case "claude":
		return []string{"-p", prompt}, nil
	case "codex":
		return []string{"exec", prompt}, nil
	case "opencode":
		return []string{"run", prompt}, nil
	case "gemini":
		return []string{"-p", prompt}, nil
	default:
		return nil, fmt.Errorf("unsupported provider %q", providerID)
	}
}

// RunPrompt spawns the official unmodified CLI binary inside workDir and emits canonical events.
func RunPrompt(ctx context.Context, providerID, workDir, role, prompt string, onEvent func(CanonicalEvent), selection ...string) (string, error) {
	inst, hasInst := GetInstance(providerID)
	driverID := providerID
	if hasInst {
		driverID = inst.Driver
	}
	var binary string
	for _, p := range KnownProviders {
		if p.ID == driverID {
			binary = p.Binary
			break
		}
	}
	if binary == "" {
		return "", fmt.Errorf("unknown provider %q", providerID)
	}
	lp := ""
	if hasInst && inst.BinaryPath != "" {
		if _, statErr := os.Stat(inst.BinaryPath); statErr == nil {
			lp = inst.BinaryPath
		}
	}
	if lp == "" {
		var err error
		lp, err = exec.LookPath(binary)
		if err != nil {
			lp = fallbackBinaryPath(driverID)
		}
		if lp == "" {
			return "", fmt.Errorf("provider CLI %q not installed on PATH", binary)
		}
	}
	args, err := BuildArgs(driverID, prompt)
	if err != nil {
		return "", err
	}
	model, effort, permMode := "", "", ""
	if len(selection) > 0 {
		model = strings.TrimSpace(selection[0])
	}
	if len(selection) > 1 {
		effort = selection[1]
	}
	if len(selection) > 2 {
		permMode = selection[2]
	}
	switch driverID {
	case "codex":
		args = []string{"exec", "--json", "--skip-git-repo-check"}
		switch permMode {
		case "full_access":
			args = append(args, "--dangerously-bypass-approvals-and-sandbox")
		case "auto_accept_edits", "auto":
			args = append(args, "--full-auto")
		default:
			args = append(args, "--sandbox", "read-only")
		}
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" {
			switch effort {
			case "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
				args = append(args, "--effort", effort)
			default:
				return "", fmt.Errorf("unsupported Codex reasoning effort %q", effort)
			}
		}
		args = append(args, "-")
	case "opencode":
		args = []string{"run", "--format", "json"}
		if hasInst && inst.ServerURL != "" {
			args = append(args, "--attach", inst.ServerURL)
		}
		if model != "" {
			args = append(args, "--model", model)
		}
		args = append(args, "--", prompt)
	case "claude":
		if permMode == "full_access" {
			args = append([]string{"--dangerously-skip-permissions"}, args...)
		} else if permMode == "auto_accept_edits" || permMode == "auto" {
			args = append([]string{"--permission-mode", "acceptEdits"}, args...)
		}
		if model != "" {
			args = append([]string{"--model", model}, args...)
		}
	case "gemini":
		if permMode == "full_access" {
			args = append([]string{"--approval-mode", "yolo"}, args...)
		} else if permMode == "auto_accept_edits" || permMode == "auto" {
			args = append([]string{"--approval-mode", "auto_edit"}, args...)
		}
		if model != "" {
			args = append([]string{"--model", model}, args...)
		}
	}

	emit := func(typ, text string) {
		if onEvent != nil {
			onEvent(CanonicalEvent{
				Type:      typ,
				Provider:  providerID,
				Role:      role,
				Text:      text,
				Timestamp: time.Now().UTC().Format(time.RFC3339),
			})
		}
	}

	emit("turn_started", "")
	cmd := exec.CommandContext(ctx, lp, args...)
	proc.HideWindow(cmd)
	cmd.Dir = workDir
	if hasInst {
		cmd.Env = BuildProcessEnv(inst)
	}
	if driverID == "codex" {
		cmd.Stdin = strings.NewReader(prompt)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	if err := cmd.Start(); err != nil {
		return "", err
	}

	var full strings.Builder
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text() + "\n"
		if driverID == "codex" || driverID == "opencode" {
			if activity := toolActivity(driverID, sc.Bytes()); activity != "" {
				emit("activity", activity)
			}
			if thought := thinkingEvent(driverID, sc.Bytes()); thought != "" {
				emit("thinking", thought)
			}
			line = assistantEvent(driverID, sc.Bytes())
			if line == "" {
				continue
			}
		}
		full.WriteString(line)
		emit("text_delta", line)
	}
	scanErr := sc.Err()
	if scanErr != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if scanErr != nil {
		return full.String(), scanErr
	}
	if waitErr != nil {
		emit("error", waitErr.Error())
		emit("turn_completed", "error")
		if detail := strings.TrimSpace(diagnostics.String()); detail != "" {
			if len(detail) > 2000 {
				detail = detail[len(detail)-2000:]
			}
			return full.String(), fmt.Errorf("%w: %s", waitErr, detail)
		}
		return full.String(), waitErr
	}
	emit("turn_completed", "ok")
	return full.String(), nil
}

func countDiffLines(oldStr, newStr string) (added, removed int) {
	if oldStr != "" {
		removed = strings.Count(oldStr, "\n") + 1
	}
	if newStr != "" {
		added = strings.Count(newStr, "\n") + 1
	}
	return
}

func countUnifiedDiff(diff string) (added, removed int) {
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			added++
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			removed++
		}
	}
	return
}

func shortenActivity(s string, max int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if len(s) > max {
		return s[:max-1] + "…"
	}
	return s
}

func toolActivity(provider string, data []byte) string {
	if provider == "opencode" {
		var event struct {
			Type string `json:"type"`
			Part struct {
				Tool  string `json:"tool"`
				State struct {
					Status string `json:"status"`
					Title  string `json:"title"`
					Input  struct {
						FilePath  string `json:"filePath"`
						FilePath2 string `json:"file_path"`
						Path      string `json:"path"`
						Command   string `json:"command"`
						Pattern   string `json:"pattern"`
						OldString string `json:"oldString"`
						NewString string `json:"newString"`
						OldStr    string `json:"old_string"`
						NewStr    string `json:"new_string"`
						Content   string `json:"content"`
					} `json:"input"`
					Metadata struct {
						Diff string `json:"diff"`
					} `json:"metadata"`
				} `json:"state"`
			} `json:"part"`
		}
		if json.Unmarshal(data, &event) != nil || event.Type != "tool_use" {
			return ""
		}
		tool := strings.TrimSpace(event.Part.Tool)
		if tool == "" {
			tool = "tool"
		}
		in := event.Part.State.Input
		target := in.FilePath
		if target == "" {
			target = in.FilePath2
		}
		if target == "" {
			target = in.Path
		}
		added, removed := 0, 0
		if event.Part.State.Metadata.Diff != "" {
			added, removed = countUnifiedDiff(event.Part.State.Metadata.Diff)
		} else if in.OldString != "" || in.NewString != "" {
			added, removed = countDiffLines(in.OldString, in.NewString)
		} else if in.OldStr != "" || in.NewStr != "" {
			added, removed = countDiffLines(in.OldStr, in.NewStr)
		} else if in.Content != "" && (strings.Contains(strings.ToLower(tool), "write") || strings.Contains(strings.ToLower(tool), "create")) {
			added = strings.Count(in.Content, "\n") + 1
		}
		detail := ""
		switch {
		case in.Command != "":
			detail = shortenActivity(in.Command, 90)
		case target != "":
			detail = shortenActivity(target, 90)
		case in.Pattern != "":
			detail = `"` + shortenActivity(in.Pattern, 60) + `"`
		case event.Part.State.Title != "":
			detail = shortenActivity(event.Part.State.Title, 90)
		}
		label := strings.ToUpper(tool[:1]) + tool[1:]
		if detail != "" {
			label += " " + detail
		}
		if added > 0 || removed > 0 {
			if added > 0 && removed > 0 {
				label += fmt.Sprintf(" (+%d -%d)", added, removed)
			} else if added > 0 {
				label += fmt.Sprintf(" (+%d)", added)
			} else {
				label += fmt.Sprintf(" (-%d)", removed)
			}
		}
		return label
	}
	if provider == "codex" {
		var event struct {
			Type string `json:"type"`
			Item struct {
				Type    string `json:"type"`
				Status  string `json:"status"`
				Command string `json:"command"`
				Server  string `json:"server"`
				Tool    string `json:"tool"`
				Changes []struct {
					Path string `json:"path"`
					Kind string `json:"kind"`
				} `json:"changes"`
			} `json:"item"`
		}
		if json.Unmarshal(data, &event) != nil {
			return ""
		}
		switch event.Type {
		case "item.started", "item.completed":
			if event.Item.Type == "command_execution" {
				cmdText := shortenActivity(event.Item.Command, 90)
				if cmdText == "" {
					cmdText = "command"
				}
				if event.Type == "item.started" {
					return "Run " + cmdText
				}
				if event.Item.Status == "failed" {
					return "Failed: " + cmdText
				}
				return "Ran " + cmdText
			}
			if event.Item.Type == "file_change" && event.Type == "item.completed" {
				if len(event.Item.Changes) == 0 {
					return "Edited workspace file"
				}
				first := event.Item.Changes[0]
				kind := first.Kind
				if kind == "" {
					kind = "Edit"
				}
				suffix := ""
				if len(event.Item.Changes) > 1 {
					suffix = fmt.Sprintf(" (+%d more)", len(event.Item.Changes)-1)
				}
				return fmt.Sprintf("%s %s%s", strings.ToUpper(kind[:1])+kind[1:], shortenActivity(first.Path, 80), suffix)
			}
			if event.Item.Type == "mcp_tool_call" && event.Type == "item.completed" {
				if event.Item.Tool != "" {
					return "MCP " + shortenActivity(event.Item.Server+"."+event.Item.Tool, 80)
				}
				return "MCP tool completed"
			}
		}
	}
	return ""
}

func thinkingEvent(provider string, data []byte) string {
	var event struct {
		Type string `json:"type"`
		Item struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"item"`
		Part struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"part"`
	}
	if json.Unmarshal(data, &event) != nil {
		return ""
	}
	if provider == "opencode" && event.Type == "reasoning" && event.Part.Text != "" {
		return event.Part.Text + "\n"
	}
	if provider == "codex" && event.Type == "item.completed" && event.Item.Type == "reasoning" && event.Item.Text != "" {
		return event.Item.Text + "\n"
	}
	return ""
}

func assistantEvent(provider string, data []byte) string {
	var event struct {
		Type string
		Item struct{ Type, Text string }
		Part struct{ Type, Text string }
	}
	if json.Unmarshal(data, &event) != nil {
		return ""
	}
	if provider == "codex" && event.Type == "item.completed" && event.Item.Type == "agent_message" {
		return event.Item.Text + "\n"
	}
	if provider == "opencode" && event.Type == "text" && event.Part.Type == "text" {
		return event.Part.Text + "\n"
	}
	return ""
}
