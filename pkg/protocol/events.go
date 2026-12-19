package protocol

import (
	"encoding/json"
	"slices"
)

// AgentEventType enumerates cross-surface agent events emitted by the core.
// These are the only observation channel for TUI / SDK / print / RPC.
type AgentEventType string

const (
	EvPluginSessionChanged AgentEventType = "plugin_session_changed"
	EvSessionUpdated       AgentEventType = "session_updated"
	EvRunStatsUpdated      AgentEventType = "run_stats_updated"
	EvTextDelta            AgentEventType = "text_delta"
	EvThinkingDelta        AgentEventType = "thinking_delta"
	EvToolStart            AgentEventType = "tool_start"
	EvToolProgress         AgentEventType = "tool_progress"
	EvToolEnd              AgentEventType = "tool_end"
	EvToolRouting          AgentEventType = "tool_routing"
	EvPermissionRequest    AgentEventType = "permission_request"
	EvUserInputRequest     AgentEventType = "user_input_request"
	EvUsage                AgentEventType = "usage"
	EvProviderRetry        AgentEventType = "provider_retry"
	EvQueueUpdated         AgentEventType = "queue_updated"
	EvTurnDone             AgentEventType = "turn_done"
	EvError                AgentEventType = "error"
	EvAborted              AgentEventType = "aborted"
	EvModelChanged         AgentEventType = "model_changed"
	EvModeChanged          AgentEventType = "mode_changed"
	EvPlanStarted          AgentEventType = "plan_started"
	EvPlanDelta            AgentEventType = "plan_delta"
	EvPlanCompleted        AgentEventType = "plan_completed"
	EvPlanUpdate           AgentEventType = "plan_update"
	EvCompactionStarted    AgentEventType = "compaction_started"
	EvCompactionDone       AgentEventType = "compaction_done"
	EvThreadGoalUpdated    AgentEventType = "thread_goal_updated"
	EvSubagentStarted      AgentEventType = "subagent_started"
	EvSubagentStatus       AgentEventType = "subagent_status"
	EvSubagentMessage      AgentEventType = "subagent_message"
	EvSubagentActivity     AgentEventType = "subagent_activity"
)

// KnownAgentEventTypes returns every normalized event type in protocol order.
func KnownAgentEventTypes() []AgentEventType {
	return []AgentEventType{
		EvPluginSessionChanged,
		EvSessionUpdated,
		EvRunStatsUpdated,
		EvTextDelta,
		EvThinkingDelta,
		EvToolStart,
		EvToolProgress,
		EvToolEnd,
		EvToolRouting,
		EvPermissionRequest,
		EvUserInputRequest,
		EvUsage,
		EvProviderRetry,
		EvQueueUpdated,
		EvTurnDone,
		EvError,
		EvAborted,
		EvModelChanged,
		EvModeChanged,
		EvPlanStarted,
		EvPlanDelta,
		EvPlanCompleted,
		EvPlanUpdate,
		EvCompactionStarted,
		EvCompactionDone,
		EvThreadGoalUpdated,
		EvSubagentStarted,
		EvSubagentStatus,
		EvSubagentMessage,
		EvSubagentActivity,
	}
}

// ToolProgress is emitted by tools running through the agent.
type ToolProgress struct {
	ToolCallID string `json:"tool_call_id"`
	Name       string `json:"name"`
	Message    string `json:"message,omitempty"`
	Done       bool   `json:"done"`
	IsError    bool   `json:"is_error,omitzero"`
}

// ToolRouting describes one automatic or model-requested deferred-tool search.
// ToolIDs is bounded by the agent; the raw user query is never included.
type ToolRouting struct {
	Trigger        string   `json:"trigger"`
	ToolIDs        []string `json:"tool_ids,omitempty"`
	CandidateCount int      `json:"candidate_count"`
	SelectedCount  int      `json:"selected_count"`
	ExposedCount   int      `json:"exposed_count"`
	SchemaBytes    int      `json:"schema_bytes"`
	LatencyMS      int64    `json:"latency_ms"`
	Fallback       bool     `json:"fallback,omitzero"`
}

// ProviderRetry describes a nonterminal provider recovery wait. Message text is
// deliberately excluded so raw provider diagnostics cannot leak through the
// normalized event stream.
type ProviderRetry struct {
	Provider     string `json:"provider"`
	Kind         string `json:"kind"`
	Phase        string `json:"phase"`
	Attempt      int    `json:"attempt"`
	MaxAttempts  int    `json:"max_attempts"`
	DelayMS      int64  `json:"delay_ms"`
	ElapsedMS    int64  `json:"elapsed_ms"`
	MaxElapsedMS int64  `json:"max_elapsed_ms"`
}

