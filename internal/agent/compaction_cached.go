package agent

import (
	"context"
	"errors"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// summarizeFromTurnPrefix asks for the checkpoint as a continuation of the last
// turn request, with the same system prompt, tools, reasoning and history, so
// the provider's prompt cache serves most of it. It reports false when there is
// no matching request or no usable summary, and the caller then asks separately.
func (a *Agent) summarizeFromTurnPrefix(ctx context.Context, candidates []protocol.Message) (string, bool, error) {
	model := a.Model()
	a.mu.RLock()
	last := a.lastTurnRequest
	a.mu.RUnlock()
	if last == nil || last.Model.ID != model.ID || last.Model.Provider != model.Provider {
		return "", false, nil
	}
	req := *last
	history := a.pruneRequestToolResults(ctx, append([]protocol.Message(nil), candidates...))
	req.Messages = append(providerMessages(withoutUnsupportedImages(model, history)), protocol.Message{
		Role:    protocol.RoleUser,
		Content: []protocol.ContentBlock{protocol.NewTextBlock(compactionSummaryRequest + "\n\n" + a.compactionContract())},
	})
	req.MaxTokens = a.compactionSummaryTokens(model)

	for grown := false; ; {
		stream, err := a.currentProvider().Chat(ctx, req)
		if err == nil && stream == nil {
			err = errors.New("provider summary returned a nil stream")
		}
		var summary string
		if err == nil {
			tracked := &compactionUsageStream{EventStream: stream}
			summary, _, err = readCompactionSummary(ctx, tracked)
			if accountingErr := a.recordCompactionUsage(tracked.usage); accountingErr != nil {
				return "", false, &compactionAccountingError{err: accountingErr}
			}
		}
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		if errors.Is(err, errSummaryTruncated) {
			if larger := largerSummaryTokens(model, req.MaxTokens); !grown && larger > req.MaxTokens {
				grown, req.MaxTokens = true, larger
				continue
			}
			return summary + cutOffSummaryNote, true, nil
		}
		if err != nil {
			a.mu.RLock()
			budgetReached := a.budgetWrap
			a.mu.RUnlock()
			if budgetReached {
				return "", false, err
			}
			return "", false, nil
		}
		return summary, true, nil
	}
}

// rememberTurnRequest keeps everything but the history of a request the provider
// accepted.
func (a *Agent) rememberTurnRequest(req protocol.ChatRequest) {
	req.Messages, req.InternalContext = nil, nil
	a.mu.Lock()
	a.lastTurnRequest = &req
	a.mu.Unlock()
}
