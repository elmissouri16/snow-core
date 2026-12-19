package acp

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	// maxReplayMessages bounds how much of a long conversation is shown again.
	maxReplayMessages = 4000
	// maxRawInput keeps large file contents out of the raw argument view; they
	// are shown as a diff instead.
	maxRawInput = 64 << 10
)

// stream shows the work of one agent in one editor session.
type stream struct {
	server *server
	id     sdk.SessionId
	cwd    string
	// messages returns the agent's stored messages.
	messages  func() ([]protocol.Message, error)
	toolCalls toolCalls
	// compaction identifies the summary being written.
	compaction sdk.CompactionId
	// subagent finds the session of a subagent that a tool call names.
	subagent func(target string) (sdk.SessionId, bool)
}

func (s *stream) send(update sdk.SessionUpdate) error { return s.server.update(s.id, update) }

// onEvent sends one agent event. Events arrive in order, one at a time.
func (c *conversation) onEvent(event protocol.AgentEvent) {
	switch {
	case event.Agent != nil || event.Type == protocol.EvSubagentMessage:
		c.onChildEvent(event)
	case !c.live.Load() || event.Snapshot:
	case event.Type == protocol.EvUsage:
		if event.Usage != nil {
			c.sendUsage(*event.Usage)
		}
	case event.Type == protocol.EvModelChanged || event.Type == protocol.EvModeChanged:
		c.sendChangedOptions()
	case event.Type == protocol.EvProviderRetry:
		if retry := event.ProviderRetry; retry != nil {
			c.notice(sdk.NoticeSeverityWarning, "The model request failed. Trying again",
				fmt.Sprintf("%s: attempt %d of %d in %s", retry.Provider, retry.Attempt, retry.MaxAttempts, time.Duration(retry.DelayMS)*time.Millisecond))
		}
	default:
		c.stream.onEvent(event)
	}
}

func (s *stream) onEvent(event protocol.AgentEvent) {
	switch event.Type {
	case protocol.EvTextDelta, protocol.EvPlanDelta:
		_ = s.send(sdk.UpdateAgentMessageText(event.Text))
	case protocol.EvThinkingDelta:
		_ = s.send(sdk.UpdateAgentThoughtText(event.Text))
	case protocol.EvPlanUpdate:
		if event.PlanUpdate != nil {
			_ = s.send(s.planUpdate(event.PlanUpdate.Plan))
		}
	case protocol.EvCompactionStarted, protocol.EvCompactionDone:
		s.sendCompaction(event)
	case protocol.EvToolStart:
		if hiddenTool(event.ToolName) {
			return
		}
		_, updates := s.toolCalls.announce(event.ToolCallID, s.liveCall(event), sdk.ToolCallStatusInProgress)
		for _, update := range updates {
			_ = s.send(update)
		}
	case protocol.EvToolEnd:
		if hiddenTool(event.ToolName) {
			return
		}
		call := s.liveCall(event)
		// Calls refused before they ran have no start event.
		_, updates := s.toolCalls.announce(event.ToolCallID, call, sdk.ToolCallStatusInProgress)
		output := event.Message
		if event.ToolResult != nil {
			output = event.ToolResult.Text
		}
		result := call.result(event.ToolOutput, output, event.IsError)
		if call.subagent != "" && s.subagent != nil {
			if id, known := s.subagent(call.subagent); known {
				result.content = append(result.content, sdk.ToolCallContent{Session: &sdk.ToolCallContentSession{Type: "session", SessionId: id}})
			}
		}
		updates = append(updates, s.toolCalls.complete(event.ToolCallID, result, event.IsError))
		for _, update := range updates {
			_ = s.send(update)
		}
	}
}

// sendCompaction reports that earlier messages are being summarized.
func (s *stream) sendCompaction(event protocol.AgentEvent) {
	if session := s.server.client.Session; session == nil || session.Compaction == nil {
		return
	}
	update := &sdk.SessionCompactionUpdate{SessionUpdate: "compaction_update", Status: sdk.CompactionStatusInProgress}
	switch {
	case event.Type == protocol.EvCompactionStarted:
		s.compaction = sdk.CompactionId(fmt.Sprintf("compaction-%d", time.Now().UnixNano()))
	case event.Message == context.Canceled.Error():
		update.Status = sdk.CompactionStatusCancelled
	case event.IsError:
		update.Status, update.Error = sdk.CompactionStatusFailed, sdk.PatchSet(event.Message)
	case event.Compaction != nil && event.Compaction.SummarizedMessages == 0:
		// Nothing was old enough, so the context did not change.
		update.Status = sdk.CompactionStatusCancelled
	default:
		update.Status = sdk.CompactionStatusCompleted
		if event.Compaction != nil && event.Compaction.Summary != "" {
			update.Summary = sdk.PatchSet([]sdk.ContentBlock{sdk.TextBlock(event.Compaction.Summary)})
		}
	}
	update.CompactionId = s.compaction
	_ = s.send(sdk.SessionUpdate{CompactionUpdate: update})
}

