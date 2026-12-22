package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Entry marks are empty SGR sequences: they take no cells and survive wrapping.
// Marked entries are set apart by a blank line; other rows, such as tool calls
// and notices, stay together.
const (
	blockMark = "\x1b[0;0;0m"
	userMark  = "\x1b[0;0;0;0m" // full width, without the gutter
	gutter    = "  "
)

// paint styles one line of text. Rendering each part of a tool row through
// Lip Gloss would dominate the cost of resuming a long session.
type paint struct{ prefix, suffix string }

func (p paint) line(text string) string { return p.prefix + text + p.suffix }

var paintOK, paintError, paintName, paintDetail, paintMeta, paintUserBar paint

func refreshRowPaints() {
	of := func(style lipgloss.Style) paint {
		prefix, suffix := splitStyleSequences(style)
		return paint{prefix, suffix}
	}
	paintOK, paintError = of(styleDiffAdd), of(styleError)
	paintName, paintDetail, paintMeta = of(styleAssistant), of(styleHeaderDim), of(styleFooter)
	paintUserBar = of(styleUserBar)
}

func init() { refreshRowPaints() }

func markBlock(text string) string {
	if text == "" {
		return ""
	}
	return blockMark + text
}

func isBlock(entry string) bool {
	return strings.HasPrefix(entry, blockMark) || strings.HasPrefix(entry, userMark)
}

func needsGap(previous, next string) bool {
	return previous != "" && next != "" && (isBlock(previous) || isBlock(next))
}

// wrapUnpadded is the layout for native scrollback, where trailing padding
// would be copied along with the text.
func wrapUnpadded(text string, width int, indent string) string {
	text = isolateTranscriptRows(ansi.Wrap(strings.ReplaceAll(text, "\t", "    "), width, ""))
	if indent == "" {
		return text
	}
	return indent + strings.ReplaceAll(text, "\n", "\n"+indent)
}

// layoutTranscript joins complete entries, following previous, with spacing and
// the left gutter. It spreads long histories over several cores.
func layoutTranscript(previous string, entries []string, width int, wrap func(string, int, string) string) string {
	const minGroupBytes = 32 << 10
	total := 0
	for _, entry := range entries {
		total += len(entry)
	}
	groupBytes := max(minGroupBytes, total/renderWorkers()+1)
	var starts []int
	for i, size := 0, groupBytes; i < len(entries); i++ {
		if size >= groupBytes {
			starts, size = append(starts, i), 0
		}
		size += len(entries[i])
	}
	groups := make([]string, len(starts))
	inParallel(len(starts), func(g int) {
		start, end := starts[g], len(entries)
		if g+1 < len(starts) {
			end = starts[g+1]
		}
		before := previous
		if start > 0 {
			before = entries[start-1]
		}
		groups[g] = layoutEntries(before, entries[start:end], width, wrap)
	})
	return strings.Join(groups, "\n")
}

// layoutEntries wraps each run of guttered entries in one pass.
func layoutEntries(previous string, entries []string, width int, wrap func(string, int, string) string) string {
	indented := width > len(gutter)
	var parts, run []string
	flush := func() {
		if len(run) == 0 {
			return
		}
		text := strings.Join(run, "\n")
		switch {
		case indented:
			text = wrap(text, width-len(gutter), gutter)
		case width > 0:
			text = wrap(text, width, "")
		}
		parts, run = append(parts, text), run[:0]
	}
	for _, entry := range entries {
		gap := needsGap(previous, entry)
		previous = entry
		if strings.HasPrefix(entry, userMark) {
			flush()
			if gap {
				parts = append(parts, "")
			}
			if width > 0 {
				entry = wrap(entry, width, "")
			}
			parts = append(parts, entry)
			continue
		}
		if gap {
			run = append(run, "")
		}
		run = append(run, entry)
	}
	flush()
	return strings.Join(parts, "\n")
}
