// Package acp lets code editors drive Snow over the Agent Client Protocol
// (ACP) version 1. It translates between ACP and app.App; the agent loop,
// permissions, tools, and sessions stay where every other surface uses them.
package acp

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/app"
)

const (
	// maxConversations bounds open runtimes; each holds its own tools, MCP
	// connections, and session store.
	maxConversations = 32
	writeTimeout     = 30 * time.Second
	settleTimeout    = 10 * time.Second

	codeResourceNotFound = -32002
)

// Main serves one editor connection on standard input and output.
func Main(ctx context.Context, opts app.Options) error {
	return Serve(ctx, opts, os.Stdin, os.Stdout)
}

// Serve handles one ACP connection until the editor disconnects, ctx ends, or
// the editor stops reading. The SDK limits one message to 10 MiB. opts is the
// template for every conversation; the editor's request replaces its CWD and
// SessionPath.
func Serve(ctx context.Context, opts app.Options, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	s := &server{
		ctx: ctx, opts: opts, ready: make(chan struct{}),
		conversations: make(map[sdk.SessionId]*conversation),
		opening:       make(map[sdk.SessionId]bool),
		unannounced:   make(map[sdk.SessionId]*conversation),
	}
	output := &boundedWriter{out: out, timeout: writeTimeout, failed: cancel, written: s.written}
	s.conn = sdk.NewAgentSideConnection(s, output, newForkPointReader(in))
	// Connection diagnostics can quote the editor's messages, which hold
	// prompts and file contents, so they are not logged.
	s.conn.SetLogger(slog.New(slog.DiscardHandler))
	close(s.ready)

	select {
	case <-s.conn.Done():
	case <-ctx.Done():
	}
	// The editor is gone or stuck: stop all work before releasing runtimes.
	cause := context.Cause(ctx)
	cancel(nil)
	err := s.closeAll()
	if errors.Is(cause, errOutput) {
		return errors.Join(cause, err)
	}
	return err
}

type server struct {
	ctx   context.Context
	opts  app.Options
	conn  *sdk.AgentSideConnection
	ready chan struct{}
	// initialized admits other requests only after the handshake.
	initialized atomic.Bool
	// client holds what the editor supports. It is set before initialized.
	client sdk.ClientCapabilities

	mu            sync.Mutex
	closed        bool
	conversations map[sdk.SessionId]*conversation
	// opening holds sessions being loaded; starting counts every runtime that
	// is not in conversations yet, so the limit covers concurrent requests.
	opening     map[sdk.SessionId]bool
	starting    int
	unannounced map[sdk.SessionId]*conversation
	// authCWD is the folder of the last opened conversation.
	authCWD string
}

var _ interface {
	sdk.Agent
	sdk.AgentLoader
	sdk.AgentUnstableAuthStatus
	sdk.AgentUnstableForkSession
	sdk.AgentUnstableSessionOptions
	sdk.AgentUnstableSessionStatus
	sdk.AgentUnstableSetSessionTitle
} = (*server)(nil)

func (s *server) Initialize(_ context.Context, params sdk.InitializeRequest) (sdk.InitializeResponse, error) {
	<-s.ready
	if s.initialized.Load() {
		return sdk.InitializeResponse{}, sdk.NewInvalidRequest(map[string]string{"error": "already initialized"})
	}
	s.client = params.ClientCapabilities
	s.initialized.Store(true)
	version := cmp.Or(s.opts.BuildVersion, "dev")
	return sdk.InitializeResponse{
		ProtocolVersion: sdk.ProtocolVersionNumber,
		AgentInfo:       &sdk.Implementation{Name: "snow", Title: sdk.Ptr("Snow"), Version: version},
		AgentCapabilities: sdk.AgentCapabilities{
			LoadSession:        true,
			Auth:               sdk.AgentAuthCapabilities{Logout: &sdk.LogoutCapabilities{}, Status: &sdk.AuthStatusCapabilities{}},
			McpCapabilities:    sdk.McpCapabilities{Http: true, Sse: true},
			PromptCapabilities: sdk.PromptCapabilities{Image: true, EmbeddedContext: true},
			SessionCapabilities: sdk.SessionCapabilities{
				AdditionalDirectories: &sdk.SessionAdditionalDirectoriesCapabilities{},
				Close:                 &sdk.SessionCloseCapabilities{},
				Delete:                &sdk.SessionDeleteCapabilities{},
				Fork:                  &sdk.SessionForkCapabilities{},
				List:                  &sdk.SessionListCapabilities{},
				Options:               &sdk.SessionOptionsCapabilities{},
				Resume:                &sdk.SessionResumeCapabilities{},
				Status:                &sdk.SessionStatusCapabilities{},
				SystemPrompt: &sdk.SessionSystemPromptCapabilities{
					Mode: &sdk.SessionSystemPromptModeCapabilities{Override: &sdk.SessionSystemPromptOverrideCapabilities{}},
				},
				Title: &sdk.SessionTitleCapabilities{},
			},
		},
		AuthMethods: authMethods(s.client),
	}, nil
}

