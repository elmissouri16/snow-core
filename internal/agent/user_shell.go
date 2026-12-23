package agent

import (
	"errors"
	"strings"

	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// UserShellPrefix starts the history message that records a command the user
// ran themselves, so the model sees it with the next request.
const UserShellPrefix = "<user_shell>\nThe user ran this command themselves.\n$ "

const (
	userShellSuffix    = "\n</user_shell>"
	maxUserShellOutput = 16 << 10
)

// RecordUserShell appends a user-run command and its output to the idle
// session.
func (a *Agent) RecordUserShell(command, output string) error {
	unlock := a.LockAdmission()
	defer unlock()
	if a.IsRunning() {
		return errors.New("agent: cannot record a shell command while running")
	}
	if len(output) > maxUserShellOutput {
		// Keep the start and, mostly, the end.
		output = strings.ToValidUTF8(output[:maxUserShellOutput/4]+"\n... [output truncated] ...\n"+output[len(output)-maxUserShellOutput*3/4:], "")
	}
	parent := a.opts.Session.BranchTip()
	message := protocol.NewUserMessage(newID(), parent, UserShellPrefix+command+"\n"+strings.TrimRight(output, "\n")+userShellSuffix)
	message.Role = protocol.RoleCustom
	return a.opts.Session.Append(session.Entry{Type: session.EntryMessage, ID: message.ID, ParentID: parent, Message: &message})
}

// ParseUserShell splits a recorded message back into its command and output.
// A multi-line command is shown by its first line.
func ParseUserShell(text string) (command, output string, ok bool) {
	rest, ok := strings.CutPrefix(text, UserShellPrefix)
	if !ok {
		return "", "", false
	}
	command, output, _ = strings.Cut(strings.TrimSuffix(rest, userShellSuffix), "\n")
	return command, output, true
}
