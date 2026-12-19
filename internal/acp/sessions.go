package acp

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/artifact"
	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/internal/filehistory"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/internal/sessiondelete"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	listPageSize    = 100
	maxSystemPrompt = 256 << 10
	// maxTitleRunes matches the limit of Snow's stored titles.
	maxTitleRunes = 72
)

// setup is everything an editor can choose when it opens a conversation.
type setup struct {
	cwd     string
	servers []sdk.McpServer
	// extra are further folders that file tools may use.
	extra   []string
	prompt  *sdk.SystemPrompt
	options []sdk.InitialSessionConfigOption
}

// validate reports requests that must fail before anything is opened.
func (p setup) validate() error {
	if err := existingFolder("cwd", p.cwd); err != nil {
		return err
	}
	for _, folder := range p.extra {
		if err := existingFolder("every additional folder", folder); err != nil {
			return err
		}
	}
	if _, _, err := p.systemPrompt(); err != nil {
		return err
	}
	seen := make(map[sdk.SessionConfigId]bool)
	for _, option := range p.options {
		var id sdk.SessionConfigId
		switch {
		case option.ValueId != nil:
			id = option.ValueId.ConfigId
		case option.Boolean != nil:
			id = option.Boolean.ConfigId
		}
		if id == "" || seen[id] {
			return invalidParams("every initial option needs its own configId")
		}
		seen[id] = true
	}
	return nil
}

func existingFolder(name, path string) error {
	if !filepath.IsAbs(path) {
		return invalidParams(name + " must be an absolute path")
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return invalidParams(name + " must be an existing folder")
	}
	return nil
}

// systemPrompt returns text to add to Snow's instructions, or text that
// replaces its built-in ones. Project instructions are kept in both cases.
func (p setup) systemPrompt() (add, replace string, err error) {
	if p.prompt == nil {
		return "", "", nil
	}
	var parts []string
	size := 0
	for _, block := range p.prompt.Content {
		if block.Text == nil {
			return "", "", invalidParams("the system prompt can only contain text")
		}
		parts = append(parts, block.Text.Text)
		size += len(block.Text.Text)
	}
	text := strings.Join(parts, "\n\n")
	if strings.TrimSpace(text) == "" || size > maxSystemPrompt {
		return "", "", invalidParams("the system prompt is empty or too long")
	}
	switch p.prompt.Mode {
	case sdk.SystemPromptModeAppend:
		return text, "", nil
	case sdk.SystemPromptModeOverride:
		return "", text, nil
	}
	return "", "", invalidParams("unknown system prompt mode")
}

// sameRuntime reports whether an open conversation already fits a request.
// Options can change while it is open, so they are not compared.
func (p setup) sameRuntime(other setup) bool {
	same := func(a, b any, empty bool) bool { return empty || reflect.DeepEqual(a, b) }
	return filepath.Clean(p.cwd) == filepath.Clean(other.cwd) &&
		same(p.servers, other.servers, len(p.servers)+len(other.servers) == 0) &&
		same(p.extra, other.extra, len(p.extra)+len(other.extra) == 0) &&
		reflect.DeepEqual(p.prompt, other.prompt)
}

func (s *server) NewSession(ctx context.Context, params sdk.NewSessionRequest) (sdk.NewSessionResponse, error) {
	c, err := s.open(ctx, "", setup{params.Cwd, params.McpServers, params.AdditionalDirectories, params.SystemPrompt, params.ConfigOptions})
	if err != nil {
		return sdk.NewSessionResponse{}, err
	}
	s.announceLater(c)
	return sdk.NewSessionResponse{SessionId: c.id, ConfigOptions: c.reportOptions(), Modes: c.modes()}, nil
}

func (s *server) LoadSession(ctx context.Context, params sdk.LoadSessionRequest) (sdk.LoadSessionResponse, error) {
	c, err := s.reopen(ctx, params.SessionId, setup{params.Cwd, params.McpServers, params.AdditionalDirectories, params.SystemPrompt, params.ConfigOptions})
	if err != nil {
		return sdk.LoadSessionResponse{}, err
	}
	if err := c.replay(ctx); err != nil {
		logCleanup(s.closeConversation(c.id))
		return sdk.LoadSessionResponse{}, err
	}
	c.announce()
	return sdk.LoadSessionResponse{ConfigOptions: c.reportOptions(), Modes: c.modes()}, nil
}

