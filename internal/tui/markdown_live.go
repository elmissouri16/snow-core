package tui

import (
	"strings"

	"github.com/charmbracelet/glamour/ansi"

	"github.com/elmissouri16/snow-core/pkg/markdown"
)

// maxLiveMarkdownBlock bounds one redraw. A larger unfinished block is shown as
// plain text until it ends, because rendering it would stall typing.
const maxLiveMarkdownBlock = 16 << 10

// liveMarkdown renders text that is still streaming. Finished blocks are
// rendered once and kept, so each redraw costs only the block being written.
type liveMarkdown struct {
	source   string // finished blocks
	rendered string // source, rendered
	width    int
	style    *ansi.StyleConfig
}

func (l *liveMarkdown) render(renderer *mdRenderer, text string, width int) string {
	text = strings.TrimLeft(text, " \t\r\n")
	if renderer == nil || text == "" {
		return text
	}
	if l.width != width || l.style != renderer.style || !strings.HasPrefix(text, l.source) {
		*l = liveMarkdown{width: width, style: renderer.style}
	}
	done := len(l.source)
	if cut := markdown.LastBlock(text[done:]); cut > 0 {
		l.rendered = joinMarkdownBlocks(l.rendered, renderer.render(text[done:done+cut], width))
		done += cut
		l.source = text[:done]
	}
	block := text[done:]
	if len(block) > maxLiveMarkdownBlock {
		block = styleAssistant.Render(block)
	} else if block = markdown.Complete(block); strings.TrimSpace(block) != "" {
		block = renderer.render(block, width)
	}
	return strings.TrimSpace(joinMarkdownBlocks(l.rendered, block))
}

func joinMarkdownBlocks(done, next string) string {
	next = strings.Trim(next, "\n")
	if done == "" || strings.TrimSpace(next) == "" {
		return done + next
	}
	return done + "\n\n" + next
}

// liveWrap wraps streaming text to the transcript width. Blocks that did not
// change since the previous update are wrapped once and kept.
type liveWrap struct {
	source   string // kept blocks, ending in a newline
	wrapped  string // source, wrapped
	previous string
	width    int
}

func (w *liveWrap) wrap(live string, width int) string {
	if w.width != width || !strings.HasPrefix(live, w.source) {
		*w = liveWrap{width: width}
	}
	rest := live[len(w.source):]
	same := 0
	if strings.HasPrefix(w.previous, w.source) {
		before := w.previous[len(w.source):]
		for same < min(len(rest), len(before)) && rest[same] == before[same] {
			same++
		}
	}
	w.previous = live
	if cut := strings.LastIndex(rest[:same], "\n\n"); cut > 0 && endsUnstyled(rest[:cut]) {
		w.wrapped += wrapTranscript(rest[:cut], width) + "\n"
		w.source = live[:len(w.source)+cut+1]
		rest = rest[cut+1:]
	}
	return w.wrapped + wrapTranscript(rest, width)
}

// endsUnstyled reports whether no terminal style can continue after text.
func endsUnstyled(text string) bool {
	line := text[strings.LastIndexByte(text, '\n')+1:]
	return strings.HasSuffix(line, "\x1b[0m") || strings.HasSuffix(line, "\x1b[m")
}
