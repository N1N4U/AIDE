package app

import (
	"testing"

	"github.com/N1N4U/AIDE/internal/rules"
)

func TestContainsWordAvoidsSubstringFalsePositive(t *testing.T) {
	if containsWord("check the latest release", "test") {
		t.Fatal("expected 'test' NOT to match inside 'latest'")
	}
	if !containsWord("run the test suite", "test") {
		t.Fatal("expected 'test' to match standalone word")
	}
	if !containsWord("fix internal/auth/login.go please", "login.go") {
		t.Fatal("expected 'login.go' to match path token")
	}
}

func TestMapRoleToGateStageAndTestGate(t *testing.T) {
	if got := mapRoleToGateStage("coder"); got != "code" {
		t.Fatalf("expected coder->code, got %q", got)
	}
	if got := mapRoleToGateStage("tester"); got != "test" {
		t.Fatalf("expected tester->test, got %q", got)
	}
	eff := rules.EffectiveRules{Strict: true}
	if res := rules.VerifyGate(eff, "test", rules.GateEvidence{Summary: "ok"}); res.Passed {
		t.Fatal("expected strict test gate to fail without exit code")
	}
	zero := 0
	if res := rules.VerifyGate(eff, "test", rules.GateEvidence{Summary: "ok", ExitCode: &zero}); !res.Passed {
		t.Fatalf("expected strict test gate to pass with exit code 0, got %+v", res)
	}
	one := 1
	if res := rules.VerifyGate(eff, "test", rules.GateEvidence{Summary: "ok", ExitCode: &one}); res.Passed {
		t.Fatal("expected strict test gate to fail with exit code 1")
	}
}
