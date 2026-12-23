package compact

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// workStateSection is added by Snow so the checklist and background processes
// survive compaction whether or not the summarizer mentions them.
const workStateSection = "Plan and processes (recorded by Snow)"

// WithWorkState records in the checkpoint the latest update_plan checklist,
// unless the retained messages still show one or it is finished, and the
// processes running now.
func WithWorkState(checkpoint string, compacted, retained []protocol.Message, running []string) string {
	checkpoint = withoutSection(checkpoint, workStateSection)
	var lines []string
	if latestPlan(retained) == nil {
		if plan := latestPlan(compacted); slices.ContainsFunc(plan, isOpenStep) {
			lines = append(lines, plan...)
		}
	}
	for _, process := range running {
		lines = append(lines, "* running when this was written, check with process_status: "+oneLine(process))
	}
	if len(lines) == 0 {
		return checkpoint
	}
	return strings.TrimRight(checkpoint, "\n") + "\n\n## " + workStateSection + "\n" + strings.Join(lines, "\n")
}

func isOpenStep(line string) bool {
	return !strings.HasPrefix(line, "- ["+string(protocol.PlanStepCompleted)+"]")
}

// latestPlan returns the last checklist in msgs, from an update_plan call or
// from an earlier checkpoint.
func latestPlan(msgs []protocol.Message) []string {
	var plan []string
	for _, message := range msgs {
		for _, block := range message.Content {
			switch {
			case message.Role == protocol.RoleCustom:
				var carried []string
				for line := range strings.SplitSeq(checkpointSection(block.Text, workStateSection), "\n") {
					if strings.HasPrefix(line, "- [") {
						carried = append(carried, line)
					}
				}
				if carried != nil {
					plan = carried
				}
			case message.Role == protocol.RoleAssistant && block.Type == protocol.BlockToolCall && block.Name == "update_plan":
				var update protocol.PlanUpdate
				if jsonv2.Unmarshal(block.Arguments, &update) != nil || len(update.Plan) == 0 {
					continue
				}
				plan = nil
				for _, item := range update.Plan {
					plan = append(plan, fmt.Sprintf("- [%s] %s", item.Status, oneLine(item.Step)))
				}
			}
		}
	}
	return plan
}

// oneLine keeps model and process text from adding checkpoint headings.
func oneLine(text string) string {
	return strings.Join(strings.Fields(sanitizeProviderToolMarkup(text)), " ")
}

// withoutSection removes one section and its body from a checkpoint.
func withoutSection(checkpoint, section string) string {
	start := strings.Index(checkpoint, "\n## "+section)
	if start < 0 {
		return checkpoint
	}
	rest := checkpoint[start+1:]
	checkpoint = strings.TrimRight(checkpoint[:start], "\n")
	if next := strings.Index(rest, "\n## "); next >= 0 {
		checkpoint += "\n" + rest[next:]
	}
	return checkpoint
}
