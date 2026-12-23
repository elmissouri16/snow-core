// Package openaicompat implements a user-configured OpenAI Responses-compatible provider.
package openaicompat

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/elmissouri16/snow-core/internal/auth"
	providerpkg "github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/internal/provider/opencodego"
	"github.com/elmissouri16/snow-core/internal/provider/responsesapi"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	ProviderID = "openai-compatible"
	EnvAPIKey  = "OPENAI_API_KEY"
)

const (
	maxModelsResponseBytes = 4 << 20
	maxErrorResponseBytes  = 1000
)

type Config struct {
	// ProviderID names this endpoint/profile in Snow. Empty uses the legacy
	// openai-compatible ID.
	ProviderID string
	BaseURL    string
	// APIKey is an explicit adapter fallback usable for discovery and Chat.
	APIKey string
	// DiscoveryAPIKey is used only by ListModels. App wiring places auth-store
	// keys here so deleting a stored key cannot leave a live Chat fallback.
	DiscoveryAPIKey   string
	DefaultModel      string
	HTTPClient        *http.Client
	DiscoveryTimeout  time.Duration
	StreamIdleTimeout time.Duration
	// DisableEnvAPIKey prevents named profiles from silently sharing the legacy
	// OPENAI_API_KEY fallback.
	DisableEnvAPIKey bool
}

type Provider struct {
	providerID        string
	responsesURL      string
	chatURL           string
	modelsURL         string
	apiKey            string
	discoveryAPIKey   string
	defaultModel      string
	client            *http.Client
	discoveryTimeout  time.Duration
	streamIdleTimeout time.Duration
	useEnvAPIKey      bool
	wireMode          atomic.Uint32
}

func New(cfg Config) (*Provider, error) {
	providerID := strings.TrimSpace(cfg.ProviderID)
	if providerID == "" {
		providerID = ProviderID
	}
	var responsesURL, modelsURL string
	var err error
	if strings.TrimSpace(cfg.BaseURL) != "" {
		responsesURL, modelsURL, err = normalizeEndpoints(cfg.BaseURL)
		if err != nil {
			return nil, err
		}
	}
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	timeout := cfg.DiscoveryTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	streamIdleTimeout := cfg.StreamIdleTimeout
	if streamIdleTimeout == 0 {
		streamIdleTimeout = providerpkg.DefaultStreamIdleTimeout
	} else if streamIdleTimeout < 0 {
		streamIdleTimeout = -1
	}
	return &Provider{providerID: providerID, responsesURL: responsesURL, chatURL: siblingEndpoint(responsesURL, "chat/completions"), modelsURL: modelsURL, apiKey: cfg.APIKey, discoveryAPIKey: cfg.DiscoveryAPIKey, defaultModel: strings.TrimSpace(cfg.DefaultModel), client: client, discoveryTimeout: timeout, streamIdleTimeout: streamIdleTimeout, useEnvAPIKey: !cfg.DisableEnvAPIKey}, nil
}

func normalizeEndpoints(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("openai-compatible: invalid base URL: %w", err)
	}
	if !u.IsAbs() || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", errors.New("openai-compatible: base URL must be an absolute HTTP(S) URL")
	}
	if u.User != nil {
		return "", "", errors.New("openai-compatible: base URL must not contain userinfo")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return "", "", errors.New("openai-compatible: base URL must not contain a query string")
	}
	if u.Fragment != "" {
		return "", "", errors.New("openai-compatible: base URL must not contain a fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(u.Path, "/responses") {
		responses := u.String()
		u.Path = strings.TrimSuffix(u.Path, "/responses") + "/models"
		return responses, u.String(), nil
	}
	if before, ok := strings.CutSuffix(u.Path, "/chat/completions"); ok {
		basePath := before
		u.Path = basePath + "/responses"
		responses := u.String()
		u.Path = basePath + "/models"
		return responses, u.String(), nil
	}
	basePath := u.Path
	u.Path = basePath + "/responses"
	responses := u.String()
	u.Path = basePath + "/models"
	return responses, u.String(), nil
}

func siblingEndpoint(responsesURL, suffix string) string {
	u, err := url.Parse(responsesURL)
	if err != nil || responsesURL == "" {
		return ""
	}
	u.Path = strings.TrimSuffix(u.Path, "/responses") + "/" + suffix
	return u.String()
}

const (
	wireModeUnknown uint32 = iota
	wireModeResponses
	wireModeChatCompletions
)