// ToolResultPreview is public tool-result text, bounded to 8 KiB of valid UTF-8
// with terminal control characters removed (except newline and tab). It contains
// only explicit text blocks from the tool-result message, never private display
// details, thinking, provider continuity, images, arguments, or plugin metadata.
// A nil preview means unavailable or suppressed for private tool results; an
// empty Text is a valid public result. Public text is not automatically scrubbed
// for credentials or other task-output secrets. Consumers must render it as text.
type ToolResultPreview struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

// AgentEvent is a single event delivered to subscribers.
type AgentEvent struct {
	Type AgentEventType `json:"type"`

	Text       string `json:"text,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
	ToolName   string `json:"tool_name,omitempty"`
	Message    string `json:"message,omitempty"` // error / progress text / tool path
	// ToolArguments holds a call's arguments on tool_start and tool_end, for
	// observers in this process only. It is never serialized.
	ToolArguments string `json:"-"`
	// ToolOutput is a bounded preview of a completed tool result for UIs and
	// SDK consumers. The complete result remains in the session message.
	PluginSessionChanged *PluginSessionChanged `json:"plugin_session_changed,omitempty"`
	PluginView           *PluginNode           `json:"plugin_view,omitempty"`
	ToolOutput           string                `json:"tool_output,omitempty"`
	// ToolResult is the strict public-text preview on tool_end. ToolOutput is
	// the legacy UI preview and may instead contain private display details.
	ToolResult *ToolResultPreview `json:"tool_result,omitempty"`
	// ToolDurationMS is populated on tool_end when timing is available.
	ToolDurationMS int64 `json:"tool_duration_ms,omitzero"`
	// ToolProgress carries structured progress emitted by a running tool.
	ToolProgress  *ToolProgress           `json:"tool_progress,omitempty"`
	ToolRouting   *ToolRouting            `json:"tool_routing,omitempty"`
	ProviderRetry *ProviderRetry          `json:"provider_retry,omitempty"`
	Usage         *Usage                  `json:"usage,omitempty"`
	Model         *Model                  `json:"model,omitempty"`
	Mode          *CollaborationModeState `json:"mode,omitempty"`
	Plan          *PlanItem               `json:"plan,omitempty"`
	PlanUpdate    *PlanUpdate             `json:"plan_update,omitempty"`
	Compaction    *CompactionResult       `json:"compaction,omitempty"`
	Permission    *Permission             `json:"permission,omitempty"`
	UserInput     *UserInputRequest       `json:"user_input,omitempty"`
	QueueControl  *QueueControl           `json:"queue_control,omitempty"`
	Queue         *InputQueue             `json:"queue,omitempty"`
	ThreadGoal    *ThreadGoalUpdate       `json:"thread_goal,omitempty"`
	// Agent correlates ordinary child stream/tool/usage events. Root events keep
	// this nil for backward compatibility. Lifecycle snapshots use Subagent.
	Agent        *AgentRef      `json:"agent,omitempty"`
	Subagent     *SubagentState `json:"subagent,omitempty"`
	AgentMessage *AgentMessage  `json:"agent_message,omitempty"`
	GoalRunID    string         `json:"goal_run_id,omitempty"`
	TurnID       string         `json:"turn_id,omitempty"`
	TurnOrigin   string         `json:"turn_origin,omitempty"`
	TurnSequence uint64         `json:"turn_sequence,omitzero"`
	RootEpoch    uint64         `json:"root_epoch,omitzero"`
	// Snapshot marks state published to initialize observers after restore or a
	// session switch, rather than a lifecycle transition that just occurred.
	Snapshot       bool `json:"snapshot,omitzero"`
	GoalContinuing bool `json:"goal_continuing,omitzero"`
	IsError        bool `json:"is_error,omitzero"`
}

// Clone returns a fully independent event for one observer. Event subscribers
// are isolation boundaries: mutating one callback's payload must not affect
// later SDK, plugin, RPC, or TUI observers.
func (e AgentEvent) Clone() AgentEvent {
	out := e
	if e.ToolResult != nil {
		out.ToolResult = new(*e.ToolResult)
	}
	if e.PluginSessionChanged != nil {
		out.PluginSessionChanged = new(*e.PluginSessionChanged)
	}
	out.PluginView = e.PluginView.Clone()
	if e.ToolProgress != nil {
		v := *e.ToolProgress
		out.ToolProgress = &v
	}
	if e.ToolRouting != nil {
		v := *e.ToolRouting
		v.ToolIDs = slices.Clone(e.ToolRouting.ToolIDs)
		out.ToolRouting = &v
	}
	if e.ProviderRetry != nil {
		v := *e.ProviderRetry
		out.ProviderRetry = &v
	}
	out.Usage = e.Usage.Clone()
	if e.Model != nil {
		v := e.Model.Clone()
		out.Model = &v
	}
	if e.Mode != nil {
		v := *e.Mode
		out.Mode = &v
	}
	if e.Plan != nil {
		v := *e.Plan
		out.Plan = &v
	}
	out.PlanUpdate = e.PlanUpdate.Clone()
	if e.Compaction != nil {
		v := *e.Compaction
		out.Compaction = &v
	}
	if e.Permission != nil {
		v := *e.Permission
		v.Request.Args = append(json.RawMessage(nil), e.Permission.Request.Args...)
		if e.Permission.Request.Plugin != nil {
			v.Request.Plugin = new(*e.Permission.Request.Plugin)
		}
		v.Request.Paths = slices.Clone(e.Permission.Request.Paths)
		v.Request.Effects = slices.Clone(e.Permission.Request.Effects)
		v.Request.Capabilities = slices.Clone(e.Permission.Request.Capabilities)
		out.Permission = &v
	}
	if e.UserInput != nil {
		v := *e.UserInput
		v.Questions = make([]UserInputQuestion, len(e.UserInput.Questions))
		for i, question := range e.UserInput.Questions {
			v.Questions[i] = question
			v.Questions[i].Options = slices.Clone(question.Options)
		}
		out.UserInput = &v
	}
	out.Queue = e.Queue.Clone()
	out.QueueControl = e.QueueControl.Clone()
	out.ThreadGoal = e.ThreadGoal.Clone()
	out.Agent = e.Agent.Clone()
	out.Subagent = e.Subagent.Clone()
	out.AgentMessage = e.AgentMessage.Clone()
	return out
}

// PermissionEffect is a bounded public summary of one inferred tool effect.
type PermissionEffect struct {
	Type       string `json:"type"`
	Capability string `json:"capability"`
	Operation  string `json:"operation,omitempty"`
	Resource   string `json:"resource,omitempty"`
	Command    string `json:"command,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Confidence string `json:"confidence,omitempty"`
	Dynamic    bool   `json:"dynamic,omitzero"`
}

