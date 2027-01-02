package providers

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/N1N4U/AIDE/internal/proc"
)

// UsageWindow mirrors T3 Code's ServerProviderUsageWindow for Session/Weekly/Monthly bars.
type UsageWindow struct {
	ID                 string  `json:"id"`
	Group              string  `json:"group,omitempty"`
	Kind               string  `json:"kind"` // session | weekly | monthly
	Label              string  `json:"label"`
	UsedPercent        float64 `json:"used_percent"`
	LeftPercent        float64 `json:"left_percent"`
	WindowDurationMins int     `json:"window_duration_mins,omitempty"`
	ResetsAt           string  `json:"resets_at,omitempty"`
}

// ProviderUsage describes live rate limit status for one configured provider instance.
type ProviderUsage struct {
	InstanceID  string        `json:"instance_id"`
	Driver      string        `json:"driver"`
	DisplayName string        `json:"display_name"`
	Available   bool          `json:"available"`
	Plan        string        `json:"plan,omitempty"`
	Message     string        `json:"message,omitempty"`
	CheckedAt   string        `json:"checked_at"`
	Windows     []UsageWindow `json:"windows,omitempty"`
}

func clampPct(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return math.Round(v)
}

// FetchAllUsage probes official local usage/rate-limit interfaces concurrently
// for all enabled & installed provider instances.
func FetchAllUsage() []ProviderUsage {
	instances, err := LoadInstances()
	if err != nil || len(instances) == 0 {
		instances = DefaultInstances()
	}
	detected := map[string]Info{}
	for _, info := range DetectAll() {
		detected[info.ID] = info
	}
	targets := make([]Instance, 0, len(instances))
	for _, inst := range instances {
		info := detected[inst.Driver]
		if !inst.Enabled || !inst.UsageAccess {
			continue
		}
		if !info.Installed && inst.BinaryPath == "" {
			continue
		}
		targets = append(targets, inst)
	}
	out := make([]ProviderUsage, len(targets))
	var wg sync.WaitGroup
	for i, inst := range targets {
		wg.Add(1)
		go func(idx int, target Instance) {
			defer wg.Done()
			out[idx] = FetchInstanceUsage(target)
		}(i, inst)
	}
	wg.Wait()
	return out
}

