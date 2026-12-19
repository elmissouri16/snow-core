package acp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/agent"
	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/auth"
	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	optionMode     sdk.SessionConfigId = "mode"
	optionModel    sdk.SessionConfigId = "model"
	optionThinking sdk.SessionConfigId = "thinking"

	// catalogTimeout bounds how long opening a conversation waits for the
	// models of other signed-in providers. Slow providers are left out.
	catalogTimeout = 5 * time.Second

	// maxPendingUpdates bounds updates waiting for a slow editor.
	maxPendingUpdates = 4096
)

// conversation is one editor session and the Snow runtime behind it.
type conversation struct {
	stream
	app *app.App
	// setup is the request that opened this conversation.
	setup setup

	unsubscribe func()
	evicted     func() error
	release     context.CancelFunc

	// turn admits one prompt at a time; done ends that prompt on close.
	turn   chan struct{}
	done   context.Context
	finish context.CancelFunc
	// live forwards agent events only while a prompt owns them.
	live atomic.Bool
	// outbox separates the event bus, which drops a subscriber that stalls for
	// a second, from an editor that may pause for longer.
	outbox chan func()

	mu    sync.Mutex
	title string
	// options are the ones the editor last received.
	options []sdk.SessionConfigOption
	// children are the subagents the editor knows, by thread ID.
	children map[string]*child
}

func newConversation(ctx context.Context, s *server, path string, request setup) (_ *conversation, retErr error) {
	servers, err := mcpServers(request.servers)
	if err != nil {
		return nil, err
	}
	c := &conversation{stream: stream{server: s, cwd: request.cwd}, setup: request, turn: make(chan struct{}, 1), unsubscribe: func() {}, outbox: make(chan func(), maxPendingUpdates)}
	c.subagent = func(target string) (sdk.SessionId, bool) { return c.subagentNear(protocol.RootAgentPath, target) }
	c.done, c.finish = context.WithCancel(s.ctx)
	runtimeCtx, release := context.WithCancel(context.WithoutCancel(s.ctx))
	c.release = release

	opts := s.opts
	opts.CWD, opts.SessionPath, opts.RequireExistingSession = request.cwd, path, path != ""
	opts.ExtraRoots = request.extra
	opts.Editor = c.editor()
	add, replace, err := request.systemPrompt()
	if err != nil {
		return nil, err
	}
	opts.AppendSystemPrompt = add
	if replace != "" {
		opts.SystemPrompt = replace
	}
	opts.MCPServers = append(slices.Clone(opts.MCPServers), servers...)
	opts.PermissionHandler = c.askPermission
	if elicitation := s.client.Elicitation; elicitation != nil && elicitation.Form != nil {
		opts.UserInputHandler = c.askQuestions
	} else {
		opts.NoUserInput = true
	}
	// Goals run on without a prompt, which an editor can neither show nor stop.
	opts.ManagedExplicitGoals = true

	// The runtime outlives this request, but a cancelled request stops startup.
	stopStartup := context.AfterFunc(ctx, release)
	stopShutdown := context.AfterFunc(s.ctx, release)
	a, err := app.New(runtimeCtx, opts)
	stopped := !stopStartup()
	stopShutdown()
	if err != nil {
		release()
		c.finish()
		return nil, startError(err)
	}
	c.app = a
	defer func() {
		if retErr != nil {
			logCleanup(c.close())
		}
	}()
	if stopped {
		return nil, sdk.NewRequestCancelled(nil)
	}
	for _, diagnostic := range a.Diagnostics {
		fmt.Fprintf(os.Stderr, "config warning: %s: %s\n", diagnostic.Path, diagnostic.Message)
	}
	if err := signedIn(ctx, a); err != nil {
		return nil, err
	}
	id, _, err := a.Agent.SessionIdentity()
	if err != nil {
		return nil, internalError(err)
	}
	c.id = sdk.SessionId(id)
	c.messages = a.Agent.Messages
	go c.deliver()
	c.unsubscribe, c.evicted = a.Agent.SubscribeMonitored(func(event protocol.AgentEvent) {
		select {
		case c.outbox <- func() { c.onEvent(event) }:
		case <-c.done.Done():
		}
	})
	if err := a.ReadySubagents(); err != nil {
		return nil, internalError(err)
	}
	a.StartPluginExtensions()

	catalogCtx, cancel := context.WithTimeout(ctx, catalogTimeout)
	defer cancel()
	// A provider that cannot be listed is only missing from the model menu.
	_, _ = a.LoadProviderCatalogs(catalogCtx)
	if path != "" {
		messages, err := a.Agent.Messages()
		if err != nil {
			return nil, internalError(err)
		}
		c.toolCalls.reserve(messages)
		c.restoreModel(catalogCtx, messages)
	}
	c.applyOptions(ctx, request.options)
	return c, nil
}

