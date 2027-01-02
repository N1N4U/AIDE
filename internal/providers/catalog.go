package providers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/N1N4U/AIDE/internal/proc"
)

type Model struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Efforts []string `json:"efforts,omitempty"`
}

type Catalog struct {
	Models  []Model `json:"models"`
	Account string  `json:"account,omitempty"`
}

var catalogID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+#-]{0,180}$`)

func DiscoverModels(provider string) (Catalog, error) {
	if inst, ok := GetInstance(provider); ok {
		return DiscoverModelsForInstance(inst)
	}
	return discoverModelsWith(provider, "", nil)
}

// DiscoverModelsForInstance fetches the live model catalog using an instance's
// own binary path, home/profile directory, and environment variables (so Free/Pro/Max
// accounts on the same provider driver get distinct cached catalogs).
func DiscoverModelsForInstance(inst Instance) (Catalog, error) {
	return discoverModelsWith(inst.Driver, inst.BinaryPath, BuildProcessEnv(inst))
}

func discoverModelsWith(provider, binaryOverride string, env []string) (Catalog, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	switch provider {
	case "codex":
		return codexCatalog(ctx, binaryOverride, env)
	case "opencode", "antigravity":
		command := provider
		if provider == "antigravity" {
			command = "agy"
		}
		if binaryOverride != "" {
			if _, err := os.Stat(binaryOverride); err == nil {
				command = binaryOverride
			}
		} else if _, err := exec.LookPath(command); err != nil {
			if fb := fallbackBinaryPath(provider); fb != "" {
				command = fb
			}
		}
		cmd := exec.CommandContext(ctx, command, "models")
		if len(env) > 0 {
			cmd.Env = env
		}
		proc.HideWindow(cmd)
		data, err := cmd.Output()
		if err != nil {
			return Catalog{}, err
		}
		out := Catalog{Models: []Model{}}
		seen := make(map[string]bool)
		modelIndex := make(map[string]int)
		for _, line := range strings.Split(string(data), "\n") {
			id, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
			if !catalogID.MatchString(id) || seen[id] || (provider == "opencode" && !strings.Contains(id, "/")) {
				continue
			}
			seen[id] = true
			if provider == "antigravity" {
				for _, effort := range []string{"xhigh", "medium", "high", "low", "max", "none"} {
					if base, ok := strings.CutSuffix(id, "-"+effort); ok {
						index, exists := modelIndex[base]
						if !exists {
							index = len(out.Models)
							modelIndex[base] = index
							label, _, _ := strings.Cut(name, " (")
							if label == "" {
								label = base
							}
							out.Models = append(out.Models, Model{ID: base, Name: label})
						}
						out.Models[index].Efforts = append(out.Models[index].Efforts, effort)
						id = ""
						break
					}
				}
				if id == "" {
					continue
				}
			}
			if name == "" {
				name = id
			}
			out.Models = append(out.Models, Model{ID: id, Name: name})
		}
		if len(out.Models) == 0 {
			return Catalog{}, errors.New("provider returned no models")
		}
		return out, nil
	case "claude":
		return Catalog{Models: []Model{
			{ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.6", Efforts: []string{"low", "medium", "high"}},
			{ID: "claude-opus-4-6", Name: "Claude Opus 4.6", Efforts: []string{"low", "medium", "high"}},
			{ID: "claude-haiku-4-5", Name: "Claude Haiku 4.5"},
		}}, nil
	case "gemini":
		return Catalog{Models: []Model{
			{ID: "gemini-2.5-pro", Name: "Gemini 2.5 Pro", Efforts: []string{"low", "medium", "high"}},
			{ID: "gemini-2.5-flash", Name: "Gemini 2.5 Flash"},
		}}, nil
	default:
		return Catalog{}, errors.New("unknown provider")
	}
}

func codexCatalog(ctx context.Context, binaryOverride string, env []string) (Catalog, error) {
	command := "codex"
	if binaryOverride != "" {
		if _, err := os.Stat(binaryOverride); err == nil {
			command = binaryOverride
		}
	} else if _, err := exec.LookPath(command); err != nil {
		if fb := fallbackBinaryPath("codex"); fb != "" {
			command = fb
		}
	}
	cmd := exec.CommandContext(ctx, command, "app-server")
	if len(env) > 0 {
		cmd.Env = env
	}
	proc.HideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return Catalog{}, err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Catalog{}, err
	}
	defer out.Close()
	if err := cmd.Start(); err != nil {
		return Catalog{}, err
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 65536), 4*1024*1024)
	enc := json.NewEncoder(in)
	id := 0
	request := func(method string, params any, result any) error {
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
			return json.Unmarshal(msg.Result, result)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := scan.Err(); err != nil {
			return err
		}
		return fmt.Errorf("Codex closed the connection during %s", method)
	}
	var ack json.RawMessage
	if err := request("initialize", map[string]any{"clientInfo": map[string]string{"name": "aide", "version": "0.2.0"}}, &ack); err != nil {
		return Catalog{}, err
	}
	if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "method": "initialized"}); err != nil {
		return Catalog{}, err
	}
	catalog := Catalog{Models: []Model{}}
	var account struct{ Account *struct{ Type string } }
	if request("account/read", map[string]bool{"refreshToken": false}, &account) == nil && account.Account != nil {
		catalog.Account = account.Account.Type
	}
	cursor := ""
	for page := 0; page < 10; page++ {
		var result struct {
			Data []struct {
				Model                     string
				DisplayName               string
				SupportedReasoningEfforts []struct{ ReasoningEffort string }
			}
			NextCursor string
		}
		params := map[string]any{"limit": 100}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if err := request("model/list", params, &result); err != nil {
			return Catalog{}, err
		}
		for _, row := range result.Data {
			if row.Model == "" {
				continue
			}
			model := Model{ID: row.Model, Name: row.DisplayName}
			if model.Name == "" {
				model.Name = model.ID
			}
			for _, effort := range row.SupportedReasoningEfforts {
				model.Efforts = append(model.Efforts, effort.ReasoningEffort)
			}
			catalog.Models = append(catalog.Models, model)
		}
		if result.NextCursor == "" || result.NextCursor == cursor {
			break
		}
		cursor = result.NextCursor
	}
	return catalog, nil
}
