package agent

import (
	"context"
	"strings"

	"github.com/elmissouri16/snow-core/internal/artifact"
	"github.com/elmissouri16/snow-core/internal/compact"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// pruneHistoricalToolResults shortens every oversized result. Summarizer input
// uses it because all of those messages are being replaced.
func (a *Agent) pruneHistoricalToolResults(ctx context.Context, messages []protocol.Message) []protocol.Message {
	threshold := a.historicalToolResultThreshold()
	if !compact.NeedsHistoricalToolResultPruning(messages, threshold) {
		return messages
	}
	return compact.PruneHistoricalToolResultsWithRefs(messages, threshold, compact.HistoricalToolResultHead, compact.HistoricalToolResultTail, a.toolResultResolver(ctx))
}

// pruneRequestToolResults caps a caller-owned provider request in place at the
// inline limit. The cap does not depend on a result's age, so sent content is
// never rewritten and the provider's prompt cache stays valid.
func (a *Agent) pruneRequestToolResults(ctx context.Context, messages []protocol.Message) []protocol.Message {
	a.capToolResults(messages, a.toolResultResolver(ctx))
	return messages
}

// capToolResults replaces the Content of oversized results in messages, without
// touching the blocks they share with other slices.
func (a *Agent) capToolResults(messages []protocol.Message, resolver func(protocol.Message, string) string) {
	inline := a.toolResultInlineBytes()
	// The margin leaves a spilled preview, which is the inline limit plus its
	// omission marker, unchanged.
	limit := inline + 1<<10
	if compact.NeedsHistoricalToolResultPruning(messages, limit) {
		compact.PruneHistoricalToolResultsOwnedWithRefs(messages, limit, inline*3/4, inline/4, resolver)
	}
}

func (a *Agent) historicalToolResultThreshold() int {
	if threshold := a.opts.Compaction.HistoricalToolResultThreshold; threshold > 0 {
		return threshold
	}
	return compact.HistoricalToolResultThreshold
}

func (a *Agent) toolResultInlineBytes() int {
	if inline := a.opts.Compaction.ToolResultInlineBytes; inline > 0 {
		return inline
	}
	return 16 << 10
}

func (a *Agent) toolResultResolver(ctx context.Context) func(protocol.Message, string) string {
	return func(message protocol.Message, text string) string {
		if a.opts.Artifacts == nil || message.ToolName == "artifact_read" || message.ToolName == "artifact_grep" {
			return ""
		}
		a.mu.RLock()
		sessionID := ""
		if a.opts.Session != nil {
			sessionID = a.opts.Session.ID()
		}
		a.mu.RUnlock()
		if ref := a.spilledReference(ctx, sessionID, text); ref != "" {
			return ref
		}
		key := message.ToolName + "\x00" + message.ToolCallID + "\x00" + message.ID
		return a.saveHistoricalToolArtifact(ctx, sessionID, key, text, message.ID != "")
	}
}

// spilledReference keeps a spilled preview pointing at the full result rather
// than at a copy of the preview. Only the marker where spilling puts it counts,
// because tool output can quote markers.
func (a *Agent) spilledReference(ctx context.Context, sessionID, text string) string {
	verifier, ok := a.opts.Artifacts.(artifact.ReferenceVerifier)
	start := a.toolResultInlineBytes()*3/4 - 3 // UTF-8 boundary slack
	if !ok || start < 0 || start >= len(text) {
		return ""
	}
	window := text[start:min(start+256, len(text))]
	if at := strings.Index(window, "\n\n[… "); at < 0 || at > 3 {
		return ""
	}
	refs := compactedArtifactReferences([]protocol.Message{protocol.NewUserMessage("", "", window)})
	if len(refs) == 0 {
		return ""
	}
	if verified, err := verifier.TextReferenceVerified(ctx, sessionID, refs[0]); err != nil || !verified {
		return ""
	}
	return refs[0]
}
