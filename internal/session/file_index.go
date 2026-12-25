package session

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// DeleteWithIDs binds confirmation to expectedID, exclusively leases the root
// and every child database, stages the complete deletion set in a uniquely
// created quarantine directory, and revalidates the quarantined root before
// irreversible cleanup.
func (f *FileIndex) DeleteWithIDs(cwd, path, expectedID string) ([]string, error) {
	if strings.TrimSpace(expectedID) == "" {
		return nil, ErrNotFound
	}
	infos, err := f.List(cwd)
	if err != nil {
		return nil, err
	}
	requested, err := filepath.Abs(path)
	if err != nil {
		return nil, ErrNotFound
	}
	target := ""
	for _, info := range infos {
		listed, listedErr := filepath.Abs(info.Path)
		if listedErr == nil && filepath.Clean(requested) == filepath.Clean(listed) && info.ID == expectedID {
			target = listed
			break
		}
	}
	if target == "" {
		return nil, ErrNotFound
	}
	rootPath, err := filepath.Abs(f.Root)
	if err != nil {
		return nil, fmt.Errorf("session: resolve sessions root: %w", err)
	}
	rel, err := filepath.Rel(rootPath, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !strings.HasSuffix(rel, ".db") {
		return nil, ErrNotFound
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, fmt.Errorf("session: open sessions root: %w", err)
	}
	defer root.Close()

	var leases []*os.File
	databaseInfos := make(map[string]os.FileInfo)
	closeLeases := func() {
		for i := len(leases) - 1; i >= 0; i-- {
			unlockSessionFile(leases[i])
			_ = leases[i].Close()
		}
	}
	defer closeLeases()
	lockDatabase := func(database string) error {
		info, err := root.Lstat(database)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !singleLink(info) {
			return errors.New("session: database must be a regular, non-aliased file")
		}
		lease, err := root.OpenFile(database+".lock", os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return err
		}
		if err := tryLockSessionExclusive(lease); err != nil {
			_ = lease.Close()
			return err
		}
		leases = append(leases, lease)
		databaseInfos[database] = info
		return nil
	}
	if err := lockDatabase(rel); err != nil {
		if errors.Is(err, errSessionInUse) {
			return nil, err
		}
		return nil, fmt.Errorf("session: lock root deletion lease: %w", err)
	}
	recordedChildPaths, err := subagentChildSessionPaths(target)
	if err != nil {
		return nil, fmt.Errorf("session: list owned child histories: %w", err)
	}

	ownedIDs := []string{expectedID}
	agentsRel := rel + ".agents"
	if agentsInfo, err := root.Lstat(agentsRel); err == nil && agentsInfo.IsDir() {
		var childPaths []string
		walkErr := fs.WalkDir(root.FS(), agentsRel, func(childPath string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !strings.HasSuffix(childPath, ".db") {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || !singleLink(info) {
				return errors.New("session: child database must be a regular, non-aliased file")
			}
			childPaths = append(childPaths, childPath)
			return nil
		})
		if walkErr != nil {
			return nil, fmt.Errorf("session: inspect child histories: %w", walkErr)
		}
		slices.Sort(childPaths)
		for _, childPath := range childPaths {
			if err := lockDatabase(childPath); err != nil {
				if errors.Is(err, errSessionInUse) {
					return nil, err
				}
				return nil, fmt.Errorf("session: lock child deletion lease: %w", err)
			}
			childInfo, err := root.Stat(childPath)
			if err != nil {
				return nil, err
			}
			absoluteChild := filepath.Clean(filepath.Join(rootPath, childPath))
			child, include, inspectErr := inspectSQLiteSession(absoluteChild, cwd, childInfo.ModTime().UnixMilli())
			if inspectErr == nil && include && recordedChildPaths[absoluteChild] {
				ownedIDs = append(ownedIDs, child.ID)
			}
		}
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	parent := filepath.Dir(rel)
	var quarantine string
	for range 16 {
		candidate := filepath.Join(parent, ".delete-"+randomSuffix())
		if err := root.Mkdir(candidate, 0o700); err == nil {
			quarantine = candidate
			break
		} else if !os.IsExist(err) {
			return nil, fmt.Errorf("session: create deletion quarantine: %w", err)
		}
	}
	if quarantine == "" {
		return nil, errors.New("session: could not allocate deletion quarantine")
	}
	removeQuarantine := true
	defer func() {
		if removeQuarantine {
			_ = root.RemoveAll(quarantine)
		}
	}()
	type stagedPath struct{ source, target string }
	staged := make([]stagedPath, 0, 5)
	rollback := func() error {
		var rollbackErrs []error
		for i := len(staged) - 1; i >= 0; i-- {
			if _, err := root.Lstat(staged[i].source); err == nil {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("restore destination already exists: %s", staged[i].source))
				continue
			} else if !os.IsNotExist(err) {
				rollbackErrs = append(rollbackErrs, err)
				continue
			}
			if err := root.Rename(staged[i].target, staged[i].source); err != nil && !os.IsNotExist(err) {
				rollbackErrs = append(rollbackErrs, err)
			}
		}
		return errors.Join(rollbackErrs...)
	}
	failAndRollback := func(failure error) error {
		rollbackErr := rollback()
		if rollbackErr != nil {
			// A failed restore leaves the only safe copy in quarantine.
			removeQuarantine = false
		}
		return errors.Join(failure, rollbackErr)
	}
	stage := func(source, name string) error {
		if _, err := root.Lstat(source); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		destination := filepath.Join(quarantine, name)
		if err := root.Rename(source, destination); err != nil {
			return err
		}
		staged = append(staged, stagedPath{source: source, target: destination})
		return nil
	}
	for _, item := range []struct{ source, name string }{
		{rel + "-wal", "session.db-wal"}, {rel + "-shm", "session.db-shm"},
		{rel + "-journal", "session.db-journal"}, {agentsRel, "agents"}, {rel, "session.db"},
	} {
		if err := stage(item.source, item.name); err != nil {
			return nil, failAndRollback(fmt.Errorf("session: quarantine deletion set: %w", err))
		}
	}
	quarantinedRel := filepath.Join(quarantine, "session.db")
	quarantinedInfo, err := root.Lstat(quarantinedRel)
	if err != nil || !quarantinedInfo.Mode().IsRegular() || !singleLink(quarantinedInfo) || !os.SameFile(databaseInfos[rel], quarantinedInfo) {
		if err == nil {
			err = errors.New("session root identity changed while staging")
		}
		return nil, failAndRollback(fmt.Errorf("session: inspect quarantined database: %w", err))
	}
	for childPath, originalInfo := range databaseInfos {
		if childPath == rel {
			continue
		}
		childRel, relErr := filepath.Rel(agentsRel, childPath)
		stagedChild := filepath.Join(quarantine, "agents", childRel)
		stagedInfo, statErr := root.Lstat(stagedChild)
		if relErr != nil || statErr != nil || !stagedInfo.Mode().IsRegular() || !singleLink(stagedInfo) || !os.SameFile(originalInfo, stagedInfo) {
			if statErr == nil {
				statErr = errors.New("session child identity changed while staging")
			}
			return nil, failAndRollback(fmt.Errorf("session: inspect quarantined child database: %w", statErr))
		}
	}
	quarantinedPath := filepath.Join(rootPath, quarantinedRel)
	info, include, err := inspectSQLiteSession(quarantinedPath, cwd, quarantinedInfo.ModTime().UnixMilli())
	if err != nil || !include || info.ID != expectedID {
		if err == nil {
			err = errors.New("session identity changed before deletion")
		}
		return nil, failAndRollback(fmt.Errorf("session: validate quarantined database: %w", err))
	}
	if err := root.RemoveAll(quarantine); err != nil {
		removeQuarantine = false
		return ownedIDs, fmt.Errorf("session: remove deletion quarantine: %w", err)
	}
	removeQuarantine = false
	// The saved inventory still names the deleted session.
	_ = root.Remove(filepath.Join(parent, inventoryFileName))
	if err := root.Remove(rel + ".lock"); err != nil && !os.IsNotExist(err) {
		return ownedIDs, fmt.Errorf("session: remove lifetime lease: %w", err)
	}
	_ = root.Remove(parent)
	return ownedIDs, nil
}

func normalizeSessionPath(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return filepath.Clean(absolute)
}

func isExcludedSessionPath(path, excludedPath string) bool {
	return excludedPath != "" && normalizeSessionPath(path) == excludedPath
}

// queryFileCacheKey returns a cheap identity for the prior-session corpus.
// Unlike List it never opens SQLite databases, so unchanged search-cache hits
// pay only directory walking and file metadata checks. WAL and journal files
// are included for historical sessions, while writes to the actively excluded
// session cannot invalidate results that never include it.
func (f *FileIndex) queryFileCacheKey(cwd, excludedPath string) (string, error) {
	excludedPath = normalizeSessionPath(excludedPath)
	dirNames := []string{EncodeCWD(cwd), legacyEncodeCWD(cwd)}
	seenDirs := make(map[string]bool, len(dirNames))
	var identities []string
	for _, dirName := range dirNames {
		dir := filepath.Join(f.Root, dirName)
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if info.IsDir() {
				if strings.HasSuffix(path, ".db.agents") {
					return filepath.SkipDir
				}
				return nil
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			base := path
			switch {
			case strings.HasSuffix(path, ".db"):
			case strings.HasSuffix(path, ".db-wal"):
				base = strings.TrimSuffix(path, "-wal")
			case strings.HasSuffix(path, ".db-journal"):
				base = strings.TrimSuffix(path, "-journal")
			default:
				return nil
			}
			if strings.Contains(base, ".db.agents"+string(filepath.Separator)) || isExcludedSessionPath(base, excludedPath) {
				return nil
			}
			identities = append(identities, fmt.Sprintf("%s\x00%d\x00%d\x00%t", path, info.Size(), info.ModTime().UnixNano(), singleLink(info)))
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	slices.Sort(identities)
	h := sha256.New()
	for _, identity := range identities {
		_, _ = h.Write([]byte(identity))
		_, _ = h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (f *FileIndex) findByID(cwd, id string) (SessionInfo, error) {
	if strings.TrimSpace(id) == "" {
		return SessionInfo{}, ErrNotFound
	}
	dirNames := []string{EncodeCWD(cwd), legacyEncodeCWD(cwd)}
	seenDirs := make(map[string]bool, len(dirNames))
	var found SessionInfo
	stop := errors.New("session: found query target")
	for _, dirName := range dirNames {
		dir := filepath.Join(f.Root, dirName)
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if info.IsDir() {
				if strings.HasSuffix(path, ".db.agents") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".db") || !info.Mode().IsRegular() || !singleLink(info) {
				return nil
			}
			candidate, include, inspectErr := inspectSQLiteSession(path, cwd, info.ModTime().UnixMilli())
			if inspectErr == nil && include && candidate.ID == id {
				found = candidate
				return stop
			}
			return nil
		})
		if errors.Is(err, stop) {
			return found, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return SessionInfo{}, err
		}
	}
	return SessionInfo{}, ErrNotFound
}

func (f *FileIndex) listRecentForQuery(cwd string, limit int, excludedPath string) ([]SessionInfo, error) {
	if limit < 1 {
		return nil, nil
	}
	excludedPath = normalizeSessionPath(excludedPath)
	type candidate struct {
		path      string
		info      os.FileInfo
		updatedAt int64
	}
	dirNames := []string{EncodeCWD(cwd), legacyEncodeCWD(cwd)}
	seenDirs := make(map[string]bool, len(dirNames))
	byPath := make(map[string]*candidate)
	sidecarUpdated := make(map[string]int64)
	var candidates []candidate
	for _, dirName := range dirNames {
		dir := filepath.Join(f.Root, dirName)
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if info.IsDir() {
				if strings.HasSuffix(path, ".db.agents") {
					return filepath.SkipDir
				}
				return nil
			}
			if !info.Mode().IsRegular() || !singleLink(info) {
				return nil
			}
			updatedAt := info.ModTime().UnixMilli()
			switch {
			case strings.HasSuffix(path, ".db"):
				if isExcludedSessionPath(path, excludedPath) {
					return nil
				}
				entry := &candidate{path: path, info: info, updatedAt: max(updatedAt, sidecarUpdated[path])}
				byPath[path] = entry
			case strings.HasSuffix(path, ".db-wal"):
				base := strings.TrimSuffix(path, "-wal")
				if isExcludedSessionPath(base, excludedPath) {
					return nil
				}
				sidecarUpdated[base] = max(sidecarUpdated[base], updatedAt)
				if entry := byPath[base]; entry != nil {
					entry.updatedAt = max(entry.updatedAt, updatedAt)
				}
			case strings.HasSuffix(path, ".db-journal"):
				base := strings.TrimSuffix(path, "-journal")
				if isExcludedSessionPath(base, excludedPath) {
					return nil
				}
				sidecarUpdated[base] = max(sidecarUpdated[base], updatedAt)
				if entry := byPath[base]; entry != nil {
					entry.updatedAt = max(entry.updatedAt, updatedAt)
				}
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	for _, entry := range byPath {
		candidates = append(candidates, *entry)
	}
	slices.SortFunc(candidates, func(a, b candidate) int {
		return cmp.Compare(b.updatedAt, a.updatedAt)
	})
	out := make([]SessionInfo, 0, min(limit, len(candidates)))
	for _, candidate := range candidates {
		info, include, err := inspectSQLiteSession(candidate.path, cwd, candidate.updatedAt)
		if err != nil || !include {
			continue
		}
		out = append(out, info)
		if len(out) == limit {
			break
		}
	}
	slices.SortFunc(out, func(a, b SessionInfo) int { return cmp.Compare(b.UpdatedAt, a.UpdatedAt) })
	return out, nil
}

const maxListWorkers = 8

// List implements Index. Returns sessions sorted by most recently updated.
// It searches the collision-resistant directory and the legacy flattened
// directory, filtering the latter by its stored CWD so colliding projects can
// never see each other's sessions.
func (f *FileIndex) List(cwd string) ([]SessionInfo, error) {
	dirNames := []string{EncodeCWD(cwd), legacyEncodeCWD(cwd)}
	seenDirs := make(map[string]bool, len(dirNames))
	seenPaths := make(map[string]bool)
	type database struct {
		path      string
		updatedAt int64
	}
	var databases []database
	type directory struct {
		path  string
		saved []byte
		files []string
	}
	var directories []directory
	for _, dirName := range dirNames {
		dir := filepath.Join(f.Root, dirName)
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		listed := directory{path: dir, saved: loadInventory(dir, cwd)}
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if info.IsDir() {
				if strings.HasSuffix(path, ".db.agents") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".db") || seenPaths[path] || !info.Mode().IsRegular() || !singleLink(info) {
				return nil
			}
			databases = append(databases, database{path: path, updatedAt: info.ModTime().UnixMilli()})
			seenPaths[path] = true
			listed.files = append(listed.files, path)
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		directories = append(directories, listed)
	}
	// Listing is read-only discovery. Reuse unchanged successful inspections;
	// misses use a query-only connection without schema migration. Most of the
	// time goes to waiting for storage, so inspect several databases at once.
	found := make([]*SessionInfo, len(databases))
	var next atomic.Int64
	var workers sync.WaitGroup
	for range min(maxListWorkers, len(databases)) {
		workers.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(databases); i = int(next.Add(1)) - 1 {
				info, include, err := inspectInventorySession(databases[i].path, cwd, databases[i].updatedAt)
				if err == nil && include { // skip corrupt, partial, foreign, and root-only files
					found[i] = &info
				}
			}
		})
	}
	workers.Wait()
	for _, dir := range directories {
		saveInventory(dir.path, cwd, dir.files, dir.saved)
	}
	var out []SessionInfo
	for _, info := range found {
		if info != nil {
			out = append(out, *info)
		}
	}
	slices.SortFunc(out, func(a, b SessionInfo) int { return cmp.Compare(b.UpdatedAt, a.UpdatedAt) })
	return out, nil
}

// ListPage returns sessions of every project, most recently updated first. It
// opens only the databases of the requested page, because a history can hold
// thousands. offset counts database files; next is the offset of the following
// page, or zero at the end.
func (f *FileIndex) ListPage(offset, limit int) (infos []SessionInfo, next int, err error) {
	databases, err := f.databases()
	if err != nil {
		return nil, 0, err
	}
	for i := max(offset, 0); i < len(databases); i++ {
		if len(infos) == limit {
			return infos, i, nil
		}
		_, cwd := storedSessionIdentity(databases[i].path)
		if info, ok := databases[i].inspect(cwd); ok {
			infos = append(infos, info)
		}
	}
	return infos, 0, nil
}

// Find returns the listed session with this ID from any project.
func (f *FileIndex) Find(ctx context.Context, id string) (SessionInfo, error) {
	databases, err := f.databases()
	if err != nil {
		return SessionInfo{}, err
	}
	for _, database := range databases {
		if err := ctx.Err(); err != nil {
			return SessionInfo{}, err
		}
		stored, cwd := storedSessionIdentity(database.path)
		if stored != id || id == "" {
			continue
		}
		if info, ok := database.inspect(cwd); ok {
			return info, nil
		}
	}
	return SessionInfo{}, ErrNotFound
}

// sessionDatabase is one database file below the sessions root.
type sessionDatabase struct {
	dir, path string
	updatedAt int64
}

// inspect reads a session, which List finds only in its project's directory.
func (d sessionDatabase) inspect(cwd string) (SessionInfo, bool) {
	if cwd == "" || d.dir != EncodeCWD(cwd) && d.dir != legacyEncodeCWD(cwd) {
		return SessionInfo{}, false
	}
	info, include, err := inspectInventorySession(d.path, cwd, d.updatedAt)
	return info, include && err == nil
}

// databases finds the session files of every project, newest first.
func (f *FileIndex) databases() ([]sessionDatabase, error) {
	dirs, err := os.ReadDir(f.Root)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var out []sessionDatabase
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(f.Root, dir.Name()))
		if err != nil {
			continue
		}
		for _, file := range files {
			if !strings.HasSuffix(file.Name(), ".db") {
				continue
			}
			info, err := file.Info()
			if err != nil || !info.Mode().IsRegular() || !singleLink(info) {
				continue
			}
			out = append(out, sessionDatabase{dir.Name(), filepath.Join(f.Root, dir.Name(), file.Name()), info.ModTime().UnixMilli()})
		}
	}
	slices.SortFunc(out, func(a, b sessionDatabase) int {
		return cmp.Or(cmp.Compare(b.updatedAt, a.updatedAt), cmp.Compare(a.path, b.path))
	})
	return out, nil
}

// EncodeCWD returns a fixed-size, collision-resistant directory name for an
// absolute project path. The v2 prefix distinguishes it from legacy slugs.
func EncodeCWD(cwd string) string {
	cleaned := normalizeCWD(cwd)
	sum := sha256.Sum256([]byte(cleaned))
	return fmt.Sprintf("cwd-v2-%x", sum[:])
}

func legacyEncodeCWD(cwd string) string {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		abs = cwd
	}
	cleaned := filepath.Clean(abs)
	if cleaned == "." || cleaned == "" {
		cleaned, _ = os.Getwd()
	}
	return legacyEncodeCleanedCWD(cleaned)
}

// legacyEncodeCleanedCWD intentionally reproduces the original encoder byte
// for byte. In particular it removes only one leading hyphen and preserves
// trailing hyphens.
func legacyEncodeCleanedCWD(cleaned string) string {
	if cleaned == "/" {
		return "root"
	}
	enc := strings.ReplaceAll(cleaned, "/", "-")
	enc = strings.ReplaceAll(enc, ":", "-")
	enc = strings.TrimPrefix(enc, "-")
	if enc == "" {
		enc = "root"
	}
	return enc
}

func normalizeCWD(cwd string) string {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		abs = cwd
	}
	cleaned := filepath.Clean(abs)
	if cleaned == "." || cleaned == "" {
		if current, getwdErr := os.Getwd(); getwdErr == nil {
			cleaned = filepath.Clean(current)
		}
	}
	return cleaned
}

func sameCWD(left, right string) bool {
	return normalizeCWD(left) == normalizeCWD(right)
}
