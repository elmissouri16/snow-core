package permission

import (
	"context"
	"slices"
	"strings"
)

// Capability is a stable policy primitive inferred for one tool invocation.
type Capability string

const (
	CapabilityFilesystemReadWorkspace   Capability = "filesystem.read.workspace"
	CapabilityFilesystemWriteWorkspace  Capability = "filesystem.write.workspace"
	CapabilityFilesystemDeleteWorkspace Capability = "filesystem.delete.workspace"
	CapabilityFilesystemReadExternal    Capability = "filesystem.read.external"
	CapabilityFilesystemWriteExternal   Capability = "filesystem.write.external"
	CapabilityFilesystemDeleteExternal  Capability = "filesystem.delete.external"
	CapabilityProtectedResourceAccess   Capability = "resource.protected.access"
	CapabilityCredentialsRead           Capability = "credentials.read"
	CapabilitySSHAuthorizationWrite     Capability = "ssh.authorization.write"
	CapabilityRawDeviceAccess           Capability = "device.raw.access"
	CapabilityDockerSocketAccess        Capability = "container.socket.access"
	CapabilityPersistenceWrite          Capability = "persistence.write"
	CapabilityPrivilegeEscalation       Capability = "privilege.escalation"
	CapabilityProcessExec               Capability = "process.exec"
	CapabilityNetworkRead               Capability = "network.read"
	CapabilityNetworkWrite              Capability = "network.write"
	CapabilityGitWrite                  Capability = "git.write"
	CapabilityGitRemoteRead             Capability = "git.remote_read"
	CapabilityGitRemoteWrite            Capability = "git.remote_write"
	CapabilityUnknown                   Capability = "effect.unknown"
	CapabilityAnalysisIncomplete        Capability = "analysis.incomplete"
)

// Effect is a bounded, tool-independent description of an inferred operation.
type Effect struct {
	Type       string     `json:"type"`
	Capability Capability `json:"capability"`
	Operation  string     `json:"operation,omitempty"`
	Resource   string     `json:"resource,omitempty"`
	Command    string     `json:"command,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	Confidence string     `json:"confidence,omitempty"`
	Dynamic    bool       `json:"dynamic,omitzero"`
}

// Analysis is the preflight result used by policy and permission handling.
type Analysis struct {
	Effects      []Effect
	Capabilities []Capability
	Paths        []string
	Summary      string
	Unknown      bool
	Rememberable bool
	ScopeKey     string
	ScopeLabel   string
	// Sandboxed and NeedsApproval carry the request fields of the same name.
	Sandboxed     bool
	NeedsApproval bool
}

// PolicyDecision is the non-interactive hard-policy result.
type PolicyDecision struct {
	Denied bool
	Reason string
}

// InvocationPolicy applies non-overridable rules before user permission.
type InvocationPolicy interface {
	Evaluate(context.Context, Request) (PolicyDecision, error)
}

// DefaultPolicy denies high-confidence protected capabilities. Static analysis
// is advisory for all other effects, which continue through the normal
// ask/allow/deny permission service.
type DefaultPolicy struct{}

// incompleteReason says what could not be analyzed, so the caller can change
// approach instead of retrying the same command.
func incompleteReason(effects []Effect) string {
	reason := "shell analysis was incomplete"
	for _, effect := range effects {
		if effect.Capability == CapabilityAnalysisIncomplete && effect.Reason != "" {
			reason += " (" + effect.Reason + ")"
			break
		}
	}
	return reason + ". The command was not run. Use a simpler command, or write the script to a file and run that file."
}

// Evaluate implements InvocationPolicy.
func (DefaultPolicy) Evaluate(_ context.Context, req Request) (PolicyDecision, error) {
	if slices.Contains(req.Capabilities, CapabilityAnalysisIncomplete) {
		return PolicyDecision{Denied: true, Reason: incompleteReason(req.Effects)}, nil
	}
	for _, effect := range req.Effects {
		if effect.Confidence != "high" {
			continue
		}
		switch effect.Capability {
		case CapabilityProtectedResourceAccess, CapabilityCredentialsRead,
			CapabilitySSHAuthorizationWrite,
			CapabilityRawDeviceAccess,
			CapabilityDockerSocketAccess,
			CapabilityPersistenceWrite,
			CapabilityPrivilegeEscalation:
			reason := strings.TrimSpace(effect.Reason)
			if reason == "" {
				reason = "protected operation"
			}
			if effect.Resource != "" {
				reason += ": " + effect.Resource
			}
			return PolicyDecision{Denied: true, Reason: reason}, nil
		}
	}
	return PolicyDecision{}, nil
}
