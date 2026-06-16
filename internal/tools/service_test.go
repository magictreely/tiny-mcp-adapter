package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"tiny-rag-mcp-adapter/internal/apperror"
	"tiny-rag-mcp-adapter/internal/config"
	"tiny-rag-mcp-adapter/internal/observability"
	"tiny-rag-mcp-adapter/internal/retry"
	"tiny-rag-mcp-adapter/internal/tinyrag"
)

type fakeTinyRAG struct {
	last       tinyrag.SearchRequest
	searchErrs []error
	calls      int
}

func (f *fakeTinyRAG) Search(ctx context.Context, req tinyrag.SearchRequest) (tinyrag.SearchResponse, error) {
	f.calls++
	f.last = req
	if len(f.searchErrs) > 0 {
		err := f.searchErrs[0]
		f.searchErrs = f.searchErrs[1:]
		if err != nil {
			return tinyrag.SearchResponse{}, err
		}
	}
	return tinyrag.SearchResponse{
		Query:         req.Query,
		KBID:          req.KBID,
		IndexID:       req.IndexID,
		RetrievalMode: req.RetrievalMode,
		ResultCount:   0,
	}, nil
}

func (f *fakeTinyRAG) Health(ctx context.Context) (string, error) {
	return "ok", nil
}

func TestSearchUsesConfiguredScopeAndInternalCaps(t *testing.T) {
	upstream := &fakeTinyRAG{}
	service := NewService(testConfig(), upstream, nil)

	out, fallback, err := service.RagSearch(context.Background(), SearchInput{Query: " 热处理 "})
	if err != nil {
		t.Fatalf("RagSearch() error = %v", err)
	}
	if out.KnowledgeScope != "spec" || out.KBID != "kb" || out.IndexID != "idx" {
		t.Fatalf("unexpected output: %+v", out)
	}
	if upstream.last.Query != "热处理" {
		t.Fatalf("query was not trimmed: %q", upstream.last.Query)
	}
	if upstream.last.MaxResults != 5 || upstream.last.MaxCharsPerResult != 1200 || upstream.last.IncludeFullText {
		t.Fatalf("unexpected upstream request: %+v", upstream.last)
	}
	if upstream.last.IncludeNeighbors != "snippets" || upstream.last.Filters == nil {
		t.Fatalf("expected snippets neighbors and empty filters: %+v", upstream.last)
	}
	if fallback == "" {
		t.Fatalf("expected fallback")
	}
}

func TestSearchRejectsUnknownScope(t *testing.T) {
	service := NewService(testConfig(), &fakeTinyRAG{}, nil)
	_, _, err := service.RagSearch(context.Background(), SearchInput{Query: "热处理", KnowledgeScope: "unknown"})
	if err == nil {
		t.Fatalf("expected unknown scope error")
	}
	assertCode(t, err, "UNKNOWN_KNOWLEDGE_SCOPE")
}

func TestSearchRejectsOverlongQuery(t *testing.T) {
	cfg := testConfig()
	cfg.MaxQueryChars = 3
	service := NewService(cfg, &fakeTinyRAG{}, nil)

	_, _, err := service.RagSearch(context.Background(), SearchInput{Query: "热处理要求"})
	if err == nil {
		t.Fatalf("expected query limit error")
	}
	assertCode(t, err, "REQUEST_LIMIT_EXCEEDED")
}

func TestSearchRetriesOnce(t *testing.T) {
	upstream := &fakeTinyRAG{
		searchErrs: []error{retry.RetryableError{Err: apperror.New("UPSTREAM_UNAVAILABLE", "down")}, nil},
	}
	cfg := testConfig()
	cfg.RetryBaseDelay = time.Nanosecond
	cfg.RetryMaxDelay = time.Nanosecond
	service := NewService(cfg, upstream, nil)

	_, _, err := service.RagSearch(context.Background(), SearchInput{Query: "热处理"})
	if err != nil {
		t.Fatalf("RagSearch() error = %v", err)
	}
	if upstream.calls != 2 {
		t.Fatalf("calls = %d", upstream.calls)
	}
}

func TestHealthReturnsConfiguredScopes(t *testing.T) {
	service := NewService(testConfig(), &fakeTinyRAG{}, nil)
	out, err := service.RagHealth(context.Background())
	if err != nil {
		t.Fatalf("RagHealth() error = %v", err)
	}
	if out.AdapterStatus != "ok" || out.UpstreamStatus != "ok" || out.DefaultScope != "spec" {
		t.Fatalf("unexpected health output: %+v", out)
	}
	if len(out.ConfiguredScopes) != 1 || out.ConfiguredScopes[0] != "spec" {
		t.Fatalf("unexpected scopes: %+v", out.ConfiguredScopes)
	}
}

func testConfig() config.Config {
	return config.Config{
		HTTPBaseURL:               "http://tiny_rag:8080",
		DefaultScope:              "spec",
		Scopes:                    map[string]config.Scope{"spec": {Name: "spec", KBID: "kb", IndexID: "idx"}},
		RetrievalMode:             "auto",
		Timeout:                   60 * time.Second,
		UpstreamMaxRetries:        1,
		RetryBaseDelay:            100 * time.Millisecond,
		RetryMaxDelay:             300 * time.Millisecond,
		MaxRequestBytes:           32768,
		MaxQueryChars:             2000,
		MaxScopeChars:             64,
		SearchMaxResults:          5,
		ResultTextMaxChars:        1200,
		FallbackMaxTotalChars:     4000,
		FallbackMaxCharsPerResult: 500,
	}
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected app error, got %T: %v", err, err)
	}
	if appErr.Code != code {
		t.Fatalf("code = %s, want %s", appErr.Code, code)
	}
}