func (s *server) Prompt(ctx context.Context, params sdk.PromptRequest) (sdk.PromptResponse, error) {
	c, err := s.conversation(params.SessionId)
	if err != nil {
		return sdk.PromptResponse{}, err
	}
	text, images, err := promptContent(params.Prompt)
	if err != nil {
		return sdk.PromptResponse{}, err
	}
	return c.prompt(ctx, text, images)
}

// Cancel stops a subagent. A conversation needs no work here: the SDK cancels
// the context of its running Prompt before it delivers this notification.
func (s *server) Cancel(ctx context.Context, params sdk.CancelNotification) error {
	if c, child := s.findChild(params.SessionId); child != nil {
		_, err := c.app.InterruptSubagent(ctx, string(child.path))
		return err
	}
	return nil
}

func (s *server) SetSessionConfigOption(ctx context.Context, params sdk.SetSessionConfigOptionRequest) (sdk.SetSessionConfigOptionResponse, error) {
	if params.ValueId == nil {
		return sdk.SetSessionConfigOptionResponse{}, invalidParams("this option takes one of its listed values")
	}
	c, err := s.conversation(params.ValueId.SessionId)
	if err != nil {
		return sdk.SetSessionConfigOptionResponse{}, err
	}
	if err := c.setOption(ctx, params.ValueId.ConfigId, string(params.ValueId.Value)); err != nil {
		return sdk.SetSessionConfigOptionResponse{}, err
	}
	options := c.reportOptions()
	if params.ValueId.ConfigId == optionMode {
		_ = c.sendMode()
	}
	return sdk.SetSessionConfigOptionResponse{ConfigOptions: options}, nil
}

func (s *server) SetSessionMode(ctx context.Context, params sdk.SetSessionModeRequest) (sdk.SetSessionModeResponse, error) {
	c, err := s.conversation(params.SessionId)
	if err != nil {
		return sdk.SetSessionModeResponse{}, err
	}
	if err := c.setOption(ctx, optionMode, string(params.ModeId)); err != nil {
		return sdk.SetSessionModeResponse{}, err
	}
	c.sendChangedOptions()
	return sdk.SetSessionModeResponse{}, nil
}

func (s *server) checkInitialized() error {
	if !s.initialized.Load() {
		return sdk.NewInvalidRequest(map[string]string{"error": "initialize must come first"})
	}
	return nil
}

// known rejects requests before the handshake and for subagents, which the
// editor can only watch and stop.
func (s *server) known(id sdk.SessionId) error {
	if err := s.checkInitialized(); err != nil {
		return err
	}
	if _, child := s.findChild(id); child != nil {
		return invalidParams("this is a subagent; it belongs to its conversation")
	}
	return nil
}