func (p *Provider) ID() string       { return p.providerID }
func (p *Provider) Configured() bool { return p.responsesURL != "" }

func (p *Provider) DefaultModel() protocol.Model {
	if p.defaultModel == "" {
		return protocol.Model{}
	}
	return protocol.Model{Provider: p.providerID, ID: p.defaultModel, SupportsTools: true}
}

func (p *Provider) resolveKey(creds auth.Credential) string {
	if creds.Key != "" {
		return creds.Key
	}
	if p.apiKey != "" {
		return p.apiKey
	}
	if p.useEnvAPIKey {
		return os.Getenv(EnvAPIKey)
	}
	return ""
}

func (p *Provider) resolveDiscoveryKey() string {
	if p.apiKey != "" {
		return p.apiKey
	}
	if p.discoveryAPIKey != "" {
		return p.discoveryAPIKey
	}
	if p.useEnvAPIKey {
		return os.Getenv(EnvAPIKey)
	}
	return ""
}

func (p *Provider) staticCatalog() []protocol.Model {
	if p.defaultModel == "" {
		return nil
	}
	return []protocol.Model{{Provider: p.providerID, ID: p.defaultModel, SupportsTools: true}}
}

type modelList struct {
	Data []modelRecord `json:"data"`
}
type modelRecord struct {
	ID                        string                 `json:"id"`
	Name                      string                 `json:"name"`
	DisplayName               string                 `json:"display_name"`
	ContextWindow             int                    `json:"context_window"`
	ContextLength             int                    `json:"context_length"`
	MaxOutputTokens           int                    `json:"max_output_tokens"`
	MaxCompletionTokens       int                    `json:"max_completion_tokens"`
	Pricing                   *protocol.ModelPricing `json:"pricing,omitempty"`
	SupportsTools             *bool                  `json:"supports_tools"`
	SupportsThinking          *bool                  `json:"supports_thinking"`
	SupportsVision            *bool                  `json:"supports_vision"`
	SupportsVerbosity         *bool                  `json:"supports_verbosity"`
	SupportsReasoningSummary  *bool                  `json:"supports_reasoning_summary"`
	Reasoning                 *bool                  `json:"reasoning"`
	ThinkingLevels            []string               `json:"thinking_levels"`
	ReasoningEfforts          []string               `json:"reasoning_efforts"`
	SupportedReasoningEfforts []string               `json:"supported_reasoning_efforts"`
	Input                     []string               `json:"input"`
	Capabilities              *modelCapabilities     `json:"capabilities,omitempty"`
	Architecture              *modelArchitecture     `json:"architecture,omitempty"`
}
type modelCapabilities struct {
	Tools            *bool    `json:"tools"`
	Thinking         *bool    `json:"thinking"`
	Reasoning        *bool    `json:"reasoning"`
	Vision           *bool    `json:"vision"`
	Verbosity        *bool    `json:"verbosity"`
	ReasoningSummary *bool    `json:"reasoning_summary"`
	ThinkingLevels   []string `json:"thinking_levels"`
	ReasoningEfforts []string `json:"reasoning_efforts"`
}
type modelArchitecture struct {
	InputModalities []string `json:"input_modalities"`
}

func (p *Provider) ListModels(ctx context.Context) ([]protocol.Model, error) {
	return p.listModels(ctx, p.resolveDiscoveryKey())
}

func (p *Provider) ListModelsWithCredential(ctx context.Context, credential auth.Credential) ([]protocol.Model, error) {
	return p.listModels(ctx, credential.Key)
}

