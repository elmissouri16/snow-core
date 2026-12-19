package web

import (
	"strings"
	"testing"
)

func TestOnlyStreamingMessagesHaveTheirMarkdownCompleted(t *testing.T) {
	r := &liveRuntime{busy: true, assistant: 1, plan: -1, snapshot: RuntimeSnapshot{Messages: []RuntimeMessage{
		{Role: "assistant", Text: "literal **open"}, {Role: "assistant", Text: "now **bold te"},
	}}}
	html := func() (string, string) {
		r.publishLocked()
		messages := displaySnapshot(r.snapshot.clone()).Messages
		return messages[0].HTML, messages[1].HTML
	}
	finished, streaming := html()
	if !strings.Contains(finished, "**open") || !strings.Contains(streaming, "<strong>bold te</strong>") {
		t.Fatalf("finished = %q, streaming = %q", finished, streaming)
	}
	if r.snapshot.Messages[1].Text != "now **bold te" {
		t.Fatal("display changed the stored text")
	}
	r.busy = false
	if _, done := html(); !strings.Contains(done, "**bold te") {
		t.Fatalf("finished message = %q", done)
	}
}
