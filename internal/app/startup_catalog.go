package app

import (
	"context"
	"slices"

	"github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// startupModels lists the active provider's models. An expired saved list is
// good enough only when it already contains the configured model and effort:
// anything else could reject a newly released model or rewrite saved settings
// on old evidence, so those starts wait for discovery. saved reports that the
// caller still has to refresh the list.
func startupModels(ctx context.Context, p provider.Provider, modelID string, thinking protocol.ThinkingLevel) (models []protocol.Model, saved bool, err error) {
	source, ok := p.(interface {
		StartupModels(context.Context, func([]protocol.Model) bool) ([]protocol.Model, bool, error)
	})
	if !ok {
		models, err = p.ListModels(ctx)
		return models, false, err
	}
	return source.StartupModels(ctx, func(models []protocol.Model) bool {
		return slices.ContainsFunc(models, func(model protocol.Model) bool {
			return model.ID == modelID && model.SupportsThinkingLevel(thinking)
		})
	})
}

// refreshSavedCatalog replaces an expired startup catalog in the background.
// Like opening the model picker, it leaves the active selection alone. The
// returned function cancels the refresh and waits for it to stop.
func (s *liveRuntimeSelection) refreshSavedCatalog() (stop func()) {
	s.mu.RLock()
	providerID := s.savedCatalog
	s.mu.RUnlock()
	if providerID == "" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		// A failure is kept with the catalog and reported by the next lookup.
		_, _ = s.ensureCatalog(ctx, providerID, false)
	}()
	return func() {
		cancel()
		<-done
	}
}
