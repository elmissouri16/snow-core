package builtin

import (
	"bufio"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"regexp"
	"strings"

	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/internal/tools"
)

// NewGrep creates the grep tool.
func NewGrep(guard *PathGuard) *Grep {
	return &Grep{
		guard:          guard,
		MaxOutputBytes: defaultSearchOutputBytes,
		MaxMatches:     defaultGrepMaxMatches,
		Policy:         config.DefaultSearchPolicy(),
	}
}

// Schema implements tools.Tool.
func (g *Grep) Schema() tools.ToolSchema {
	return tools.ToolSchema{
		Name:        "grep",
		Description: "Search one file or recursively search regular text files within allowed roots using a Go RE2 expression. Results are grouped under each file path as 'line: text' for matches and 'line- text' for context; respects ignore rules by default and never follows symlinks.",
		Parameters: json.RawMessage(`{
			"type": "object",
			"required": ["pattern"],
			"properties": {
				"pattern": {"type": "string", "maxLength": 4096, "description": "Go regular expression (RE2) to search for"},
				"path": {"type": "string", "description": "File or directory to search. Defaults to cwd."},
				"glob": {"type": "string", "description": "Filename/path glob filter, for example '*.go' or '**/*.md'. Empty matches all files."},
				"ignore_case": {"type": "boolean", "default": false},
				"max_matches": {"type": "integer", "description": "Per-call match cap. Omitted or non-positive uses the configured cap, which defaults to 1000; this can lower but not raise that cap."},
				"context": {"type": "integer", "minimum": 0, "maximum": 10, "description": "Lines to show before and after each match; use it instead of reading the file."},
				"files_only": {"type": "boolean", "description": "Return only the paths of matching files."},
				"hidden": {"type": "boolean", "description": "Include hidden files/directories for this call"},
				"include_ignored": {"type": "boolean", "description": "Bypass soft ignore rules (never .git or symlinks)"},
				"exclude": {"type": "array", "items":{"type":"string"}, "description":"Additional path globs to exclude"}
			}
		}`),
	}
}

// Run implements tools.Tool.
func (g *Grep) Run(ctx context.Context, args json.RawMessage, host tools.ToolHost) (tools.ToolResult, error) {
	ctx = nonNilContext(ctx)
	var a grepArgs
	if err := jsonv2.Unmarshal(args, &a); err != nil {
		return tools.ErrorResult(fmt.Errorf("grep: invalid args: %w", err)), nil
	}
	if strings.TrimSpace(a.Pattern) == "" {
		return tools.ErrorResult(fmt.Errorf("grep: pattern is required")), nil
	}
	if len(a.Pattern) > maxSearchPatternBytes {
		return tools.ErrorResult(fmt.Errorf("grep: pattern exceeds %d byte limit", maxSearchPatternBytes)), nil
	}
	if len(a.Glob) > maxSearchGlobBytes {
		return tools.ErrorResult(fmt.Errorf("grep: glob exceeds %d byte limit", maxSearchGlobBytes)), nil
	}

	pattern := a.Pattern
	if a.IgnoreCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return tools.ErrorResult(fmt.Errorf("grep: invalid regex: %w", err)), nil
	}
	var filter *globMatcher
	if a.Glob != "" {
		compiled, err := compileSearchGlob(a.Glob)
		if err != nil {
			return tools.ErrorResult(fmt.Errorf("grep: invalid glob: %w", err)), nil
		}
		filter = &compiled
	}

	searchGuard := g.guard
	if searchGuard == nil && host != nil {
		searchGuard = NewPathGuard(host.Roots(), host.CWD())
		defer searchGuard.Close()
	}
	root, guard, rootIsFile, err := resolveSearchRoot(a.Path, host, searchGuard, "grep")
	if err != nil {
		return tools.ErrorResult(err), nil
	}
	emitProgress(host, "searching text files", false, false)
	defer emitProgress(host, "grep finished", true, false)
	maxMatches := g.MaxMatches
	if maxMatches <= 0 {
		maxMatches = defaultGrepMaxMatches
	}
	if a.MaxMatches > 0 && a.MaxMatches < maxMatches {
		maxMatches = a.MaxMatches
	}
	maxOutput := g.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = defaultSearchOutputBytes
	}

	search := grepSearch{re: re, literals: requiredLiterals(pattern), maxMatches: maxMatches, maxOutput: maxOutput,
		context: min(max(a.Context, 0), maxGrepContext), filesOnly: a.FilesOnly}
	walk := func(ctx context.Context, visit func(searchFile) error) error {
		return walkSearchFiles(ctx, root, guard, searchWalkOptions{PolicyRoot: searchPolicyRoot(root, host), Policy: g.Policy, Hidden: a.Hidden, IncludeIgnored: a.IncludeIgnored, Exclude: a.Exclude}, func(file searchFile) error {
			file.display = relativeSearchPath(root, file.path, rootIsFile)
			if filter != nil {
				if ok, matchErr := filter.Match(file.display); matchErr != nil || !ok {
					return matchErr
				}
			}
			file.display = searchResultPath(root, file.path, file.display, host)
			return visit(file)
		})
	}
	var out strings.Builder
	matches := 0
	truncated := false
	current := ""
	flat := tools.ProgramCaller(ctx)
	walkErr := search.run(ctx, walk, func(line grepLine) bool {
		// Past the limit, only the last match's trailing context still belongs.
		if matches >= maxMatches && (line.match || line.path != current) {
			return false
		}
		if line.match {
			matches++
		}
		text := line.text
		switch {
		case search.filesOnly:
			text = line.path + "\n"
		case flat:
			text = line.path + ":" + text
		case line.path != current:
			text = line.path + "\n" + text
		}
		if out.Len()+len(text) > maxOutput {
			truncated = true
			return false
		}
		current = line.path
		out.WriteString(text)
		truncated = truncated || matches >= maxMatches
		return !truncated || search.context > 0
	})
	if walkErr != nil {
		return tools.ErrorResult(fmt.Errorf("grep: %w", walkErr)), nil
	}
	if out.Len() == 0 {
		if matches > 0 && truncated {
			return tools.TextResult("[output truncated before a matching line could be rendered]"), nil
		}
		return tools.TextResult(fmt.Sprintf("no matches for %q", a.Pattern) + skippedDirsNote(searchPolicyRoot(root, host), g.Policy, a.IncludeIgnored)), nil
	}
	if truncated {
		if matches >= maxMatches {
			out.WriteString(fmt.Sprintf("[max matches reached: %d]\n", maxMatches))
		} else {
			out.WriteString("[output truncated; narrow the pattern, path, or glob]\n")
		}
	}
	return tools.TextResult(out.String()), nil
}

func readBoundedSearchLine(ctx context.Context, reader *bufio.Reader, maxBytes int) (string, bool, error) {
	var line []byte
	oversized := false
	for {
		if err := ctx.Err(); err != nil {
			return "", oversized, err
		}
		part, err := reader.ReadSlice('\n')
		// A complete buffered line needs only the owned string copy. Keep the
		// accumulation/drain path for fragmented and oversized lines.
		if len(line) == 0 && !oversized && err != bufio.ErrBufferFull && len(part) <= maxBytes {
			return string(part), false, err
		}
		if !oversized {
			if len(line)+len(part) > maxBytes {
				oversized = true
				line = nil
			} else {
				line = append(line, part...)
			}
		}
		if err == nil {
			return string(line), oversized, nil
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		return string(line), oversized, err
	}
}
