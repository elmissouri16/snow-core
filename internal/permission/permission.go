// Package permission implements the ask/allow/deny decision service that
// gates mutating and exec tools.
package permission

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"sync"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// Mode is the permission policy.
type Mode string

const (
	ModeAsk   Mode = "ask"
	ModeAllow Mode = "allow"
	ModeDeny  Mode = "deny"
)

// Risk classifies a tool request.
type Risk string

const (
	RiskRead  Risk = "read"
	RiskWrite Risk = "write"
	RiskExec  Risk = "exec"
	RiskNet   Risk = "network"
	// RiskDelegate starts additional paid model work. It is distinct from OS
	// execution so exposure and remembered decisions remain narrowly scoped.
	RiskDelegate Risk = "delegate"
)

// Request describes a tool invocation for authorization.
type Request struct {
	Plugin       *protocol.PluginOrigin `json:"plugin,omitempty"`
	Tool         string                 `json:"tool"`
	Args         json.RawMessage        `json:"args"`
	Paths        []string               `json:"paths,omitempty"`
	Risk         Risk                   `json:"risk"`
	Reason       string                 `json:"reason,omitempty"`
	Agent        *protocol.AgentRef     `json:"agent,omitempty"`
	Effects      []Effect               `json:"effects,omitempty"`
	Capabilities []Capability           `json:"capabilities,omitempty"`
	Unknown      bool                   `json:"unknown,omitzero"`
	Rememberable bool                   `json:"rememberable,omitzero"`
	ScopeKey     string                 `json:"-"`
	ScopeLabel   string                 `json:"scope_label,omitempty"`
	// Sandboxed marks an invocation the operating system confines, so ask mode
	// runs it without a prompt. Deny mode and remembered denials still apply.
	Sandboxed bool `json:"-"`
	// NeedsApproval makes allow mode ask too.
	NeedsApproval bool `json:"-"`
	// ToolCallID names the provider tool call that needs this decision. Hosts
	// read it with RequestOrigin; it is not part of the public request.
	ToolCallID string `json:"-"`
}

// Decision is the authorization outcome.
type Decision string

const (
	DecisionAllow        Decision = "allow"
	DecisionDeny         Decision = "deny"
	DecisionAllowSession Decision = "allow_session"
	DecisionAllowAlways  Decision = "allow_always"
)

// Asker resolves interactive ask-mode requests. The TUI and SDK provide
// implementations; headless callers use a deny-by-default asker.
type Asker interface {
	Ask(ctx context.Context, req Request) (Decision, error)
}

// DenyAll is an Asker that always denies (safe headless default).
type DenyAll struct{}

// Ask implements Asker.
func (DenyAll) Ask(context.Context, Request) (Decision, error) { return DecisionDeny, nil }

// Service is the permission gate used by the agent loop and tools.
type Service interface {
	Mode() Mode
	SetMode(Mode)
	// Authorize returns the decision for req, blocking on the Asker when mode
	// is ask and no cached rule applies. An error means the request is denied.
	Authorize(ctx context.Context, req Request) (Decision, error)
	// Remember records a session-scoped rule (allow_session / deny).
	Remember(req Request, d Decision)
	SetAsker(Asker)
}

// ExposurePolicy is an optional, non-interactive permission view used before
// deferred schemas are sent to a model. Authorize remains the final execution
// gate and must still be called for every invocation.
type ExposurePolicy interface {
	CanExpose(tool string, risk Risk) bool
}

// SimpleService is the default in-memory implementation.
type SimpleService struct {
	mu       sync.Mutex
	mode     Mode
	asker    Asker
	rules    map[string]Decision // tool:decision for session rules
	onChange func(State)
	project  *ProjectRules
}

// State is the serializable permission state associated with one session.
type State struct {
	Mode  Mode                `json:"mode"`
	Rules map[string]Decision `json:"rules,omitempty"`
}

// NewService creates a service with the given mode. asker defaults to
// DenyAll when mode is ask and none is provided.
func NewService(mode Mode, asker Asker) *SimpleService {
	if asker == nil {
		asker = DenyAll{}
	}
	return &SimpleService{mode: mode, asker: asker, rules: make(map[string]Decision)}
}

// Mode returns the current mode.
func (s *SimpleService) Mode() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

// SetMode changes the mode.
func (s *SimpleService) SetMode(m Mode) {
	s.mu.Lock()
	s.mode = m
	h := s.onChange
	state := s.stateLocked()
	s.mu.Unlock()
	if h != nil {
		h(state)
	}
}

