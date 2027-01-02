package rules

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/N1N4U/AIDE/internal/codespace"
	"gopkg.in/yaml.v3"
)

// Config holds parsed frontmatter from global or per-codespace rules.md.
type Config struct {
	Workflow string   `yaml:"workflow,omitempty" json:"workflow,omitempty"`
	Strict   *bool    `yaml:"strict,omitempty" json:"strict,omitempty"`
	Locked   bool     `yaml:"locked,omitempty" json:"locked,omitempty"`
	BuildCmd string   `yaml:"build_cmd,omitempty" json:"build_cmd,omitempty"`
	TestCmd  string   `yaml:"test_cmd,omitempty" json:"test_cmd,omitempty"`
	Pipeline []string `yaml:"pipeline,omitempty" json:"pipeline,omitempty"`
}

// EffectiveRules merges global (%AppData%\AIDE\rules.md) and codespace (.ai/rules.md) rules.
// Codespace overrides global unless global sets `locked: true` for strict enforcement.
type EffectiveRules struct {
	Workflow string   `json:"workflow"`
	Strict   bool     `json:"strict"`
	BuildCmd string   `json:"build_cmd,omitempty"`
	TestCmd  string   `json:"test_cmd,omitempty"`
	Pipeline []string `json:"pipeline,omitempty"`
	Body     string   `json:"body"`
}

// GateEvidence provides deterministic facts for verifying a workflow stage gate.
type GateEvidence struct {
	Summary      string   `json:"summary,omitempty"`
	ChangedFiles []string `json:"changed_files,omitempty"`
	ExitCode     *int     `json:"exit_code,omitempty"`
	CheckpointID string   `json:"checkpoint_id,omitempty"`
}

// GateResult reports whether a rule gate passed, warned, or strictly failed.
type GateResult struct {
	Stage   string `json:"stage"`
	Passed  bool   `json:"passed"`
	Strict  bool   `json:"strict"`
	Status  string `json:"status"` // pass | warn | fail
	Message string `json:"message"`
}

// DefaultPipeline is used when no custom pipeline is specified.
var DefaultPipeline = []string{
	"research", "plan", "code", "fix", "commit", "build", "list_changes", "list_tests",
}

func parseRulesFile(path string) (Config, string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Config{}, "", nil
	}
	if err != nil {
		return Config{}, "", err
	}
	text := string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
	var cfg Config
	body := strings.TrimSpace(text)
	if strings.HasPrefix(text, "---\n") {
		rest := text[4:]
		if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
			if err := yaml.Unmarshal([]byte(rest[:idx]), &cfg); err != nil {
				return Config{}, "", fmt.Errorf("parse rules frontmatter in %s: %w", path, err)
			}
			body = strings.TrimSpace(rest[idx+5:])
		}
	}
	return cfg, body, nil
}

// Load merges global and per-codespace rules for the given project root.
func Load(root string) (EffectiveRules, error) {
	globalDir, err := codespace.GlobalDir()
	if err != nil {
		return EffectiveRules{}, err
	}
	gCfg, gBody, err := parseRulesFile(filepath.Join(globalDir, "rules.md"))
	if err != nil {
		return EffectiveRules{}, err
	}
	cCfg, cBody, err := parseRulesFile(filepath.Join(root, codespace.AIDirName, "rules.md"))
	if err != nil {
		return EffectiveRules{}, err
	}

	eff := EffectiveRules{
		Workflow: "default",
		Strict:   false, // warn by default unless strict: true
		Pipeline: append([]string(nil), DefaultPipeline...),
	}
	if gCfg.Workflow != "" {
		eff.Workflow = gCfg.Workflow
	}
	if cCfg.Workflow != "" {
		eff.Workflow = cCfg.Workflow
	}
	if gCfg.Strict != nil {
		eff.Strict = *gCfg.Strict
	}
	if cCfg.Strict != nil && !(gCfg.Locked && eff.Strict) {
		eff.Strict = *cCfg.Strict
	}
	if gCfg.BuildCmd != "" {
		eff.BuildCmd = gCfg.BuildCmd
	}
	if cCfg.BuildCmd != "" {
		eff.BuildCmd = cCfg.BuildCmd
	}
	if gCfg.TestCmd != "" {
		eff.TestCmd = gCfg.TestCmd
	}
	if cCfg.TestCmd != "" {
		eff.TestCmd = cCfg.TestCmd
	}
	if len(gCfg.Pipeline) > 0 {
		eff.Pipeline = gCfg.Pipeline
	}
	if len(cCfg.Pipeline) > 0 {
		eff.Pipeline = cCfg.Pipeline
	}

	var bodies []string
	if gBody != "" {
		bodies = append(bodies, "### Global\n"+gBody)
	}
	if cBody != "" {
		bodies = append(bodies, "### Codespace\n"+cBody)
	}
	eff.Body = strings.Join(bodies, "\n\n")
	return eff, nil
}

// VerifyGate evaluates a workflow stage against concrete backend evidence.
func VerifyGate(eff EffectiveRules, stage string, ev GateEvidence) GateResult {
	ok := true
	msg := "ok"
	switch stage {
	case "research", "plan", "list_tests":
		if strings.TrimSpace(ev.Summary) == "" {
			ok = false
			msg = fmt.Sprintf("stage %q requires non-empty summary/checklist", stage)
		}
	case "code", "list_changes":
		if len(ev.ChangedFiles) == 0 {
			ok = false
			msg = fmt.Sprintf("stage %q detected no changed files", stage)
		}
	case "fix", "build", "test":
		if ev.ExitCode == nil {
			ok = false
			msg = fmt.Sprintf("stage %q requires command exit code", stage)
		} else if *ev.ExitCode != 0 {
			ok = false
			msg = fmt.Sprintf("stage %q command exited with code %d", stage, *ev.ExitCode)
		}
	case "commit":
		if strings.TrimSpace(ev.CheckpointID) == "" {
			ok = false
			msg = "stage \"commit\" requires a recorded checkpoint ID"
		}
	default:
		if strings.TrimSpace(ev.Summary) == "" {
			ok = false
			msg = fmt.Sprintf("custom stage %q requires summary evidence", stage)
		}
	}

	status := "pass"
	if !ok {
		if eff.Strict {
			status = "fail"
		} else {
			status = "warn"
		}
	}
	return GateResult{
		Stage:   stage,
		Passed:  ok || !eff.Strict,
		Strict:  eff.Strict,
		Status:  status,
		Message: msg,
	}
}
