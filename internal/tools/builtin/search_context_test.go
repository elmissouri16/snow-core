package builtin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGrepContextFilesOnlyAndGroupedGlob(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\ntwo\nhit\nthree\nfour\nfive\nhit\nsix\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	host := stubHost{cwd: root, roots: []string{root}}
	grep := NewGrep(NewPathGuard([]string{root}, root))
	run := func(args map[string]any) string {
		result, err := grep.Run(context.Background(), searchArgs(t, args), host)
		if err != nil || result.IsError {
			t.Fatalf("grep %v: %+v %v", args, result, err)
		}
		return result.Content[0].Text
	}
	want := "a.txt\n2- two\n3: hit\n4- three\n6- five\n7: hit\n8- six\n"
	if got := run(map[string]any{"pattern": "hit", "context": 1}); got != want {
		t.Fatalf("context = %q", got)
	}
	if got := run(map[string]any{"pattern": "hit", "context": 1, "max_matches": 1}); got != "a.txt\n2- two\n3: hit\n4- three\n[max matches reached: 1]\n" {
		t.Fatalf("limited context = %q", got)
	}
	if got := run(map[string]any{"pattern": "hit", "files_only": true}); got != "a.txt\n" {
		t.Fatalf("files only = %q", got)
	}

	var paths []string
	for i := range 300 {
		paths = append(paths, fmt.Sprintf("some/deeply/nested/directory/file%03d.go", i))
	}
	listed := listPaths(paths)
	if !strings.Contains(listed, "some/deeply/nested/directory/\n  file000.go\n") || len(listed) > len(strings.Join(paths, "\n"))/2 {
		t.Fatalf("grouped listing = %q", listed[:200])
	}
}