// PermissionRequest is embedded in permission_request events. ID uniquely
// identifies one interaction so a host can correlate a reply to a specific
// request even when the root and subagents ask concurrently (they are still
// serialized FIFO).
type PermissionRequest struct {
	Plugin                *PluginOrigin      `json:"plugin,omitempty"`
	ID                    string             `json:"id"`
	Tool                  string             `json:"tool"`
	Args                  json.RawMessage    `json:"args"`
	Paths                 []string           `json:"paths,omitempty"`
	Risk                  string             `json:"risk"`
	Reason                string             `json:"reason,omitempty"`
	Effects               []PermissionEffect `json:"effects,omitempty"`
	Capabilities          []string           `json:"capabilities,omitempty"`
	Unknown               bool               `json:"unknown,omitzero"`
	Rememberable          bool               `json:"rememberable,omitzero"`
	EffectsTruncated      bool               `json:"effects_truncated,omitzero"`
	CapabilitiesTruncated bool               `json:"capabilities_truncated,omitzero"`
	PathsTruncated        bool               `json:"paths_truncated,omitzero"`
	ScopeLabel            string             `json:"scope_label,omitempty"`
}

// PermissionDecision is a trusted host's response to an interactive request.
type PermissionDecision string

const (
	PermissionAllow        PermissionDecision = "allow"
	PermissionAllowSession PermissionDecision = "allow_session"
	PermissionAllowAlways  PermissionDecision = "allow_always"
	PermissionDeny         PermissionDecision = "deny"
)

// PermissionResponse correlates one trusted-host decision to its request.
type PermissionResponse struct {
	RequestID string             `json:"request_id"`
	Decision  PermissionDecision `json:"decision"`
}

// Permission is the resolved view for a permission_request event.
type Permission struct {
	Request PermissionRequest `json:"request"`
}
