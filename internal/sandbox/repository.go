package sandbox

import (
	"os"
	"path/filepath"
	"strings"
)

// repository locates Git metadata for a project. worktree is set only for a
// linked worktree whose metadata names the project back.
type repository struct {
	dir      string
	worktree string
}

// findRepository looks for .git in root and its parents, as Git does. Metadata
// it cannot verify is left out, so it stays read-only unless inside root.
func findRepository(root string) repository {
	for dir := root; ; dir = filepath.Dir(dir) {
		dotGit := filepath.Join(dir, ".git")
		info, err := os.Stat(dotGit)
		switch {
		case err != nil:
			if dir == filepath.Dir(dir) {
				return repository{}
			}
		case info.IsDir():
			return repository{dir: canonical(dotGit)}
		default:
			return linkedWorktree(dotGit)
		}
	}
}

func linkedWorktree(dotGit string) repository {
	target, ok := strings.CutPrefix(readLine(dotGit), "gitdir: ")
	if !ok {
		return repository{}
	}
	worktree := canonical(from(filepath.Dir(dotGit), target))
	worktrees := filepath.Dir(worktree)
	dir := filepath.Dir(worktrees)
	if filepath.Base(worktrees) != "worktrees" ||
		canonical(from(worktree, readLine(filepath.Join(worktree, "gitdir")))) != canonical(dotGit) ||
		canonical(from(worktree, readLine(filepath.Join(worktree, "commondir")))) != dir {
		return repository{}
	}
	return repository{dir: dir, worktree: worktree}
}

func from(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}

func readLine(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return ""
	}
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}
