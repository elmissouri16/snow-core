package session

import (
	"path/filepath"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// Older Snow versions append entries without a projection, and restored history
// seeds the turn counts that later appends extend.
func TestSummaryQueriesWithoutProjectionsAndAfterHydration(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "s.db"), t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	add := func(id string, role protocol.Role, tokens int) {
		t.Helper()
		message := protocol.Message{ID: id, Role: role, Content: []protocol.ContentBlock{{Type: protocol.BlockText, Text: id}}}
		if tokens > 0 {
			message.Usage = &protocol.Usage{Input: tokens, Total: tokens}
		}
		if err := store.Append(Entry{Type: EntryMessage, ID: id, Message: &message}); err != nil {
			t.Fatal(err)
		}
	}
	add("u1", protocol.RoleUser, 0)
	add("a1", protocol.RoleAssistant, 10)
	add("a2", protocol.RoleAssistant, 5)
	if _, err := store.db.Exec(`DELETE FROM entry_hydration_projection WHERE entry_id='a1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE entry_hydration_projection SET projection_version=1, projection=x'00' WHERE entry_id='a2'`); err != nil {
		t.Fatal(err)
	}
	if usage, err := store.AggregateUsage(); err != nil || usage.Input != 15 {
		t.Fatalf("usage = %+v, %v; want 15 input tokens", usage, err)
	}

	if _, err := store.BranchHydration(); err != nil {
		t.Fatal(err)
	}
	add("u2", protocol.RoleUser, 0) // still before the first turn marker
	if err := store.Append(Entry{Type: EntryMeta, Key: MetaAgentTurn, Value: "user"}); err != nil {
		t.Fatal(err)
	}
	add("u3", protocol.RoleUser, 0)
	add("a3", protocol.RoleAssistant, 0)
	assertRunStats(t, store, AgentRunStats{Turns: 3, Steps: 3})
	store.runStatsCache = agentRunStatsCache{}
	assertRunStats(t, store, AgentRunStats{Turns: 3, Steps: 3})
}
