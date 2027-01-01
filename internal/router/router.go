package router

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
)

// RoleConfig maps an agent role to a preferred provider and model hint.
type RoleConfig struct {
	Role     string `json:"role"`
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	Notes    string `json:"notes,omitempty"`
}

// DefaultRoles provides sensible out-of-the-box role routing presets.
func DefaultRoles() []RoleConfig {
	return []RoleConfig{
		{Role: "research", Provider: "claude", Model: "high", Notes: "Explore nodes, code, and blast radius"},
		{Role: "architect", Provider: "claude", Model: "high", Notes: "Draft concise plan and invariants"},
		{Role: "coder", Provider: "codex", Model: "fast", Notes: "Implement approved plan in scoped files"},
		{Role: "fixer", Provider: "opencode", Model: "fast", Notes: "Fix lint, test, and build errors"},
		{Role: "auditor", Provider: "gemini", Model: "high", Notes: "Review real git diff and security rules"},
	}
}

// LoadRoles loads per-codespace .ai/roles.json, falling back to %AppData%\AIDE\roles.json, then defaults.
func LoadRoles(root string) ([]RoleConfig, error) {
	if root != "" {
		if roles, err := readRolesFile(filepath.Join(root, codespace.AIDirName, "roles.json")); err == nil && len(roles) > 0 {
			return roles, nil
		}
	}
	if globalDir, err := codespace.GlobalDir(); err == nil {
		if roles, err := readRolesFile(filepath.Join(globalDir, "roles.json")); err == nil && len(roles) > 0 {
			return roles, nil
		}
	}
	return DefaultRoles(), nil
}

// SaveRoles writes per-codespace role routing overrides to .ai/roles.json.
func SaveRoles(root string, roles []RoleConfig) error {
	if err := codespace.EnsureLayout(root); err != nil {
		return err
	}
	data, err := json.MarshalIndent(roles, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, codespace.AIDirName, "roles.json"), append(data, '\n'), 0o644)
}

func readRolesFile(path string) ([]RoleConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var roles []RoleConfig
	if err := json.Unmarshal(data, &roles); err != nil {
		return nil, err
	}
	return roles, nil
}

// BuildHandoff generates a compact, structured handoff packet for switching AI providers cleanly.
func BuildHandoff(root, threadID, goal, stage, nextStep string, activeNodes []string) (string, error) {
	drift, err := contextgit.DetectDrift(root)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# Structured Handoff Packet\n\n")
	fmt.Fprintf(&b, "- thread: %s\n", threadID)
	fmt.Fprintf(&b, "- generated_at: %s\n", time.Now().UTC().Format(time.RFC3339))
	if stage != "" {
		fmt.Fprintf(&b, "- stage: %s\n", stage)
	}
	if drift.GitSHA != "" {
		fmt.Fprintf(&b, "- git_head: %s\n", drift.GitSHA)
	}
	b.WriteString("\n## Goal\n")
	if strings.TrimSpace(goal) == "" {
		b.WriteString("(not specified)\n")
	} else {
		b.WriteString(strings.TrimSpace(goal) + "\n")
	}
	b.WriteString("\n## Active Graph Nodes\n")
	if len(activeNodes) == 0 {
		b.WriteString("- none\n")
	} else {
		for _, id := range activeNodes {
			status := "unknown"
			if n, err := contextgit.GetNode(root, id); err == nil {
				status = n.Status
			}
			fmt.Fprintf(&b, "- %s (%s)\n", id, status)
		}
	}
	b.WriteString("\n## Pending File Changes\n")
	total := len(drift.Added) + len(drift.Modified) + len(drift.Deleted)
	if total == 0 {
		b.WriteString("- clean (matches last checkpoint)\n")
	} else {
		for _, f := range drift.Added {
			fmt.Fprintf(&b, "- [A] %s\n", f)
		}
		for _, f := range drift.Modified {
			fmt.Fprintf(&b, "- [M] %s\n", f)
		}
		for _, f := range drift.Deleted {
			fmt.Fprintf(&b, "- [D] %s\n", f)
		}
	}
	if strings.TrimSpace(nextStep) != "" {
		b.WriteString("\n## Next Step\n")
		b.WriteString(strings.TrimSpace(nextStep) + "\n")
	}
	content := b.String()
	if threadID != "" {
		if _, err := contextgit.WriteHandoff(root, threadID, content); err != nil {
			return "", err
		}
	}
	return content, nil
}
