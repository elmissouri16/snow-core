package tui

import (
	"regexp"
	"strings"
	"sync"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	xansi "github.com/charmbracelet/x/ansi"
	"github.com/elmissouri16/snow-core/internal/config"
)

// mdRenderer converts markdown assistant content to ANSI for the transcript.
// One renderer is reused across messages; renders are cached by (raw, width)
// so the streaming path re-renders only when a new delta actually changes the
// text. Width or theme changes recreate the renderer and drop the cache.
// liveMarkdown builds on it for text that is still streaming.
type mdRenderer struct {
	mu       sync.Mutex
	renderer *glamour.TermRenderer   // nil while a caller uses it
	spare    []*glamour.TermRenderer // extra renderers from concurrent calls
	width    int
	lastRaw  string
	lastOut  string
	lastW    int
	style    *ansi.StyleConfig
	thinking bool
}

var blankLines = regexp.MustCompile(`\n[ \t]*\n[ \t]*\n`)

func newMarkdownRenderer() *mdRenderer {
	return &mdRenderer{style: markdownStyleForTheme(activeTUITheme, terminalDark, false)}
}

func newThinkingMarkdownRenderer() *mdRenderer {
	return &mdRenderer{
		style:    markdownStyleForTheme(activeTUITheme, terminalDark, true),
		thinking: true,
	}
}

func resolvedThemeColor(pair config.AdaptiveColor, dark bool) string {
	if dark {
		return pair.Dark
	}
	return pair.Light
}

func markdownStyleForTheme(theme tuiTheme, dark, thinking bool) *ansi.StyleConfig {
	style := styles.DarkStyleConfig
	foreground := resolvedThemeColor(theme.soft, dark)
	accent := resolvedThemeColor(theme.accent, dark)
	muted := resolvedThemeColor(theme.muted, dark)
	code := resolvedThemeColor(theme.code, dark)
	if thinking {
		foreground = muted
		code = muted
	}

	primitives := []*ansi.StylePrimitive{
		&style.Document.StylePrimitive,
		&style.BlockQuote.StylePrimitive,
		&style.Paragraph.StylePrimitive,
		&style.List.StylePrimitive,
		&style.Heading.StylePrimitive,
		&style.H1.StylePrimitive,
		&style.H2.StylePrimitive,
		&style.H3.StylePrimitive,
		&style.H4.StylePrimitive,
		&style.H5.StylePrimitive,
		&style.H6.StylePrimitive,
		&style.HorizontalRule,
		&style.Item,
		&style.Enumeration,
		&style.Task.StylePrimitive,
		&style.Link,
		&style.LinkText,
		&style.Image,
		&style.ImageText,
		&style.Code.StylePrimitive,
		&style.CodeBlock.StylePrimitive,
		&style.Table.StylePrimitive,
		&style.DefinitionList.StylePrimitive,
		&style.DefinitionTerm,
		&style.DefinitionDescription,
		&style.HTMLBlock.StylePrimitive,
		&style.HTMLSpan.StylePrimitive,
	}
	for _, primitive := range primitives {
		primitive.Color = stringPointer(foreground)
		primitive.BackgroundColor = nil
	}

	style.BlockQuote.Color = stringPointer(muted)
	style.HorizontalRule.Color = stringPointer(muted)
	style.Link.Color = stringPointer(muted)
	style.LinkText.Color = stringPointer(accent)
	style.Image.Color = stringPointer(muted)
	style.ImageText.Color = stringPointer(accent)
	style.Item.Color = stringPointer(accent)
	style.Enumeration.Color = stringPointer(accent)
	style.Code.Color = stringPointer(code)
	style.Code.Prefix, style.Code.Suffix = "", ""
	style.CodeBlock.Color = stringPointer(code)
	style.CodeBlock.Theme = ""
	style.CodeBlock.Chroma = nil
	// Text without a color of its own takes the color of its block, so headings
	// keep their accent throughout.
	for _, inline := range []*ansi.StylePrimitive{&style.Text, &style.Strikethrough, &style.Emph, &style.Strong} {
		inline.Color, inline.BackgroundColor = nil, nil
	}
	bold, underline, plain := true, true, false
	for _, heading := range []*ansi.StyleBlock{&style.Heading, &style.H1, &style.H2, &style.H3, &style.H4, &style.H5, &style.H6} {
		heading.Color = stringPointer(accent)
		heading.Prefix, heading.Suffix = "", ""
		heading.Bold = &plain
	}
	style.H1.Bold, style.H1.Underline = &bold, &underline
	style.H2.Bold = &bold

	zero := uint(0)
	style.Document.Margin = &zero
	style.Document.BlockPrefix = ""
	style.Document.BlockSuffix = ""
	style.Paragraph.Margin = &zero
	return &style
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (r *mdRenderer) applyTheme(theme tuiTheme) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.style = markdownStyleForTheme(theme, terminalDark, r.thinking)
	r.renderer, r.spare = nil, nil
	r.width = 0
	r.lastRaw = ""
	r.lastOut = ""
	r.lastW = 0
	r.mu.Unlock()
}

