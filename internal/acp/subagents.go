package acp

import (
	"cmp"
	"context"
	"slices"
	"strings"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// child is a subagent shown as its own session. The editor can watch and stop
// it, and nothing else.
type child struct {
	stream
	path   protocol.AgentPath
	parent sdk.SessionId
	// taskShown is only used by the goroutine that delivers events.
	taskShown bool
}

// child returns the session of a subagent the editor knows, or nil.
func (c *conversation) child(agent *protocol.AgentRef) *child {
	if agent == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.children[agent.ThreadID]
}

// onChildEvent shows subagent work. Its events can arrive between prompts,
// because a subagent can outlive the turn that started it.
func (c *conversation) onChildEvent(event protocol.AgentEvent) {
	if c.server.client.Subagents == nil || event.Snapshot {
		return
	}
	if event.Type == protocol.EvSubagentMessage {
		if event.AgentMessage != nil {
			c.sendMessage(*event.AgentMessage)
		}
		return
	}
	current := c.child(event.Agent)
	if current == nil {
		if current = c.announceChild(event); current == nil {
			return
		}
	}
	if event.Type != protocol.EvSubagentStatus || event.Subagent == nil {
		switch event.Type {
		case protocol.EvTextDelta, protocol.EvThinkingDelta, protocol.EvToolStart:
			c.sendTask(current)
		}
		current.onEvent(event)
		return
	}
	var state sdk.StateUpdate
	switch event.Subagent.Status {
	case protocol.AgentRunning:
		state.Running = &sdk.StateUpdateRunning{State: "running"}
	case protocol.AgentCompleted:
		state.Idle = &sdk.StateUpdateIdle{EndTurn: &sdk.StateUpdateIdleEndTurn{State: "idle", StopReason: "end_turn"}}
	case protocol.AgentInterrupted, protocol.AgentShutdown:
		state.Idle = &sdk.StateUpdateIdle{Cancelled: &sdk.StateUpdateIdleCancelled{State: "idle", StopReason: "cancelled"}}
	case protocol.AgentErrored:
		state.Idle = &sdk.StateUpdateIdle{Error: &sdk.StateUpdateIdleError{State: "idle", StopReason: "error",
			Error: &sdk.Error{Code: sdk.ErrorCode{InternalError: sdk.Ptr(sdk.ErrorCodeInternalError(sdk.NewInternalError(nil).Code))}, Message: cmp.Or(event.Subagent.Error, "the subagent failed")}}}
	default:
		return
	}
	if state.Idle != nil {
		for _, update := range current.toolCalls.finish() {
			_ = current.send(update)
		}
	}
	c.sendChildState(current, state)
}

// announceChild introduces a subagent to the editor. One whose parent is not
// known stays hidden, because the editor needs the right place for it.
func (c *conversation) announceChild(event protocol.AgentEvent) *child {
	if event.Agent == nil || event.Agent.ThreadID == "" {
		return nil
	}
	agent := *event.Agent
	parent, known := c.sessionOf(agent.ParentPath)
	if !known {
		return nil
	}
	added := &child{path: agent.Path, parent: parent, stream: stream{server: c.server, id: sdk.SessionId(agent.ThreadID), cwd: c.cwd}}
	added.subagent = func(target string) (sdk.SessionId, bool) { return c.subagentNear(agent.Path, target) }
	added.messages = func() ([]protocol.Message, error) {
		ctx, cancel := context.WithTimeout(c.done, settleTimeout)
		defer cancel()
		return c.app.SubagentMessages(ctx, string(agent.Path))
	}
	update := &sdk.SessionSubagentUpdate{
		SessionUpdate: "subagent_update", SessionId: added.id,
		Title:        sdk.PatchSet(cmp.Or(agent.Nickname, lastPart(agent.Path))),
		Capabilities: sdk.PatchSet(sdk.SubagentSessionCapabilities{Cancel: &sdk.SessionCancelCapabilities{}}),
	}
	if agent.Role != "" {
		update.Description = sdk.PatchSet("Role: " + agent.Role)
	}
	if err := c.server.update(parent, sdk.SessionUpdate{SubagentUpdate: update}); err != nil {
		return nil
	}
	c.mu.Lock()
	if c.children == nil {
		c.children = make(map[string]*child)
	}
	c.children[agent.ThreadID] = added
	c.mu.Unlock()
	if state := event.Subagent; state != nil && state.Model != "" {
		_ = added.send(sdk.SessionUpdate{ConfigOptionUpdate: &sdk.SessionConfigOptionUpdate{
			SessionUpdate: "config_option_update", ConfigOptions: childOptions(*state),
		}})
	}
	return added
}

// childOptions shows a subagent's fixed settings: each has one choice.
func childOptions(state protocol.SubagentState) []sdk.SessionConfigOption {
	fixed := func(id sdk.SessionConfigId, name string, category sdk.SessionConfigOptionCategory, value, label string) sdk.SessionConfigOption {
		return selectOption(id, name, category, value, []sdk.SessionConfigSelectOption{{Value: sdk.SessionConfigValueId(value), Name: label}})
	}
	options := []sdk.SessionConfigOption{
		fixed(optionModel, "Model", sdk.SessionConfigOptionCategoryModel, modelValue(protocol.Model{Provider: state.Provider, ID: state.Model}), state.Model),
	}
	if state.Thinking != "" {
		options = append(options, fixed(optionThinking, "Thinking", sdk.SessionConfigOptionCategoryThoughtLevel, string(state.Thinking), string(state.Thinking)))
	}
	return options
}

// subagentNear finds a subagent by the name or path that another agent used.
func (c *conversation) subagentNear(caller protocol.AgentPath, target string) (sdk.SessionId, bool) {
	path, err := protocol.ResolveAgentPath(caller, target)
	if err != nil || path == protocol.RootAgentPath {
		return "", false
	}
	return c.sessionOf(path)
}

func lastPart(path protocol.AgentPath) string {
	return string(path)[strings.LastIndexByte(string(path), '/')+1:]
}

func (c *conversation) sendChildState(target *child, state sdk.StateUpdate) {
	_ = c.server.update(target.parent, sdk.SessionUpdate{SubagentUpdate: &sdk.SessionSubagentUpdate{
		SessionUpdate: "subagent_update", SessionId: target.id, State: sdk.PatchSet(state),
	}})
}

// sendTask shows what a subagent was first asked to do. Snow has no event for
// it, but stores it before the subagent's first output.
func (c *conversation) sendTask(target *child) {
	if target.taskShown {
		return
	}
	target.taskShown = true
	messages, err := target.messages()
	if err != nil {
		return
	}
	for _, message := range slices.Backward(messages) {
		if message.Role != protocol.RoleUser {
			continue
		}
		var blocks []sdk.ContentBlock
		for _, block := range message.Content {
			if block.Type == protocol.BlockText && block.Text != "" {
				blocks = append(blocks, sdk.TextBlock(block.Text))
			}
		}
		_ = target.send(sdk.SessionUpdate{SessionMessage: &sdk.SessionUpdateSessionMessage{
			SessionUpdate: "session_message", MessageId: sdk.MessageId(message.ID), Content: sdk.PatchSet(blocks),
			SenderSessionId: sdk.PatchSet(target.parent), RecipientSessionId: sdk.PatchSet(target.id),
		}})
		return
	}
}

// sendMessage shows a message between agents where it was received.
func (c *conversation) sendMessage(message protocol.AgentMessage) {
	author, known := c.sessionOf(message.Author)
	recipient, found := c.sessionOf(message.Recipient)
	if !found {
		return
	}
	update := &sdk.SessionUpdateSessionMessage{
		SessionUpdate: "session_message", MessageId: sdk.MessageId(message.ID), RecipientSessionId: sdk.PatchSet(recipient),
		Content: sdk.PatchSet([]sdk.ContentBlock{sdk.TextBlock(message.Content)}),
	}
	if known {
		update.SenderSessionId = sdk.PatchSet(author)
	}
	_ = c.server.update(recipient, sdk.SessionUpdate{SessionMessage: update})
}

func (c *conversation) sessionOf(path protocol.AgentPath) (sdk.SessionId, bool) {
	if path == protocol.RootAgentPath {
		return c.id, true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, child := range c.children {
		if child.path == path {
			return child.id, true
		}
	}
	return "", false
}

// findChild looks up a subagent session in every open conversation.
func (s *server) findChild(id sdk.SessionId) (*conversation, *child) {
	s.mu.Lock()
	open := make([]*conversation, 0, len(s.conversations))
	for _, c := range s.conversations {
		open = append(open, c)
	}
	s.mu.Unlock()
	for _, c := range open {
		if found := c.child(&protocol.AgentRef{ThreadID: string(id)}); found != nil {
			return c, found
		}
	}
	return nil, nil
}