// restoreModel continues a stored conversation with the model that last
// answered in it, unless the command line chose one.
func (c *conversation) restoreModel(ctx context.Context, messages []protocol.Message) {
	if c.server.opts.Model != "" || c.server.opts.Provider != "" {
		return
	}
	for _, message := range slices.Backward(messages) {
		if message.Role != protocol.RoleAssistant || message.Provider == "" || message.Model == "" {
			continue
		}
		if active := c.app.Agent.Model(); active.Provider != message.Provider || active.ID != message.Model {
			_ = c.selectModel(ctx, message.Provider, message.Model)
		}
		return
	}
}

func (c *conversation) busy() bool { return len(c.turn) > 0 }

func (c *conversation) close() error {
	c.finish()
	c.abort()
	// A prompt that ignores cancellation must not keep the editor waiting;
	// closing the app below stops it.
	select {
	case c.turn <- struct{}{}:
	case <-time.After(settleTimeout):
	}
	c.unsubscribe()
	err := c.app.Close()
	c.release()
	return err
}

func (c *conversation) abort() {
	ctx, cancel := context.WithTimeout(context.Background(), settleTimeout)
	defer cancel()
	_ = c.app.Agent.AbortContext(ctx)
}

// prompt runs one turn or command. All updates reach the editor before it
// returns.
func (c *conversation) prompt(ctx context.Context, text string, images []protocol.ContentBlock) (sdk.PromptResponse, error) {
	stopped := func(reason sdk.StopReason) (sdk.PromptResponse, error) {
		return sdk.PromptResponse{StopReason: reason}, nil
	}
	select {
	case c.turn <- struct{}{}:
	case <-ctx.Done():
		return stopped(sdk.StopReasonCancelled)
	case <-c.done.Done():
		return stopped(sdk.StopReasonCancelled)
	}
	defer func() { <-c.turn }()
	if len(images) > 0 && !c.app.Agent.Model().SupportsVision {
		return sdk.PromptResponse{}, invalidParams("The selected model cannot read images. Choose another model or remove the image.")
	}
	if err := c.evicted(); err != nil {
		return sdk.PromptResponse{}, internalError(err)
	}
	before, _ := c.app.Agent.Usage()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(c.done, cancel)()
	ctx, outcome := agent.CapturePromptOutcome(ctx)

	c.live.Store(true)
	err := c.work(text, images)(ctx)
	cancelled := ctx.Err() != nil || errors.Is(err, context.Canceled) || err == nil && outcome.ProviderAborted()
	if cancelled {
		// Also stop child agents that the turn started.
		c.abort()
	}
	// A stopped turn still reports what it did. The output timeout bounds this
	// wait when the editor is stuck.
	c.drain(context.WithoutCancel(ctx))
	c.live.Store(false)
	for _, update := range c.toolCalls.finish() {
		_ = c.send(update)
	}
	c.sendSummary()
	c.sendChangedOptions()

	if evicted := c.evicted(); evicted != nil {
		return sdk.PromptResponse{}, internalError(evicted)
	}
	var response sdk.PromptResponse
	if after, usageErr := c.app.Agent.Usage(); usageErr == nil {
		response.Usage = usageSince(before, after)
	}
	switch {
	case cancelled:
		response.StopReason = sdk.StopReasonCancelled
	case err == nil:
		response.StopReason = sdk.StopReasonEndTurn
	case errors.Is(err, agent.ErrMaxTurns):
		response.StopReason = sdk.StopReasonMaxTurnRequests
	case errors.Is(err, auth.ErrLoginRequired):
		return sdk.PromptResponse{}, authRequired(c.app.Agent.Model().Provider)
	default:
		return sdk.PromptResponse{}, internalError(err)
	}
	return response, nil
}