// clearCache releases the last raw and rendered documents while retaining the
// width-specific renderer. Finalized transcript rows own their rendered output,
// so keeping these duplicate strings would only extend their lifetime.
func (r *mdRenderer) clearCache() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.lastRaw = ""
	r.lastOut = ""
	r.lastW = 0
	r.spare = nil
	r.mu.Unlock()
}

func (m *Model) clearFinalizedMarkdownCaches() {
	if m == nil {
		return
	}
	m.md.clearCache()
	m.thinkingMD.clearCache()
}

// render converts markdown to ANSI, word-wrapped at width. On any failure it
// degrades to the raw text so the transcript never goes blank.
func (r *mdRenderer) render(md string, width int) string {
	if width < 10 {
		width = 10
	}
	r.mu.Lock()
	if r.width != width {
		r.renderer, r.spare, r.width = nil, nil, width
		r.lastRaw, r.lastOut, r.lastW = "", "", 0
	}
	if r.style == nil {
		r.style = markdownStyleForTheme(activeTUITheme, terminalDark, r.thinking)
	}
	if md == r.lastRaw && r.lastW == width {
		defer r.mu.Unlock()
		return r.lastOut
	}
	style := r.style
	renderer := r.renderer
	r.renderer = nil
	if last := len(r.spare) - 1; renderer == nil && last >= 0 {
		renderer, r.spare = r.spare[last], r.spare[:last]
	}
	r.mu.Unlock()

	if renderer == nil {
		created, err := glamour.NewTermRenderer(
			glamour.WithStyles(*style),
			glamour.WithWordWrap(width),
			glamour.WithPreservedNewLines(),
		)
		if err != nil {
			return md
		}
		renderer = created
	}
	out, err := renderer.Render(terminalMarkdown(md))
	if err == nil {
		out = trimANSIRight(strings.TrimRight(out, "\n"))
		// Glamour leaves an extra blank line after a nested list. Keep repeated
		// blank lines only where the source, such as a code block, has them.
		for !blankLines.MatchString(md) && strings.Contains(out, "\n\n\n") {
			out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	// A theme or width change while rendering makes this renderer stale.
	current := r.width == width && r.style == style
	if current && r.renderer == nil {
		r.renderer = renderer
	} else if current {
		r.spare = append(r.spare, renderer)
	}
	if err != nil {
		return md
	}
	if current {
		r.lastRaw, r.lastOut, r.lastW = md, out, width
	}
	return out
}

func trimANSIRight(value string) string {
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		visible := strings.TrimRight(xansi.Strip(line), " \t\r")
		if visible == "" {
			lines[i] = ""
			continue
		}
		lines[i] = xansi.Truncate(line, xansi.StringWidth(visible), "")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
