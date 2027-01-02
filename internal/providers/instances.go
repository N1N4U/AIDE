package providers

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/N1N4U/AIDE/internal/codespace"
)

var (
	validInstanceSlug = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`)
	validEnvKey       = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,127}$`)
	instancesMu       sync.Mutex
)

// EnvVar holds a per-instance environment variable passed to the official CLI process.
type EnvVar struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Sensitive bool   `json:"sensitive,omitempty"`
}

// Instance represents a configured provider account/instance (mirroring T3 Code's ProviderInstanceConfig).
type Instance struct {
	ID             string   `json:"id"`
	Driver         string   `json:"driver"`
	DisplayName    string   `json:"display_name"`
	Enabled        bool     `json:"enabled"`
	UsageAccess    bool     `json:"usage_access"`
	BinaryPath     string   `json:"binary_path,omitempty"`
	HomeDir        string   `json:"home_dir,omitempty"`
	ServerURL      string   `json:"server_url,omitempty"`
	ServerPassword string   `json:"server_password,omitempty"`
	SignInMethod   string   `json:"sign_in_method,omitempty"`
	Env            []EnvVar `json:"env,omitempty"`
	CustomModels   []string `json:"custom_models,omitempty"`
	AccentColor    string   `json:"accent_color,omitempty"`
}

// InstanceView combines persisted instance settings with live runtime detection and cache state.
type InstanceView struct {
	Instance
	Binary              string `json:"binary"`
	Protocol            string `json:"protocol"`
	Installed           bool   `json:"installed"`
	ResolvedPath        string `json:"resolved_path,omitempty"`
	Version             string `json:"version,omitempty"`
	SupportsResume      bool   `json:"supports_resume"`
	SupportsApprovals   bool   `json:"supports_approvals"`
	SupportsCatalog     bool   `json:"supports_catalog"`
	SupportsEffort      bool   `json:"supports_effort"`
	SupportsPermissions bool   `json:"supports_permissions"`
	ModelCount          int    `json:"model_count"`
	Account             string `json:"account,omitempty"`
	IsDefault           bool   `json:"is_default"`
}

// InstancesPath returns %AppData%\AIDE\providers.json.
func InstancesPath() (string, error) {
	dir, err := codespace.GlobalDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "providers.json"), nil
}

// DriverInfo returns the static metadata for a known driver kind.
func DriverInfo(driver string) (Info, bool) {
	for _, p := range KnownProviders {
		if p.ID == driver {
			return p, true
		}
	}
	return Info{}, false
}

// DefaultInstances returns the default single instance per known driver.
func DefaultInstances() []Instance {
	out := make([]Instance, 0, len(KnownProviders))
	for _, p := range KnownProviders {
		inst := Instance{
			ID:          p.ID,
			Driver:      p.ID,
			DisplayName: p.Name,
			Enabled:     false,
			UsageAccess: true,
		}
		if p.ID == "antigravity" {
			inst.SignInMethod = "google_account"
		}
		out = append(out, inst)
	}
	return out
}

// LoadInstances reads providers.json, seeding defaults for missing built-in drivers.
func LoadInstances() ([]Instance, error) {
	instancesMu.Lock()
	defer instancesMu.Unlock()
	return loadInstancesLocked()
}

func loadInstancesLocked() ([]Instance, error) {
	p, err := InstancesPath()
	if err != nil {
		return DefaultInstances(), err
	}
	data, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return DefaultInstances(), nil
	}
	if err != nil {
		return DefaultInstances(), err
	}
	var list []Instance
	if err := json.Unmarshal(data, &list); err != nil {
		return DefaultInstances(), err
	}
	seen := map[string]bool{}
	for i := range list {
		seen[list[i].ID] = true
		if list[i].DisplayName == "" {
			if info, ok := DriverInfo(list[i].Driver); ok {
				list[i].DisplayName = info.Name
			} else {
				list[i].DisplayName = list[i].ID
			}
		}
	}
	// Ensure all built-in driver default IDs exist so they remain selectable.
	for _, def := range DefaultInstances() {
		if !seen[def.ID] {
			list = append(list, def)
		}
	}
	return list, nil
}

func saveInstancesLocked(list []Instance) error {
	p, err := InstancesPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(data, '\n'), 0o600)
}

// GetInstance returns an instance by ID, falling back to driver default if present.
func GetInstance(idOrDriver string) (Instance, bool) {
	list, err := LoadInstances()
	if err != nil {
		return Instance{}, false
	}
	for _, inst := range list {
		if inst.ID == idOrDriver {
			return inst, true
		}
	}
	for _, inst := range list {
		if inst.Driver == idOrDriver {
			return inst, true
		}
	}
	return Instance{}, false
}

