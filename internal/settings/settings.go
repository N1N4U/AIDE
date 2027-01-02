package settings

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/N1N4U/AIDE/internal/codespace"
)

// Layout stores memorized global pane dimensions (in px / ratios).
type Layout struct {
	SidebarWidth  int     `json:"sidebar_width"`
	SideWidth     int     `json:"side_width"`
	ExplorerWidth int     `json:"explorer_width"`
	ChatRatio     float64 `json:"chat_ratio"`
	EditorRatio   float64 `json:"editor_ratio"`
}

// Panels controls visibility toggles for workspace panes across Chat and Code modes.
type Panels struct {
	ShowTerminal bool `json:"show_terminal"`
	ShowEditor   bool `json:"show_editor"`
	ShowExplorer bool `json:"show_explorer"`
}

// Settings holds global AIDE preferences persisted in %AppData%\AIDE\settings.json.
type Settings struct {
	Mode             string `json:"mode"`
	PermissionMode   string `json:"permission_mode"`
	AutoUpdate       *bool  `json:"auto_update,omitempty"`
	SidebarCollapsed bool   `json:"sidebar_collapsed"`
	SideTab          string `json:"side_tab"`
	Panels           Panels `json:"panels"`
	Layout           Layout `json:"layout"`
}

func boolPtr(b bool) *bool { return &b }

// Default returns sensible default global settings.
func Default() Settings {
	return Settings{
		Mode:             "chat",
		PermissionMode:   "supervised",
		AutoUpdate:       boolPtr(true),
		SidebarCollapsed: false,
		SideTab:          "terminal",
		Panels: Panels{
			ShowTerminal: true,
			ShowEditor:   true,
			ShowExplorer: true,
		},
		Layout: Layout{
			SidebarWidth:  244,
			SideWidth:     390,
			ExplorerWidth: 236,
			ChatRatio:     0.44,
			EditorRatio:   0.68,
		},
	}
}

func clamp(s Settings) Settings {
	def := Default()
	if s.Mode != "chat" && s.Mode != "code" {
		s.Mode = def.Mode
	}
	switch s.PermissionMode {
	case "supervised", "auto_accept_edits", "auto", "full_access":
	default:
		s.PermissionMode = def.PermissionMode
	}
	switch s.SideTab {
	case "terminal", "graph", "checkpoints", "rules":
	default:
		s.SideTab = def.SideTab
	}
	if s.Layout.SidebarWidth < 180 || s.Layout.SidebarWidth > 480 {
		s.Layout.SidebarWidth = def.Layout.SidebarWidth
	}
	if s.Layout.SideWidth < 260 || s.Layout.SideWidth > 760 {
		s.Layout.SideWidth = def.Layout.SideWidth
	}
	if s.Layout.ExplorerWidth < 170 || s.Layout.ExplorerWidth > 480 {
		s.Layout.ExplorerWidth = def.Layout.ExplorerWidth
	}
	if s.Layout.ChatRatio < 0.2 || s.Layout.ChatRatio > 0.7 {
		s.Layout.ChatRatio = def.Layout.ChatRatio
	}
	if s.Layout.EditorRatio < 0.22 || s.Layout.EditorRatio > 0.85 {
		s.Layout.EditorRatio = def.Layout.EditorRatio
	}
	if s.AutoUpdate == nil {
		s.AutoUpdate = boolPtr(true)
	}
	return s
}

// Path returns the path to the global settings.json file.
func Path() (string, error) {
	dir, err := codespace.GlobalDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// Load reads %AppData%\AIDE\settings.json, returning defaults if missing.
func Load() (Settings, error) {
	p, err := Path()
	if err != nil {
		return Default(), err
	}
	data, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	s := Default()
	if err := json.Unmarshal(data, &s); err != nil {
		return Default(), err
	}
	return clamp(s), nil
}

// Save writes global settings to %AppData%\AIDE\settings.json.
func Save(s Settings) (Settings, error) {
	s = clamp(s)
	p, err := Path()
	if err != nil {
		return s, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return s, err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return s, err
	}
	data = append(data, '\n')
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return s, err
	}
	return s, nil
}