func (p *Provider) listModels(ctx context.Context, key string) ([]protocol.Model, error) {
	fallback := p.staticCatalog()
	if p.modelsURL == "" {
		return fallback, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	discoveryCtx, cancel := context.WithTimeout(ctx, p.discoveryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(discoveryCtx, http.MethodGet, p.modelsURL, nil)
	if err != nil {
		return fallbackOrError(fallback, err)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := secureClient(p.client).Do(req)
	if err != nil {
		return fallbackOrError(fallback, errors.New("model discovery request failed"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fallbackOrError(fallback, fmt.Errorf("model discovery returned HTTP %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxModelsResponseBytes+1))
	if err != nil || len(body) > maxModelsResponseBytes {
		return fallbackOrError(fallback, errors.New("model discovery response is invalid or too large"))
	}
	var payload modelList
	if json.Unmarshal(body, &payload) != nil {
		return fallbackOrError(fallback, errors.New("model discovery response is invalid"))
	}
	models := make([]protocol.Model, 0, len(payload.Data))
	seen := map[string]bool{}
	for _, record := range payload.Data {
		model, ok := normalizeModel(record)
		if !ok || seen[model.ID] {
			continue
		}
		model.Provider = p.providerID
		seen[model.ID] = true
		models = append(models, model)
	}
	if len(models) == 0 {
		return fallbackOrError(fallback, errors.New("model discovery returned no valid models"))
	}
	if p.defaultModel != "" && !seen[p.defaultModel] {
		models = append(models, protocol.Model{Provider: p.providerID, ID: p.defaultModel, SupportsTools: true})
	}
	return models, nil
}

func fallbackOrError(fallback []protocol.Model, err error) ([]protocol.Model, error) {
	if len(fallback) > 0 {
		return fallback, nil
	}
	return nil, fmt.Errorf("openai-compatible: %w", err)
}

func normalizeModel(r modelRecord) (protocol.Model, bool) {
	r.ID = strings.TrimSpace(r.ID)
	if r.ID == "" {
		return protocol.Model{}, false
	}
	m := protocol.Model{Provider: ProviderID, ID: r.ID, DisplayName: firstNonempty(r.DisplayName, r.Name), SupportsTools: true, Pricing: r.Pricing,
		ContextWindow:   max(r.ContextWindow, r.ContextLength),
		MaxOutputTokens: max(r.MaxOutputTokens, r.MaxCompletionTokens)}
	if r.SupportsTools != nil {
		m.SupportsTools = *r.SupportsTools
	} else if r.Capabilities != nil && r.Capabilities.Tools != nil {
		m.SupportsTools = *r.Capabilities.Tools
	}
	visionExplicit := false
	if r.SupportsVision != nil {
		m.SupportsVision = *r.SupportsVision
		visionExplicit = true
	} else if r.Capabilities != nil && r.Capabilities.Vision != nil {
		m.SupportsVision = *r.Capabilities.Vision
		visionExplicit = true
	}
	if !visionExplicit {
		inputs := slices.Clone(r.Input)
		if r.Architecture != nil {
			inputs = append(inputs, r.Architecture.InputModalities...)
		}
		for _, input := range inputs {
			if strings.EqualFold(input, "image") {
				m.SupportsVision = true
			}
		}
	}
	if r.SupportsVerbosity != nil {
		m.SupportsVerbosity = *r.SupportsVerbosity
	} else if r.Capabilities != nil && r.Capabilities.Verbosity != nil {
		m.SupportsVerbosity = *r.Capabilities.Verbosity
	}
	if r.SupportsReasoningSummary != nil {
		value := *r.SupportsReasoningSummary
		m.SupportsReasoningSummary = &value
	} else if r.Capabilities != nil && r.Capabilities.ReasoningSummary != nil {
		value := *r.Capabilities.ReasoningSummary
		m.SupportsReasoningSummary = &value
	}
	thinking, thinkingExplicit := false, false
	switch {
	case r.SupportsThinking != nil:
		thinking, thinkingExplicit = *r.SupportsThinking, true
	case r.Reasoning != nil:
		thinking, thinkingExplicit = *r.Reasoning, true
	case r.Capabilities != nil && r.Capabilities.Thinking != nil:
		thinking, thinkingExplicit = *r.Capabilities.Thinking, true
	case r.Capabilities != nil && r.Capabilities.Reasoning != nil:
		thinking, thinkingExplicit = *r.Capabilities.Reasoning, true
	}
	var levels []string
	levels = append(levels, r.ThinkingLevels...)
	levels = append(levels, r.ReasoningEfforts...)
	levels = append(levels, r.SupportedReasoningEfforts...)
	if r.Capabilities != nil {
		levels = append(levels, r.Capabilities.ThinkingLevels...)
		levels = append(levels, r.Capabilities.ReasoningEfforts...)
	}
	if !thinkingExplicit || thinking {
		m.ThinkingLevels = normalizeLevels(levels)
	}
	m.SupportsThinking = thinking || (!thinkingExplicit && len(m.ThinkingLevels) > 0)
	return m, true
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
func normalizeLevels(values []string) []protocol.ThinkingLevel {
	seen := map[protocol.ThinkingLevel]bool{}
	var out []protocol.ThinkingLevel
	for _, value := range values {
		level := protocol.ThinkingLevel(strings.ToLower(strings.TrimSpace(value)))
		if level == "none" {
			level = protocol.ThinkingOff
		}
		if level == protocol.ThinkingOff || level == "" || seen[level] {
			continue
		}
		switch level {
		case protocol.ThinkingMinimal, protocol.ThinkingLow, protocol.ThinkingMedium, protocol.ThinkingHigh, protocol.ThinkingXHigh, protocol.ThinkingMax, protocol.ThinkingUltra:
			seen[level] = true
			out = append(out, level)
		}
	}
	slices.SortStableFunc(out, func(a, b protocol.ThinkingLevel) int {
		return cmp.Compare(levelRank(a), levelRank(b))
	})
	return out
}
func levelRank(level protocol.ThinkingLevel) int {
	for i, candidate := range protocol.KnownThinkingLevels() {
		if candidate == level {
			return i
		}
	}
	return 99
}

func (p *Provider) Chat(ctx context.Context, creds auth.Credential, request protocol.ChatRequest) (protocol.EventStream, error) {
	if p.responsesURL == "" {
		return newErrorStream(ctx, errors.New("openai-compatible: base URL is required; pass --base-url or configure providers.openai-compatible.base_url")), nil
	}
	if !request.Model.SupportsVision && requestHasImages(request) {
		return newErrorStream(ctx, fmt.Errorf("openai-compatible: model %q does not advertise image input support", request.Model.ID)), nil
	}
	if !request.Model.SupportsThinking {
		request = withoutProviderReasoning(request)
	}
	key := p.resolveKey(creds)
	if p.wireMode.Load() == wireModeChatCompletions {
		return p.chatCompletions(ctx, key, request)
	}
	options := responsesapi.RequestOptions{ProviderID: p.providerID, IncludeEncryptedReasoning: request.Model.SupportsThinking && protocol.NormalizeThinkingLevel(request.Thinking) != protocol.ThinkingOff}
	// OpenAI routes by this key; strict compatible servers may reject it.
	if strings.HasPrefix(p.responsesURL, "https://api.openai.com/") {
		options.PromptCacheKey = request.SessionAffinityKey[:min(len(request.SessionAffinityKey), 64)]
	}
	body, err := responsesapi.BuildRequest(request, options)
	if err != nil {
		return newErrorStream(ctx, fmt.Errorf("openai-compatible: build request: %w", err)), nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.responsesURL, bytes.NewReader(body))
	if err != nil {
		return newErrorStream(ctx, errors.New("openai-compatible: create request failed")), nil
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := secureClient(p.client).Do(req)
	if err != nil {
		cause := &providerpkg.CauseError{Message: "openai-compatible: network request failed", Cause: err}
		return newErrorStream(ctx, &providerpkg.AdvisedError{Err: cause, Advice: providerpkg.RetryAdvice{Kind: providerpkg.RetryTransient}}), nil
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorResponseBytes))
		_ = resp.Body.Close()
		p.wireMode.Store(wireModeChatCompletions)
		return p.chatCompletions(ctx, key, request)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorResponseBytes))
		message := providerpkg.RedactSecrets(responseMessage(snippet), key)
		if resp.StatusCode == http.StatusPaymentRequired {
			return newErrorStream(ctx, &providerpkg.LimitError{Provider: p.providerID, Status: resp.StatusCode, Message: message}), nil
		}
		if resp.StatusCode == http.StatusUnauthorized {
			return newErrorStream(ctx, errors.New("openai-compatible: credential rejected (HTTP 401)")), nil
		}
		cause := fmt.Errorf("openai-compatible: HTTP %d: %s", resp.StatusCode, truncate(message, 500))
		if advice, retryable := providerpkg.HTTPRetryAdvice(resp.StatusCode, resp.Header, time.Now(), 24*time.Hour); retryable {
			if advice.Kind == providerpkg.RetryRateLimit {
				return newErrorStream(ctx, &providerpkg.RateLimitError{Provider: p.providerID, Status: resp.StatusCode, Message: message, RetryAfter: advice.RetryAfter}), nil
			}
			return newErrorStream(ctx, &providerpkg.AdvisedError{Err: cause, Advice: advice}), nil
		}
		return newErrorStream(ctx, cause), nil
	}
	p.wireMode.Store(wireModeResponses)
	mediaType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if !strings.EqualFold(mediaType, "text/event-stream") {
		defer resp.Body.Close()
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorResponseBytes))
		message := providerpkg.RedactSecrets(responseMessage(snippet), key)
		message = strings.ToValidUTF8(message, "�")
		if message == "" {
			message = "expected text/event-stream response"
		}
		return newErrorStream(ctx, fmt.Errorf("openai-compatible: incompatible response content type %q: %s", mediaType, truncate(message, 500))), nil
	}
	return responsesapi.NewStreamWithIdleTimeout(ctx, resp, p.providerID, p.streamIdleTimeout, key), nil
}

func (p *Provider) chatCompletions(ctx context.Context, key string, request protocol.ChatRequest) (protocol.EventStream, error) {
	compatible, err := opencodego.New(opencodego.Config{
		BaseURL:           strings.TrimSuffix(p.chatURL, "/chat/completions"),
		APIKey:            key,
		HTTPClient:        secureClient(p.client),
		DefaultModel:      request.Model.ID,
		ProviderID:        p.providerID,
		AllowAnonymous:    true,
		DisableEnvAPIKey:  true,
		StreamIdleTimeout: p.streamIdleTimeout,
	})
	if err != nil {
		return newErrorStream(ctx, fmt.Errorf("openai-compatible: initialize Chat Completions fallback: %w", err)), nil
	}
	return compatible.Chat(ctx, auth.Credential{Type: auth.CredentialAPIKey, Key: key}, request)
}

func requestHasImages(request protocol.ChatRequest) bool {
	for _, message := range request.Messages {
		for _, block := range message.Content {
			if block.Type == protocol.BlockImage {
				return true
			}
		}
	}
	return false
}

func withoutProviderReasoning(request protocol.ChatRequest) protocol.ChatRequest {
	hasProviderData := false
	for _, message := range request.Messages {
		for _, block := range message.Content {
			if block.Type == protocol.BlockProviderData {
				hasProviderData = true
				break
			}
		}
		if hasProviderData {
			break
		}
	}
	if !hasProviderData {
		return request
	}

	request.Messages = slices.Clone(request.Messages)
	for i, message := range request.Messages {
		removeProviderData := false
		for _, block := range message.Content {
			if block.Type == protocol.BlockProviderData {
				removeProviderData = true
				break
			}
		}
		if !removeProviderData {
			continue
		}
		message = message.Clone()
		content := message.Content[:0]
		for _, block := range message.Content {
			if block.Type != protocol.BlockProviderData {
				content = append(content, block)
			}
		}
		message.Content = content
		request.Messages[i] = message
	}
	return request
}

func responseMessage(body []byte) string {
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) == nil && payload.Error.Message != "" {
		return payload.Error.Message
	}
	return strings.TrimSpace(string(body))
}
func truncate(value string, n int) string {
	value = strings.ToValidUTF8(value, "�")
	if len(value) <= n {
		return value
	}
	body := []byte(value)[:n]
	for len(body) > 0 && !utf8.Valid(body) {
		body = body[:len(body)-1]
	}
	return string(body) + "…"
}

type noUserinfoTransport struct{ base http.RoundTripper }

func (t noUserinfoTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.User != nil {
		return nil, errors.New("request URL userinfo rejected")
	}
	return t.base.RoundTrip(req)
}
func secureClient(base *http.Client) *http.Client {
	copy := *base
	transport := copy.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	copy.Transport = noUserinfoTransport{base: transport}
	previous := copy.CheckRedirect
	copy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.User != nil {
			return errors.New("redirect URL userinfo rejected")
		}
		if len(via) > 0 {
			origin := via[0].URL
			if origin.User != nil || req.URL.Scheme != origin.Scheme || req.URL.Host != origin.Host {
				return errors.New("cross-origin redirect rejected")
			}
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if previous != nil {
			return previous(req, via)
		}
		return nil
	}
	return &copy
}

type errorStream struct {
	ctx  context.Context
	err  error
	once sync.Once
}

func newErrorStream(ctx context.Context, err error) *errorStream {
	return &errorStream{ctx: ctx, err: err}
}
func (s *errorStream) Next(ctx context.Context) (protocol.StreamEvent, error) {
	var event protocol.StreamEvent
	emitted := false
	s.once.Do(func() { event = protocol.StreamEvent{Type: protocol.EvStreamError, Err: s.err}; emitted = true })
	if emitted {
		return event, nil
	}
	select {
	case <-ctx.Done():
		return protocol.StreamEvent{}, ctx.Err()
	case <-s.ctx.Done():
		return protocol.StreamEvent{}, s.ctx.Err()
	default:
		return protocol.StreamEvent{}, io.EOF
	}
}
func (*errorStream) Close() error { return nil }
