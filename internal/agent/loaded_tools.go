package agent

import (
	"slices"

	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// maxLoadedDeferredTools bounds how many routed tools stay loaded.
const maxLoadedDeferredTools = 24

// keepDeferredTools records the routed tools a request carried. Tool definitions
// precede the whole conversation, so removing or reordering one on a later turn
// would lose the provider's prompt cache; a session only ever appends to them.
func (a *Agent) keepDeferredTools(sent []protocol.ToolSchema) {
	var names []string
	for _, schema := range sent {
		if metadata, ok := tools.Metadata(a.opts.Registry, schema.Name); ok && metadata.Deferred {
			names = append(names, schema.Name)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, name := range names {
		if len(a.loadedDeferred) < maxLoadedDeferredTools && !slices.Contains(a.loadedDeferred, name) {
			a.loadedDeferred = append(a.loadedDeferred, name)
			a.markRequestStateLocked(loadedToolsMeta)
		}
	}
}
