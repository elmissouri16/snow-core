package session

import (
	"fmt"
	"path/filepath"
	"testing"
)

// The index-only count must agree with walking the branch, whatever its shape.
func TestCountBranchMessages(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "s.db"), t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	add := func(id, parent string, kind EntryType) {
		t.Helper()
		if _, err := store.db.Exec(`INSERT INTO entries(id, parent_id, entry_type, summary, compacted_through, meta_key, meta_value) VALUES(?, ?, ?, '', '', '', '')`, id, parent, kind); err != nil {
			t.Fatal(err)
		}
	}
	check := func(tip string, want int, wantCapped bool) {
		t.Helper()
		got, capped, err := countBranchMessages(store.db, tip)
		if err != nil || got != want || capped != wantCapped {
			t.Errorf("from %q: %d messages, capped %v, err %v; want %d, %v", tip, got, capped, err, want, wantCapped)
		}
	}
	add("a", "root", EntryMessage)
	add("note", "a", EntryMeta)
	add("b", "note", EntryMessage)
	check("b", 2, false)
	check("a", 1, false) // rewound: later entries are not on the branch
	check("missing", 0, false)
	add("other", "a", EntryMessage)
	check("b", 2, false)
	check("other", 2, false)

	parent := "b"
	for i := range maxSessionQueryDepth {
		id := fmt.Sprintf("long-%d", i)
		add(id, parent, EntryMessage)
		parent = id
	}
	check(parent, maxSessionQueryDepth+1, true)
}
