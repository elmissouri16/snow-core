package cli

import (
	"errors"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/elmissouri16/snow-core/internal/acp"
)

// acpCmd serves code editors over the Agent Client Protocol.
func acpCmd() *cobra.Command {
	var login bool
	cmd := &cobra.Command{
		Use:   "acp",
		Short: "Run Snow inside a code editor over the Agent Client Protocol",
		Long:  "Run Snow as an Agent Client Protocol (ACP) agent on standard input and output.\nA code editor starts this command; see docs/editors.md.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			for _, name := range []string{"prompt", "mode", "session", "no-session", "rpc-startup", "managed-explicit-goals", "usage", "collaboration-mode"} {
				if cmd.Flags().Changed(name) {
					return fmt.Errorf("acp: --%s is not supported; the editor chooses conversations and modes", name)
				}
			}
			if login {
				return acpLogin(cmd)
			}
			opts, err := buildOptions(cmd)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return acp.Main(ctx, opts)
		},
	}
	cmd.Flags().BoolVar(&login, "login", false, "sign in to the selected provider on this terminal, then exit")
	return cmd
}

// acpLogin signs in to the provider that conversations would use. An editor
// runs it in a terminal with the same options it starts the agent with.
func acpLogin(cmd *cobra.Command) error {
	provider, _ := cmd.Flags().GetString("provider")
	if provider == "" {
		cfg, _, err := loadCLIAuthConfig(cmd)
		if err != nil {
			return err
		}
		provider = cfg.DefaultProvider
	}
	if provider == "" {
		return errors.New("acp: no provider is selected; run `snow login <provider>` instead")
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Signing in to %s\n", provider)
	return runLogin(cmd, provider)
}
