package builtin

import (
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/internal/tools"
)

// maxBraceAlternatives bounds expansion of patterns such as {a,b}{c,d}.
const maxBraceAlternatives = 64

// compileSearchGlob compiles a model-supplied glob, which may use shell braces.
// Ignore files keep compileGlob: .gitignore has no brace syntax.
func compileSearchGlob(pattern string) (globMatcher, error) {
	expanded := expandBraces(pattern)
	if len(expanded) > maxBraceAlternatives {
		return globMatcher{}, fmt.Errorf("pattern expands to more than %d alternatives", maxBraceAlternatives)
	}
	first, err := compileGlob(expanded[0])
	if err != nil {
		return globMatcher{}, err
	}
	for _, value := range expanded[1:] {
		matcher, err := compileGlob(value)
		if err != nil {
			return globMatcher{}, err
		}
		first.alternates = append(first.alternates, matcher)
	}
	return first, nil
}

// expandBraces expands {a,b} groups, including nested ones. Braces without a
// comma, and unbalanced braces, stay literal. It stops just past the bound.
func expandBraces(pattern string) []string {
	depth, open := 0, -1
	var commas []int
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '{':
			if depth == 0 {
				open, commas = i, commas[:0]
			}
			depth++
		case ',':
			if depth == 1 {
				commas = append(commas, i)
			}
		case '}':
			if depth == 0 {
				continue
			}
			depth--
			if depth != 0 || len(commas) == 0 {
				continue
			}
			var out []string
			start := open + 1
			for _, end := range append(commas, i) {
				out = append(out, expandBraces(pattern[:open]+pattern[start:end]+pattern[i+1:])...)
				if len(out) > maxBraceAlternatives {
					return out
				}
				start = end + 1
			}
			return out
		}
	}
	return []string{pattern}
}

// searchResultPath names a result the way read and edit resolve it: relative to
// the working directory, or absolute outside it. rel is relative to the root.
func searchResultPath(root, path, rel string, host tools.ToolHost) string {
	if host == nil || host.CWD() == "" {
		return rel
	}
	cwd := host.CWD()
	if resolved, err := evalWithAncestors(cwd); err == nil {
		cwd = resolved
	}
	if !within(cwd, path) {
		return filepath.ToSlash(path)
	}
	out, err := filepath.Rel(cwd, path)
	if err != nil {
		return rel
	}
	return filepath.ToSlash(out)
}

// skippedDirsNote explains an empty result when top-level generated directories
// were left out of the search.
func skippedDirsNote(policyRoot string, policy config.EffectiveSearchPolicy, includeIgnored bool) string {
	if includeIgnored {
		return ""
	}
	var skipped []string
	for _, name := range policy.GeneratedDirs {
		if info, err := os.Lstat(filepath.Join(policyRoot, name)); err == nil && info.IsDir() {
			skipped = append(skipped, name+"/")
		}
	}
	if len(skipped) == 0 {
		return ""
	}
	slices.Sort(skipped)
	return fmt.Sprintf(" (not searched: %s; set include_ignored=true to include)", strings.Join(skipped, ", "))
}

// groupedGlobBytes is the size above which a listing names each directory once.
const groupedGlobBytes = 4 << 10

// listPaths renders sorted paths, one per line. A long listing puts each
// directory on its own line with its files indented below.
func listPaths(paths []string) string {
	plain := strings.Join(paths, "\n") + "\n"
	if len(plain) <= groupedGlobBytes {
		return plain
	}
	files := make(map[string][]string)
	var dirs []string
	for _, path := range paths {
		dir, name := pathpkg.Split(path)
		if _, ok := files[dir]; !ok {
			dirs = append(dirs, dir)
		}
		files[dir] = append(files[dir], name)
	}
	slices.Sort(dirs)
	var out strings.Builder
	out.WriteString("Indented files are inside the directory line above them.\n")
	for _, dir := range dirs {
		indent := ""
		if dir != "" {
			out.WriteString(dir + "\n")
			indent = "  "
		}
		for _, name := range files[dir] {
			out.WriteString(indent + name + "\n")
		}
	}
	if out.Len() >= len(plain) {
		return plain
	}
	return out.String()
}