func (c *conversation) deliver() {
	for {
		select {
		case send := <-c.outbox:
			send()
		case <-c.done.Done():
			return
		}
	}
}

// drain waits until published events have been sent to the editor.
func (c *conversation) drain(ctx context.Context) {
	if err := c.app.Agent.DrainEvents(ctx); err != nil {
		return
	}
	sent := make(chan struct{})
	select {
	case c.outbox <- func() { close(sent) }:
	case <-ctx.Done():
		return
	case <-c.done.Done():
		return
	}
	select {
	case <-sent:
	case <-ctx.Done():
	case <-c.done.Done():
	}
}

// sendSummary reports the title, which settles after the turn.
func (c *conversation) sendSummary() {
	if title, err := c.app.Agent.SessionTitle(); err == nil && title != "" {
		c.mu.Lock()
		changed := title != c.title
		c.title = title
		c.mu.Unlock()
		if changed {
			_ = c.send(sdk.SessionUpdate{SessionInfoUpdate: &sdk.SessionSessionInfoUpdate{
				SessionUpdate: "session_info_update", Title: sdk.PatchSet(title),
			}})
		}
	}
}

// usageSince returns the tokens of one turn, or nil when it used none.
func usageSince(before, after protocol.Usage) *sdk.Usage {
	if after.Requests <= before.Requests && after.Total <= before.Total {
		return nil
	}
	input, output := int64(after.Input-before.Input), int64(after.Output-before.Output)
	return &sdk.Usage{
		InputTokens: input, OutputTokens: output, TotalTokens: input + output,
		CachedReadTokens: sdk.Ptr(int64(after.CacheRead - before.CacheRead)), CachedWriteTokens: sdk.Ptr(int64(after.CacheWrite - before.CacheWrite)),
		ThoughtTokens: sdk.Ptr(int64(after.Reasoning - before.Reasoning)),
	}
}

// reportOptions returns the options for a response and remembers them.
func (c *conversation) reportOptions() []sdk.SessionConfigOption {
	options := c.configOptions()
	c.mu.Lock()
	c.options = options
	c.mu.Unlock()
	return options
}

// sendChangedOptions reports options that changed without a request from the
// editor, such as by a plugin.
func (c *conversation) sendChangedOptions() {
	c.mu.Lock()
	sent := c.options
	c.mu.Unlock()
	options := c.reportOptions()
	if reflect.DeepEqual(sent, options) {
		return
	}
	_ = c.sendMode()
	_ = c.send(sdk.SessionUpdate{ConfigOptionUpdate: &sdk.SessionConfigOptionUpdate{
		SessionUpdate: "config_option_update", ConfigOptions: options,
	}})
}

func (c *conversation) sendMode() error {
	return c.send(sdk.SessionUpdate{CurrentModeUpdate: &sdk.SessionCurrentModeUpdate{
		SessionUpdate: "current_mode_update", CurrentModeId: c.modes().CurrentModeId,
	}})
}

// applyOptions sets the values an editor chose in advance. Values that no
// longer apply are ignored, as the protocol asks.
func (c *conversation) applyOptions(ctx context.Context, options []sdk.InitialSessionConfigOption) {
	for _, option := range options {
		if option.ValueId != nil {
			_ = c.setOption(ctx, option.ValueId.ConfigId, string(option.ValueId.Value))
		}
	}
}

const (
	choiceOnce         sdk.PermissionOptionId = "allow"
	choiceConversation sdk.PermissionOptionId = "allow_session"
	choiceDeny         sdk.PermissionOptionId = "deny"
)

