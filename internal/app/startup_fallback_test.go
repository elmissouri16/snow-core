package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// A saved provider or effort that stopped working warns instead of blocking
// startup; the same value asked for on this run still fails.
func TestStartupFallsBackFromUnusableSavedSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SNOW_HOME", home)
	configPath := filepath.Join(home, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"default_provider":"opencode-zen","default_model":"gone","thinking":"high","subagents":{"enabled":true,"roles":{"general":{"model":"missing-model","provider":"fake"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	options := Options{NoSession: true, Permission: "deny", CWD: t.TempDir(), ConfigPath: configPath, NoMCP: true, NoPlugins: true, NoSkills: true}
	a, err := New(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var warnings []string
	for _, diagnostic := range a.Diagnostics {
		warnings = append(warnings, diagnostic.Message)
	}
	if !strings.Contains(strings.Join(warnings, "\n"), `saved provider "opencode-zen" cannot be used`) {
		t.Fatalf("warnings = %v", warnings)
	}
	explicit := options
	explicit.Provider = "opencode-zen"
	if other, err := New(context.Background(), explicit); err == nil {
		other.Close()
		t.Fatal("an explicitly requested disabled provider started")
	}

	// The fake model takes no effort, so the saved "high" is lowered.
	options.Provider, options.Model = "fake", "fake-1"
	b, err := New(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if got := b.Agent.Thinking(); !b.Agent.Model().SupportsThinkingLevel(got) || got == protocol.ThinkingHigh && !b.Agent.Model().SupportsThinking {
		t.Fatalf("thinking = %q", got)
	}
}
