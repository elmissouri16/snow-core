package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools/builtin"
)

const userShellTimeout = 10 * time.Minute

// RunUserShell runs a command the user typed. It needs no approval and no
// sandbox: the user is the authority those protect.
func (a *App) RunUserShell(ctx context.Context, command string) (output string, failed bool) {
	shell := builtin.NewBash()
	shell.Timeout = userShellTimeout
	args, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		return err.Error(), true
	}
	result, err := shell.Run(ctx, args, &toolHost{cwd: a.cwd, roots: []string{a.cwd}})
	if err != nil {
		return err.Error(), true
	}
	var b strings.Builder
	for _, block := range result.Content {
		b.WriteString(block.Text)
	}
	return b.String(), result.IsError || strings.HasPrefix(b.String(), "exit code ")
}

// EnableProjectPermissionRules lets ask mode honor and save approvals the user
// keeps for this project. Headless and RPC hosts do not enable it.
func (a *App) EnableProjectPermissionRules() {
	if a.ConfigPath == "" || a.Perm == nil {
		return
	}
	path := filepath.Join(filepath.Dir(a.ConfigPath), "permissions.json")
	a.Perm.SetProjectRules(permission.NewProjectRules(path, a.cwd))
}