// askPermission resolves one Snow approval in the editor. Anything but an
// offered allow choice denies the request.
func (c *conversation) askPermission(ctx context.Context, request protocol.PermissionRequest) (protocol.PermissionResponse, error) {
	response := protocol.PermissionResponse{RequestID: request.ID, Decision: protocol.PermissionDeny}
	// Show the reasoning that led here before the question.
	c.drain(ctx)
	origin := permission.RequestOrigin(ctx)
	call := describeTool(c.cwd, request.Tool, request.Args)
	// A subagent that the editor does not show asks in its conversation.
	target, shown := &c.stream, c.child(origin.Agent)
	if shown != nil {
		target = &shown.stream
		c.sendChildState(shown, sdk.StateUpdate{RequiresAction: &sdk.StateUpdateRequiresAction{State: "requires_action"}})
		defer c.sendChildState(shown, sdk.StateUpdate{Running: &sdk.StateUpdateRunning{State: "running"}})
	}
	hidden := origin.Agent != nil && shown == nil
	var callID sdk.ToolCallId
	if !hidden {
		var updates []sdk.SessionUpdate
		callID, updates = target.toolCalls.announce(origin.ToolCallID, call, sdk.ToolCallStatusPending)
		for _, update := range updates {
			if err := target.send(update); err != nil {
				return response, err
			}
		}
	} else {
		callID = sdk.ToolCallId(fmt.Sprintf("subagent:%s:%s", origin.Agent.Path, request.ID))
		call.title = fmt.Sprintf("Subagent %s: %s", origin.Agent.Path, call.title)
	}
	options := []sdk.PermissionOption{{OptionId: choiceOnce, Name: "Allow once", Kind: sdk.PermissionOptionKindAllowOnce}}
	if request.Rememberable {
		scope := cmp.Or(request.ScopeLabel, request.Tool)
		options = append(options, sdk.PermissionOption{
			OptionId: choiceConversation, Name: "Allow " + scope + " for this conversation", Kind: sdk.PermissionOptionKindAllowAlways,
		})
	}
	options = append(options, sdk.PermissionOption{OptionId: choiceDeny, Name: "Deny", Kind: sdk.PermissionOptionKindRejectOnce})

	content := append(slices.Clone(call.proposal), reviewContent(request, len(call.proposal) == 0)...)
	result, err := c.server.conn.RequestPermission(ctx, sdk.RequestPermissionRequest{
		SessionId: target.id, Options: options,
		ToolCall: sdk.ToolCallUpdate{
			ToolCallId: callID, Title: sdk.PatchSet(call.title), Kind: sdk.PatchSet(call.kind),
			Status: sdk.PatchSet(sdk.ToolCallStatusPending), Content: sdk.PatchSet(content),
			Locations: sdk.PatchSet(call.locations), RawInput: sdk.PatchSet(call.rawInput),
		},
	})
	if err != nil {
		return response, err
	}
	if selected := result.Outcome.Selected; selected != nil {
		switch {
		case selected.OptionId == choiceOnce:
			response.Decision = protocol.PermissionAllow
		case selected.OptionId == choiceConversation && request.Rememberable:
			response.Decision = protocol.PermissionAllowSession
		}
	}
	if hidden {
		// Its later tool events stay inside Snow, so settle its entry.
		status := sdk.ToolCallStatusCompleted
		if response.Decision == protocol.PermissionDeny {
			status = sdk.ToolCallStatusFailed
		}
		_ = c.send(sdk.UpdateToolCall(callID, sdk.WithUpdateStatus(status)))
	}
	return response, nil
}

func (c *conversation) modes() *sdk.SessionModeState {
	return &sdk.SessionModeState{
		CurrentModeId: sdk.SessionModeId(cmp.Or(c.app.Agent.Mode(), protocol.ModeDefault)),
		AvailableModes: []sdk.SessionMode{
			{Id: sdk.SessionModeId(protocol.ModeDefault), Name: "Default", Description: sdk.Ptr("Read, edit, and run commands")},
			{Id: sdk.SessionModeId(protocol.ModePlan), Name: "Plan", Description: sdk.Ptr("Explore and plan without changing files")},
		},
	}
}

