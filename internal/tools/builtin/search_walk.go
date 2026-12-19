package builtin

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// searchFile names one regular file found by a walk. Opening it goes through
// the pinned root, so a later path swap cannot escape it.
type searchFile struct {
	path    string // absolute, for matching and ignore rules
	display string // path shown in results
	root    *os.Root
	name    string
}

func (f searchFile) open() (*os.File, error) {
	file, _, err := openRootedRegular(f.root, f.name)
	return file, err
}

// walkSearchFiles visits regular, non-symlink files below root in name order
// while applying hard exclusions and one invocation-scoped hierarchical ignore
// matcher. Every enumeration is relative to the pinned os.Root; ambient WalkDir
// would reintroduce an ancestor-swap race before the per-file confinement
// check. Files are not opened: types and ignore files come from the listing.
func walkSearchFiles(ctx context.Context, root string, guard *PathGuard, opts searchWalkOptions, visit func(searchFile) error) error {
	rooted, err := guard.rooted(root)
	if err != nil {
		return err
	}
	opened, info, err := openRooted(rooted.root, rooted.name)
	if err != nil {
		return err
	}
	_ = opened.Close()
	if !info.Mode().IsRegular() && !info.IsDir() {
		return fmt.Errorf("%q is not a file or directory", root)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if hardSearchExcluded(root, opts.PolicyRoot) {
		return nil
	}
	matcher := newSearchIgnoreMatcher(root, opts, guard)
	if info.Mode().IsRegular() {
		if matcher.ignore(root, false) {
			return nil
		}
		return visit(searchFile{path: root, root: rooted.root, name: rooted.name})
	}
	var walk func(string, string) error
	walk = func(absDir, rootedName string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir, dirInfo, err := openRooted(rooted.root, rootedName)
		if err != nil || !dirInfo.IsDir() {
			if dir != nil {
				_ = dir.Close()
			}
			return nil
		}
		entries, err := dir.ReadDir(maxSearchDirectoryEntries + 1)
		_ = dir.Close()
		if err != nil && err != io.EOF {
			return nil
		}
		if len(entries) > maxSearchDirectoryEntries {
			return fmt.Errorf("directory %q exceeds %d entry search limit", absDir, maxSearchDirectoryEntries)
		}
		matcher.noteListing(absDir, entries)
		slices.SortFunc(entries, func(a, b os.DirEntry) int { return cmp.Compare(a.Name(), b.Name()) })
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := entry.Name()
			childAbs := filepath.Join(absDir, name)
			childRooted := filepath.Join(rootedName, name)
			switch {
			case entry.IsDir():
				if strings.EqualFold(name, ".git") || matcher.ignore(childAbs, true) {
					continue
				}
				if err := walk(childAbs, childRooted); err != nil {
					return err
				}
			case entry.Type().IsRegular():
				if matcher.ignore(childAbs, false) {
					continue
				}
				if err := visit(searchFile{path: childAbs, root: rooted.root, name: childRooted}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(root, rooted.name)
}
