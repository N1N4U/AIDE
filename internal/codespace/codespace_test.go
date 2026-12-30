package codespace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitAndRelocate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AIDE_HOME", home)

	oldDir := filepath.Join(t.TempDir(), "AIDE-old")
	newDir := filepath.Join(t.TempDir(), "AIDE-new")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}

	reg, err := OpenRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()

	meta, err := Init(oldDir, "AIDE", reg)
	if err != nil {
		t.Fatal(err)
	}
	if meta.ID == "" || meta.Name != "AIDE" {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	// Simulate moving the folder on disk.
	if err := os.Rename(oldDir, newDir); err != nil {
		t.Fatal(err)
	}
	moved, err := Relocate(newDir, reg)
	if err != nil {
		t.Fatal(err)
	}
	if moved.ID != meta.ID {
		t.Fatalf("expected UUID %s after relocate, got %s", meta.ID, moved.ID)
	}

	entry, err := reg.GetByID(meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Path != newDir {
		t.Fatalf("expected registry path %s, got %s", newDir, entry.Path)
	}
}
