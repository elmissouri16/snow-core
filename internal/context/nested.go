package context

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxNestedBytes bounds one directory's instruction file.
const maxNestedBytes = 16 * 1024

// Nested returns the instruction files of the directories below cwd that hold
// path, outermost first. Files at cwd and above are already in the system
// prompt. Reads stay inside cwd, so a symlinked directory cannot leave it.
func (l *Loader) Nested(cwd, path string) []ProjectFileContent {
	if cwd == "" || path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	rel, err := filepath.Rel(cwd, filepath.Dir(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil
	}
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return nil
	}
	defer root.Close()
	var found []ProjectFileContent
	for dir := rel; dir != "."; dir = filepath.Dir(dir) {
		for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
			file := filepath.Join(dir, name)
			info, err := root.Lstat(file)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			handle, err := root.Open(file)
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(handle, maxNestedBytes))
			handle.Close()
			if err == nil && len(data) > 0 {
				found = append(found, ProjectFileContent{Path: filepath.ToSlash(file), Content: strings.ToValidUTF8(string(data), "")})
				break
			}
		}
	}
	slices.Reverse(found)
	return found
}

// ProjectFileContent is one loaded instruction file, with a path relative to cwd.
type ProjectFileContent struct {
	Path    string
	Content string
}
