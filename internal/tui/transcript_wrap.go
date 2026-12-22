package tui

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// wrapTranscript applies the width-only Lip Gloss layout contract without its
// v2 WrapWriter's per-byte interface writes. Each row owns its SGR/link state so
// viewport slices and selection overlays cannot lose or leak terminal styling.
func wrapTranscript(text string, width int) string {
	return wrapTranscriptIndented(text, width, "")
}

// wrapTranscriptIndented starts every row with indent, outside width.
func wrapTranscriptIndented(text string, width int, indent string) string {
	text = strings.ReplaceAll(text, "\t", "    ")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = isolateTranscriptRows(ansi.Wrap(text, width, ""))
	// A grapheme wider than the requested width must remain intact. Match the
	// widest resulting row as well as the requested width when padding.
	for line := range strings.SplitSeq(text, "\n") {
		width = max(width, lineCellWidth(line))
	}
	spaces := strings.Repeat(" ", width)
	var out strings.Builder
	out.Grow(len(text) + len(indent)*(strings.Count(text, "\n")+1))
	first := true
	for line := range strings.SplitSeq(text, "\n") {
		if !first {
			out.WriteByte('\n')
		}
		first = false
		out.WriteString(indent)
		out.WriteString(line)
		out.WriteString(spaces[:width-lineCellWidth(line)])
	}
	return out.String()
}

// wrapTranscriptEntries wraps complete transcript entries, which never carry
// styling into the next one, and spreads long histories over several cores.
func wrapTranscriptEntries(entries []string, width int) string {
	const minGroupBytes = 32 << 10
	total := 0
	for _, entry := range entries {
		total += len(entry)
	}
	groupBytes := max(minGroupBytes, total/renderWorkers()+1)
	groups := make([][]string, 0, renderWorkers())
	start, size := 0, 0
	for i, entry := range entries {
		size += len(entry)
		if size >= groupBytes {
			groups = append(groups, entries[start:i+1])
			start, size = i+1, 0
		}
	}
	if start < len(entries) {
		groups = append(groups, entries[start:])
	}
	if len(groups) == 1 {
		return wrapTranscript(strings.Join(entries, "\n"), width)
	}
	wrapped := make([]string, len(groups))
	inParallel(len(groups), func(i int) {
		wrapped[i] = wrapTranscript(strings.Join(groups[i], "\n"), width)
	})
	return strings.Join(wrapped, "\n")
}

func isolateTranscriptRows(text string) string {
	if strings.IndexByte(text, '\x1b') < 0 && strings.IndexByte(text, '\x9b') < 0 && strings.IndexByte(text, '\x9d') < 0 {
		return text
	}
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	var style uv.Style
	var link uv.Link
	var styleSequence, linkSequence string
	styleDirty, linkDirty := false, false
	p.SetHandler(ansi.Handler{
		HandleCsi: func(cmd ansi.Cmd, params ansi.Params) {
			if cmd == 'm' {
				uv.ReadStyle(params, &style)
				styleDirty = true
			}
		},
		HandleOsc: func(cmd int, data []byte) {
			if cmd == 8 {
				uv.ReadLink(data, &link)
				linkDirty = true
			}
		},
	})
	var out strings.Builder
	out.Grow(len(text))
	start := 0
	for i := 0; i < len(text); i++ {
		p.Advance(text[i])
		if text[i] != '\n' {
			continue
		}
		out.WriteString(text[start:i])
		if !style.IsZero() {
			out.WriteString(ansi.ResetStyle)
		}
		if !link.IsZero() {
			out.WriteString(ansi.ResetHyperlink())
		}
		out.WriteByte('\n')
		if !link.IsZero() {
			if linkDirty {
				linkSequence = ansi.SetHyperlink(link.URL, link.Params)
				linkDirty = false
			}
			out.WriteString(linkSequence)
		}
		if !style.IsZero() {
			if styleDirty {
				styleSequence = style.String()
				styleDirty = false
			}
			out.WriteString(styleSequence)
		}
		start = i + 1
	}
	out.WriteString(text[start:])
	if !style.IsZero() {
		out.WriteString(ansi.ResetStyle)
	}
	if !link.IsZero() {
		out.WriteString(ansi.ResetHyperlink())
	}
	return out.String()
}
