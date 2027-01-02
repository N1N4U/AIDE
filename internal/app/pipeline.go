package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
	"github.com/N1N4U/AIDE/internal/lean"
	"github.com/N1N4U/AIDE/internal/providers"
	"github.com/N1N4U/AIDE/internal/router"
	"github.com/N1N4U/AIDE/internal/rules"
	"github.com/N1N4U/AIDE/internal/settings"
)

// StageState records the persisted outcome of a workflow pipeline stage.
type StageState struct {
	Stage    string `json:"stage"`
	Role     string `json:"role,omitempty"`
	Provider string `json:"provider,omitempty"`
	Status   string `json:"status"` // pending | running | pass | warn | fail | skipped
	Summary  string `json:"summary,omitempty"`
	Tokens   int    `json:"tokens_est,omitempty"`
}

// PipelineResult is returned after running a gated multi-agent workflow.
type PipelineResult struct {
	Workflow     string       `json:"workflow"`
	Strict       bool         `json:"strict"`
	Passed       bool         `json:"passed"`
	StoppedAt    string       `json:"stopped_at,omitempty"`
	Stages       []StageState `json:"stages"`
	CheckpointID string       `json:"checkpoint_id,omitempty"`
	RawTokens    int          `json:"raw_tokens_est"`
	LeanTokens   int          `json:"lean_tokens_est"`
}

// AutoIndexGraph scans the codespace, updates .ai/graph/ nodes & edges without overwriting notes,
// and refreshes .ai/index.toon + .ai/snapshot.md.
func (s *Service) AutoIndexGraph(dir string) (contextgit.IndexReport, error) {
	if _, err := registeredRoot(dir); err != nil {
		return contextgit.IndexReport{}, err
	}
	rep, err := contextgit.AutoIndex(dir)
	if err != nil {
		return rep, err
	}
	nodes, _ := contextgit.ListNodes(dir)
	_, _ = lean.WriteIndexAndNodes(dir, nodes)
	if meta, merr := codespace.ReadMeta(dir); merr == nil {
		eff, _ := rules.Load(dir)
		_, _ = lean.BuildSnapshot(dir, meta, eff.Body, "", nodes)
	}
	return rep, nil
}

// LoadWorkflowState loads the persisted stage tracker for a thread.
func (s *Service) LoadWorkflowState(dir, threadID string) ([]StageState, error) {
	if threadID == "" {
		threadID = "default"
	}
	p := filepath.Join(dir, codespace.AIDirName, "threads", threadID, "workflow.json")
	data, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []StageState
	return out, json.Unmarshal(data, &out)
}

func saveWorkflowState(dir, threadID string, stages []StageState) {
	if threadID == "" {
		threadID = "default"
	}
	p := filepath.Join(dir, codespace.AIDirName, "threads", threadID, "workflow.json")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if data, err := json.MarshalIndent(stages, "", "  "); err == nil {
		_ = os.WriteFile(p, append(data, '\n'), 0o644)
	}
}

