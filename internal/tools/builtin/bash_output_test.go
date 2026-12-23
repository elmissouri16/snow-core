//go:build darwin || linux

package builtin

import (
	"strings"
	"testing"
)

// Failures and summaries come last, so capped output must keep the end, and a
// stopped command must keep what it already printed.
func TestLimitedBufferKeepsStartAndEnd(t *testing.T) {
	buf := &limitedBuffer{cap: 400}
	_, _ = buf.Write([]byte("FIRST\n"))
	for range 1000 {
		_, _ = buf.Write([]byte("middle line\n"))
	}
	_, _ = buf.Write([]byte("LAST\n"))
	got := buf.text()
	if !strings.HasPrefix(got, "FIRST\n") || !strings.HasSuffix(got, "LAST\n") || !strings.Contains(got, "output truncated]") || len(got) > 440 {
		t.Fatalf("kept %d bytes: %q", len(got), got)
	}
}
