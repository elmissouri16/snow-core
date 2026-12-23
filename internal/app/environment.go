package app

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
)

// environmentFacts tells the model what it would otherwise have to discover or
// guess. The values are read once, so the system prompt stays stable for
// provider prompt caching.
func environmentFacts(cwd string, now time.Time) string {
	system := runtime.GOOS
	if system == "darwin" {
		system = "macOS (BSD command-line tools)"
	}
	lines := []string{
		"Working directory: " + cwd,
		"Operating system: " + system + ", " + runtime.GOARCH,
		"Shell commands run with POSIX sh.",
		"Date: " + now.Format("2006-01-02"),
	}
	repository, branch := gitFacts(cwd)
	switch {
	case !repository:
		lines = append(lines, "Git repository: no")
	case branch == "":
		lines = append(lines, "Git repository: yes")
	default:
		lines = append(lines, "Git repository: yes, on branch "+branch+" when this session started")
	}
	return strings.Join(lines, "\n")
}

// gitFacts reads HEAD directly: running git in an untrusted repository can
// execute programs its configuration names.
func gitFacts(dir string) (repository bool, branch string) {
	for range 64 {
		dot := filepath.Join(dir, ".git")
		if info, err := os.Lstat(dot); err == nil {
			gitDir := dot
			if !info.IsDir() {
				target, ok := strings.CutPrefix(firstLine(dot), "gitdir: ")
				if !ok {
					return true, ""
				}
				if !filepath.IsAbs(target) {
					target = filepath.Join(dir, target)
				}
				gitDir = target
			}
			name, ok := strings.CutPrefix(firstLine(filepath.Join(gitDir, "HEAD")), "ref: refs/heads/")
			if !ok || len(name) > 100 || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsGraphic(r) || unicode.IsSpace(r) }) >= 0 {
				return true, ""
			}
			return true, name
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return false, ""
}

// firstLine returns the start of a small regular file, or nothing.
func firstLine(path string) string {
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4096))
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line)
}
