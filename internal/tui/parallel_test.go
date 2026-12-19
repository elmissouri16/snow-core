package tui

import (
	"fmt"
	"strings"
	"testing"
)

func TestWrapTranscriptEntriesMatchesSerialWrap(t *testing.T) {
	entries := []string{""}
	for i := range 400 {
		entries = append(entries, fmt.Sprintf("\x1b[3%dmentry %d 界 %s\x1b[0m\n\tplain tail", i%8, i, strings.Repeat("word ", i%90)))
	}
	for _, list := range [][]string{entries, entries[:1], entries[:3]} {
		if got, want := wrapTranscriptEntries(list, 40), wrapTranscript(strings.Join(list, "\n"), 40); got != want {
			t.Fatalf("%d entries: parallel wrap differs from serial wrap", len(list))
		}
	}
}

func TestInParallelRunsEveryIndexAndRethrowsPanic(t *testing.T) {
	seen := make([]int, 500)
	inParallel(len(seen), func(i int) { seen[i]++ })
	for i, count := range seen {
		if count != 1 {
			t.Fatalf("index %d ran %d times", i, count)
		}
	}
	defer func() {
		if reason := recover(); reason != "broken row" {
			t.Fatalf("recovered %v", reason)
		}
	}()
	inParallel(50, func(i int) {
		if i == 20 {
			panic("broken row")
		}
	})
}
