package tui

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	permissionCommandRows   = 6
	permissionDiffLineLimit = 2000
	permissionDiffContext   = 2
)

// permissionCardState is what the user has done with the current request.
type permissionCardState struct {
	scroll int
	typing bool // writing what the agent should do instead
	note   string
}

func (m *Model) permissionWrapped(text string, width int) []string {
	return strings.Split(xansi.Hardwrap(xansi.Wordwrap(text, width, ""), width, true), "\n")
}

func permissionCommand(req *protocol.PermissionRequest) string {
	var args struct {
		Command string `json:"command"`
	}
	if jsonv2.Unmarshal(req.Args, &args) != nil {
		return ""
	}
	return strings.TrimSpace(args.Command)
}

// permissionProjectChoice offers to keep an approval only when the card shows
// all of what would be allowed again.
func (m *Model) permissionProjectChoice() (permissionPickerChoice, bool) {
	req := m.permRequest
	if req == nil || req.Plugin != nil || m.app == nil {
		return permissionPickerChoice{}, false
	}
	command, ok := permission.ProjectRuleTarget(req.Tool, req.Args)
	if !ok {
		return permissionPickerChoice{}, false
	}
	choice := permissionPickerChoice{permChoiceProject, "Always allow " + req.Tool + " here", "saved for this project"}
	if command == "" {
		return choice, true
	}
	geometry := m.permissionCardGeometry()
	rows := m.permissionWrapped("Command: "+permissionInlineText(permissionCommand(req)), geometry.innerWidth)
	if len([]rune(command)) > permissionCommandRuneLimit || len(rows) > min(permissionCommandRows, max(1, geometry.innerHeight-9)) {
		return permissionPickerChoice{}, false
	}
	choice.name = "Always allow this command here"
	return choice, true
}

// permissionChangeLines renders what a write or edit would do, from its
// arguments, one diff line per element.
func permissionChangeLines(req *protocol.PermissionRequest) (title string, lines []string) {
	var args struct {
		Path    string  `json:"path"`
		OldStr  string  `json:"old_str"`
		NewStr  string  `json:"new_str"`
		All     bool    `json:"replace_all"`
		Content *string `json:"content"`
	}
	if jsonv2.Unmarshal(req.Args, &args) != nil || args.Path == "" {
		return "", nil
	}
	split := func(s string) []string {
		if s == "" {
			return nil
		}
		return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	}
	add := func(marker string, values []string) {
		for _, value := range values {
			if len(lines) == permissionDiffLineLimit {
				lines = append(lines, "  … more lines not shown")
			}
			if len(lines) > permissionDiffLineLimit {
				return
			}
			lines = append(lines, marker+strings.ReplaceAll(value, "\t", "    "))
		}
	}
	switch {
	case req.Tool == "write" && args.Content != nil:
		content := split(*args.Content)
		add("+ ", content)
		return fmt.Sprintf("Write %s (%d lines)", args.Path, len(content)), lines
	case req.Tool == "edit":
		before, after := split(args.OldStr), split(args.NewStr)
		head := 0
		for head < len(before) && head < len(after) && before[head] == after[head] {
			head++
		}
		tail := 0
		for tail < len(before)-head && tail < len(after)-head && before[len(before)-1-tail] == after[len(after)-1-tail] {
			tail++
		}
		add("  ", before[max(0, head-permissionDiffContext):head])
		add("- ", before[head:len(before)-tail])
		add("+ ", after[head:len(after)-tail])
		add("  ", before[len(before)-tail:len(before)-tail+min(tail, permissionDiffContext)])
		title = "Edit " + args.Path
		if args.All {
			title += " (every occurrence)"
		}
		return title, lines
	}
	return "", nil
}

// permissionChangeRows fits the change into budget rows, scrolled by the card.
func (m *Model) permissionChangeRows(title string, lines []string, width, budget int) []string {
	rows := []string{truncatePermissionLine(permissionInlineText(title), width)}
	var wrapped []string
	for _, line := range lines {
		marker := line[:2]
		for _, part := range m.permissionWrapped(permissionInlineText(line[2:]), max(1, width-2)) {
			switch marker {
			case "+ ":
				wrapped = append(wrapped, styleDiffAdd.Render(marker+part))
			case "- ":
				wrapped = append(wrapped, styleDiffDel.Render(marker+part))
			default:
				wrapped = append(wrapped, styleHeaderDim.Render(marker+part))
			}
		}
	}
	space := budget - 1
	if space <= 0 {
		return rows[:min(len(rows), budget)]
	}
	if len(wrapped) <= space {
		return append(rows, wrapped...)
	}
	space-- // the position row
	m.permCard.scroll = min(max(0, m.permCard.scroll), len(wrapped)-space)
	start := m.permCard.scroll
	rows = append(rows, wrapped[start:start+space]...)
	return append(rows, styleFooter.Render(truncatePermissionLine(fmt.Sprintf("lines %d–%d of %d · PgUp/PgDn", start+1, start+space, len(wrapped)), width)))
}

func (m *Model) permissionNoteRows(width int) []string {
	note := m.permissionWrapped("> "+permissionInlineText(m.permCard.note)+"▌", width)
	if len(note) > 4 {
		note = note[len(note)-4:]
	}
	return append([]string{styleTool.Render("Tell the agent what to do instead:")}, note...)
}

// handlePermissionNote edits the instruction that replaces a denied call.
func (m *Model) handlePermissionNote(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Code == tea.KeyEscape:
		m.permCard.typing = false
	case msg.Code == tea.KeyEnter:
		return m, m.denyWithNote()
	case msg.Code == tea.KeyBackspace:
		if runes := []rune(m.permCard.note); len(runes) > 0 {
			m.permCard.note = string(runes[:len(runes)-1])
		}
	case msg.Code == 'u' && msg.Mod.Contains(tea.ModCtrl):
		m.permCard.note = ""
	case msg.Text != "":
		m.permCard.note += msg.Text
	}
	return m, nil
}

// denyWithNote queues the instruction before denying, so it reaches the model
// together with the denial.
func (m *Model) denyWithNote() tea.Cmd {
	note := strings.TrimSpace(m.permCard.note)
	m.permChoice = permChoiceDeny
	if note == "" || m.app == nil || m.asker == nil {
		m.resolvePermission()
		return nil
	}
	queue := m.submitQueuedInput(note, note, protocol.QueuedInputSteer)
	asker := m.asker
	m.permPending, m.permRequest, m.permAgent = false, nil, nil
	m.permCard = permissionCardState{}
	m.pushLine(styleFooter.Render("permission: deny, with instructions"))
	return func() tea.Msg {
		queued := queue()
		_ = asker.Respond(permission.DecisionDeny)
		return queued
	}
}
