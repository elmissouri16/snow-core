package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const liveMarkdownSample = "## What changed\n\nThe **old loader** read `every file` twice, see [the guide](https://example.com/a).\nIt is *much* faster and ~~not~~ safe.\n\n- **First:** open the `cache`\n- Second item with a [link](https://example.com/b)\n  - nested **point**\n\n| Tool | Time |\n|---|---|\n| `grep` | **84 ms** |\n| glob | 24 ms |\n\n```go\nfunc main() {\n\tprintln(\"hi\")\n}\n```\n\n1. one\n2. two **done**\n\n> quoted *words*\n\nUse <Header /> last.\n"

func TestLiveMarkdownHidesSyntaxAndEndsLikeFinishedText(t *testing.T) {
	for _, kind := range []protocol.AgentEventType{protocol.EvTextDelta, protocol.EvThinkingDelta, protocol.EvPlanDelta} {
		t.Run(string(kind), func(t *testing.T) {
			m := newModel(context.Background(), app.Options{})
			m.width, m.height = 100, 40
			m.layout()
			for i := range len(liveMarkdownSample) {
				m.handleAgentEvent(protocol.AgentEvent{Type: kind, Text: liveMarkdownSample[i : i+1]})
				plain := stripANSI(m.liveText())
				for _, syntax := range []string{"**", "`", "](", "~~", "|-", "| ", "[", "#"} {
					if strings.Contains(plain, syntax) {
						t.Fatalf("after %q the stream shows %q:\n%s", liveMarkdownSample[:i+1], syntax, plain)
					}
				}
			}
			live := m.liveText()
			m.finishAssistant()
			if finished := m.lines[len(m.lines)-1]; stripANSI(live) != stripANSI(finished) {
				t.Fatalf("text moved when it finished\nlive:\n%s\nfinished:\n%s", stripANSI(live), stripANSI(finished))
			}
		})
	}
}

func TestLiveMarkdownFollowsWidthAndBoundsOneBlock(t *testing.T) {
	renderer := newMarkdownRenderer()
	var live liveMarkdown
	text := "First **paragraph** with several words in it.\n\nSecond **paragraph**"
	live.render(renderer, text, 80)
	var fresh liveMarkdown
	if got, want := live.render(renderer, text, 20), fresh.render(renderer, text, 20); got != want {
		t.Fatalf("resized stream = %q, want %q", got, want)
	}
	long := text + "\n\n" + strings.Repeat("- **item**\n", maxLiveMarkdownBlock/8)
	out := stripANSI(live.render(renderer, long, 80))
	if !strings.HasPrefix(out, "First paragraph with") || !strings.HasSuffix(strings.TrimSpace(out), "- **item**") {
		t.Fatalf("oversized block: starts %q, ends %q", out[:80], out[len(out)-40:])
	}
}

func TestFinishedMarkdownRendersWithoutCommonMarkers(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	m.width, m.height = 100, 40
	m.layout()
	for text, want := range map[string]string{
		"This is **important**.":     "This is important.",
		"1. one\n2. two **x**":       "1. one\n2. two x",
		"first line\nsecond line":    "first line\nsecond line",
		"# Title":                    "Title",
		"Put <Header /> above":       "Put <Header /> above",
		"safe &#27;]52;c;AAAA&#7; x": "safe \uFFFD]52;c;AAAA\uFFFD x",
	} {
		if got := strings.ReplaceAll(stripANSI(renderMarkdownBody(m.md, text, 96)), " \n", "\n"); got != want {
			t.Errorf("%q rendered as %q, want %q", text, got, want)
		}
	}
}

func TestTerminalMarkdownSource(t *testing.T) {
	for source, want := range map[string]string{
		"Put <Header /> here":           `Put \<Header /> here`,
		"keep `<b>` and <https://a.b>":  "keep `<b>` and <https://a.b>",
		"```html\n<div>\n```\n":         "```html\n<div>\n```\n",
		"<div>\nsee <b>x</b>\n</div>\n": "\\<div>\nsee \\<b>x\\</b>\n\\</div>\n",
		"1 < 2 &#65; &#27;[2J &#x1b;":   "1 < 2 &#65; \uFFFD[2J \uFFFD",
		"<!-- note -->":                 `\<!-- note -->`,
	} {
		if got := terminalMarkdown(source); got != want {
			t.Errorf("terminalMarkdown(%q) = %q, want %q", source, got, want)
		}
	}
}

func BenchmarkLiveMarkdownStream(b *testing.B) {
	text := strings.Repeat(liveMarkdownSample+"\n", 40)
	renderer := newMarkdownRenderer()
	b.ReportAllocs()
	for b.Loop() {
		var live liveMarkdown
		for end := 64; end < len(text); end += 64 {
			live.render(renderer, text[:end], 96)
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*(len(text)/64)), "ns/update")
}

func TestLiveWrapMatchesWrappingEverything(t *testing.T) {
	renderer := newMarkdownRenderer()
	var live liveMarkdown
	var wrap liveWrap
	for end := 1; end <= len(liveMarkdownSample); end += 3 {
		text := live.render(renderer, liveMarkdownSample[:end], 60)
		width := 64
		if end > len(liveMarkdownSample)/2 {
			width = 30
		}
		if got, want := stripANSI(wrap.wrap(text, width)), stripANSI(wrapTranscript(text, width)); got != want {
			t.Fatalf("after %d bytes wrapped text differs\n got %q\nwant %q", end, got, want)
		}
	}
	if wrap.source == "" {
		t.Fatal("no finished block was kept")
	}
}
