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
func TestAssistantEventOmitsTranscriptAndToolOutput(t *testing.T) {
	tests := []struct{ provider, event, want string }{
		{"codex", `{"type":"item.completed","item":{"type":"agent_message","text":"hello"}}`, "hello\n"},
		{"codex", `{"type":"item.completed","item":{"type":"command_execution","text":"private tool output"}}`, ""},
		{"codex", "Reading additional input from stdin.", ""},
		{"opencode", `{"type":"text","part":{"type":"text","text":"**Markdown**"}}`, "**Markdown**\n"},
		{"opencode", `{"type":"tool_use","part":{"type":"tool","text":"diagnostics"}}`, ""},
	}
	for _, test := range tests {
		if got := assistantEvent(test.provider, []byte(test.event)); got != test.want {
			t.Errorf("%s: got %q, want %q", test.event, got, test.want)
		}
	}
}