func (s *server) ResumeSession(ctx context.Context, params sdk.ResumeSessionRequest) (sdk.ResumeSessionResponse, error) {
	c, err := s.reopen(ctx, params.SessionId, setup{params.Cwd, params.McpServers, params.AdditionalDirectories, params.SystemPrompt, params.ConfigOptions})
	if err != nil {
		return sdk.ResumeSessionResponse{}, err
	}
	c.announce()
	return sdk.ResumeSessionResponse{ConfigOptions: c.reportOptions(), Modes: c.modes()}, nil
}

// reopen starts a runtime for a stored session. One already open on this
// connection is reused, or restarted when the request needs another runtime.
func (s *server) reopen(ctx context.Context, id sdk.SessionId, request setup) (*conversation, error) {
	if err := s.known(id); err != nil {
		return nil, err
	}
	if err := request.validate(); err != nil {
		return nil, err
	}
	info, err := storedIn(request.cwd, id)
	if err != nil && !errors.Is(err, session.ErrNotFound) {
		return nil, internalError(err)
	}
	s.mu.Lock()
	if s.opening[id] {
		s.mu.Unlock()
		return nil, busyError("this conversation is already being opened")
	}
	s.opening[id] = true
	current := s.conversations[id]
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.opening, id)
		s.mu.Unlock()
	}()
	if current != nil && current.busy() {
		return nil, busyError("this conversation is still working; stop it first")
	}
	if current != nil && request.sameRuntime(current.setup) {
		current.applyOptions(ctx, request.options)
		return current, nil
	}
	if err != nil {
		return nil, notFound(id, "Snow has no such conversation for this folder.")
	}
	if current != nil {
		if err := s.closeConversation(id); err != nil {
			return nil, internalError(err)
		}
	}
	return s.open(ctx, info.Path, request)
}

// storedIn finds a conversation of one project.
func storedIn(cwd string, id sdk.SessionId) (session.SessionInfo, error) {
	infos, err := sessions().List(cwd)
	if err != nil {
		return session.SessionInfo{}, err
	}
	if at := slices.IndexFunc(infos, func(info session.SessionInfo) bool { return info.ID == string(id) }); at >= 0 {
		return infos[at], nil
	}
	return session.SessionInfo{}, session.ErrNotFound
}

func sessions() *session.FileIndex { return session.NewFileIndex(session.DefaultSessionsRoot()) }

func (s *server) ListSessions(_ context.Context, params sdk.ListSessionsRequest) (sdk.ListSessionsResponse, error) {
	if err := s.checkInitialized(); err != nil {
		return sdk.ListSessionsResponse{}, err
	}
	offset := 0
	if params.Cursor != nil {
		value, err := strconv.Atoi(*params.Cursor)
		if err != nil || value < 0 {
			return sdk.ListSessionsResponse{}, invalidParams("unknown cursor")
		}
		offset = value
	}
	var infos []session.SessionInfo
	var next int
	var err error
	if params.Cwd == nil {
		infos, next, err = sessions().ListPage(offset, listPageSize)
	} else if !filepath.IsAbs(*params.Cwd) {
		return sdk.ListSessionsResponse{}, invalidParams("cwd must be an absolute path")
	} else if infos, err = sessions().List(*params.Cwd); err == nil {
		infos = infos[min(offset, len(infos)):]
		if len(infos) > listPageSize {
			infos, next = infos[:listPageSize], offset+listPageSize
		}
	}
	if err != nil {
		return sdk.ListSessionsResponse{}, internalError(err)
	}
	response := sdk.ListSessionsResponse{Sessions: make([]sdk.SessionInfo, 0, len(infos))}
	for _, info := range infos {
		row := sdk.SessionInfo{
			SessionId: sdk.SessionId(info.ID), Cwd: info.CWD,
			UpdatedAt: sdk.Ptr(time.UnixMilli(info.UpdatedAt).UTC().Format(time.RFC3339)),
		}
		if info.Name != "" {
			row.Title = sdk.Ptr(info.Name)
		}
		response.Sessions = append(response.Sessions, row)
	}
	if next > 0 {
		response.NextCursor = sdk.Ptr(strconv.Itoa(next))
	}
	return response, nil
}

func (s *server) CloseSession(_ context.Context, params sdk.CloseSessionRequest) (sdk.CloseSessionResponse, error) {
	if err := s.known(params.SessionId); err != nil {
		return sdk.CloseSessionResponse{}, err
	}
	if err := s.closeConversation(params.SessionId); err != nil {
		return sdk.CloseSessionResponse{}, internalError(err)
	}
	return sdk.CloseSessionResponse{}, nil
}