// hiddenTool reports tools whose effect has its own place in the editor.
func hiddenTool(name string) bool { return name == "update_plan" }

func (c *conversation) sendUsage(usage protocol.Usage) {
	window := c.app.Agent.Model().ContextWindow
	if window <= 0 {
		return
	}
	used := usage.Total
	if used == 0 {
		used = usage.Input + usage.Output
	}
	update := &sdk.SessionUsageUpdate{SessionUpdate: "usage_update", Used: int64(used), Size: int64(window)}
	if cost := c.cost(); cost != nil {
		update.Cost = cost
	}
	_ = c.send(sdk.SessionUpdate{UsageUpdate: update})
}

// cost returns what the conversation and its subagents cost so far, when the
// provider reports prices in one currency.
func (c *conversation) cost() *sdk.Cost {
	total, err := c.app.Agent.Usage()
	if err != nil || total.Cost == nil || total.Cost.Currency == "" {
		return nil
	}
	amount := total.Cost.Total
	if children, err := c.app.SubagentUsage(); err != nil || children.CostCurrencyConflict {
		return nil
	} else if children.Cost != nil {
		if children.Cost.Currency != total.Cost.Currency {
			return nil
		}
		amount += children.Cost.Total
	}
	return &sdk.Cost{Amount: amount, Currency: total.Cost.Currency}
}

// liveCall describes a running tool. Agent events omit arguments, so they come
// from the stored assistant message, read once per batch of calls.
func (c *stream) liveCall(event protocol.AgentEvent) toolCall {
	arguments, ok := c.toolCalls.arguments(event.ToolCallID)
	if !ok {
		if messages, err := c.messages(); err == nil {
			for _, message := range slices.Backward(messages) {
				if message.Role == protocol.RoleAssistant {
					c.toolCalls.remember(message)
					break
				}
			}
		}
		arguments, _ = c.toolCalls.arguments(event.ToolCallID)
	}
	return describeTool(c.cwd, event.ToolName, arguments)
}

// replay sends a stored conversation to the editor.
func (c *conversation) replay(ctx context.Context) error {
	messages, err := c.app.Agent.Messages()
	if err != nil {
		return internalError(err)
	}
	if len(messages) > maxReplayMessages {
		messages = messages[len(messages)-maxReplayMessages:]
		if err := c.send(sdk.UpdateAgentMessageText("*Earlier messages are not shown here. Snow still has them.*\n\n")); err != nil {
			return err
		}
	}
	calls := make(map[string]toolCall)
	ids := make(map[string]sdk.ToolCallId)
	var replayed toolCalls
	for _, message := range messages {
		if err := ctx.Err(); err != nil {
			return sdk.NewRequestCancelled(nil)
		}
		id := sdk.Ptr(sdk.MessageId(message.ID))
		var updates []sdk.SessionUpdate
		switch message.Role {
		case protocol.RoleUser:
			for _, block := range message.Content {
				var update sdk.SessionUpdate
				switch block.Type {
				case protocol.BlockText:
					update = sdk.UpdateUserMessageText(block.Text)
				case protocol.BlockImage:
					update = sdk.UpdateUserMessage(sdk.ImageBlock(base64.StdEncoding.EncodeToString(block.Data), block.MIMEType))
				default:
					continue
				}
				update.UserMessageChunk.MessageId = id
				updates = append(updates, update)
			}
		case protocol.RoleAssistant:
			for _, block := range message.Content {
				switch block.Type {
				case protocol.BlockThinking:
					update := sdk.UpdateAgentThoughtText(block.Text)
					update.AgentThoughtChunk.MessageId = id
					updates = append(updates, update)
				case protocol.BlockText, protocol.BlockPlan:
					update := sdk.UpdateAgentMessageText(block.Text)
					update.AgentMessageChunk.MessageId = id
					updates = append(updates, update)
				case protocol.BlockToolCall:
					if hiddenTool(block.Name) {
						continue
					}
					call := describeTool(c.cwd, block.Name, block.Arguments)
					callID, started := replayed.announce(block.ToolCallID, call, sdk.ToolCallStatusInProgress)
					calls[block.ToolCallID], ids[block.ToolCallID] = call, callID
					updates = append(updates, started...)
				}
			}
		case protocol.RoleTool:
			call, ok := calls[message.ToolCallID]
			if !ok {
				continue
			}
			delete(calls, message.ToolCallID)
			display, output := "", ""
			if message.ToolDisplay != nil {
				display = message.ToolDisplay.Output
			}
			if message.PublicToolResult != nil {
				output = message.PublicToolResult.Text
			}
			updates = append(updates, replayed.complete(message.ToolCallID, call.result(display, output, message.IsError), message.IsError))
		}
		for _, update := range updates {
			if err := c.send(update); err != nil {
				return err
			}
		}
	}
	for _, update := range replayed.finish() {
		if err := c.send(update); err != nil {
			return err
		}
	}
	return nil
}

