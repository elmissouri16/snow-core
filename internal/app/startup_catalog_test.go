package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elmissouri16/snow-core/internal/auth"
	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestStartupUsesRecentSavedCatalogWithoutWaiting(t *testing.T) {
	for _, providerID := range []string{"opencode-go", "chatgpt"} {
		t.Run(providerID, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("SNOW_HOME", home)
			release := make(chan struct{})
			models := []string{"old-model"}
			blocked := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if blocked {
					select {
					case <-release:
					case <-r.Context().Done():
						return
					}
				}
				var records []map[string]string
				for _, id := range models {
					records = append(records, map[string]string{"id": id, "slug": id, "visibility": "list"})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": records, "models": records})
			}))
			defer server.Close()
			cfg := config.Default()
			cfg.DefaultProvider = providerID
			cfg.DefaultModel = "old-model"
			cfg.Thinking = "off"
			configPath := filepath.Join(home, "config.json")
			if err := config.Save(configPath, cfg); err != nil {
				t.Fatal(err)
			}
			authPath := filepath.Join(home, "auth.json")
			store, err := auth.NewFileStore(authPath)
			if err != nil {
				t.Fatal(err)
			}
			credential := auth.Credential{Provider: providerID, Type: auth.CredentialAPIKey, Key: "test-key"}
			if providerID == "chatgpt" {
				credential = auth.Credential{Provider: providerID, Type: auth.CredentialOAuth, Access: "test-token", AccountID: "workspace"}
			}
			if err := store.Put(providerID, credential); err != nil {
				t.Fatal(err)
			}
			start := func(model string) *App {
				t.Helper()
				a, err := New(t.Context(), Options{CWD: home, ConfigPath: configPath, AuthPath: authPath, Model: model,
					BaseURL: server.URL, NoSession: true, Permission: "deny", NoPlugins: true, NoMCP: true, NoSkills: true})
				if err != nil {
					t.Fatal(err)
				}
				return a
			}
			stop := func(a *App) {
				t.Helper()
				if err := a.Close(); err != nil {
					t.Fatal(err)
				}
			}
			stop(start("")) // saves the catalog

			// An unanswered refresh delays neither startup nor shutdown.
			ageSavedCatalog(t, home, time.Hour)
			models, blocked = []string{"old-model", "new-model"}, true
			a := start("")
			if _, active, catalog := a.ActiveModelsSnapshot(); active.ID != "old-model" || len(catalog) != 1 {
				t.Fatalf("startup selection = %q, catalog = %+v", active.ID, catalog)
			}
			stop(a)

			// Lookups wait for the running refresh instead of using the old list.
			a = start("")
			time.AfterFunc(20*time.Millisecond, func() { close(release) })
			if _, err := a.ResolveProviderModel(t.Context(), providerID, "new-model"); err != nil {
				t.Fatal(err)
			}
			stop(a)

			// Old evidence never rejects a newer model, and expires itself.
			blocked = false
			models = append(models, "newest-model")
			ageSavedCatalog(t, home, time.Hour)
			a = start("newest-model")
			if a.Model.ID != "newest-model" || len(a.Models) != 3 {
				t.Fatalf("new model selection = %q, catalog = %+v", a.Model.ID, a.Models)
			}
			stop(a)
			models = models[:1]
			ageSavedCatalog(t, home, provider.SavedCatalogMaxAge+time.Hour)
			a = start("")
			if len(a.Models) != 1 {
				t.Fatalf("startup used an outdated catalog: %+v", a.Models)
			}
			stop(a)
		})
	}
}

func TestActiveModelsSnapshotIsDeepCopy(t *testing.T) {
	summarySupported := true
	a := &App{runtimeSelection: &liveRuntimeSelection{provider: "fake", catalogs: map[string][]protocol.Model{"fake": {{
		ID: "fake-1", Upgrade: &protocol.ModelUpgrade{Model: "fake-2"}, SupportsReasoningSummary: &summarySupported,
	}}}}}
	_, _, models := a.ActiveModelsSnapshot()
	models[0].ID = "changed"
	models[0].Upgrade.Model = "changed-upgrade"
	*models[0].SupportsReasoningSummary = false
	if _, _, got := a.ActiveModelsSnapshot(); got[0].ID != "fake-1" || got[0].Upgrade.Model != "fake-2" || !*got[0].SupportsReasoningSummary {
		t.Fatalf("snapshot returned an aliased value: %+v", got[0])
	}
}

// ageSavedCatalog rewrites the fetch time of the only saved catalog.
func ageSavedCatalog(t *testing.T, home string, age time.Duration) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(home, "cache", "*", "*.json"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("saved catalogs = %v, err = %v", paths, err)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]json.RawMessage
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	fetched := time.Now().Add(-age)
	if saved["fetched_at"][0] == '"' {
		saved["fetched_at"] = json.RawMessage(fmt.Sprintf("%q", fetched.Format(time.RFC3339Nano)))
	} else {
		saved["fetched_at"] = json.RawMessage(fmt.Sprint(fetched.UnixMilli()))
	}
	if data, err = json.Marshal(saved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths[0], data, 0o600); err != nil {
		t.Fatal(err)
	}
}
