package tui

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// terminalMarkdownParser uses the same extensions as glamour.
var terminalMarkdownParser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList)).Parser()

var numericEntity = regexp.MustCompile(`&#(?:[0-9]+|[xX][0-9a-fA-F]+);?`)

// terminalMarkdown returns source with two changes the terminal renderer needs.
// HTML tags are escaped, because it deletes them and "use <Header />" would
// lose a word. Numeric entities for control characters are replaced, because it
// decodes them after the text was sanitized.
func terminalMarkdown(source string) string {
	if strings.Contains(source, "&#") {
		source = numericEntity.ReplaceAllStringFunc(source, func(entity string) string {
			if strings.ContainsFunc(html.UnescapeString(entity), func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
				return "\uFFFD"
			}
			return entity
		})
	}
	// Escaping a tag that opens an HTML block turns its content into Markdown,
	// which can hold more tags. Every round escapes at least one of them.
	for range 4 {
		escaped := escapeTags(source)
		if escaped == source {
			break
		}
		source = escaped
	}
	return source
}

func escapeTags(source string) string {
	if !strings.Contains(source, "<") {
		return source
	}
	raw := []byte(source)
	var at []int
	mark := func(segment text.Segment) {
		for i := segment.Start; i < segment.Stop; i++ {
			if raw[i] == '<' {
				at = append(at, i)
			}
		}
	}
	_ = ast.Walk(terminalMarkdownParser.Parse(text.NewReader(raw)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *ast.RawHTML:
			for i := range node.Segments.Len() {
				mark(node.Segments.At(i))
			}
		case *ast.HTMLBlock:
			for i := range node.Lines().Len() {
				mark(node.Lines().At(i))
			}
			if node.HasClosure() {
				mark(node.ClosureLine)
			}
		}
		return ast.WalkContinue, nil
	})
	if len(at) == 0 {
		return source
	}
	slices.Sort(at)
	var out strings.Builder
	out.Grow(len(source) + len(at))
	previous := 0
	for _, i := range slices.Compact(at) {
		out.WriteString(source[previous:i])
		out.WriteByte('\\')
		previous = i
	}
	out.WriteString(source[previous:])
	return out.String()
}