func TestSearchRejectsLargeSerializedInput(t *testing.T) {
	cfg := testConfig()
	cfg.MaxRequestBytes = 20
	service := NewService(cfg, &fakeTinyRAG{}, nil)

	_, _, err := service.RagSearch(context.Background(), SearchInput{Query: strings.Repeat("a", 30)})
	if err == nil {
		t.Fatalf("expected request size error")
	}
	assertCode(t, err, "REQUEST_LIMIT_EXCEEDED")
}

func TestSearchWritesToolAndDownstreamLogs(t *testing.T) {
	var buf bytes.Buffer
	observability.SetLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{})))
	t.Cleanup(func() {
		observability.SetLogger(nil)
	})

	upstream := &fakeTinyRAG{}
	service := NewService(testConfig(), upstream, nil)
	ctx := observability.WithContext(context.Background(), observability.Context{
		TraceID:             "trace-1",
		AdapterRequestID:    "adapter-1",
		CallerRequestID:     "caller-1",
		DownstreamRequestID: "trace-1",
	})

	_, _, err := service.RagSearch(ctx, SearchInput{Query: "热处理", KnowledgeScope: "spec"})
	if err != nil {
		t.Fatalf("RagSearch() error = %v", err)
	}

	logs := decodeJSONLogs(t, buf.String())
	if len(logs) != 2 {
		t.Fatalf("log count = %d, logs = %#v", len(logs), logs)
	}
	if logs[0]["event"] != "downstream_call" {
		t.Fatalf("first event = %v", logs[0]["event"])
	}
	if logs[0]["downstream_service"] != "tiny_rag" || logs[0]["downstream_endpoint"] != "/api/v1/search" {
		t.Fatalf("unexpected downstream log: %#v", logs[0])
	}
	if logs[1]["event"] != "mcp_tool_call" {
		t.Fatalf("second event = %v", logs[1]["event"])
	}
	if logs[1]["tool"] != "rag_search" || logs[1]["status"] != "success" {
		t.Fatalf("unexpected tool log: %#v", logs[1])
	}
	if logs[1]["trace_id"] != "trace-1" || logs[1]["adapter_request_id"] != "adapter-1" || logs[1]["caller_request_id"] != "caller-1" {
		t.Fatalf("missing request ids: %#v", logs[1])
	}
	if _, ok := logs[1]["query"]; ok {
		t.Fatalf("tool log must not include query text: %#v", logs[1])
	}
}

func TestSearchMarksRetriedDownstreamLog(t *testing.T) {
	var buf bytes.Buffer
	observability.SetLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{})))
	t.Cleanup(func() {
		observability.SetLogger(nil)
	})

	upstream := &fakeTinyRAG{
		searchErrs: []error{retry.RetryableError{Err: apperror.New("UPSTREAM_UNAVAILABLE", "down")}, nil},
	}
	cfg := testConfig()
	cfg.RetryBaseDelay = time.Nanosecond
	cfg.RetryMaxDelay = time.Nanosecond
	service := NewService(cfg, upstream, nil)
	ctx := observability.WithContext(context.Background(), observability.Context{
		TraceID:             "trace-2",
		AdapterRequestID:    "adapter-2",
		DownstreamRequestID: "trace-2",
	})

	_, _, err := service.RagSearch(ctx, SearchInput{Query: "热处理"})
	if err != nil {
		t.Fatalf("RagSearch() error = %v", err)
	}

	logs := decodeJSONLogs(t, buf.String())
	var downstream []map[string]any
	for _, item := range logs {
		if item["event"] == "downstream_call" {
			downstream = append(downstream, item)
		}
	}
	if len(downstream) != 2 {
		t.Fatalf("downstream log count = %d, logs = %#v", len(downstream), logs)
	}
	if downstream[0]["retry"] != false {
		t.Fatalf("first retry = %v", downstream[0]["retry"])
	}
	if downstream[1]["retry"] != true {
		t.Fatalf("second retry = %v", downstream[1]["retry"])
	}
}

func TestSearchGeneratesConsistentIDsWithoutHTTPMiddleware(t *testing.T) {
	var buf bytes.Buffer
	observability.SetLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{})))
	t.Cleanup(func() {
		observability.SetLogger(nil)
	})

	service := NewService(testConfig(), &fakeTinyRAG{}, nil)
	_, _, err := service.RagSearch(context.Background(), SearchInput{Query: "热处理"})
	if err != nil {
		t.Fatalf("RagSearch() error = %v", err)
	}

	logs := decodeJSONLogs(t, buf.String())
	if len(logs) != 2 {
		t.Fatalf("log count = %d, logs = %#v", len(logs), logs)
	}
	if logs[0]["trace_id"] == "" || logs[0]["adapter_request_id"] == "" {
		t.Fatalf("missing generated ids: %#v", logs[0])
	}
	if logs[0]["trace_id"] != logs[1]["trace_id"] {
		t.Fatalf("trace ids differ: %#v", logs)
	}
	if logs[0]["adapter_request_id"] != logs[1]["adapter_request_id"] {
		t.Fatalf("adapter request ids differ: %#v", logs)
	}
}

func decodeJSONLogs(t *testing.T, raw string) []map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	out := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var item map[string]any
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			t.Fatalf("decode log %q: %v", line, err)
		}
		out = append(out, item)
	}
	return out
}
