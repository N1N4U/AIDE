package codespace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureAgentsStubCreatesAndPreserves(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureAgentsStub(dir, "DemoApp"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "AGENTS.md")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "DemoApp") || !strings.Contains(string(data), ".ai/snapshot.md") {
		t.Fatalf("unexpected AGENTS.md stub: %q", string(data))
	}
	// Custom AGENTS.md must never be overwritten.
	custom := "# Custom Instructions\n"
	if err := os.WriteFile(p, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureAgentsStub(dir, "DemoApp"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	if string(after) != custom {
		t.Fatalf("existing AGENTS.md was overwritten: %q", string(after))
	}
}