// DeleteSession permanently removes a conversation, its subagents, and the
// private data Snow keeps for it. Project files stay as they are.
func (s *server) DeleteSession(ctx context.Context, params sdk.DeleteSessionRequest) (sdk.DeleteSessionResponse, error) {
	if err := s.known(params.SessionId); err != nil {
		return sdk.DeleteSessionResponse{}, err
	}
	if err := s.closeConversation(params.SessionId); err != nil {
		return sdk.DeleteSessionResponse{}, internalError(err)
	}
	info, err := sessions().Find(ctx, string(params.SessionId))
	if errors.Is(err, session.ErrNotFound) {
		return sdk.DeleteSessionResponse{}, nil
	}
	if err != nil {
		return sdk.DeleteSessionResponse{}, startError(err)
	}
	home := config.GlobalDir()
	err = sessiondelete.Delete(ctx, sessions(), info.CWD, info.Path, info.ID, home, artifact.SessionDeleters{
		artifact.ExistingSessionDeleter{Path: filepath.Join(home, "artifacts")},
		artifact.ExistingSessionDeleter{Path: filepath.Join(home, filehistory.DirName)},
	})
	if cleanup, ok := errors.AsType[*sessiondelete.CleanupError](err); ok {
		logCleanup(cleanup)
		return sdk.DeleteSessionResponse{}, nil
	}
	if err != nil {
		return sdk.DeleteSessionResponse{}, internalError(err)
	}
	return sdk.DeleteSessionResponse{}, nil
}

func (s *server) UnstableSetSessionTitle(ctx context.Context, params sdk.UnstableSetSessionTitleRequest) (sdk.UnstableSetSessionTitleResponse, error) {
	if err := s.known(params.SessionId); err != nil {
		return sdk.UnstableSetSessionTitleResponse{}, err
	}
	title := []rune(strings.Join(strings.Fields(params.Title), " "))
	stored := strings.TrimSpace(string(title[:min(len(title), maxTitleRunes)]))
	if stored == "" {
		return sdk.UnstableSetSessionTitleResponse{}, invalidParams("the title is empty")
	}
	if c, err := s.conversation(params.SessionId); err == nil {
		if err := c.app.Agent.RenameSession(stored); err != nil {
			return sdk.UnstableSetSessionTitleResponse{}, internalError(err)
		}
		c.mu.Lock()
		c.title = stored
		c.mu.Unlock()
		return sdk.UnstableSetSessionTitleResponse{Title: stored}, nil
	}
	info, err := s.saved(ctx, params.SessionId)
	if err != nil {
		return sdk.UnstableSetSessionTitleResponse{}, err
	}
	if err := sessions().Rename(info.CWD, info.Path, stored); err != nil {
		return sdk.UnstableSetSessionTitleResponse{}, internalError(err)
	}
	return sdk.UnstableSetSessionTitleResponse{Title: stored}, nil
}

func (s *server) UnstableSessionStatus(ctx context.Context, params sdk.UnstableSessionStatusRequest) (sdk.UnstableSessionStatusResponse, error) {
	if err := s.known(params.SessionId); err != nil {
		return sdk.UnstableSessionStatusResponse{}, err
	}
	if _, err := s.conversation(params.SessionId); err == nil {
		return sdk.UnstableSessionStatusResponse{Status: sdk.UnstableSessionStatusOpen}, nil
	}
	if _, err := s.saved(ctx, params.SessionId); err != nil {
		return sdk.UnstableSessionStatusResponse{}, err
	}
	return sdk.UnstableSessionStatusResponse{Status: sdk.UnstableSessionStatusSaved}, nil
}

// saved finds a stored conversation of any project.
func (s *server) saved(ctx context.Context, id sdk.SessionId) (session.SessionInfo, error) {
	info, err := sessions().Find(ctx, string(id))
	if errors.Is(err, session.ErrNotFound) {
		return info, notFound(id, "Snow has no such conversation.")
	}
	if err != nil {
		return info, startError(err)
	}
	return info, nil
}

