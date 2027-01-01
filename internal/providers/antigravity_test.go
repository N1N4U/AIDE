package providers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestACPRelaysPermissionAndQuestionAnswers(t *testing.T) {
	wire := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"session"}}`,
		`{"jsonrpc":"2.0","id":"permission","method":"session/request_permission","params":{"toolCall":{"title":"Read file"},"options":[{"optionId":"allow","name":"Allow once","kind":"allow_once"},{"optionId":"always","name":"Always","kind":"allow_always"}]}}`,
		`{"jsonrpc":"2.0","id":"question","method":"session/request_permission","params":{"toolCall":{"toolCallId":"interaction_choice","title":"Which target?"},"options":[{"optionId":"test","name":"Test","kind":"allow_once"}]}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Done"}}}}`,
		`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`,
	}, "\n"))
	var sent, reply strings.Builder
	err := runACP(context.Background(), wire, &sent, t.TempDir(), "Check the project", func(text string) {
		reply.WriteString(text)
	}, func(req PermissionRequest) string {
		if len(req.Options) != 1 {
			t.Fatalf("unexpected options: %+v", req.Options)
		}
		if req.Question {
			return "test"
		}
		return "allow"
	})
	if err != nil {
		t.Fatal(err)
	}
	if reply.String() != "Done" {
		t.Fatalf("got %q", reply.String())
	}
	responses := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(sent.String()), "\n") {
		var msg struct {
			ID     json.RawMessage
			Result struct{ Outcome struct{ OptionID string } }
		}
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Result.Outcome.OptionID != "" {
			responses[string(msg.ID)] = msg.Result.Outcome.OptionID
		}
	}
	if responses[`"permission"`] != "allow" || responses[`"question"`] != "test" {
		t.Fatalf("unexpected responses: %v", responses)
	}
}
func TestACPResumesWithoutReplayingHistoryIntoChat(t *testing.T) {
	wire := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true}}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"old replay"}}}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"configOptions":[{"id":"model","category":"model"}]}}`,
		`{"jsonrpc":"2.0","id":3,"result":{}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"new reply"}}}}`,
		`{"jsonrpc":"2.0","id":4,"result":{"stopReason":"end_turn"}}`,
	}, "\n"))
	var sent, reply strings.Builder
	var resumed string
	err := runACP(context.Background(), wire, &sent, t.TempDir(), "full-history prompt", func(s string) {
		reply.WriteString(s)
	}, func(PermissionRequest) string { return "" }, ACPSelection{
		ResumeID: "previous", ResumePrompt: "new request", Model: "new-model", OnSession: func(id string) { resumed = id },
	})
	if err != nil {
		t.Fatal(err)
	}
	if reply.String() != "new reply" || resumed != "previous" {
		t.Fatalf("got reply %q, session %q", reply.String(), resumed)
	}
	for _, method := range []string{"session/load", "session/set_config_option", "session/prompt", "new request"} {
		if !strings.Contains(sent.String(), method) {
			t.Errorf("request missing %s", method)
		}
	}
	if strings.Contains(sent.String(), "full-history prompt") {
		t.Fatal("resumed turn resent old history")
	}
}
