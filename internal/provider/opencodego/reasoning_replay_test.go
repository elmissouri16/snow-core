package opencodego

import (
	"bytes"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// Only DeepSeek gets its own reasoning back: other models on this wire format
// may reject the field, and another model's reasoning is not its to continue.
func TestReasoningReplayedOnlyToTheDeepSeekModelThatProducedIt(t *testing.T) {
	for _, tc := range []struct {
		model, from string
		want        bool
	}{
		{"deepseek-v4.1-flash", "deepseek-v4.1-flash", true},
		{"deepseek-v4.1-flash", "glm-5", false},
		{"glm-5", "glm-5", false},
	} {
		body, err := (&Provider{}).buildBody(protocol.ChatRequest{
			Model: protocol.Model{ID: tc.model},
			Messages: []protocol.Message{{Role: protocol.RoleAssistant, Model: tc.from, Content: []protocol.ContentBlock{
				{Type: protocol.BlockThinking, Text: "earlier thought"},
				{Type: protocol.BlockText, Text: "answer"},
			}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := bytes.Contains(body, []byte(`"reasoning_content":"earlier thought"`)); got != tc.want {
			t.Errorf("model %s, from %s: replayed=%v want %v", tc.model, tc.from, got, tc.want)
		}
	}
}
