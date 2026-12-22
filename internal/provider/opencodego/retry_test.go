package opencodego

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/elmissouri16/snow-core/internal/auth"
	providerpkg "github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestChatClassifiesTemporaryHTTPFailures(t *testing.T) {
	for _, status := range []int{http.StatusRequestTimeout, http.StatusTooEarly, http.StatusInternalServerError, http.StatusServiceUnavailable, 599, http.StatusTooManyRequests} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "4")
				http.Error(w, "temporary", status)
			}))
			defer server.Close()
			p, err := New(Config{BaseURL: server.URL, APIKey: "secret", HTTPClient: server.Client(), DefaultModel: "m"})
			if err != nil {
				t.Fatal(err)
			}
			stream, err := p.Chat(context.Background(), auth.Credential{}, protocol.ChatRequest{Model: protocol.Model{ID: "m"}})
			if err != nil {
				t.Fatal(err)
			}
			event, err := stream.Next(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			advice, ok := providerpkg.RetryAdviceFor(event.Err)
			wantKind := providerpkg.RetryTransient
			if status == http.StatusTooManyRequests {
				wantKind = providerpkg.RetryRateLimit
			}
			if !ok || advice.Kind != wantKind || advice.RetryAfter != 4*time.Second {
				t.Fatalf("event=%+v advice=%+v ok=%v", event, advice, ok)
			}
		})
	}
}

func TestChatKeepsPaymentLimitTerminal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "quota", http.StatusPaymentRequired)
	}))
	defer server.Close()
	p, _ := New(Config{BaseURL: server.URL, APIKey: "secret", HTTPClient: server.Client(), DefaultModel: "m"})
	stream, _ := p.Chat(context.Background(), auth.Credential{}, protocol.ChatRequest{Model: protocol.Model{ID: "m"}})
	event, _ := stream.Next(context.Background())
	if _, ok := errors.AsType[providerpkg.UsageLimitedError](event.Err); !ok {
		t.Fatalf("event=%+v", event)
	}
	if _, ok := providerpkg.RetryAdviceFor(event.Err); ok {
		t.Fatal("payment limit was retryable")
	}
}

func TestReadSSEClassifiesFailedReads(t *testing.T) {
	const text = "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"
	const finish = "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"
	for _, tc := range []struct {
		name  string
		wire  string
		err   error
		want  protocol.StreamEventType
		retry bool
	}{
		{"reset between lines", text, syscall.ECONNRESET, protocol.EvStreamError, true},
		{"reset inside a line", text + "data: {\"choi", syscall.ECONNRESET, protocol.EvStreamError, true},
		{"idle inside a line", text + "data: {\"choi", providerpkg.ErrStreamIdle, protocol.EvStreamError, true},
		{"reset after finish reason", text + finish, syscall.ECONNRESET, protocol.EvStreamDone, false},
		{"oversized line", text + "data: " + strings.Repeat("x", maxSSELineBytes), io.EOF, protocol.EvStreamError, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStream(t.Context(), 4, nil, ProviderID, "")
			body := io.MultiReader(strings.NewReader(tc.wire), iotest.ErrReader(tc.err))
			go s.readSSE(&http.Response{Body: io.NopCloser(body)})
			events := drain(t, s, t.Context())
			if len(events) != 2 || events[0].Type != protocol.EvStreamTextDelta || events[1].Type != tc.want {
				t.Fatalf("events=%+v", events)
			}
			if advice, ok := providerpkg.RetryAdviceFor(events[1].Err); ok != tc.retry || ok && advice.Kind != providerpkg.RetryTransient {
				t.Fatalf("err=%v advice=%+v retryable=%v, want %v", events[1].Err, advice, ok, tc.retry)
			}
		})
	}
}