func (s *stream) planUpdate(steps []protocol.PlanStep) sdk.SessionUpdate {
	entries := make([]sdk.PlanEntry, 0, len(steps))
	for _, step := range steps {
		entries = append(entries, sdk.PlanEntry{
			Content: step.Step, Status: sdk.PlanEntryStatus(step.Status), Priority: sdk.PlanEntryPriorityMedium,
		})
	}
	if s.server.client.Plan != nil {
		return sdk.SessionUpdate{PlanUpdate: &sdk.SessionPlanUpdate{SessionUpdate: "plan_update",
			Plan: sdk.PlanUpdateContent{Items: &sdk.PlanUpdateContentItems{Type: "items", PlanId: "plan", Entries: entries}}}}
	}
	return sdk.UpdatePlan(entries...)
}

// toolCalls maps provider tool-call IDs, which some providers reuse, to IDs
// that are unique within the conversation.
type toolCalls struct {
	mu     sync.Mutex
	used   map[string]bool
	active map[string]activeCall
	args   map[string]json.RawMessage
}

type activeCall struct {
	id     sdk.ToolCallId
	status sdk.ToolCallStatus
	// terminal is set while the editor shows the output itself.
	terminal bool
}

// reserve keeps new calls from reusing an ID of the stored conversation.
func (t *toolCalls) reserve(messages []protocol.Message) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, message := range messages {
		for _, block := range message.Content {
			if block.Type == protocol.BlockToolCall {
				t.allocate(block.ToolCallID)
			}
		}
	}
}

func (t *toolCalls) allocate(providerID string) string {
	if t.used == nil {
		t.used = make(map[string]bool)
	}
	id := providerID
	for n := 2; t.used[id] || id == ""; n++ {
		id = fmt.Sprintf("%s#%d", providerID, n)
	}
	t.used[id] = true
	return id
}

// announce returns the editor's ID for a call and the updates that bring it to
// status: a new entry the first time, a change of status after that.
func (t *toolCalls) announce(providerID string, call toolCall, status sdk.ToolCallStatus) (sdk.ToolCallId, []sdk.SessionUpdate) {
	t.mu.Lock()
	defer t.mu.Unlock()
	current, ok := t.active[providerID]
	if ok && current.status == status {
		return current.id, nil
	}
	if t.active == nil {
		t.active = make(map[string]activeCall)
	}
	if ok {
		current.status = status
		t.active[providerID] = current
		return current.id, []sdk.SessionUpdate{sdk.UpdateToolCall(current.id, sdk.WithUpdateStatus(status))}
	}
	id := sdk.ToolCallId(t.allocate(providerID))
	t.active[providerID] = activeCall{id: id, status: status}
	update := sdk.StartToolCall(id, call.title, sdk.WithStartName(call.name), sdk.WithStartKind(call.kind),
		sdk.WithStartStatus(status), sdk.WithStartLocations(call.locations))
	update.ToolCall.RawInput = call.rawInput
	return id, []sdk.SessionUpdate{update}
}

// id returns the editor's ID of a running call.
func (t *toolCalls) id(providerID string) (sdk.ToolCallId, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	call, ok := t.active[providerID]
	return call.id, ok
}

