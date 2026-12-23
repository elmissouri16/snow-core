package builtin

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	maxGrepWorkers = 8
	// Files up to this size are checked for a required literal in one pass. It
	// must not exceed maxSearchLineBytes: skipped files may not hide the notice
	// about an oversized line.
	grepWholeFileBytes = 256 << 10
	grepTextProbeBytes = 8 << 10
	maxGrepContext     = 10
)

// grepLine is one rendered result line.
type grepLine struct {
	path  string // the file the line belongs to
	text  string
	match bool // false for the oversized-line notice
}

type grepSearch struct {
	re         *regexp.Regexp
	literals   []string // every match contains one of these; empty means unknown
	maxMatches int
	maxOutput  int
	context    int // lines shown around each match
	filesOnly  bool
}

type grepJob struct {
	file  searchFile
	lines chan []grepLine
}

// run searches walked files concurrently and emits lines in walk order, so
// results and limits are the same as for a serial search. It stops when emit
// returns false, and returns only after every goroutine has finished.
func (s grepSearch) run(ctx context.Context, walk func(context.Context, func(searchFile) error) error, emit func(grepLine) bool) error {
	workers := min(runtime.GOMAXPROCS(0), maxGrepWorkers)
	searchCtx, cancel := context.WithCancel(ctx)
	var group sync.WaitGroup
	defer group.Wait()
	defer cancel()

	// ordered bounds how far workers may run ahead of the emitted results.
	ordered := make(chan grepJob, 8*workers)
	jobs := make(chan grepJob, 8*workers)
	var walkErr error // read only after ordered is closed
	group.Go(func() {
		defer close(ordered)
		defer close(jobs)
		walkErr = walk(searchCtx, func(file searchFile) error {
			job := grepJob{file: file, lines: make(chan []grepLine, 1)}
			for _, queue := range []chan grepJob{ordered, jobs} {
				select {
				case queue <- job:
				case <-searchCtx.Done():
					return searchCtx.Err()
				}
			}
			return nil
		})
	})
	for range workers {
		group.Go(func() {
			buf := make([]byte, grepWholeFileBytes)
			for job := range jobs {
				job.lines <- s.file(searchCtx, job.file, buf)
			}
		})
	}
	for job := range ordered {
		var lines []grepLine
		select {
		case lines = <-job.lines:
		case <-ctx.Done():
			return ctx.Err()
		}
		for _, line := range lines {
			if !emit(line) {
				return nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return walkErr
}

// file returns the result lines of one file, bounded by the search limits. An
// unreadable or binary file has none; a partly readable one is searched up to
// the failure.
func (s grepSearch) file(ctx context.Context, target searchFile, buf []byte) []grepLine {
	if ctx.Err() != nil {
		return nil
	}
	file, err := target.open()
	if err != nil {
		return nil
	}
	defer file.Close()
	n, err := io.ReadFull(file, buf)
	head := buf[:n]
	if bytes.IndexByte(head[:min(n, grepTextProbeBytes)], 0) >= 0 {
		return nil
	}
	var source io.Reader = bytes.NewReader(head)
	if err == nil {
		source = io.MultiReader(source, file)
	} else if !s.possible(head) {
		return nil
	}

	var lines []grepLine
	matches, size, after := 0, 0, 0
	var before []string // the preceding lines, not yet emitted
	add := func(line grepLine) {
		line.path = target.display
		lines = append(lines, line)
		size += len(line.text)
	}
	reader := bufio.NewReaderSize(source, 32*1024)
	for number := 1; (matches < s.maxMatches || after > 0) && size <= s.maxOutput; number++ {
		line, oversized, readErr := readBoundedSearchLine(ctx, reader, maxSearchLineBytes)
		text := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		switch {
		case oversized:
			add(grepLine{text: fmt.Sprintf("%d: [skipped line larger than %d bytes]\n", number, maxSearchLineBytes)})
			before, after = before[:0], max(0, after-1)
		case len(line) > 0 && matches < s.maxMatches && s.re.MatchString(text):
			matches++
			if s.filesOnly {
				return []grepLine{{path: target.display, match: true}}
			}
			for i, value := range before {
				add(grepLine{text: fmt.Sprintf("%d- %s\n", number-len(before)+i, value)})
			}
			add(grepLine{text: fmt.Sprintf("%d: %s\n", number, truncate(text, searchLinePreviewBytes)), match: true})
			before, after = before[:0], s.context
		case len(line) > 0 && after > 0:
			after--
			add(grepLine{text: fmt.Sprintf("%d- %s\n", number, truncate(text, searchLinePreviewBytes))})
		case s.context > 0 && len(line) > 0:
			if len(before) == s.context {
				before = before[1:]
			}
			before = append(before, truncate(text, searchLinePreviewBytes))
		}
		if readErr != nil {
			break
		}
	}
	return lines
}

// possible reports whether data can contain a match.
func (s grepSearch) possible(data []byte) bool {
	for _, literal := range s.literals {
		if bytes.Contains(data, []byte(literal)) {
			return true
		}
	}
	return len(s.literals) == 0
}

// requiredLiterals returns strings of which every match of pattern contains at
// least one, or nil when none can be derived.
func requiredLiterals(pattern string) []string {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil
	}
	return literalsOf(parsed)
}

func literalsOf(re *syntax.Regexp) []string {
	const maxLiterals = 16
	switch re.Op {
	case syntax.OpLiteral:
		// Folded literals match several spellings, and U+FFFD matches any
		// invalid byte.
		if re.Flags&syntax.FoldCase != 0 || strings.ContainsRune(string(re.Rune), utf8.RuneError) {
			return nil
		}
		return []string{string(re.Rune)}
	case syntax.OpCapture, syntax.OpPlus:
		return literalsOf(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min > 0 {
			return literalsOf(re.Sub[0])
		}
	case syntax.OpConcat:
		var best []string
		for _, sub := range re.Sub {
			if found := literalsOf(sub); shortestLen(found) > shortestLen(best) {
				best = found
			}
		}
		return best
	case syntax.OpAlternate:
		var all []string
		for _, sub := range re.Sub {
			found := literalsOf(sub)
			if len(found) == 0 || len(all)+len(found) > maxLiterals {
				return nil
			}
			all = append(all, found...)
		}
		return all
	}
	return nil
}

func shortestLen(values []string) int {
	shortest := 0
	for i, value := range values {
		if i == 0 || len(value) < shortest {
			shortest = len(value)
		}
	}
	return shortest
}