// UpsertInstance creates or updates a provider instance in providers.json.
func UpsertInstance(inst Instance) (Instance, error) {
	inst.ID = strings.TrimSpace(inst.ID)
	inst.Driver = strings.TrimSpace(inst.Driver)
	if !validInstanceSlug.MatchString(inst.ID) {
		return Instance{}, errors.New("invalid provider instance ID")
	}
	info, ok := DriverInfo(inst.Driver)
	if !ok {
		return Instance{}, fmt.Errorf("unknown provider driver %q", inst.Driver)
	}
	inst.DisplayName = strings.TrimSpace(inst.DisplayName)
	if inst.DisplayName == "" {
		inst.DisplayName = info.Name
	}
	inst.BinaryPath = strings.TrimSpace(inst.BinaryPath)
	inst.HomeDir = strings.TrimSpace(inst.HomeDir)
	inst.ServerURL = strings.TrimSpace(inst.ServerURL)
	cleanEnv := make([]EnvVar, 0, len(inst.Env))
	for _, ev := range inst.Env {
		name := strings.TrimSpace(ev.Name)
		if name == "" {
			continue
		}
		if !validEnvKey.MatchString(name) {
			return Instance{}, fmt.Errorf("invalid environment variable name %q", name)
		}
		cleanEnv = append(cleanEnv, EnvVar{
			Name:      name,
			Value:     ev.Value,
			Sensitive: ev.Sensitive,
		})
	}
	inst.Env = cleanEnv

	instancesMu.Lock()
	defer instancesMu.Unlock()
	list, err := loadInstancesLocked()
	if err != nil {
		return Instance{}, err
	}
	updated := false
	for i := range list {
		if list[i].ID == inst.ID {
			list[i] = inst
			updated = true
			break
		}
	}
	if !updated {
		list = append(list, inst)
	}
	if err := saveInstancesLocked(list); err != nil {
		return Instance{}, err
	}
	return inst, nil
}

// AddInstance creates a new account/instance for an existing driver (e.g., antigravity-2).
func AddInstance(driver, displayName string) (Instance, error) {
	info, ok := DriverInfo(driver)
	if !ok {
		return Instance{}, fmt.Errorf("unknown provider driver %q", driver)
	}
	instancesMu.Lock()
	defer instancesMu.Unlock()
	list, err := loadInstancesLocked()
	if err != nil {
		return Instance{}, err
	}
	used := map[string]bool{}
	for _, item := range list {
		used[item.ID] = true
	}
	n := 2
	id := fmt.Sprintf("%s-%d", driver, n)
	for used[id] {
		n++
		id = fmt.Sprintf("%s-%d", driver, n)
	}
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = fmt.Sprintf("%s (%d)", info.Name, n)
	}
	inst := Instance{
		ID:          id,
		Driver:      driver,
		DisplayName: name,
		Enabled:     true,
		UsageAccess: true,
	}
	if driver == "antigravity" {
		inst.SignInMethod = "google_account"
	}
	list = append(list, inst)
	if err := saveInstancesLocked(list); err != nil {
		return Instance{}, err
	}
	return inst, nil
}

// DeleteInstance removes a custom (non-default) instance from providers.json.
func DeleteInstance(id string) error {
	if _, isDefaultDriver := DriverInfo(id); isDefaultDriver {
		return errors.New("default provider entries cannot be deleted; disable them instead")
	}
	instancesMu.Lock()
	defer instancesMu.Unlock()
	list, err := loadInstancesLocked()
	if err != nil {
		return err
	}
	next := make([]Instance, 0, len(list))
	found := false
	for _, item := range list {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return errors.New("provider instance not found")
	}
	return saveInstancesLocked(next)
}

// BuildProcessEnv returns os.Environ() merged with instance-specific overrides
// (HomeDir mapped to CODEX_HOME/CLAUDE_CONFIG_DIR/GEMINI_CLI_HOME/XDG_CONFIG_HOME,
// OpenCode ServerPassword, and custom EnvVars).
func BuildProcessEnv(inst Instance) []string {
	env := os.Environ()
	overrides := map[string]string{}
	if inst.HomeDir != "" {
		switch inst.Driver {
		case "codex":
			overrides["CODEX_HOME"] = inst.HomeDir
		case "claude":
			overrides["CLAUDE_CONFIG_DIR"] = inst.HomeDir
		case "gemini":
			overrides["GEMINI_CLI_HOME"] = inst.HomeDir
		case "opencode":
			overrides["XDG_CONFIG_HOME"] = inst.HomeDir
		case "antigravity":
			overrides["HOME"] = inst.HomeDir
			overrides["USERPROFILE"] = inst.HomeDir
		}
	}
	if inst.Driver == "opencode" && inst.ServerPassword != "" {
		overrides["OPENCODE_SERVER_PASSWORD"] = inst.ServerPassword
	}
	for _, ev := range inst.Env {
		if ev.Name != "" {
			overrides[ev.Name] = ev.Value
		}
	}
	if len(overrides) == 0 {
		return env
	}
	out := make([]string, 0, len(env)+len(overrides))
	seen := map[string]bool{}
	for _, kv := range env {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			out = append(out, kv)
			continue
		}
		if val, has := overrides[key]; has {
			out = append(out, key+"="+val)
			seen[key] = true
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if !seen[k] {
			out = append(out, k+"="+v)
		}
	}
	return out
}