func (s *server) conversation(id sdk.SessionId) (*conversation, error) {
	if err := s.known(id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.conversations[id]; c != nil {
		return c, nil
	}
	return nil, notFound(id, "This conversation is not open. Load it first.")
}

func notFound(id sdk.SessionId, message string) error {
	return sdk.NewRequestError(codeResourceNotFound, message, map[string]string{"sessionId": string(id)})
}

// open starts a runtime for a new conversation, or for the stored one at path.
func (s *server) open(ctx context.Context, path string, request setup) (*conversation, error) {
	if err := s.checkInitialized(); err != nil {
		return nil, err
	}
	if err := request.validate(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, sdk.NewRequestCancelled(nil)
	}
	if len(s.conversations)+s.starting >= maxConversations {
		s.mu.Unlock()
		return nil, sdk.NewRequestError(-32603, fmt.Sprintf("Snow has %d conversations open here. Close one, or restart the agent.", maxConversations), nil)
	}
	s.starting++
	s.authCWD = request.cwd
	s.mu.Unlock()

	c, err := newConversation(ctx, s, path, request)
	s.mu.Lock()
	s.starting--
	closed := s.closed
	if err == nil && !closed {
		s.conversations[c.id] = c
	}
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if closed {
		logCleanup(c.close())
		return nil, sdk.NewRequestCancelled(nil)
	}
	return c, nil
}

// announceLater waits until the editor has been sent the response that names
// a new conversation. Updates before that would be for an unknown session.
func (s *server) announceLater(c *conversation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unannounced[c.id] = c
}

// written runs after each message to the editor. The response to session/new
// or session/fork is the first that carries the new ID.
func (s *server) written(message []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, c := range s.unannounced {
		if bytes.Contains(message, []byte(id)) {
			delete(s.unannounced, id)
			go c.announce()
		}
	}
}

func (s *server) update(id sdk.SessionId, update sdk.SessionUpdate) error {
	return s.conn.SessionUpdate(s.ctx, sdk.SessionNotification{SessionId: id, Update: update})
}

// logCleanup reports a failed cleanup beside the error being returned. The SDK
// sends the code of a RequestError only when it is not wrapped or joined.
func logCleanup(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "snow acp: cleanup:", err)
	}
}

func (s *server) closeConversation(id sdk.SessionId) error {
	s.mu.Lock()
	c := s.conversations[id]
	delete(s.conversations, id)
	delete(s.unannounced, id)
	s.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.close()
}

func (s *server) closeAll() error {
	s.mu.Lock()
	s.closed = true
	open := s.conversations
	s.conversations = make(map[sdk.SessionId]*conversation)
	s.mu.Unlock()
	var wg sync.WaitGroup
	errs := make(chan error, len(open))
	for _, c := range open {
		wg.Go(func() { errs <- c.close() })
	}
	wg.Wait()
	close(errs)
	var out error
	for err := range errs {
		out = errors.Join(out, err)
	}
	return out
}

func startError(err error) error {
	if errors.Is(err, context.Canceled) {
		return sdk.NewRequestCancelled(nil)
	}
	return internalError(err)
}

func busyError(message string) error {
	return sdk.NewRequestError(sdk.NewInvalidRequest(nil).Code, message, nil)
}

func invalidParams(message string) error {
	return sdk.NewRequestError(sdk.NewInvalidParams(nil).Code, message, nil)
}

func internalError(err error) error {
	return sdk.NewRequestError(sdk.NewInternalError(nil).Code, err.Error(), nil)
}

var errOutput = errors.New("acp: the editor stopped reading")

// boundedWriter ends the connection when the editor stops reading. A timed-out
// write leaves one goroutine blocked until the process exits.
type boundedWriter struct {
	out     io.Writer
	timeout time.Duration
	failed  context.CancelCauseFunc
	written func([]byte)
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	type result struct {
		n   int
		err error
	}
	payload := slices.Clone(p)
	done := make(chan result, 1)
	go func() {
		n, err := w.out.Write(payload)
		done <- result{n, err}
	}()
	timer := time.NewTimer(w.timeout)
	defer timer.Stop()
	var err error
	select {
	case r := <-done:
		if r.err == nil {
			w.written(payload)
			return r.n, nil
		}
		err = fmt.Errorf("%w: %w", errOutput, r.err)
	case <-timer.C:
		err = fmt.Errorf("%w: no progress for %s", errOutput, w.timeout)
	}
	w.failed(err)
	return 0, err
}
