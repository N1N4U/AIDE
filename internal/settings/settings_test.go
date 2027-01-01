package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSaveAndClamp(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AIDE_HOME", home)

	def, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if def.Layout.SidebarWidth != 244 || def.Mode != "chat" {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	saved, err := Save(Settings{
		Mode:             "code",
		SidebarCollapsed: true,
		SideTab:          "graph",
		Layout: Layout{
			SidebarWidth:  310,
			SideWidth:     440,
			ExplorerWidth: 280,
			ChatRatio:     0.5,
			EditorRatio:   0.72,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Layout.SidebarWidth != 310 {
		t.Fatalf("expected 310, got %d", saved.Layout.SidebarWidth)
	}

	if _, err := os.Stat(filepath.Join(home, "settings.json")); err != nil {
		t.Fatalf("expected settings.json on disk: %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Mode != "code" || !loaded.SidebarCollapsed || loaded.SideTab != "graph" || loaded.Layout.EditorRatio != 0.72 {
		t.Fatalf("unexpected reloaded settings: %+v", loaded)
	}
}
