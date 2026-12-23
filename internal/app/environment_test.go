package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnvironmentFactsReadBranchWithoutRunningGit(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	head := filepath.Join(root, ".git", "HEAD")
	for content, want := range map[string]string{
		"ref: refs/heads/feature/x\n":     "Git repository: yes, on branch feature/x when",
		"ref: refs/heads/two words\n":     "Git repository: yes",
		"not a ref: leaked file line\n":   "Git repository: yes",
		"3f9c0000000000000000000000000\n": "Git repository: yes",
	} {
		if err := os.WriteFile(head, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		got := environmentFacts(sub, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
		if !strings.Contains(got, want) || strings.Contains(got, "leaked") || strings.Contains(got, "two words") || !strings.Contains(got, "Date: 2026-12-23") {
			t.Fatalf("HEAD %q gave %q", content, got)
		}
	}
}
