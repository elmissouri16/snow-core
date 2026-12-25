package session

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// The in-memory cache ends with the process, so List also keeps what it read
// from each project directory in a file there. An entry is used only while its
// database files keep the identity, size, mode, and times recorded with it. The
// file is disposable: if anything is wrong with it, the databases are opened.
const (
	inventoryFileName = ".inventory.json"
	// Raise when inspectSQLiteSession derives a row differently.
	inventoryFileFormat = 1
)

type inventoryFile struct {
	Format   int
	CWD      string
	Sessions map[string]inventoryRecord // by database file name
}

type inventoryRecord struct {
	Fingerprint inventoryFingerprint
	Include     bool
	Session     SessionInfo
	Search      string
}

// loadInventory adds a directory's saved inspections to the in-memory cache. It
// returns what it read, so that saveInventory can tell whether to write.
func loadInventory(dir, cwd string) []byte {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	path := filepath.Join(dir, inventoryFileName)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !singleLink(info) || info.Size() > inventoryCacheMaxBytes {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var file inventoryFile
	cwd = normalizeCWD(cwd)
	if json.Unmarshal(data, &file) != nil || file.Format != inventoryFileFormat || file.CWD != cwd {
		return data
	}
	for name, record := range file.Sessions {
		if name != filepath.Base(name) {
			continue
		}
		record.Session.searchFingerprint = record.Search
		key := inventoryKey{path: filepath.Join(dir, name), cwd: cwd}
		sessionInventoryCache.seed(key, record.Fingerprint, record.Session, record.Include)
	}
	return data
}

// saveInventory replaces a directory's file with the current inspections of its
// databases. Listing works without it, so failures are ignored.
func saveInventory(dir, cwd string, databases []string, previous []byte) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	path := filepath.Join(dir, inventoryFileName)
	file := inventoryFile{Format: inventoryFileFormat, CWD: normalizeCWD(cwd), Sessions: make(map[string]inventoryRecord)}
	for _, database := range databases {
		name := filepath.Base(database)
		if record, ok := sessionInventoryCache.record(inventoryKey{path: filepath.Join(dir, name), cwd: file.CWD}); ok {
			file.Sessions[name] = record
		}
	}
	if len(file.Sessions) == 0 {
		if previous != nil {
			_ = os.Remove(path)
		}
		return
	}
	data, err := json.Marshal(file)
	if err != nil || len(data) > inventoryCacheMaxBytes || bytes.Equal(data, previous) {
		return
	}
	temp, err := os.CreateTemp(dir, inventoryFileName+".*") // mode 0600
	if err != nil {
		return
	}
	defer os.Remove(temp.Name()) // nothing is left to remove after the rename
	_, writeErr := temp.Write(data)
	if closeErr := temp.Close(); writeErr == nil && closeErr == nil {
		_ = os.Rename(temp.Name(), path)
	}
}

// seed adds a saved inspection unless this process already has its own.
func (c *inventoryCache) seed(key inventoryKey, fingerprint inventoryFingerprint, row SessionInfo, include bool) {
	c.mu.Lock()
	_, known := c.entries[key]
	c.mu.Unlock()
	if !known {
		c.put(key, fingerprint, row, include)
	}
}

func (c *inventoryCache) record(key inventoryKey) (inventoryRecord, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element := c.entries[key]
	if element == nil {
		return inventoryRecord{}, false
	}
	entry := element.Value.(inventoryEntry)
	return inventoryRecord{Fingerprint: entry.fingerprint, Include: entry.include, Session: entry.row, Search: entry.row.searchFingerprint}, true
}
