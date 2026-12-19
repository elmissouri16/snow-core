package session

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// branchWalkSQL lists the entries from a tip back to the root. Following the
// chain through entries itself would read a page of message text for nearly
// every step; entries_chain_idx holds everything the walk needs. SQLite prefers
// the unique index on id unless told otherwise. Only opened stores are certain
// to have the index, so read-only inspection of other files cannot use this.
const branchWalkSQL = `WITH RECURSIVE branch(seq, id, parent_id, entry_type, meta_key) AS (
	SELECT seq, id, parent_id, entry_type, meta_key
	FROM entries INDEXED BY entries_chain_idx WHERE id = ?
	UNION ALL
	SELECT e.seq, e.id, e.parent_id, e.entry_type, e.meta_key
	FROM branch b CROSS JOIN entries e INDEXED BY entries_chain_idx ON e.id = b.parent_id
)`

// branchMarkerSQL classifies entry b as an agent turn (1) or provider step (2).
// Every provider step has a marker, so their values have an index of their own.
const branchMarkerSQL = `CASE WHEN b.entry_type = 'meta' AND b.meta_key IN ('agent_turn_v1', 'agent_step_v1') THEN (
	SELECT CASE
		WHEN meta_key = 'agent_turn_v1' AND meta_value IN ('user', 'goal', 'subagent') THEN 1
		WHEN meta_key = 'agent_step_v1' AND meta_value = 'provider' THEN 2
	END FROM entries INDEXED BY entries_run_marker_idx
	WHERE id = b.id AND meta_key IN ('agent_turn_v1', 'agent_step_v1')) END`

// branchPreview returns the start of the newest message with text.
func branchPreview(q *sql.Tx, tip string) (string, error) {
	for id := tip; id != ""; {
		var parentID string
		var typ EntryType
		var raw []byte
		if err := q.QueryRow(`SELECT parent_id, entry_type, message FROM entries WHERE id = ?`, id).Scan(&parentID, &typ, &raw); errors.Is(err, sql.ErrNoRows) {
			return "", nil
		} else if err != nil {
			return "", fmt.Errorf("session: sqlite branch preview: %w", err)
		}
		id = parentID
		if typ != EntryMessage {
			continue
		}
		var message protocol.Message
		if err := json.Unmarshal(raw, &message); err != nil {
			return "", err
		}
		var text strings.Builder
		for _, block := range message.Content {
			if block.Type == protocol.BlockText {
				text.WriteString(block.Text)
			}
		}
		if text.Len() > 0 {
			preview := strings.Join(strings.Fields(text.String()), " ")
			if runes := []rune(preview); len(runes) > 120 {
				preview = string(runes[:119]) + "…"
			}
			if preview != "" {
				return preview, nil
			}
		}
	}
	return "", nil
}
