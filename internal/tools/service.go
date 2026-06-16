package tools

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"tiny-rag-mcp-adapter/internal/apperror"
	"tiny-rag-mcp-adapter/internal/config"
	"tiny-rag-mcp-adapter/internal/formatting"
	"tiny-rag-mcp-adapter/internal/metrics"
	"tiny-rag-mcp-adapter/internal/observability"
	"tiny-rag-mcp-adapter/internal/retry"
	"tiny-rag-mcp-adapter/internal/tinyrag"
)

// TinyRAGClient 是工具服务依赖的 tiny_rag HTTP 能力接口，便于测试替换。
type TinyRAGClient interface {
	Search(ctx context.Context, req tinyrag.SearchRequest) (tinyrag.SearchResponse, error)
	Health(ctx context.Context) (string, error)
}

// SearchInput 是 rag_search 暴露给 agent 的全部输入。
type SearchInput struct {
	Query          string `json:"query"`
	KnowledgeScope string `json:"knowledge_scope,omitempty"`
}

// HealthOutput 是 rag_health 的 structuredContent 输出。
type HealthOutput struct {
	AdapterStatus    string   `json:"adapter_status"`
	UpstreamStatus   string   `json:"upstream_status"`
	TinyRAGBaseURL   string   `json:"tiny_rag_base_url"`
	ConfiguredScopes []string `json:"configured_scopes"`
	DefaultScope     string   `json:"default_scope"`
}

// Service 承载 MCP 工具的业务逻辑，隔离 MCP SDK 细节。
type Service struct {
	cfg      config.Config
	upstream TinyRAGClient
	metrics  *metrics.Registry
}

// NewService 创建 MCP 工具业务服务。
func NewService(cfg config.Config, upstream TinyRAGClient, registry *metrics.Registry) *Service {
	return &Service{cfg: cfg, upstream: upstream, metrics: registry}
}

// RagSearch 执行受限的知识库检索，并返回结构化证据和文本 fallback。
func (s *Service) RagSearch(ctx context.Context, input SearchInput) (formatting.Output, string, error) {
	ctx = observability.EnsureContext(ctx)
	start := time.Now()
	s.metrics.IncInflight()
	scopeName := strings.TrimSpace(input.KnowledgeScope)
	defer s.metrics.DecInflight()

	scope, err := s.validateSearchInput(input)
	if err != nil {
		s.metrics.ObserveToolCall("rag_search", "error", errorCode(err), scopeName, time.Since(start))
		observability.LogToolCall(ctx, "rag_search", "error", errorCode(err), scopeName, time.Since(start))
		return formatting.Output{}, "", err
	}
	if scopeName == "" {
		scopeName = scope.Name
	}

	request := tinyrag.SearchRequest{
		KBID:              scope.KBID,
		IndexID:           scope.IndexID,
		Query:             strings.TrimSpace(input.Query),
		RetrievalMode:     s.cfg.RetrievalMode,
		MaxResults:        s.cfg.SearchMaxResults,
		MaxCharsPerResult: s.cfg.ResultTextMaxChars,
		IncludeFullText:   false,
		IncludeNeighbors:  "snippets",
		Filters:           map[string]any{},
	}

	var response tinyrag.SearchResponse
	attempt := 0
	err = retry.Do(retry.Policy{
		MaxRetries: s.cfg.UpstreamMaxRetries,
		BaseDelay:  s.cfg.RetryBaseDelay,
		MaxDelay:   s.cfg.RetryMaxDelay,
	}, func() error {
		retryAttempt := attempt > 0
		attempt++
		callStart := time.Now()
		resp, callErr := s.upstream.Search(tinyrag.WithRequestID(ctx, observability.DownstreamRequestID(ctx)), request)
		callDuration := time.Since(callStart)
		s.observeUpstream(ctx, "/api/v1/search", callErr, callDuration, retryAttempt)
		if callErr != nil {
			if isRetryable(callErr) {
				s.metrics.IncRetry("/api/v1/search", errorCode(callErr))
			}
			return callErr
		}
		response = resp
		return nil
	})
	if err != nil {
		s.metrics.ObserveToolCall("rag_search", "error", errorCode(err), scopeName, time.Since(start))
		observability.LogToolCall(ctx, "rag_search", "error", errorCode(err), scopeName, time.Since(start))
		return formatting.Output{}, "", err
	}

	fillResponseDefaults(&response, request)
	output := formatting.Normalize(scope.Name, response, formatting.Limits{
		ResultTextMaxChars:        s.cfg.ResultTextMaxChars,
		FallbackMaxTotalChars:     s.cfg.FallbackMaxTotalChars,
		FallbackMaxCharsPerResult: s.cfg.FallbackMaxCharsPerResult,
	})
	fallback := formatting.FallbackText(output, formatting.Limits{
		FallbackMaxTotalChars:     s.cfg.FallbackMaxTotalChars,
		FallbackMaxCharsPerResult: s.cfg.FallbackMaxCharsPerResult,
	})
	s.metrics.ObserveToolCall("rag_search", "success", "", scopeName, time.Since(start))
	observability.LogToolCall(ctx, "rag_search", "success", "", scopeName, time.Since(start))
	return output, fallback, nil
}

