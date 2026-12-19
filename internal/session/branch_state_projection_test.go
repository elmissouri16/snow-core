package session

import (
	"path/filepath"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// The projection only rules messages out. Without a current one, the stored
// message still decides.
func TestBranchStateEntriesWithoutCurrentProjection(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "s.db"), t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, message := range []protocol.Message{
		protocol.NewUserMessage("user", "", "mentions activate_skill"),
		protocol.NewToolResultMessage("wanted", "user", "call-1", "activate_skill", []protocol.ContentBlock{protocol.NewTextBlock("ok")}, false),
		protocol.NewToolResultMessage("other", "wanted", "activate_skill", "read", []protocol.ContentBlock{protocol.NewTextBlock("activate_skill")}, false),
	} {
		if err := store.Append(Entry{Type: EntryMessage, ID: message.ID, ParentID: message.ParentID, Message: &message}); err != nil {
			t.Fatal(err)
		}
	}
	for _, change := range []string{
		`SELECT 1`,
		`UPDATE entry_hydration_projection SET projection_version = 0, projection = x'00'`,
		`DELETE FROM entry_hydration_projection`,
	} {
		if _, err := store.db.Exec(change); err != nil {
			t.Fatal(err)
		}
		got, err := store.BranchStateEntries(nil, []string{"activate_skill"})
		if err != nil || len(got) != 1 || got[0].ID != "wanted" {
			t.Fatalf("after %q: entries = %+v, err = %v", change, got, err)
		}
	}
}