// FetchInstanceUsage reads usage limits for a single instance using only official CLI interfaces.
func FetchInstanceUsage(inst Instance) ProviderUsage {
	now := time.Now().UTC().Format(time.RFC3339)
	res := ProviderUsage{
		InstanceID:  inst.ID,
		Driver:      inst.Driver,
		DisplayName: inst.DisplayName,
		CheckedAt:   now,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	switch inst.Driver {
	case "antigravity":
		return fetchAntigravityUsage(ctx, inst, res)
	case "codex":
		return fetchCodexUsage(ctx, inst, res)
	case "claude":
		res.Message = "Claude CLI does not expose live quota windows outside an active SDK session."
		return res
	case "opencode":
		res.Message = "OpenCode does not expose unified session/weekly rate limits via CLI."
		return res
	case "gemini":
		res.Message = "Gemini CLI does not expose live quota windows via CLI."
		return res
	default:
		res.Message = "Usage limits unavailable for this provider."
		return res
	}
}

func resolveBinary(driver, override string, fallbackName string) string {
	if override != "" {
		if _, err := os.Stat(override); err == nil {
			return override
		}
	}
	if lp, err := exec.LookPath(fallbackName); err == nil {
		return lp
	}
	return fallbackBinaryPath(driver)
}

func fetchAntigravityUsage(ctx context.Context, inst Instance, res ProviderUsage) ProviderUsage {
	bin := resolveBinary("antigravity", inst.BinaryPath, "agy")
	if bin == "" {
		res.Message = "Antigravity (agy) not found."
		return res
	}
	cmd := exec.CommandContext(ctx, bin, "usage", "--json")
	cmd.Env = BuildProcessEnv(inst)
	proc.HideWindow(cmd)
	data, err := cmd.Output()
	if err != nil {
		res.Message = "Could not read Antigravity limits (`agy usage --json` failed or update agy >= 1.5.22)."
		return res
	}
	var payload struct {
		Status  string `json:"status"`
		Command struct {
			Name string `json:"name"`
			Data struct {
				Groups []struct {
					Name    string `json:"name"`
					Buckets []struct {
						ID                string   `json:"id"`
						Name              string   `json:"name"`
						Window            string   `json:"window"`
						RemainingFraction *float64 `json:"remaining_fraction"`
						ResetTime         string   `json:"reset_time"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if json.Unmarshal(data, &payload) != nil || payload.Status != "SUCCESS" {
		res.Message = "Unexpected response from `agy usage --json`."
		return res
	}
	for _, g := range payload.Command.Data.Groups {
		for _, b := range g.Buckets {
			if b.RemainingFraction == nil {
				continue
			}
			left := clampPct(*b.RemainingFraction * 100)
			used := clampPct(100 - left)
			kind := "session"
			label := "Session"
			mins := 5 * 60
			if strings.EqualFold(b.Window, "weekly") {
				kind = "weekly"
				label = "Weekly"
				mins = 7 * 24 * 60
			} else if strings.EqualFold(b.Window, "monthly") {
				kind = "monthly"
				label = "Monthly"
				mins = 30 * 24 * 60
			}
			if g.Name != "" && len(payload.Command.Data.Groups) > 1 {
				label = g.Name + " · " + label
			}
			res.Windows = append(res.Windows, UsageWindow{
				ID:                 b.ID,
				Group:              g.Name,
				Kind:               kind,
				Label:              label,
				UsedPercent:        used,
				LeftPercent:        left,
				WindowDurationMins: mins,
				ResetsAt:           b.ResetTime,
			})
		}
	}
	if len(res.Windows) == 0 {
		res.Message = "Sign in with Google (`agy login`) to see Antigravity limits."
		return res
	}
	sortUsageWindows(res.Windows)
	res.Available = true
	return res
}

func usageKindRank(kind string) int {
	switch kind {
	case "session":
		return 0
	case "weekly":
		return 1
	case "monthly":
		return 2
	default:
		return 3
	}
}

func sortUsageWindows(windows []UsageWindow) {
	sort.SliceStable(windows, func(i, j int) bool {
		ri, rj := usageKindRank(windows[i].Kind), usageKindRank(windows[j].Kind)
		if ri != rj {
			return ri < rj
		}
		return windows[i].Label < windows[j].Label
	})
}

func fetchCodexUsage(ctx context.Context, inst Instance, res ProviderUsage) ProviderUsage {
	bin := resolveBinary("codex", inst.BinaryPath, "codex")
	if bin == "" {
		res.Message = "Codex CLI not found."
		return res
	}
	cmd := exec.CommandContext(ctx, bin, "app-server")
	cmd.Env = BuildProcessEnv(inst)
	proc.HideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		res.Message = err.Error()
		return res
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		res.Message = err.Error()
		return res
	}
	defer out.Close()
	if err := cmd.Start(); err != nil {
		res.Message = err.Error()
		return res
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 65536), 4*1024*1024)
	enc := json.NewEncoder(in)
	id := 0
	req := func(method string, params any, target any) error {
		id++
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
			return err
		}
		for scan.Scan() {
			var msg acpEnvelope
			if json.Unmarshal(scan.Bytes(), &msg) != nil || string(msg.ID) != fmt.Sprint(id) {
				continue
			}
			if msg.Error != nil {
				return fmt.Errorf("%s: %s", method, msg.Error.Message)
			}
			return json.Unmarshal(msg.Result, target)
		}
		return fmt.Errorf("codex closed stream during %s", method)
	}

	var ack json.RawMessage
	if err := req("initialize", map[string]any{"clientInfo": map[string]string{"name": "aide", "version": "0.2.0"}}, &ack); err != nil {
		res.Message = "Could not connect to Codex app-server."
		return res
	}
	_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "method": "initialized"})

	type rlWindow struct {
		UsedPercent        *float64 `json:"usedPercent"`
		ResetsAt           *int64   `json:"resetsAt"`
		WindowDurationMins *int     `json:"windowDurationMins"`
	}
	var limits struct {
		RateLimits struct {
			LimitID   string    `json:"limitId"`
			PlanType  string    `json:"planType"`
			Primary   *rlWindow `json:"primary"`
			Secondary *rlWindow `json:"secondary"`
		} `json:"rateLimits"`
	}
	if err := req("account/rateLimits/read", map[string]any{}, &limits); err != nil {
		res.Message = "Sign in with `codex login` to see Codex limits."
		return res
	}
	rl := limits.RateLimits
	res.Plan = rl.PlanType
	addWin := func(winID string, w *rlWindow, fallbackMins int) {
		if w == nil || w.UsedPercent == nil {
			return
		}
		mins := fallbackMins
		if w.WindowDurationMins != nil && *w.WindowDurationMins > 0 {
			mins = *w.WindowDurationMins
		}
		kind := "session"
		label := "Session"
		if mins >= 30*24*60 {
			kind = "monthly"
			label = "Monthly"
		} else if mins >= 7*24*60 {
			kind = "weekly"
			label = "Weekly"
		}
		used := clampPct(*w.UsedPercent)
		left := clampPct(100 - used)
		resetISO := ""
		if w.ResetsAt != nil && *w.ResetsAt > 0 {
			resetISO = time.Unix(*w.ResetsAt, 0).UTC().Format(time.RFC3339)
		}
		res.Windows = append(res.Windows, UsageWindow{
			ID:                 winID,
			Kind:               kind,
			Label:              label,
			UsedPercent:        used,
			LeftPercent:        left,
			WindowDurationMins: mins,
			ResetsAt:           resetISO,
		})
	}
	primaryFallback := 5 * 60
	if rl.PlanType == "free" || rl.PlanType == "go" {
		primaryFallback = 30 * 24 * 60
	}
	addWin("primary", rl.Primary, primaryFallback)
	addWin("secondary", rl.Secondary, 7*24*60)
	if len(res.Windows) == 0 {
		res.Message = "No rate limit windows returned by Codex."
		return res
	}
	sortUsageWindows(res.Windows)
	res.Available = true
	return res
}
