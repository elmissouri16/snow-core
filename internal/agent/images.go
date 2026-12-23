package agent

import (
	"fmt"
	"slices"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// withoutUnsupportedImages replaces images a model cannot read with a note.
// Otherwise one screenshot from a tool, or from before a model switch, fails
// every later request. The newest user message is left for the provider to
// reject, so an attachment is never dropped silently.
func withoutUnsupportedImages(model protocol.Model, messages []protocol.Message) []protocol.Message {
	if model.SupportsVision {
		return messages
	}
	newestUser := -1
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == protocol.RoleUser {
			newestUser = i
			break
		}
	}
	out, cloned := messages, false
	for i, message := range messages {
		if i == newestUser || !slices.ContainsFunc(message.Content, isImage) {
			continue
		}
		if !cloned {
			out, cloned = slices.Clone(messages), true
		}
		content := slices.Clone(message.Content)
		for j, block := range content {
			if isImage(block) {
				content[j] = protocol.NewTextBlock(fmt.Sprintf("[image omitted: this model cannot view images (%s, %d KB)]", block.MIMEType, (len(block.Data)+1023)/1024))
			}
		}
		out[i].Content = content
	}
	return out
}

func isImage(block protocol.ContentBlock) bool { return block.Type == protocol.BlockImage }
