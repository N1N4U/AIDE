package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/proc"
)

// Info describes a detected official local AI CLI on PATH (clean-room BYOS pattern).
type Info struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Binary    string `json:"binary"`
	Installed bool   `json:"installed"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Protocol  string `json:"protocol"` // cli | acp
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
	{ID: "antigravity", Name: "Antigravity", Binary: "agy", Protocol: "acp"},
	{ID: "claude", Name: "Claude Code", Binary: "claude", Protocol: "cli"},
	{ID: "codex", Name: "OpenAI Codex CLI", Binary: "codex", Protocol: "cli"},
	{ID: "opencode", Name: "OpenCode", Binary: "opencode", Protocol: "cli"},
	{ID: "gemini", Name: "Gemini CLI", Binary: "gemini", Protocol: "cli"},
}

// DetectAll checks which official unmodified CLIs are installed on PATH.
func DetectAll() []Info {
	out := make([]Info, 0, len(KnownProviders))
	for _, p := range KnownProviders {
		info := p
		if lp, err := exec.LookPath(p.Binary); err == nil {
			info.Installed = true
			info.Path = lp
			info.Version = probeVersion(lp)
		}
		out = append(out, info)
	}
	return out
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
	var binary string
	for _, p := range KnownProviders {
		if p.ID == providerID {
			binary = p.Binary
			break
		}
	}
	if binary == "" {
		return "", fmt.Errorf("unknown provider %q", providerID)
	}
	lp, err := exec.LookPath(binary)
	if err != nil {
		return "", fmt.Errorf("provider CLI %q not installed on PATH", binary)
	}
	args, err := BuildArgs(providerID, prompt)
	if err != nil {
		return "", err
	}
	model, effort := "", ""
	if len(selection) > 0 {
		model = strings.TrimSpace(selection[0])
	}
	if len(selection) > 1 {
		effort = selection[1]
	}
	switch providerID {
	case "codex":
		args = []string{"exec", "--json"}
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" {
			switch effort {
			case "low", "medium", "high", "xhigh":
				args = append(args, "--config", "model_reasoning_effort="+fmt.Sprintf("%q", effort))
			default:
				return "", fmt.Errorf("unsupported Codex reasoning effort %q", effort)
			}
		}
		args = append(args, "--", prompt)
	case "opencode":
		args = []string{"run", "--format", "json"}
		if model != "" {
			args = append(args, "--model", model)
		}
		args = append(args, "--", prompt)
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
		if providerID == "codex" || providerID == "opencode" {
			line = assistantEvent(providerID, sc.Bytes())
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
