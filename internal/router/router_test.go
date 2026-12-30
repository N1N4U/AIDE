package router

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/N1N4U/AIDE/internal/codespace"
	"github.com/N1N4U/AIDE/internal/contextgit"
)

func TestRolesAndHandoff(t *testing.T) {
	t.Setenv("AIDE_HOME", t.TempDir())
	root := t.TempDir()
	if err := codespace.EnsureLayout(root); err != nil {
		t.Fatal(err)
	}
	roles, err := LoadRoles(root)
	if err != nil || len(roles) < 4 {
		t.Fatalf("expected default roles, got %v %v", roles, err)
	}
	if err := SaveRoles(root, []RoleConfig{{Role: "coder", Provider: "codex", Model: "fast"}}); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadRoles(root)
	if err != nil || len(loaded) != 1 || loaded[0].Provider != "codex" {
		t.Fatalf("unexpected saved roles: %+v %v", loaded, err)
	}

	if err := os.WriteFile(filepath.Join(root, "app.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := contextgit.SaveNode(root, contextgit.Node{
		NodeFrontmatter: contextgit.NodeFrontmatter{ID: "core", Status: contextgit.NodeFresh, Files: []string{"app.go"}},
		Body:            "Core app",
	}); err != nil {
		t.Fatal(err)
	}
	md, err := BuildHandoff(root, "t1", "Add login", "code", "Implement JWT", []string{"core"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "Add login") || !strings.Contains(md, "core (fresh)") {
		t.Fatalf("handoff missing expected sections:\n%s", md)
	}
}
