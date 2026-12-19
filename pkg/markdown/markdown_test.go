package markdown

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

func TestComplete(t *testing.T) {
	for source, want := range map[string]string{
		"Some **bold te":                    "Some **bold te**",
		"Some **bold ":                      "Some **bold**",
		"Some **bold text*":                 "Some **bold text**",
		"Some **":                           "Some ",
		"a ***both":                         "a ***both***",
		"**bold *it":                        "**bold *it***",
		"an *emph":                          "an *emph*",
		"an _emph":                          "an _emph_",
		"a ~~str":                           "a ~~str~~",
		"snake_case_na":                     "snake_case_na",
		"2 * 3 * 4":                         "2 * 3 * 4",
		"all *.go files":                    "all *.go files",
		"Use `go te":                        "Use `go te`",
		"Use ``a`b`":                        "Use ``a`b``",
		"Use `":                             "Use ",
		"**use `go te":                      "**use `go te`**",
		"`**` then":                         "`**` then",
		"See [the do":                       "See the do",
		"See [the docs]":                    "See the docs",
		"See [the docs](":                   "See [the docs]()",
		"See [the docs](https://exa":        "See [the docs]()",
		"**[docs](https://exa":              "**[docs]()**",
		"See [docs](https://a.b/c) and **x": "See [docs](https://a.b/c) and **x**",
		"a[0] = 1":                          "a[0] = 1",
		`cost \`:                            "cost ",
		"##":                                "",
		"## He **b":                         "## He **b**",
		"one\n-":                            "one\n",
		"one\n--":                           "one\n",
		"42":                                "42",
		"1. one\n2":                         "1. one\n",
		"- one\n- [ ":                       "- one\n",
		"- **one**\n- **tw":                 "- **one**\n- **tw**",
		"* one *two":                        "* one *two*",
		"Intro\n\n``":                       "Intro\n\n",
		"Intro\n\n```g":                     "Intro\n\n",
		"```go\na := **b":                   "```go\na := **b",
		"```go\nx\n``":                      "```go\nx\n",
		"- a\n  ```\n  **x":                 "- a\n  ```\n  **x",
		"| a | b |":                         "",
		"| a | b |\n|---":                   "",
		"| a | b |\n|---|---|\n":            "| a | b |\n|---|---|\n",
		"| a | b |\n|---|---|\n| 1 | **2":   "| a | b |\n|---|---|\n",
		"done **x**\n\nnext **y":            "done **x**\n\nnext **y**",
	} {
		if got := Complete(source); got != want {
			t.Errorf("Complete(%q) = %q, want %q", source, got, want)
		}
	}
}

// Rendering finished blocks once and only the last one again must show the same
// document as rendering everything, at every point of a stream.
func TestLastBlockSplitsWithoutChangingTheDocument(t *testing.T) {
	converter := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList))
	render := func(source string) string {
		var out bytes.Buffer
		if err := converter.Convert([]byte(source), &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	sources := []string{"para\n***bold***\n\n- a\n\n  - b\n\n\n1. x\n2. y\n\nsetext\n---\n\n> q\nlazy\n\n    code\n\n<div>\nx\n</div>\n\n```\na\n\nb\n```\n| a | b |\n|---|---|\n| 1 | 2 |\n\n---\nend\n"}
	for _, name := range []string{"goals.md", "sessions.md", "security.md"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "docs", name))
		if err != nil {
			t.Fatal(err)
		}
		sources = append(sources, string(raw[:min(len(raw), 6000)]))
	}
	for _, source := range sources {
		done, html := 0, ""
		for end := 1; end <= len(source); end += 1 + len(source)/400 {
			if cut := LastBlock(source[done:end]); cut > 0 {
				html += render(source[done : done+cut])
				done += cut
			}
			if got, want := html+render(source[done:end]), render(source[:end]); got != want {
				t.Fatalf("split at %d of %d changed the document\n got %s\nwant %s", done, end, got[max(0, len(got)-300):], want[max(0, len(want)-300):])
			}
		}
		if done == 0 {
			t.Error("no block was ever finished")
		}
	}
}

func FuzzComplete(f *testing.F) {
	f.Add("**a [b](c `d\n\n| x |\n- [ ] <b>")
	f.Fuzz(func(_ *testing.T, source string) {
		Complete(source)
	})
}
