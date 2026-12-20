package tools

import "context"

type pendingInputKey struct{}

// WithPendingInput attaches a channel that closes when the user steers the
// running turn. Steering is delivered only after the current tools finish, so a
// tool that merely waits should return early instead of delaying it.
func WithPendingInput(ctx context.Context, pending <-chan struct{}) context.Context {
	return context.WithValue(ctx, pendingInputKey{}, pending)
}

// PendingInput returns the attached channel, or nil when there is none.
func PendingInput(ctx context.Context) <-chan struct{} {
	pending, _ := ctx.Value(pendingInputKey{}).(<-chan struct{})
	return pending
}