func estimateTokens(s string) int {
	n := len(s)
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

func stageToRole(stage string) string {
	switch stage {
	case "research":
		return "research"
	case "plan":
		return "architect"
	case "code":
		return "coder"
	case "fix":
		return "fixer"
	case "audit", "security":
		return "auditor"
	default:
		return "coder"
	}
}

func pickProviderForRole(role string, roles []router.RoleConfig, installed []providers.Info, fallback string) (string, string) {
	ready := map[string]bool{}
	for _, p := range installed {
		if p.Installed {
			ready[p.ID] = true
		}
	}
	for _, r := range roles {
		if r.Role == role && ready[r.Provider] {
			return r.Provider, r.Model
		}
	}
	if ready[fallback] {
		return fallback, ""
	}
	for _, p := range installed {
		if p.Installed {
			return p.ID, ""
		}
	}
	return fallback, ""
}

// RunWorkflowPipeline executes configured workflow stages with role-based delegation
// and deterministic backend gate verification (honoring strict: true vs warn mode).
func (s *Service) RunWorkflowPipeline(dir, threadID, goal, fallbackProvider string) (PipelineResult, error) {
	if threadID == "" {
		threadID = "default"
	}
	if strings.TrimSpace(goal) == "" {
		return PipelineResult{}, fmt.Errorf("goal prompt is required")
	}
	eff, err := rules.Load(dir)
	if err != nil {
		return PipelineResult{}, err
	}
	cfg, _ := settings.Load()
	roles, _ := router.LoadRoles(dir)
	installed := providers.DetectAll()
	nodes, _ := contextgit.ListNodes(dir)
	meta, _ := codespace.ReadMeta(dir)
	snap, _ := lean.BuildSnapshot(dir, meta, eff.Body, "pipeline", nodes)

	res := PipelineResult{
		Workflow: eff.Workflow,
		Strict:   eff.Strict,
		Passed:   true,
		Stages:   make([]StageState, 0, len(eff.Pipeline)),
	}

	var planSummary, lastBuildErr string
	for _, stage := range eff.Pipeline {
		st := StageState{Stage: stage, Role: stageToRole(stage), Status: "running"}
		var ev rules.GateEvidence

		switch stage {
		case "commit":
			cp, cpErr := contextgit.Checkpoint(dir, "pipeline: "+stage, nil)
			if cpErr != nil {
				st.Summary = cpErr.Error()
			} else {
				res.CheckpointID = cp.ID
				ev.CheckpointID = cp.ID
				st.Summary = fmt.Sprintf("Recorded %s (%d added, %d modified, %d deleted)", cp.ID, len(cp.Added), len(cp.Modified), len(cp.Deleted))
			}

		case "build":
			if strings.TrimSpace(eff.BuildCmd) == "" {
				st.Status = "pass"
				st.Summary = "No build_cmd configured (skipped)"
				res.Stages = append(res.Stages, st)
				continue
			}
			sh, _ := s.RunShellCommand(dir, eff.BuildCmd)
			code := sh.ExitCode
			ev.ExitCode = &code
			if code != 0 {
				lastBuildErr = sh.Output
			}
			st.Summary = fmt.Sprintf("%s → exit %d", eff.BuildCmd, code)

		case "test":
			if strings.TrimSpace(eff.TestCmd) == "" {
				st.Status = "pass"
				st.Summary = "No test_cmd configured (skipped)"
				res.Stages = append(res.Stages, st)
				continue
			}
			sh, _ := s.RunShellCommand(dir, eff.TestCmd)
			code := sh.ExitCode
			ev.ExitCode = &code
			if code != 0 {
				lastBuildErr = sh.Output
			}
			st.Summary = fmt.Sprintf("%s → exit %d", eff.TestCmd, code)

		case "list_changes":
			drift, _ := contextgit.DetectDrift(dir)
			changed := append(append([]string{}, drift.Added...), drift.Modified...)
			changed = append(changed, drift.Deleted...)
			ev.ChangedFiles = changed
			if len(changed) > 0 {
				st.Summary = strings.Join(changed, ", ")
			} else {
				st.Summary = "Clean (no pending changes)"
			}

		default:
			provID, _ := pickProviderForRole(st.Role, roles, installed, fallbackProvider)
			st.Provider = provID
			prompt := fmt.Sprintf("%s\n\n## Workflow Stage: %s (Role: %s)\n## Goal\n%s\n", snap, stage, st.Role, goal)
			if planSummary != "" && (stage == "code" || stage == "audit" || stage == "list_tests") {
				prompt += "\n## Approved Plan\n" + planSummary + "\n"
			}
			if lastBuildErr != "" && stage == "fix" {
				prompt += "\n## Build Error Output\n" + lastBuildErr + "\n"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			out := ""
			var runErr error
			if provID == "antigravity" {
				var b strings.Builder
				runErr = providers.RunAntigravity(ctx, dir, prompt, func(chunk string) { b.WriteString(chunk) }, func(req providers.PermissionRequest) string {
					if !req.Question {
						return autoApproveOption(cfg.PermissionMode, req)
					}
					return ""
				}, providers.ACPSelection{})
				out = b.String()
			} else {
				out, runErr = providers.RunPrompt(ctx, provID, dir, st.Role, prompt, nil, "", "", cfg.PermissionMode)
			}
			cancel()
			st.Tokens = estimateTokens(prompt) + estimateTokens(out)
			res.LeanTokens += st.Tokens
			res.RawTokens += st.Tokens * 3 // conservative comparison vs full-repo unindexed scans

			if runErr != nil {
				st.Summary = runErr.Error()
			} else {
				st.Summary = strings.TrimSpace(out)
				if len(st.Summary) > 400 {
					st.Summary = st.Summary[:400] + "…"
				}
				ev.Summary = st.Summary
				if stage == "plan" {
					planSummary = out
				}
				if stage == "code" {
					drift, _ := contextgit.DetectDrift(dir)
					ev.ChangedFiles = append(append(drift.Added, drift.Modified...), drift.Deleted...)
				}
			}
			if stage == "fix" {
				cmdToRun := strings.TrimSpace(eff.TestCmd)
				if cmdToRun == "" {
					cmdToRun = strings.TrimSpace(eff.BuildCmd)
				}
				if cmdToRun != "" {
					sh, serr := s.RunShellCommand(dir, cmdToRun)
					if serr == nil {
						code := sh.ExitCode
						ev.ExitCode = &code
					}
				} else if runErr == nil {
					code := 0
					ev.ExitCode = &code
				}
			}
		}

		gate := rules.VerifyGate(eff, stage, ev)
		st.Status = gate.Status
		if st.Summary == "" {
			st.Summary = gate.Message
		}
		res.Stages = append(res.Stages, st)
		saveWorkflowState(dir, threadID, res.Stages)

		if !gate.Passed {
			res.Passed = false
			res.StoppedAt = stage
			break
		}
	}
	return res, nil
}
