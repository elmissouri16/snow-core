package builtin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/tools"
)

func TestSearchBracesNestedBuildAndReadablePaths(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"internal/build/a.go", "internal/web/b.js", "build/out.go"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("needle\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	host := stubHost{cwd: dir, roots: []string{dir}}
	run := func(tool tools.Tool, args map[string]any) string {
		result, err := tool.Run(context.Background(), argsFor(t, args), host)
		if err != nil || result.IsError {
			t.Fatalf("run %v: %+v %v", args, result, err)
		}
		return result.Content[0].Text
	}
	glob, grep := NewGlob(nil), NewGrep(nil)
	if got := run(glob, map[string]any{"pattern": "**/*.{go,js}"}); got != "internal/build/a.go\ninternal/web/b.js\n" {
		t.Fatalf("glob = %q", got)
	}
	if got := run(grep, map[string]any{"pattern": "needle", "path": "internal", "glob": "*.{go,md}"}); got != "internal/build/a.go\n1: needle\n" {
		t.Fatalf("grep = %q", got)
	}
	if got := run(glob, map[string]any{"pattern": "out.go"}); !strings.Contains(got, "not searched: build/") {
		t.Fatalf("empty result = %q", got)
	}
}