// terminal shows a terminal as the output of a running call.
func (t *toolCalls) terminal(providerID string, terminal sdk.TerminalId) (sdk.SessionUpdate, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	call, ok := t.active[providerID]
	if !ok {
		return sdk.SessionUpdate{}, false
	}
	call.terminal = true
	t.active[providerID] = call
	return sdk.UpdateToolCall(call.id, sdk.WithUpdateContent([]sdk.ToolCallContent{sdk.ToolTerminalRef(string(terminal))})), true
}

func (t *toolCalls) complete(providerID string, result toolResult, failed bool) sdk.SessionUpdate {
	t.mu.Lock()
	defer t.mu.Unlock()
	current := t.active[providerID]
	delete(t.active, providerID)
	delete(t.args, providerID)
	status := sdk.ToolCallStatusCompleted
	if failed {
		status = sdk.ToolCallStatusFailed
	}
	options := []sdk.ToolCallUpdateOpt{sdk.WithUpdateStatus(status)}
	if !current.terminal {
		options = append(options, sdk.WithUpdateContent(result.content))
	}
	if len(result.locations) > 0 {
		options = append(options, sdk.WithUpdateLocations(result.locations))
	}
	return sdk.UpdateToolCall(current.id, options...)
}

// finish fails every call that will get no result, such as after Stop.
func (t *toolCalls) finish() []sdk.SessionUpdate {
	t.mu.Lock()
	defer t.mu.Unlock()
	var updates []sdk.SessionUpdate
	for _, providerID := range slices.Sorted(maps.Keys(t.active)) {
		updates = append(updates, sdk.UpdateToolCall(t.active[providerID].id, sdk.WithUpdateStatus(sdk.ToolCallStatusFailed)))
	}
	t.active, t.args = nil, nil
	return updates
}

func (t *toolCalls) remember(message protocol.Message) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.args == nil {
		t.args = make(map[string]json.RawMessage)
	}
	for _, block := range message.Content {
		if block.Type == protocol.BlockToolCall {
			t.args[block.ToolCallID] = block.Arguments
		}
	}
}

func (t *toolCalls) arguments(providerID string) (json.RawMessage, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	arguments, ok := t.args[providerID]
	return arguments, ok
}

// toolCall is what the editor shows for one tool invocation.
type toolCall struct {
	name, title string
	kind        sdk.ToolKind
	path        string
	locations   []sdk.ToolCallLocation
	rawInput    json.RawMessage
	// proposal is what an approval shows: the change or command, in full.
	proposal []sdk.ToolCallContent
	// subagent names the agent that the call works with.
	subagent string
}

type toolResult struct {
	content   []sdk.ToolCallContent
	locations []sdk.ToolCallLocation
}

func describeTool(cwd, name string, arguments json.RawMessage) toolCall {
	call := toolCall{name: name, title: name, kind: sdk.ToolKindOther}
	if len(arguments) <= maxRawInput && json.Valid(arguments) {
		call.rawInput = arguments
	}
	var input struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		OldStr  string `json:"old_str"`
		NewStr  string `json:"new_str"`
		Command string `json:"command"`
		Pattern string `json:"pattern"`
		URL     string `json:"url"`
		Name    string `json:"name"`
		Target  string `json:"target"`
	}
	// Arguments of plugin and MCP tools can give these names other types.
	_ = json.Unmarshal(arguments, &input)
	if input.Path != "" {
		call.path = input.Path
		if !filepath.IsAbs(call.path) {
			call.path = filepath.Join(cwd, call.path)
		}
	}
	switch name {
	case "read":
		call.title, call.kind = "Read "+input.Path, sdk.ToolKindRead
	case "edit":
		call.title, call.kind = "Edit "+input.Path, sdk.ToolKindEdit
		call.proposal = []sdk.ToolCallContent{sdk.ToolDiffContent(call.path, input.NewStr, input.OldStr)}
	case "write":
		call.title, call.kind = "Write "+input.Path, sdk.ToolKindEdit
		call.proposal = []sdk.ToolCallContent{sdk.ToolDiffContent(call.path, input.Content)}
	case "grep", "glob":
		call.title, call.kind = "Search for "+input.Pattern, sdk.ToolKindSearch
	case "search_tools", "session_search":
		call.kind = sdk.ToolKindSearch
	case "webfetch":
		call.title, call.kind = "Fetch "+input.URL, sdk.ToolKindFetch
	case "bash", "process_start":
		call.title, call.kind = input.Command, sdk.ToolKindExecute
		call.proposal = []sdk.ToolCallContent{fenced("sh", input.Command)}
	case "spawn_agent":
		call.title, call.subagent = "Start subagent "+input.Name, input.Name
	case "followup_task", "send_message":
		call.title, call.subagent = "Message subagent "+input.Target, input.Target
	case "interrupt_agent", "close_agent":
		call.title, call.subagent = "Stop subagent "+input.Target, input.Target
	case "ask_user", "request_user_input":
		call.title = "Ask you a question"
	case "wait_agent":
		call.title = "Wait for subagents"
	}
	if strings.TrimSpace(call.title) == "" {
		call.title = name
	}
	switch name {
	case "read", "edit", "write":
		if call.path != "" {
			call.locations = []sdk.ToolCallLocation{{Path: call.path}}
		}
	}
	return call
}

