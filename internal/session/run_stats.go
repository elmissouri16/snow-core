package session

import "github.com/elmissouri16/snow-core/pkg/protocol"

const (
	agentRunMarkerNone uint8 = iota
	agentRunMarkerTurn
	agentRunMarkerStep
)

// agentRunStatsFromEntries derives branch-local run statistics from root-to-tip
// entries. Explicit markers are authoritative from their first appearance. The
// older prefix is reconstructed conservatively so sessions created before the
// markers were introduced do not restart their visible counters at zero.
func agentRunStatsFromEntries(entries []Entry) AgentRunStats {
	turnCutoff := len(entries)
	stepCutoff := len(entries)
	var stats AgentRunStats
	for i, entry := range entries {
		if IsAgentTurnMarker(entry) {
			stats.Turns++
			if turnCutoff == len(entries) {
				turnCutoff = i
			}
		}
		if IsAgentStepMarker(entry) {
			stats.Steps++
			if stepCutoff == len(entries) {
				stepCutoff = i
			}
		}
	}

	for _, entry := range entries[:turnCutoff] {
		if entry.Type == EntryMessage && entry.Message != nil && entry.Message.Role == protocol.RoleUser {
			stats.Turns++
		}
	}

	for _, entry := range entries[:stepCutoff] {
		if entry.Type == EntryMessage && entry.Message != nil && entry.Message.Role == protocol.RoleAssistant {
			stats.Steps++
		}
	}
	return stats
}

func agentRunStatsFromSummaries(entries []BranchEntrySummary) AgentRunStats {
	turnCutoff := len(entries)
	stepCutoff := len(entries)
	var stats AgentRunStats
	for i, entry := range entries {
		switch entry.AgentRunMarker {
		case agentRunMarkerTurn:
			stats.Turns++
			if turnCutoff == len(entries) {
				turnCutoff = i
			}
		case agentRunMarkerStep:
			stats.Steps++
			if stepCutoff == len(entries) {
				stepCutoff = i
			}
		}
	}
	for _, entry := range entries[:turnCutoff] {
		if entry.Role == protocol.RoleUser {
			stats.Turns++
		}
	}
	for _, entry := range entries[:stepCutoff] {
		if entry.Role == protocol.RoleAssistant {
			stats.Steps++
		}
	}
	return stats
}

// agentRunStatsCache holds the counts of the chain ending at tip. Entries are
// append-only, so a tip always names the same chain and needs no invalidation.
type agentRunStatsCache struct {
	tip   string
	stats AgentRunStats
	// Messages count as turns and steps only until the first marker of that kind.
	turnMarked, stepMarked bool
}

// advance extends the counts after entries were appended to expectedTip.
func (c *agentRunStatsCache) advance(expectedTip string, entries []Entry) {
	if c.tip == "" || c.tip != expectedTip {
		return
	}
	for _, entry := range entries {
		if entry.ParentID != c.tip {
			*c = agentRunStatsCache{}
			return
		}
		c.tip = entry.ID
		switch {
		case IsAgentTurnMarker(entry):
			c.stats.Turns++
			c.turnMarked = true
		case IsAgentStepMarker(entry):
			c.stats.Steps++
			c.stepMarked = true
		case entry.Type != EntryMessage || entry.Message == nil:
		case entry.Message.Role == protocol.RoleUser && !c.turnMarked:
			c.stats.Turns++
		case entry.Message.Role == protocol.RoleAssistant && !c.stepMarked:
			c.stats.Steps++
		}
	}
}
