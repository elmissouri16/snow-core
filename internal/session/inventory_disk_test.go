package session

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// forgetInventory empties the in-memory cache, as a new process starts with it.
func forgetInventory() {
	sessionInventoryCache.mu.Lock()
	defer sessionInventoryCache.mu.Unlock()
	clear(sessionInventoryCache.entries)
	sessionInventoryCache.lru.Init()
	sessionInventoryCache.bytes = 0
}

func TestSavedInventoryServesOnlyUnchangedSessions(t *testing.T) {
	root, cwd := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, EncodeCWD(cwd))
	path := filepath.Join(dir, "one.db")
	saved := filepath.Join(dir, inventoryFileName)
	inventoryTestCreate(t, path, cwd, "one")
	inventoryTestList(t, root, cwd, 1)

	// Alter the saved row, so that a listing shows where its row came from.
	rename := func() {
		data, err := os.ReadFile(saved)
		if err != nil {
			t.Fatal(err)
		}
		altered := bytes.Replace(data, []byte(`"id":"one"`), []byte(`"id":"one","name":"saved"`), 1)
		if bytes.Equal(data, altered) {
			t.Fatalf("saved inventory does not hold the session: %s", data)
		}
		if err := os.WriteFile(saved, altered, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rename()
	forgetInventory()
	if rows := inventoryTestList(t, root, cwd, 1); rows[0].Name != "saved" || rows[0].Path != path {
		t.Fatalf("unchanged session was read again: %+v", rows[0])
	}

	store, err := OpenSQLiteStore(path, cwd, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(msg("later", "message", "more")); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	forgetInventory()
	if rows := inventoryTestList(t, root, cwd, 1); rows[0].Name != "" || rows[0].Messages != 2 {
		t.Fatalf("changed session kept its saved row: %+v", rows[0])
	}

	if err := os.WriteFile(saved, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	forgetInventory()
	inventoryTestList(t, root, cwd, 1)
	rename() // the damaged file was replaced

	if _, err := NewFileIndex(root).DeleteWithIDs(cwd, path, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("project directory outlived its last session: %v", err)
	}
}
