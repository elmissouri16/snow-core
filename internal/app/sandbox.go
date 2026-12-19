package app

import (
	"context"

	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/internal/sandbox"
	"github.com/elmissouri16/snow-core/internal/tools/builtin"
)

// startShellSandbox starts the configured command sandbox. When it cannot
// start, every command needs approval and the diagnostic says why.
func startShellSandbox(ctx context.Context, cfg config.Config, root, authPath, configPath string) (builtin.ShellSandbox, []config.Diagnostic) {
	if !cfg.Sandbox {
		return builtin.ShellSandbox{}, nil
	}
	box, err := sandbox.New(ctx, sandbox.Options{
		Root: root, SnowHome: config.GlobalDir(),
		Protected: append([]string{authPath, configPath}, cfg.ShellProtectedPaths...),
	})
	if err != nil {
		return builtin.ShellSandbox{Enabled: true}, []config.Diagnostic{{
			Path: "sandbox", Message: "Commands are not sandboxed, so each one needs approval: " + err.Error(),
		}}
	}
	return builtin.ShellSandbox{Enabled: true, Box: box}, nil
}
