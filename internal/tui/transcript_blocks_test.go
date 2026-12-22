package tui

import (
	"strings"
	"testing"
)

func TestTranscriptLayoutSpacesBlocksAndKeepsRowsTogether(t *testing.T) {
	entries := []string{userMark + "▌ ask", markBlock("answer"), "✓ read", "✓ grep", markBlock("done")}
	plain := func(previous string, entries []string) []string {
		rows := strings.Split(stripANSI(layoutTranscript(previous, entries, 20, wrapTranscriptIndented)), "\n")
		for i := range rows {
			rows[i] = strings.TrimRight(rows[i], " ")
		}
		return rows
	}
	want := []string{"▌ ask", "", "  answer", "", "  ✓ read", "  ✓ grep", "", "  done"}
	if got := plain("", entries); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("layout = %q, want %q", got, want)
	}
	// Appending a suffix must match laying out everything at once.
	for split := 1; split < len(entries); split++ {
		got := append(plain("", entries[:split]), plain(entries[split-1], entries[split:])...)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("split %d = %q", split, got)
		}
	}
}

func TestTranscriptCopyLeavesOutGutterAndBar(t *testing.T) {
	m := newTranscriptSelectionTestModel(t, nil)
	m.lines = []string{m.renderUserMessage("ask"), markBlock("answer")}
	m.transcriptBaseDirty, m.transcriptDirty = true, true
	m.refreshTranscriptForced()
	m.transcriptSelection.anchor = &transcriptSelectionPoint{row: 0, col: 0}
	m.transcriptSelection.focus = &transcriptSelectionPoint{row: 2, col: 8}
	if got := m.selectedTranscriptText(); got != "ask\n\nanswer" {
		t.Fatalf("copied %q", got)
	}
}
