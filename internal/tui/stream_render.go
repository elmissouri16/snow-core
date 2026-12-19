package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	streamFlushFast     = 33 * time.Millisecond
	streamFlushMedium   = 75 * time.Millisecond
	streamFlushSlow     = 150 * time.Millisecond
	streamFlushVerySlow = 300 * time.Millisecond
)

func (m *Model) scheduleTranscriptFlush() tea.Cmd {
	if m.transcriptFlushPending || !m.transcriptDirty {
		return nil
	}
	// Do not repeatedly rebuild a snapshot the user intentionally scrolled
	// away from. Mouse/PageDown/End catches it up when the old bottom is reached.
	if m.transcriptContent != "" && !m.transcript.AtBottom() {
		return nil
	}
	m.transcriptFlushPending = true
	m.transcriptFlushSeq++
	seq := m.transcriptFlushSeq
	delay := m.transcriptFlushDelay()
	return tea.Tick(delay, func(time.Time) tea.Msg { return transcriptFlushMsg(seq) })
}

func (m *Model) transcriptFlushDelay() time.Duration {
	liveBytes := m.assistantBuf.Len() + m.thinkingBuf.Len() + m.planBuf.Len()
	delay := streamFlushFast
	switch {
	case liveBytes > 1024*1024:
		delay = streamFlushVerySlow
	case liveBytes > 256*1024:
		delay = streamFlushSlow
	case liveBytes > 64*1024:
		delay = streamFlushMedium
	}
	// A long list or code block is redrawn as a whole. Leave most of the time
	// to typing and scrolling.
	return max(delay, min(4*m.liveCost, streamFlushVerySlow))
}

func (m *Model) flushTranscriptImmediately() {
	m.transcriptFlushSeq++
	m.transcriptFlushPending = false
	m.refreshTranscript()
}

func (m *Model) catchUpTranscriptAtBottom() {
	if !m.transcript.AtBottom() || !m.transcriptDirty {
		return
	}
	m.flushTranscriptImmediately()
}

func (m *Model) applyMouse(msg tea.MouseMsg) tea.Cmd {
	if handled, cmd := m.applyTranscriptSelectionMouse(msg); handled {
		return cmd
	}
	var cmd tea.Cmd
	m.transcript, cmd = m.transcript.Update(msg)
	m.catchUpTranscriptAtBottom()
	return cmd
}

func eventNeedsImmediateTranscript(kind protocol.AgentEventType) bool {
	switch kind {
	case protocol.EvCompactionStarted,
		protocol.EvCompactionDone,
		protocol.EvSessionUpdated,
		protocol.EvPlanCompleted,
		protocol.EvPlanUpdate,
		protocol.EvToolStart,
		protocol.EvToolEnd,
		protocol.EvPermissionRequest,
		protocol.EvUserInputRequest,
		protocol.EvQueueUpdated,
		protocol.EvProviderRetry,
		protocol.EvError,
		protocol.EvTurnDone,
		protocol.EvAborted:
		return true
	default:
		return false
	}
}
