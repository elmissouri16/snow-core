// Package markdown prepares Markdown that is still being streamed for display.
// It finds the block being written and completes syntax that is only half
// typed. It only reads source text; callers own rendering. The terminal and the
// web manager share it.
package markdown

import (
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// The terminal renderer uses the same extensions, so both see the same blocks.
var parser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList)).Parser()

// LastBlock returns the offset where the last top-level block of source starts.
// Earlier blocks cannot change when more text is appended. Only complete lines
// decide, because "**" may still become either a rule or bold text.
func LastBlock(source string) int {
	lines := source[:strings.LastIndexByte(source, '\n')+1]
	if lines == "" {
		return 0
	}
	last := parser.Parse(text.NewReader([]byte(lines))).LastChild()
	if last == nil || last.PreviousSibling() == nil || last.Pos() < 0 {
		return 0
	}
	return strings.LastIndexByte(lines[:last.Pos()], '\n') + 1
}

// Complete returns source as it should look while more text is on its way:
// open emphasis, code, and links are closed, and a trailing marker whose
// meaning is not known yet is held back. Finished text must not be passed here.
func Complete(source string) string {
	start := LastBlock(source)
	return source[:start] + completeBlock(source[start:])
}

var (
	listMarker   = regexp.MustCompile(`^\s*(?:[-*+]|\d{1,9}[.)])(?:\s+|$)`)
	openTask     = regexp.MustCompile(`^\s*(?:[-*+]|\d{1,9}[.)])\s+\[[ xX]?\]?\s*$`)
	openNumber   = regexp.MustCompile(`^\s*\d{1,9}[.)]?\s*$`)
	lineMarkers  = "#-=*+_~|:>` \t"
	inlineOpener = "*_~`[(\"'<$"
)

func completeBlock(block string) string {
	lineStart := strings.LastIndexByte(block, '\n') + 1
	line := strings.TrimSpace(block[lineStart:])
	if fenceOpen(block[:lineStart]) {
		if line != "" && (strings.Trim(line, "`") == "" || strings.Trim(line, "~") == "") {
			return block[:lineStart]
		}
		return block
	}
	if strings.HasPrefix(line, "```") && !strings.Contains(line[3:], "`") || strings.HasPrefix(line, "~~~") {
		return block[:lineStart] // an opening fence has nothing to show yet
	}
	if line != "" && (strings.Trim(line, lineMarkers) == "" || openTask.MatchString(line) || lineStart > 0 && openNumber.MatchString(line)) {
		block, line = block[:lineStart], ""
	}
	block = holdTable(block)
	if line == "" || strings.HasPrefix(line, "|") {
		return block
	}
	start := inlineStart(block)
	return block[:start] + completeInline(block[start:])
}

// fenceOpen reports whether the complete lines end inside a fenced code block.
func fenceOpen(lines string) bool {
	fence := ""
	for line := range strings.Lines(lines) {
		line = strings.TrimSpace(line)
		for marker := listMarker.FindString(line); fence == "" && marker != ""; marker = listMarker.FindString(line) {
			line = line[len(marker):]
		}
		run := len(line) - len(strings.TrimLeft(line, "`"))
		if run == 0 {
			run = len(line) - len(strings.TrimLeft(line, "~"))
		}
		switch {
		case run < 3:
		case fence == "":
			if line[0] == '~' || !strings.Contains(line[run:], "`") {
				fence = line[:run]
			}
		case strings.HasPrefix(line, fence) && run == len(line):
			fence = ""
		}
	}
	return fence != ""
}

// holdTable hides the row being typed, and a header until its separator line
// shows that it is one. Otherwise columns would first appear as pipes.
func holdTable(block string) string {
	end, rows, start := len(block), 0, len(block)
	for start > 0 {
		previous := strings.LastIndexByte(strings.TrimSuffix(block[:start], "\n"), '\n') + 1
		if !strings.HasPrefix(strings.TrimSpace(block[previous:start]), "|") {
			break
		}
		start = previous
		if strings.HasSuffix(block[start:end], "\n") {
			rows++
		} else {
			end = start
		}
	}
	if rows < 2 {
		return block[:start]
	}
	return block[:end]
}

