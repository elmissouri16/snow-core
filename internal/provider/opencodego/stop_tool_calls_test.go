package opencodego

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestToolCallsFinishedWithStopStillRun(t *testing.T) {
	for _, finish := range []string{`,"finish_reason":"stop"`, ""} {
		body := `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"read","arguments":"{}"}}]}` + finish + `}]}` + "\n\ndata: [DONE]\n\n"
		s := newStream(context.Background(), 8, nil, ProviderID, "")
		go s.readSSE(&http.Response{Body: io.NopCloser(strings.NewReader(body))})
		var done bool
		for {
			event, err := s.Next(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			done = done || event.Type == protocol.EvStreamToolCallDone
			if event.Type == protocol.EvStreamDone {
				if !done || event.StopReason != protocol.StopToolUse {
					t.Fatalf("finish %q: done=%v stop=%s", finish, done, event.StopReason)
				}
				break
			}
		}
	}
}
