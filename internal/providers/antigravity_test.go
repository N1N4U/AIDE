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