// inlineStart finds where the paragraph, list item, or heading that holds the
// end of block begins. Emphasis cannot continue from anything before it.
func inlineStart(block string) int {
	start := len(block)
	for start > 0 {
		previous := strings.LastIndexByte(strings.TrimSuffix(block[:start], "\n"), '\n') + 1
		line := block[previous:start]
		if strings.TrimSpace(line) == "" {
			break
		}
		start = previous
		if marker := listMarker.FindString(line); marker != "" {
			return start + len(marker)
		}
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			break
		}
	}
	return start
}

// completeInline closes the spans still open at the end of one paragraph. It
// approximates CommonMark's delimiter rules: a wrong guess lasts only until the
// next characters arrive.
func completeInline(source string) string {
	var open []string
	brackets := []int{}
	link := -1 // start of a link address that is still being typed
	i := 0
	for i < len(source) {
		c := source[i]
		switch {
		case c == '\\':
			if i+1 == len(source) {
				source = source[:i]
			}
			i += 2
			continue
		case c == '`':
			run := runLength(source[i:], '`')
			end := closingBackticks(source[i+run:], run)
			if end >= 0 {
				i += run + end + run
				continue
			}
			code := strings.TrimRight(source[i+run:], "`")
			if strings.TrimSpace(code) == "" {
				return closeSpans(source[:i], open)
			}
			return closeSpans(source[:i+run]+code+source[i:i+run], open)
		case c == '[':
			brackets = append(brackets, i)
		case c == ']' && len(brackets) > 0:
			opener := brackets[len(brackets)-1]
			brackets = brackets[:len(brackets)-1]
			if i+1 == len(source) {
				return closeSpans(source[:opener]+source[opener+1:i], open)
			}
			if source[i+1] == '(' {
				if end := strings.IndexByte(source[i:], ')'); end >= 0 {
					i += end + 1
					continue
				}
				link = i + 2
			}
		case c == '*' || c == '_' || c == '~':
			run := runLength(source[i:], c)
			token := source[i : i+run]
			atEnd := i+run == len(source)
			before, after := byte(' '), byte(' ')
			if i > 0 {
				before = source[i-1]
			}
			if !atEnd {
				after = source[i+run]
			}
			switch match := slices.Index(open, token); {
			case match >= 0 && !isSpace(before) && (c != '_' || !isWord(after)):
				open = open[:match]
			case atEnd && (c != '_' || !isWord(before)):
				return closeSpans(source[:i], open) // half of a closing marker, or an opener with no text
			case run <= 3 && (c != '~' || run == 2) && !isWord(before) && (isWord(after) || strings.IndexByte(inlineOpener, after) >= 0):
				open = append(open, token)
			}
			i += run
			continue
		}
		if link >= 0 {
			return closeSpans(source[:link]+")", open)
		}
		i++
	}
	if len(brackets) > 0 {
		source = source[:brackets[0]] + source[brackets[0]+1:]
	}
	return closeSpans(source, open)
}

func closeSpans(source string, open []string) string {
	for _, token := range slices.Backward(open) {
		source = strings.TrimRight(source, " \t\n")
		if trimmed, empty := strings.CutSuffix(source, token); empty {
			source = trimmed
			continue
		}
		source += token
	}
	return source
}

func runLength(source string, c byte) int {
	n := 0
	for n < len(source) && source[n] == c {
		n++
	}
	return n
}

func closingBackticks(source string, want int) int {
	for i := 0; i < len(source); {
		if source[i] != '`' {
			i++
			continue
		}
		run := runLength(source[i:], '`')
		if run == want {
			return i
		}
		i += run
	}
	return -1
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

func isWord(c byte) bool {
	return c >= 0x80 || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
