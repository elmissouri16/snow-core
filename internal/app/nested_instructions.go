package app

import (
	"github.com/elmissouri16/snow-core/internal/agent"
	ctxpkg "github.com/elmissouri16/snow-core/internal/context"
)

// nestedInstructions adapts the context loader for subdirectory files.
func nestedInstructions(loader *ctxpkg.Loader, cwd string) func(string) []agent.NestedInstruction {
	return func(path string) []agent.NestedInstruction {
		var out []agent.NestedInstruction
		for _, file := range loader.Nested(cwd, path) {
			out = append(out, agent.NestedInstruction{Path: file.Path, Content: file.Content})
		}
		return out
	}
}
