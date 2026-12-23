package tools

import "context"

type programCallerKey struct{}

// WithProgramCaller marks a tool call made by code, such as a plugin, whose
// results are parsed. Such calls keep the stable one-result-per-line format;
// model calls may get a more compact rendering.
func WithProgramCaller(ctx context.Context) context.Context {
	return context.WithValue(ctx, programCallerKey{}, true)
}

// ProgramCaller reports whether ctx belongs to such a call.
func ProgramCaller(ctx context.Context) bool {
	value, _ := ctx.Value(programCallerKey{}).(bool)
	return value
}
