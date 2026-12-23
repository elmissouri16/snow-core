package app

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/elmissouri16/snow-core/internal/auth"
	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// A saved provider, model, or effort that stopped working must not keep Snow
// from starting: the user needs a running app to pick another. Only what was
// asked for on this run (flags or SDK options) stays a startup error.

// startProvider builds the selected provider, falling back from a saved one that
// can no longer be built. A fallback updates cfg for this run only and returns a
// warning.
func startProvider(opts Options, cfg *config.Config, persisted config.Config, authStore auth.Store, authService *auth.Service) (startupProvider, string, error) {
	result, err := initializeProvider(opts, *cfg, authStore, authService)
	saved := cfg.DefaultProvider
	if err == nil || opts.Provider != "" || opts.Model != "" || saved == "" {
		return result, "", err
	}
	candidates := []struct{ provider, model string }{
		{persisted.DefaultProvider, persisted.DefaultModel},
		{provider: "opencode-go"},
	}
	for _, candidate := range candidates {
		if candidate.provider == "" || candidate.provider == saved {
			continue
		}
		next := *cfg
		next.DefaultProvider, next.DefaultModel = candidate.provider, candidate.model
		fallback, fallbackErr := initializeProvider(opts, next, authStore, authService)
		if fallbackErr != nil {
			continue
		}
		*cfg = next
		return fallback, fmt.Sprintf("saved provider %q cannot be used (%v); using %q for this run; choose another with /model", saved, err, candidate.provider), nil
	}
	return result, "", err
}

// supportedThinking returns the strongest effort the model accepts that does not
// exceed the saved one.
func supportedThinking(model protocol.Model, saved protocol.ThinkingLevel) protocol.ThinkingLevel {
	known := protocol.KnownThinkingLevels()
	for i := slices.Index(known, saved); i > 0; i-- {
		if model.SupportsThinkingLevel(known[i]) {
			return known[i]
		}
	}
	return protocol.ThinkingOff
}

// checkSubagentSelections verifies the configured child providers and models. A
// saved one that stopped working is dropped, so children use the parent's.
func checkSubagentSelections(ctx context.Context, opts Options, cfg *config.Config, selection *liveRuntimeSelection, providerID string) ([]string, error) {
	explicit := opts.SubagentProvider != "" || opts.SubagentModel != ""
	if err := selection.preloadCatalogs(ctx, requiredSubagentProviders(cfg.Subagents, providerID)); err != nil && explicit {
		return nil, fmt.Errorf("app: discover configured subagent providers: %w", err)
	}
	var warnings []string
	usable := func(label, provider, model string) (bool, error) {
		if provider == "" && model == "" {
			return true, nil
		}
		if provider == "" {
			provider = providerID
		}
		_, _, err := selection.childSelection(ctx, provider, model)
		if err == nil {
			return true, nil
		}
		if explicit {
			return false, fmt.Errorf("app: %s references unavailable selection %s/%s: %w", label, provider, model, err)
		}
		warnings = append(warnings, fmt.Sprintf("%s references unavailable selection %s/%s (%v); using the parent's model", label, provider, model, err))
		return false, nil
	}
	ok, err := usable("subagent defaults", cfg.Subagents.DefaultProvider, cfg.Subagents.DefaultModel)
	if err != nil {
		return nil, err
	}
	if !ok {
		cfg.Subagents.DefaultProvider, cfg.Subagents.DefaultModel = "", ""
	}
	roles := maps.Clone(cfg.Subagents.Roles)
	for _, name := range slices.Sorted(maps.Keys(roles)) {
		role := roles[name]
		provider := role.Provider
		if provider == "" {
			provider = cfg.Subagents.DefaultProvider
		}
		ok, err := usable(fmt.Sprintf("subagent role %q", name), provider, role.Model)
		if err != nil {
			return nil, err
		}
		if !ok {
			role.Provider, role.Model = "", ""
			roles[name] = role
		}
	}
	cfg.Subagents.Roles = roles
	return warnings, nil
}