func (c *conversation) configOptions() []sdk.SessionConfigOption {
	modes := c.modes()
	modeOptions := make([]sdk.SessionConfigSelectOption, 0, len(modes.AvailableModes))
	for _, mode := range modes.AvailableModes {
		modeOptions = append(modeOptions, sdk.SessionConfigSelectOption{
			Value: sdk.SessionConfigValueId(mode.Id), Name: mode.Name, Description: mode.Description,
		})
	}
	options := []sdk.SessionConfigOption{selectOption(optionMode, "Mode", sdk.SessionConfigOptionCategoryMode, string(modes.CurrentModeId), modeOptions)}

	active := c.app.Agent.Model()
	current := modelValue(active)
	var modelOptions []sdk.SessionConfigSelectOption
	for _, model := range c.models() {
		modelOptions = append(modelOptions, sdk.SessionConfigSelectOption{
			Value: sdk.SessionConfigValueId(modelValue(model)), Name: cmp.Or(model.DisplayName, model.ID), Description: sdk.Ptr(model.Provider),
		})
	}
	options = append(options, selectOption(optionModel, "Model", sdk.SessionConfigOptionCategoryModel, current, modelOptions))

	if levels := active.SupportedThinkingLevels(); len(levels) > 0 {
		thinking := protocol.NormalizeThinkingLevel(c.app.Agent.Thinking())
		levels = append([]protocol.ThinkingLevel{protocol.ThinkingOff}, levels...)
		if !slices.Contains(levels, thinking) {
			levels = append(levels, thinking)
		}
		var values []sdk.SessionConfigSelectOption
		for i, level := range levels {
			if !slices.Contains(levels[:i], level) {
				values = append(values, sdk.SessionConfigSelectOption{Value: sdk.SessionConfigValueId(level), Name: string(level)})
			}
		}
		options = append(options, selectOption(optionThinking, "Thinking", sdk.SessionConfigOptionCategoryThoughtLevel, string(thinking), values))
	}
	return options
}

func selectOption(id sdk.SessionConfigId, name string, category sdk.SessionConfigOptionCategory, current string, values []sdk.SessionConfigSelectOption) sdk.SessionConfigOption {
	ungrouped := sdk.SessionConfigSelectOptionsUngrouped(values)
	option := sdk.NewSessionConfigOptionSelect(sdk.SessionConfigValueId(current), sdk.SessionConfigSelectOptions{Ungrouped: &ungrouped})
	option.Select.Id, option.Select.Name, option.Select.Category = id, name, &category
	return option
}

func modelValue(model protocol.Model) string { return model.Provider + "/" + model.ID }

// models lists every loaded model once, always including the active one.
func (c *conversation) models() []protocol.Model {
	_, active, catalog := c.app.ActiveModelsSnapshot()
	seen := make(map[string]bool)
	var out []protocol.Model
	for _, model := range slices.Concat([]protocol.Model{active}, catalog, c.app.SubagentModels()) {
		if value := modelValue(model); !seen[value] {
			seen[value] = true
			out = append(out, model)
		}
	}
	slices.SortStableFunc(out, func(a, b protocol.Model) int { return cmp.Compare(a.Provider, b.Provider) })
	return out
}

func (c *conversation) setOption(ctx context.Context, id sdk.SessionConfigId, value string) error {
	if c.busy() {
		return sdk.NewRequestError(-32600, "Snow is still working. Stop it or wait before changing this.", nil)
	}
	var err error
	switch id {
	case optionMode:
		mode, parseErr := protocol.ParseCollaborationMode(value)
		if parseErr != nil {
			return invalidParams("unknown mode")
		}
		err = c.app.Agent.SetMode(mode)
	case optionModel:
		provider, model, ok := strings.Cut(value, "/")
		if !ok || !slices.ContainsFunc(c.models(), func(m protocol.Model) bool { return m.Provider == provider && m.ID == model }) {
			return invalidParams("unknown model")
		}
		err = c.selectModel(ctx, provider, model)
	case optionThinking:
		level, parseErr := protocol.ParseThinkingLevel(value)
		if parseErr != nil || !c.app.Agent.Model().SupportsThinkingLevel(level) {
			return invalidParams("the selected model does not support this thinking level")
		}
		err = c.app.Agent.SetThinking(level)
	default:
		return invalidParams("unknown option")
	}
	if err != nil {
		return internalError(err)
	}
	return nil
}

// selectModel changes this conversation only; saved defaults stay as they are.
func (c *conversation) selectModel(ctx context.Context, provider, id string) error {
	model, err := c.app.ResolveProviderModel(ctx, provider, id)
	if err != nil {
		return err
	}
	level := protocol.NormalizeThinkingLevel(c.app.Agent.Thinking())
	if !model.SupportsThinkingLevel(level) {
		level = protocol.NormalizeThinkingLevel(model.DefaultThinking)
	}
	if !model.SupportsThinkingLevel(level) {
		level = protocol.ThinkingOff
	}
	return c.app.SetProviderModelThinkingContext(ctx, provider, model, level)
}
