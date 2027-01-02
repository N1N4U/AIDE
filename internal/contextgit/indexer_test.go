package contextgit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoIndexAndPreserveNotes(t *testing.T) {
	root := t.TempDir()
	authDir := filepath.Join(root, "internal", "auth")
	dbDir := filepath.Join(root, "internal", "db")
	if err := os.MkdirAll(authDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dbDir, "store.go"), []byte("package db\nfunc OpenStore() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(authDir, "login.go"), []byte("package auth\nimport \"example.com/internal/db\"\nfunc LoginUser() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := AutoIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.NodesCreated != 2 || rep.EdgesAdded != 1 {
		t.Fatalf("unexpected index report: %+v", rep)
	}

	// User writes custom intent note; re-indexing must preserve it.
	n, err := GetNode(root, "internal-auth")
	if err != nil {
		t.Fatal(err)
	}
	n.Body = "Custom invariant: JWT expires in 15m."
	if err := SaveNode(root, n); err != nil {
		t.Fatal(err)
	}
	rep2, err := AutoIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.PreservedNotes != 2 {
		t.Fatalf("expected 2 preserved notes, got %+v", rep2)
	}
	reloaded, err := GetNode(root, "internal-auth")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reloaded.Body, "JWT expires in 15m") {
		t.Fatalf("custom note was overwritten: %q", reloaded.Body)
	}
}
