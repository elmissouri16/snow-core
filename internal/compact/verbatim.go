package compact

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// userMessagesSection is added by Snow, not requested from the summarizer, so
// what the user asked survives compaction exactly.
const userMessagesSection = "User messages (verbatim)"

const (
	maxVerbatimMessageRunes = 6000
	maxVerbatimTotalRunes   = 12000
)

// withUserMessages replaces the checkpoint's verbatim section with the user
// messages carried by earlier checkpoints and those being compacted now. The
// first message, usually the task, and the newest ones are kept when the total
// exceeds its bound.
func withUserMessages(checkpoint string, msgs []protocol.Message) string {
	var entries []string
	for _, message := range msgs {
		for _, block := range message.Content {
			text := strings.TrimSpace(block.Text)
			if text == "" {
				continue
			}
			switch message.Role {
			case protocol.RoleCustom:
				// Lines are quoted, so entries never contain a heading or a blank line.
				for entry := range strings.SplitSeq(checkpointSection(text, userMessagesSection), "\n\n") {
					if entry = strings.TrimSpace(entry); strings.HasPrefix(entry, ">") {
						entries = append(entries, entry)
					}
				}
			case protocol.RoleUser:
				entries = append(entries, quoteUserMessage(sanitizeProviderToolMarkup(text)))
			}
		}
	}
	// Drop any copy the summarizer wrote; only the exact one is kept.
	if start := strings.Index(checkpoint, "\n## "+userMessagesSection); start >= 0 {
		rest := checkpoint[start+1:]
		checkpoint = strings.TrimRight(checkpoint[:start], "\n")
		if next := strings.Index(rest, "\n## "); next >= 0 {
			checkpoint += "\n" + rest[next:]
		}
	}
	if len(entries) == 0 {
		return checkpoint
	}
	remaining := maxVerbatimTotalRunes - utf8.RuneCountInString(entries[0])
	kept := len(entries)
	for kept > 1 {
		size := utf8.RuneCountInString(entries[kept-1])
		if size > remaining {
			break
		}
		remaining -= size
		kept--
	}
	if kept > 1 {
		entries = slices.Concat(entries[:1], []string{"> [some earlier messages omitted]"}, entries[kept:])
	}
	return strings.TrimRight(checkpoint, "\n") + "\n\n## " + userMessagesSection + "\n" + strings.Join(entries, "\n\n")
}

func quoteUserMessage(text string) string {
	if runes := []rune(text); len(runes) > maxVerbatimMessageRunes {
		half := maxVerbatimMessageRunes / 2
		text = string(runes[:half]) + "\n[middle omitted]\n" + string(runes[len(runes)-half:])
	}
	return "> " + strings.ReplaceAll(text, "\n", "\n> ")
}
