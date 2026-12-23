package builtin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestRequiredLiterals(t *testing.T) {
	for pattern, want := range map[string][]string{
		"needle":               {"needle"},
		"foo|bar|foobaz":       {"foo", "bar"},
		`func \w+Tool\(`:       {"func "},
		`(abc)+x`:              {"abc"},
		`(?:abcd){2}`:          {"abcd"},
		`^import$`:             {"import"},
		"(?i)needle":           nil,
		"foo|.*":               nil,
		"(foo)?":               nil,
		"(foo)*":               nil,
		`[ab]`:                 nil,
		"\uFFFD":               nil,
		strings.Repeat("a", 3): {"aaa"},
	} {
		got := requiredLiterals(pattern)
		// Every reported literal set must cover what the expression accepts.
		if pattern == "foo|bar|foobaz" {
			for _, text := range []string{"foo", "bar", "foobaz"} {
				if !slices.ContainsFunc(got, func(literal string) bool { return strings.Contains(text, literal) }) {
					t.Errorf("%q: %q has none of %q", pattern, text, got)
				}
			}
			continue
		}
		if !slices.Equal(got, want) {
			t.Errorf("requiredLiterals(%q) = %q, want %q", pattern, got, want)
		}
	}
}

// Results must keep walk order and stop at exactly the same line as a serial
// search, however the workers are scheduled.
func TestGrepParallelKeepsOrderAndLimits(t *testing.T) {
	root := t.TempDir()
	var want []string
	for i := range 300 {
		name := fmt.Sprintf("d%02d/f%03d.txt", i/10, i)
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		// Earlier files are larger, so later ones finish first.
		body := "needle a\n" + strings.Repeat("filler\n", (300-i)*20) + "needle b\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		want = append(want, name+":1: needle a", fmt.Sprintf("%s:%d: needle b", name, (300-i)*20+2))
	}
	guard := NewPathGuard([]string{root}, root)
	defer guard.Close()
	host := stubHost{cwd: root, roots: []string{root}}
	for _, limit := range []int{1, 7, 1000} {
		for range 5 {
			result, _ := NewGrep(guard).Run(t.Context(), searchArgs(t, map[string]any{"pattern": "needle", "max_matches": limit}), host)
			lines := strings.Split(strings.TrimSuffix(result.Content[0].Text, "\n"), "\n")
			shown := want[:min(limit, len(want))]
			expected := groupedMatches(shown)
			if limit < len(want) {
				expected = append(expected, fmt.Sprintf("[max matches reached: %d]", limit))
			}
			if !slices.Equal(lines, expected) {
				t.Fatalf("limit %d: got %d lines, want %d; first %q", limit, len(lines), len(expected), lines[0])
			}
		}
	}
	grep := NewGrep(guard)
	grep.MaxOutputBytes = 100
	result, _ := grep.Run(t.Context(), searchArgs(t, map[string]any{"pattern": "needle"}), host)
	if text := result.Content[0].Text; !strings.HasPrefix(text, strings.Join(groupedMatches(want[:1]), "\n")+"\n") || !strings.HasSuffix(text, "[output truncated; narrow the pattern, path, or glob]\n") {
		t.Fatalf("bounded output = %q", text)
	}
}

// groupedMatches renders "path:line: text" entries the way grep groups them.
func groupedMatches(matches []string) []string {
	var out []string
	current := ""
	for _, match := range matches {
		path, rest, _ := strings.Cut(match, ":")
		if path != current {
			current = path
			out = append(out, path)
		}
		out = append(out, rest)
	}
	return out
}

func TestGrepSearchReportsWalkErrorAndCancellation(t *testing.T) {
	search := grepSearch{re: regexp.MustCompile("x"), maxMatches: 1, maxOutput: 1}
	failure := errors.New("walk failed")
	err := search.run(t.Context(), func(context.Context, func(searchFile) error) error { return failure }, func(grepLine) bool { return true })
	if !errors.Is(err, failure) {
		t.Fatalf("walk error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	err = search.run(ctx, func(inner context.Context, _ func(searchFile) error) error {
		cancel()
		<-inner.Done()
		return inner.Err()
	}, func(grepLine) bool { return true })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled search = %v", err)
	}
}

// A folder created with an ignore file that hides everything still lists as
// before: its rules apply to its contents, not to the folder.
func TestSearchLargeFileAndNestedIgnoreAll(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	large := strings.Repeat("filler line\n", 2*grepWholeFileBytes/12) + "needle\n"
	for name, body := range map[string]string{"cache/.gitignore": "*\n!keep.txt\n", "cache/drop.txt": "needle\n", "cache/keep.txt": "needle\n", "large.txt": large} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	guard := NewPathGuard([]string{root}, root)
	defer guard.Close()
	result, _ := NewGrep(guard).Run(t.Context(), searchArgs(t, map[string]any{"pattern": "needle"}), stubHost{cwd: root, roots: []string{root}})
	want := fmt.Sprintf("cache/keep.txt\n1: needle\nlarge.txt\n%d: needle\n", strings.Count(large, "\n"))
	if got := result.Content[0].Text; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