// UnstableSessionOptions reports the options a conversation would start with.
// It stores nothing and starts no MCP server, plugin, or command.
func (s *server) UnstableSessionOptions(ctx context.Context, params sdk.UnstableSessionOptionsRequest) (sdk.UnstableSessionOptionsResponse, error) {
	if err := s.checkInitialized(); err != nil {
		return sdk.UnstableSessionOptionsResponse{}, err
	}
	request := setup{cwd: params.Cwd, extra: params.AdditionalDirectories}
	if err := request.validate(); err != nil {
		return sdk.UnstableSessionOptionsResponse{}, err
	}
	var messages []protocol.Message
	mode := protocol.CollaborationMode("")
	if params.SessionId != nil && *params.SessionId != "" {
		if err := s.known(*params.SessionId); err != nil {
			return sdk.UnstableSessionOptionsResponse{}, err
		}
		if c, err := s.conversation(*params.SessionId); err == nil {
			return sdk.UnstableSessionOptionsResponse{ConfigOptions: c.configOptions(), Modes: c.modes()}, nil
		}
		info, err := storedIn(request.cwd, *params.SessionId)
		if errors.Is(err, session.ErrNotFound) {
			return sdk.UnstableSessionOptionsResponse{}, notFound(*params.SessionId, "Snow has no such conversation for this folder.")
		}
		if err == nil {
			messages, mode, err = storedState(info.Path)
		}
		if err != nil {
			return sdk.UnstableSessionOptionsResponse{}, internalError(err)
		}
	}
	a, err := s.probe(ctx, request.cwd)
	if err != nil {
		return sdk.UnstableSessionOptionsResponse{}, startError(err)
	}
	defer func() { logCleanup(a.Close()) }()
	preview := &conversation{stream: stream{server: s, cwd: request.cwd}, app: a}
	catalogCtx, cancel := context.WithTimeout(ctx, catalogTimeout)
	defer cancel()
	_, _ = a.LoadProviderCatalogs(catalogCtx)
	preview.restoreModel(catalogCtx, messages)
	if mode != "" {
		if err := a.Agent.SetMode(mode); err != nil {
			return sdk.UnstableSessionOptionsResponse{}, internalError(err)
		}
	}
	return sdk.UnstableSessionOptionsResponse{ConfigOptions: preview.configOptions(), Modes: preview.modes()}, nil
}

func storedState(path string) ([]protocol.Message, protocol.CollaborationMode, error) {
	store, err := sessions().Open(path)
	if err != nil {
		return nil, "", err
	}
	defer store.Close()
	messages, err := store.Messages()
	if err != nil {
		return nil, "", err
	}
	mode := protocol.ModeDefault
	if state, ok := store.(session.ThreadStateStore); ok {
		if mode, err = state.CollaborationMode(); err != nil {
			return nil, "", err
		}
	}
	return messages, cmp.Or(mode, protocol.ModeDefault), nil
}

// UnstableForkSession copies a conversation and opens the copy. The original
// does not change.
func (s *server) UnstableForkSession(ctx context.Context, params sdk.UnstableForkSessionRequest) (sdk.UnstableForkSessionResponse, error) {
	request := setup{params.Cwd, params.McpServers, params.AdditionalDirectories, params.SystemPrompt, params.ConfigOptions}
	if err := s.known(params.SessionId); err != nil {
		return sdk.UnstableForkSessionResponse{}, err
	}
	if err := request.validate(); err != nil {
		return sdk.UnstableForkSessionResponse{}, err
	}
	if params.Meta[forkPointMeta] != nil {
		return sdk.UnstableForkSessionResponse{}, invalidParams("Snow copies whole conversations and offers no fork points")
	}
	var source *app.App
	if c, err := s.conversation(params.SessionId); err == nil {
		if filepath.Clean(c.cwd) != filepath.Clean(request.cwd) {
			return sdk.UnstableForkSessionResponse{}, invalidParams("a copy stays in the folder of its original")
		}
		if c.busy() {
			return sdk.UnstableForkSessionResponse{}, busyError("this conversation is still working; stop it first")
		}
		source = c.app
	} else {
		info, err := storedIn(request.cwd, params.SessionId)
		if errors.Is(err, session.ErrNotFound) {
			return sdk.UnstableForkSessionResponse{}, notFound(params.SessionId, "Snow has no such conversation for this folder.")
		}
		if err != nil {
			return sdk.UnstableForkSessionResponse{}, internalError(err)
		}
		opts := s.probeOptions(request.cwd)
		opts.NoSession, opts.SessionPath, opts.RequireExistingSession = false, info.Path, true
		a, err := app.New(ctx, opts)
		if err != nil {
			return sdk.UnstableForkSessionResponse{}, startError(err)
		}
		defer func() { logCleanup(a.Close()) }()
		source = a
	}
	copied, err := source.ForkSession(ctx, protocol.SessionForkOptions{})
	if err != nil {
		return sdk.UnstableForkSessionResponse{}, internalError(err)
	}
	c, err := s.open(ctx, copied.SessionPath, request)
	if err != nil {
		return sdk.UnstableForkSessionResponse{}, err
	}
	s.announceLater(c)
	return sdk.UnstableForkSessionResponse{SessionId: c.id, ConfigOptions: c.reportOptions(), Modes: c.modes()}, nil
}