// State returns a copy of the current permission state.
func (s *SimpleService) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}

func (s *SimpleService) stateLocked() State {
	rules := make(map[string]Decision, len(s.rules))
	maps.Copy(rules, s.rules)
	return State{Mode: s.mode, Rules: rules}
}

// RestoreState replaces the mode and remembered rules from persisted session
// state. Invalid or empty modes leave the current mode unchanged.
func (s *SimpleService) RestoreState(state State) {
	s.mu.Lock()
	if state.Mode == ModeAsk || state.Mode == ModeAllow || state.Mode == ModeDeny {
		s.mode = state.Mode
	}
	s.rules = make(map[string]Decision, len(state.Rules))
	for key, decision := range state.Rules {
		if decision == DecisionAllow || decision == DecisionDeny {
			s.rules[key] = decision
		}
	}
	s.mu.Unlock()
}

// SetChangeHandler installs a callback used by the app to persist state.
func (s *SimpleService) SetChangeHandler(fn func(State)) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

// SetAsker replaces the interactive asker.
func (s *SimpleService) SetAsker(a Asker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asker = a
}

// CanExpose reports whether a deferred tool is already known to be unusable.
// Ask mode keeps undecided tools visible and hides only remembered denials.
func (s *SimpleService) CanExpose(tool string, risk Risk) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.mode {
	case ModeAllow:
		return true
	case ModeDeny:
		return risk == RiskRead
	default:
		return s.rules[ruleKey(Request{Tool: tool, Risk: risk})] != DecisionDeny
	}
}

// Remember stores a session-scoped rule keyed by tool+risk.
func (s *SimpleService) Remember(req Request, d Decision) {
	if req.ScopeKey != "" && !req.Rememberable {
		return
	}
	if d == DecisionAllowAlways {
		d = DecisionAllow
	}
	if d != DecisionAllow && d != DecisionDeny {
		return
	}
	s.mu.Lock()
	s.rules[ruleKey(req)] = d
	h := s.onChange
	state := s.stateLocked()
	s.mu.Unlock()
	if h != nil {
		h(state)
	}
}

func ruleKey(req Request) string {
	if req.ScopeKey != "" {
		return fmt.Sprintf("%s|scope|%s", req.Tool, req.ScopeKey)
	}
	return fmt.Sprintf("%s|%s", req.Tool, req.Risk)
}

func rememberedDecision(rules map[string]Decision, req Request) (Decision, bool) {
	if d, ok := rules[ruleKey(req)]; ok {
		if d == DecisionDeny || req.ScopeKey == "" || req.Rememberable {
			return d, true
		}
	}
	// A legacy broad denial remains conservative, but a legacy broad allow must
	// never authorize a newly scoped invocation.
	if req.ScopeKey != "" {
		if d := rules[fmt.Sprintf("%s|%s", req.Tool, req.Risk)]; d == DecisionDeny {
			return d, true
		}
	}
	return "", false
}

// Authorize evaluates the request.
func (s *SimpleService) Authorize(ctx context.Context, req Request) (Decision, error) {
	s.mu.Lock()
	mode := s.mode
	rules := make(map[string]Decision, len(s.rules))
	maps.Copy(rules, s.rules)
	s.mu.Unlock()

	switch mode {
	case ModeDeny:
		// Read-only requests are always allowed (reads are not mutating).
		if req.Risk == RiskRead {
			return DecisionAllow, nil
		}
		return DecisionDeny, nil
	case ModeAllow:
		if !req.NeedsApproval {
			return DecisionAllow, nil
		}
	}

	// ModeAsk, or an invocation that always needs approval.
	if req.Risk == RiskRead {
		return DecisionAllow, nil
	}
	if d, ok := rememberedDecision(rules, req); ok {
		return d, nil
	}
	if req.Sandboxed || s.allowedInProject(req) {
		return DecisionAllow, nil
	}
	s.mu.Lock()
	asker := s.asker
	s.mu.Unlock()
	if asker == nil {
		return DecisionDeny, nil
	}
	d, err := asker.Ask(ctx, req)
	if err != nil {
		return DecisionDeny, err
	}
	switch d {
	case DecisionAllow:
		return d, nil
	case DecisionAllowSession, DecisionAllowAlways:
		if req.ScopeKey != "" && !req.Rememberable {
			return DecisionAllow, nil
		}
		s.Remember(req, DecisionAllow)
		return d, nil
	case DecisionDeny:
		return d, nil
	default:
		return DecisionDeny, fmt.Errorf("permission: invalid asker decision %q", d)
	}
}
