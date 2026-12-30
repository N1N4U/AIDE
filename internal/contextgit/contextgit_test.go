package contextgit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckpointAndDriftDetection(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "auth")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	authFile := filepath.Join(srcDir, "login.go")
	if err := os.WriteFile(authFile, []byte("package auth\nfunc Login() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := SaveNode(root, Node{
		NodeFrontmatter: NodeFrontmatter{
			ID:       "auth",
			Status:   NodeFresh,
			Files:    []string{"auth/login.go"},
			EdgesOut: []string{"db"},
		},
		Body: "Handles login.",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Initial checkpoint verifying auth.
	cp1, err := Checkpoint(root, "initial", []string{"auth"})
	if err != nil {
		t.Fatal(err)
	}
	if cp1.ID != "cp_0001" {
		t.Fatalf("expected cp_0001, got %s", cp1.ID)
	}

	// External human edit without verifying node -> auth becomes stale.
	if err := os.WriteFile(authFile, []byte("package auth\nfunc Login() { /* changed */ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err := DetectDrift(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift.Modified) != 1 || drift.Modified[0] != "auth/login.go" {
		t.Fatalf("expected auth/login.go modified, got %+v", drift)
	}
	if len(drift.StaleNodes) != 1 || drift.StaleNodes[0] != "auth" {
		t.Fatalf("expected auth stale, got %+v", drift.StaleNodes)
	}

	cp2, err := Checkpoint(root, "external edit", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cp2.ParentID != "cp_0001" {
		t.Fatalf("expected parent cp_0001, got %s", cp2.ParentID)
	}
	n, err := GetNode(root, "auth")
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != NodeStale {
		t.Fatalf("expected auth node status stale, got %s", n.Status)
	}
}