// RagHealth 通过 MCP 工具路径检查 adapter 和上游 tiny_rag 可用性。
func (s *Service) RagHealth(ctx context.Context) (HealthOutput, error) {
	ctx = observability.EnsureContext(ctx)
	start := time.Now()

	out, err := s.Health(ctx)
	if err != nil {
		s.metrics.ObserveToolCall("rag_health", "error", errorCode(err), s.cfg.DefaultScope, time.Since(start))
		observability.LogToolCall(ctx, "rag_health", "error", errorCode(err), s.cfg.DefaultScope, time.Since(start))
		return HealthOutput{}, err
	}
	s.metrics.ObserveToolCall("rag_health", "success", "", s.cfg.DefaultScope, time.Since(start))
	observability.LogToolCall(ctx, "rag_health", "success", "", s.cfg.DefaultScope, time.Since(start))
	return out, nil
}

// Health 检查 adapter 和上游 tiny_rag 可用性，不记录 MCP tool 调用日志。
func (s *Service) Health(ctx context.Context) (HealthOutput, error) {
	ctx = observability.EnsureContext(ctx)
	s.metrics.IncInflight()
	defer s.metrics.DecInflight()

	callStart := time.Now()
	status, err := s.upstream.Health(tinyrag.WithRequestID(ctx, observability.DownstreamRequestID(ctx)))
	s.observeUpstream(ctx, "/health", err, time.Since(callStart), false)
	if err != nil {
		return HealthOutput{}, err
	}
	out := HealthOutput{
		AdapterStatus:    "ok",
		UpstreamStatus:   status,
		TinyRAGBaseURL:   s.cfg.HTTPBaseURL,
		ConfiguredScopes: s.configuredScopes(),
		DefaultScope:     s.cfg.DefaultScope,
	}
	return out, nil
}

func (s *Service) validateSearchInput(input SearchInput) (config.Scope, error) {
	serialized, err := json.Marshal(input)
	if err != nil {
		return config.Scope{}, apperror.New("REQUEST_LIMIT_EXCEEDED", "invalid request arguments")
	}
	if len(serialized) > s.cfg.MaxRequestBytes {
		return config.Scope{}, apperror.New("REQUEST_LIMIT_EXCEEDED", "request arguments are too large")
	}
	query := strings.TrimSpace(input.Query)
	if query == "" || len([]rune(query)) > s.cfg.MaxQueryChars {
		return config.Scope{}, apperror.New("REQUEST_LIMIT_EXCEEDED", "query is empty or too long")
	}
	scopeName := strings.TrimSpace(input.KnowledgeScope)
	if len([]rune(scopeName)) > s.cfg.MaxScopeChars {
		return config.Scope{}, apperror.New("REQUEST_LIMIT_EXCEEDED", "knowledge_scope is too long")
	}
	scope, ok := s.cfg.ResolveScope(scopeName)
	if !ok {
		return config.Scope{}, apperror.New("UNKNOWN_KNOWLEDGE_SCOPE", "requested knowledge_scope is not configured")
	}
	return scope, nil
}

func (s *Service) configuredScopes() []string {
	scopes := make([]string, 0, len(s.cfg.Scopes))
	for name := range s.cfg.Scopes {
		scopes = append(scopes, name)
	}
	sort.Strings(scopes)
	return scopes
}

func (s *Service) observeUpstream(ctx context.Context, endpoint string, err error, duration time.Duration, retryAttempt bool) {
	status := "success"
	code := ""
	if err != nil {
		status = "error"
		code = errorCode(err)
		if code == "UPSTREAM_TIMEOUT" {
			s.metrics.IncTimeout(endpoint)
		}
	}
	s.metrics.ObserveUpstream(endpoint, status, code, duration)
	observability.LogDownstreamCall(ctx, "tiny_rag", endpoint, status, code, duration, retryAttempt)
}

func fillResponseDefaults(resp *tinyrag.SearchResponse, req tinyrag.SearchRequest) {
	if resp.Query == "" {
		resp.Query = req.Query
	}
	if resp.KBID == "" {
		resp.KBID = req.KBID
	}
	if resp.IndexID == "" {
		resp.IndexID = req.IndexID
	}
	if resp.RetrievalMode == "" {
		resp.RetrievalMode = req.RetrievalMode
	}
}

func errorCode(err error) string {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return "UNKNOWN_ERROR"
}

func isRetryable(err error) bool {
	var retryable retry.RetryableError
	return errors.As(err, &retryable)
}
