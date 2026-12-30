package rules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/N1N4U/AIDE/internal/codespace"
)

func TestRulesWarnAndStrict(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AIDE_HOME", home)
	root := t.TempDir()
	if err := codespace.EnsureLayout(root); err != nil {
		t.Fatal(err)
	}

	// Warn by default (no rules.md).
	eff, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	codeZero := 1
	res := VerifyGate(eff, "build", GateEvidence{ExitCode: &codeZero})
	if !res.Passed || res.Status != "warn" {
		t.Fatalf("expected warn (non-blocking) by default, got %+v", res)
	}

	// strict: true in codespace rules.md fails gate strictly.
	rulesPath := filepath.Join(root, ".ai", "rules.md")
	if err := os.WriteFile(rulesPath, []byte("---\nstrict: true\nworkflow: strict-dev\n---\nAlways test.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	effStrict, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	resStrict := VerifyGate(effStrict, "build", GateEvidence{ExitCode: &codeZero})
	if resStrict.Passed || resStrict.Status != "fail" {
		t.Fatalf("expected strict fail, got %+v", resStrict)
	}

	// Global locked strict cannot be weakened by codespace strict: false.
	if err := os.WriteFile(filepath.Join(home, "rules.md"), []byte("---\nstrict: true\nlocked: true\n---\nGlobal rule.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rulesPath, []byte("---\nstrict: false\n---\nTry weaken.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	effLocked, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !effLocked.Strict {
		t.Fatalf("expected locked global strict rule to stay true")
	}
}
