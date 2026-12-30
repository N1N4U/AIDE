package providers

import (
	"testing"
)

func TestDetectAllAndBuildArgs(t *testing.T) {
	list := DetectAll()
	if len(list) != len(KnownProviders) {
		t.Fatalf("expected %d providers, got %d", len(KnownProviders), len(list))
	}
	args, err := BuildArgs("claude", "hello")
	if err != nil || len(args) != 2 || args[0] != "-p" {
		t.Fatalf("unexpected claude args: %v %v", args, err)
	}
	if _, err := BuildArgs("unknown", "hello"); err == nil {
		t.Fatal("expected error for unknown provider")
	}
}
