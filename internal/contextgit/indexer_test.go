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
	if rep2.PreservedNotes != 1 {
		t.Fatalf("expected 1 preserved custom note (auto-generated node refreshes), got %+v", rep2)
	}
	reloaded, err := GetNode(root, "internal-auth")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reloaded.Body, "JWT expires in 15m") {
		t.Fatalf("custom note was overwritten: %q", reloaded.Body)
	}
}

func TestAutoIndexMarkdownBOMAndReindex(t *testing.T) {
	root := t.TempDir()
	docsDir := filepath.Join(root, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(docsDir, "future.md")
	// Start with UTF-8 BOM before first heading.
	initial := "\uFEFF# Future Roadmap\n\nPlanned architecture notes.\n\n## Billing\nStripe webhook flow.\n"
	if err := os.WriteFile(docPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AutoIndex(root); err != nil {
		t.Fatal(err)
	}
	n, err := GetNode(root, "docs")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(n.Body, "Future Roadmap") || !strings.Contains(n.Body, "Billing") {
		t.Fatalf("expected BOM heading and Billing heading in node body, got: %q", n.Body)
	}
	if !strings.Contains(n.Body, "Planned architecture notes.") {
		t.Fatalf("expected prose excerpt in node body, got: %q", n.Body)
	}

	// Re-index after adding a new heading; auto-generated body must refresh.
	updated := initial + "\n## Shipping\nZero-downtime releases.\n"
	if err := os.WriteFile(docPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AutoIndex(root); err != nil {
		t.Fatal(err)
	}
	n2, err := GetNode(root, "docs")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(n2.Body, "Shipping") {
		t.Fatalf("expected newly added Shipping heading after re-index, got: %q", n2.Body)
	}
}
