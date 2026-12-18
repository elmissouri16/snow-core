package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// fileRewindState drives /rewind: choose a turn, review its files, confirm.
type fileRewindState struct {
	open    bool
	loading string
	turns   []protocol.RPCFileRewindTurn
	index   int
	preview *protocol.RPCFileRewindResult
	offset  int
}

type fileRewindListMsg struct {
	generation uint64
	list       protocol.RPCFileRewindList
	err        error
}

type fileRewindResultMsg struct {
	generation uint64
	result     protocol.RPCFileRewindResult
	err        error
}

func (m *Model) startFileRewind() (tea.Model, tea.Cmd) {
	if m.busy || m.app == nil || m.app.Agent.IsRunning() {
		m.pushLine(styleError.Render("rewind: wait for the current turn to finish"))
		return m, nil
	}
	m.rewind = fileRewindState{open: true, loading: "loading file changes…"}
	m.compVisible = false
	m.pickerGeneration++
	generation, application, ctx := m.pickerGeneration, m.app, m.ctx
	return m, func() tea.Msg {
		list, err := application.FileRewindTurns(ctx, protocol.RPCFileRewindListParams{})
		return fileRewindListMsg{generation: generation, list: list, err: err}
	}
}

func (m *Model) applyFileRewindList(msg fileRewindListMsg) {
	if msg.generation != m.pickerGeneration || !m.rewind.open {
		return
	}
	m.rewind.loading = ""
	if msg.err != nil || len(msg.list.Turns) == 0 {
		m.rewind = fileRewindState{}
		if msg.err != nil {
			m.pushLine(styleError.Render("rewind: " + msg.err.Error()))
		} else {
			m.pushLine(styleFooter.Render("rewind: Snow's file tools have not changed any files in this session"))
		}
		return
	}
	m.rewind.turns = msg.list.Turns
	m.layout()
}

func (m *Model) applyFileRewindResult(msg fileRewindResultMsg) {
	if msg.generation != m.pickerGeneration || !m.rewind.open {
		return
	}
	m.rewind.loading = ""
	if msg.err != nil {
		m.rewind = fileRewindState{}
		m.pushLine(styleError.Render("rewind: " + msg.err.Error()))
		return
	}
	if !msg.result.Committed {
		m.rewind.preview = &msg.result
		m.rewind.offset = 0
		m.layout()
		return
	}
	m.rewind = fileRewindState{}
	changed, skipped := countFileRewind(msg.result)
	m.lastStatus = fmt.Sprintf("rewound %d %s", changed, plural(changed, "file", "files"))
	lines := []string{m.lastStatus + "; use /rewind again to undo"}
	if changed == 0 {
		m.lastStatus = "no files rewound"
		lines[0] = m.lastStatus
	}
	if skipped > 0 {
		lines = append(lines, fmt.Sprintf("kept %d:", skipped))
		for _, file := range msg.result.Files {
			if file.Action == protocol.FileRewindSkip {
				lines = append(lines, "  "+fileRewindLine(file))
			}
		}
	}
	m.pushLine(styleFooter.Render(strings.Join(lines, "\n")))
}

func countFileRewind(result protocol.RPCFileRewindResult) (changed, skipped int) {
	for _, file := range result.Files {
		if file.Action.Changes() {
			changed++
		} else if file.Action == protocol.FileRewindSkip {
			skipped++
		}
	}
	return changed, skipped
}

func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

func fileRewindLine(file protocol.RPCFileRewindFile) string {
	verb := map[protocol.FileRewindAction]string{
		protocol.FileRewindRestore: "restore", protocol.FileRewindRecreate: "bring back",
		protocol.FileRewindRemove: "delete", protocol.FileRewindUnchanged: "no change", protocol.FileRewindSkip: "keep",
	}[file.Action]
	line := fmt.Sprintf("%-10s %s", verb, sanitizeTerminalText(file.Path))
	if file.Reason != "" {
		line += " (" + sanitizeTerminalText(file.Reason) + ")"
	}
	return line
}

func (m *Model) handleFileRewindKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	action := pickerKeyActionWithMap(msg, m.keys)
	if m.rewind.loading != "" {
		return m, nil
	}
	if m.rewind.preview == nil {
		if next, handled := movePicker(m.rewind.index, len(m.rewind.turns), action, m.treePickerVisibleItems()); handled && action != pickerAccept && action != pickerClose {
			m.rewind.index = next
			return m, nil
		}
	} else if next, handled := movePicker(m.rewind.offset, len(m.rewind.preview.Files), action, m.treePickerVisibleItems()); handled && action != pickerAccept && action != pickerClose {
		m.rewind.offset = next
		return m, nil
	}
	if action == pickerClose {
		if m.rewind.preview != nil {
			m.rewind.preview = nil
			return m, nil
		}
		m.rewind = fileRewindState{}
		return m, nil
	}
	if action != pickerAccept {
		return m, nil
	}
	m.pickerGeneration++
	generation, application, ctx := m.pickerGeneration, m.app, m.ctx
	if preview := m.rewind.preview; preview != nil {
		if changed, _ := countFileRewind(*preview); changed == 0 {
			return m, nil
		}
		params := protocol.RPCFileRewindCommitParams{SessionID: preview.SessionID, TurnID: preview.TurnID, Revision: preview.Revision}
		m.rewind.loading = "rewinding files…"
		return m, func() tea.Msg {
			result, err := application.CommitFileRewind(ctx, params)
			return fileRewindResultMsg{generation: generation, result: result, err: err}
		}
	}
	turn := m.rewind.turns[m.rewind.index]
	m.rewind.loading = "checking files…"
	return m, func() tea.Msg {
		result, err := application.PreviewFileRewind(ctx, protocol.RPCFileRewindPreviewParams{TurnID: turn.TurnID})
		return fileRewindResultMsg{generation: generation, result: result, err: err}
	}
}

func (m *Model) renderFileRewind() string {
	card := selectionCard{title: "Rewind files to before…", loading: m.rewind.loading, footer: "↑/↓ choose · Enter review · Esc cancel"}
	if preview := m.rewind.preview; preview != nil {
		changed, skipped := countFileRewind(*preview)
		card.title = fmt.Sprintf("Rewind %d %s?", changed, plural(changed, "file", "files"))
		card.footer = "Enter rewind · Esc back"
		if changed == 0 {
			card.title = "Nothing to rewind"
			card.footer = "Esc back"
		}
		card.detail = "Covers Snow's write and edit tools only, not Bash, plugins or MCP. The chat is unchanged."
		if skipped > 0 {
			card.detail = fmt.Sprintf("%d kept to protect changes Snow cannot undo. ", skipped) + card.detail
		}
		for _, file := range preview.Files {
			card.items = append(card.items, fileRewindLine(file))
		}
		card.selected = m.rewind.offset
		return m.renderSelectionCard(card)
	}
	for _, turn := range m.rewind.turns {
		label := sanitizeTerminalText(turn.Label)
		if label == "" {
			label = "(no text)"
		}
		if turn.Rewind {
			label = "Rewind of: " + label
		}
		card.items = append(card.items, fmt.Sprintf("%s · %d %s · %s", time.UnixMilli(turn.ChangedAt).Format("Jan 2 15:04"), turn.Files, plural(turn.Files, "file", "files"), label))
	}
	card.selected = m.rewind.index
	return m.renderSelectionCard(card)
}
