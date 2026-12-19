package acp

import (
	"context"
	"fmt"
	"os"
	"strings"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/auth"
)

const (
	authMethodID         = "snow-login"
	authTerminalMethodID = "snow-login-terminal"
)

// authMethods offers sign-in outside the editor only, so credentials never
// pass through it. An editor with a terminal can open that sign-in itself.
func authMethods(client sdk.ClientCapabilities) []sdk.AuthMethod {
	methods := []sdk.AuthMethod{{Agent: &sdk.AuthMethodAgent{
		Id: authMethodID, Name: "Sign in from a terminal",
		Description: sdk.Ptr("Run `snow login <provider>` in a terminal, then try again here."),
	}}}
	if client.Auth.Terminal {
		methods = append([]sdk.AuthMethod{{Terminal: &sdk.AuthMethodTerminalInline{
			Id: authTerminalMethodID, Type: "terminal", Name: "Sign in", Args: []string{"--login"},
			Description: sdk.Ptr("Opens a terminal where Snow asks for your provider's sign-in."),
		}}}, methods...)
	}
	return methods
}

// probeOptions configure a runtime that only answers a question about
// settings: it stores nothing and starts no extension.
func (s *server) probeOptions(cwd string) app.Options {
	opts := s.opts
	opts.CWD, opts.SessionPath, opts.NoSession = cwd, "", true
	opts.NoMCP, opts.NoPlugins, opts.NoSkills = true, true, true
	return opts
}

func (s *server) probe(ctx context.Context, cwd string) (*app.App, error) {
	return app.New(ctx, s.probeOptions(cwd))
}

// authProbe uses the folder of the last conversation, because a project can
// select its own provider.
func (s *server) authProbe(ctx context.Context) (*app.App, error) {
	s.mu.Lock()
	cwd := s.authCWD
	s.mu.Unlock()
	if cwd == "" {
		var err error
		if cwd, err = os.Getwd(); err != nil {
			return nil, err
		}
	}
	return s.probe(ctx, cwd)
}

// Authenticate confirms that the user signed in from a terminal.
func (s *server) Authenticate(ctx context.Context, params sdk.AuthenticateRequest) (sdk.AuthenticateResponse, error) {
	if params.MethodId != authMethodID && params.MethodId != authTerminalMethodID {
		return sdk.AuthenticateResponse{}, invalidParams("unknown sign-in method")
	}
	a, err := s.authProbe(ctx)
	if err != nil {
		return sdk.AuthenticateResponse{}, startError(err)
	}
	err = signedIn(ctx, a)
	logCleanup(a.Close())
	return sdk.AuthenticateResponse{}, err
}

// Logout removes the stored credential of the provider that new conversations
// use. Other providers stay signed in.
func (s *server) Logout(ctx context.Context, _ sdk.LogoutRequest) (sdk.LogoutResponse, error) {
	if err := s.checkInitialized(); err != nil {
		return sdk.LogoutResponse{}, err
	}
	a, err := s.authProbe(ctx)
	if err != nil {
		return sdk.LogoutResponse{}, startError(err)
	}
	defer func() { logCleanup(a.Close()) }()
	descriptor, status := activeProvider(ctx, a)
	if !descriptor.Required || !status.Configured() {
		return sdk.LogoutResponse{}, nil
	}
	if err := a.Logout(ctx, descriptor.ProviderID); err != nil {
		return sdk.LogoutResponse{}, internalError(err)
	}
	if _, status = activeProvider(ctx, a); status.Configured() {
		return sdk.LogoutResponse{}, internalError(fmt.Errorf("%s is still signed in by an environment variable or command option (%s). Remove it and restart the editor",
			descriptor.ProviderID, strings.Join(descriptor.Environment, ", ")))
	}
	return sdk.LogoutResponse{}, nil
}

func (s *server) UnstableAuthStatus(ctx context.Context, _ sdk.UnstableAuthStatusRequest) (sdk.UnstableAuthStatusResponse, error) {
	if err := s.checkInitialized(); err != nil {
		return sdk.UnstableAuthStatusResponse{}, err
	}
	a, err := s.authProbe(ctx)
	if err != nil {
		return sdk.UnstableAuthStatusResponse{State: sdk.UnstableAuthStateUnknown}, nil
	}
	defer func() { logCleanup(a.Close()) }()
	descriptor, status := activeProvider(ctx, a)
	switch {
	case !descriptor.Required:
		return sdk.UnstableAuthStatusResponse{State: sdk.UnstableAuthStateNotRequired}, nil
	case status.State == auth.StateMissing:
		return sdk.UnstableAuthStatusResponse{State: sdk.UnstableAuthStateUnauthenticated}, nil
	case status.Configured():
		name := descriptor.DisplayName
		if name == "" {
			name = descriptor.ProviderID
		}
		return sdk.UnstableAuthStatusResponse{
			State: sdk.UnstableAuthStateAuthenticated, Accounts: []sdk.UnstableAuthAccount{{Label: name, Active: sdk.Ptr(true)}},
		}, nil
	}
	return sdk.UnstableAuthStatusResponse{State: sdk.UnstableAuthStateUnknown}, nil
}

// activeProvider describes sign-in for the provider a runtime selected. An
// unregistered provider needs none.
func activeProvider(ctx context.Context, a *app.App) (auth.Descriptor, auth.Status) {
	provider, _, _ := a.ActiveModelsSnapshot()
	for _, descriptor := range a.AuthProviders() {
		if descriptor.ProviderID == provider {
			status, err := a.AuthStatus(ctx, provider)
			if err != nil {
				status = auth.Status{}
			}
			return descriptor, status
		}
	}
	return auth.Descriptor{ProviderID: provider}, auth.Status{}
}

// signedIn reports an ACP sign-in error when the selected provider needs a
// credential and has none.
func signedIn(ctx context.Context, a *app.App) error {
	if descriptor, status := activeProvider(ctx, a); descriptor.Required && status.State == auth.StateMissing {
		return authRequired(descriptor.ProviderID)
	}
	return nil
}

func authRequired(provider string) error {
	return sdk.NewRequestError(sdk.NewAuthRequired(nil).Code,
		fmt.Sprintf("Snow is not signed in to %s. Run `snow login %s` in a terminal, then try again.", provider, provider), nil)
}