// reviewContent lists what Snow knows about a request that needs approval.
// Values come from the model, so they are fenced rather than read as Markdown.
func reviewContent(request protocol.PermissionRequest, showArguments bool) []sdk.ToolCallContent {
	var content []sdk.ToolCallContent
	if request.EffectsTruncated || request.CapabilitiesTruncated || request.PathsTruncated {
		content = append(content, sdk.ToolContent(sdk.TextBlock("Snow's analysis was shortened. Review the request itself.")))
	}
	if request.Unknown {
		content = append(content, sdk.ToolContent(sdk.TextBlock("Snow cannot tell everything this will do.")))
	}
	if showArguments && len(request.Args) > 0 {
		content = append(content, fenced("json", string(request.Args)))
	}
	var lines []string
	if reason := strings.TrimSpace(request.Reason); reason != "" {
		lines = append(lines, reason)
	}
	for _, effect := range request.Effects {
		line := "- " + cmp.Or(effect.Operation, effect.Type)
		if effect.Resource != "" {
			line += ": " + effect.Resource
		}
		if effect.Dynamic {
			line += " (decided when it runs)"
		}
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	if len(lines) > 0 {
		content = append(content, fenced("", strings.Join(lines, "\n")))
	}
	return content
}

// result converts a finished call. display is Snow's own preview, which holds
// the diff of an edit; output is the text the tool returned.
func (c toolCall) result(display, output string, failed bool) toolResult {
	if !failed && (c.name == "edit" || c.name == "write") {
		if content, locations, ok := parseDiff(c.path, display); ok {
			return toolResult{content: content, locations: locations}
		}
		// A new file has no diff preview, so show what was written.
		if c.name == "write" {
			return toolResult{content: c.proposal}
		}
	}
	if strings.TrimSpace(output) == "" {
		return toolResult{content: []sdk.ToolCallContent{}}
	}
	return toolResult{content: []sdk.ToolCallContent{fenced("", output)}}
}

// fenced keeps the editor from reading tool text as Markdown.
func fenced(language, text string) sdk.ToolCallContent {
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return sdk.ToolContent(sdk.TextBlock(fence + language + "\n" + strings.TrimSuffix(text, "\n") + "\n" + fence))
}

var diffLine = regexp.MustCompile(`^([-+ ])(\d+) (.*)$`)

// parseDiff turns Snow's numbered diff preview into one ACP diff per changed
// region. It reports false for a shortened preview, which would misstate the
// change.
func parseDiff(path, preview string) ([]sdk.ToolCallContent, []sdk.ToolCallLocation, bool) {
	var content []sdk.ToolCallContent
	var locations []sdk.ToolCallLocation
	var before, after []string
	line := int64(0)
	flush := func() {
		if len(before)+len(after) > 0 {
			content = append(content, sdk.ToolDiffContent(path, strings.Join(after, "\n")+"\n", strings.Join(before, "\n")+"\n"))
			locations = append(locations, sdk.ToolCallLocation{Path: path, Line: sdk.Ptr(max(line, 1))})
		}
		before, after, line = nil, nil, 0
	}
	for text := range strings.SplitSeq(strings.TrimSuffix(preview, "\n"), "\n") {
		if text == "..." {
			flush()
			continue
		}
		match := diffLine.FindStringSubmatch(text)
		if match == nil {
			return nil, nil, false
		}
		number, err := strconv.ParseInt(match[2], 10, 64)
		if err != nil {
			return nil, nil, false
		}
		if line == 0 && match[1] != " " {
			line = number
		}
		if match[1] != "+" {
			before = append(before, match[3])
		}
		if match[1] != "-" {
			after = append(after, match[3])
		}
	}
	flush()
	return content, locations, len(content) > 0
}
