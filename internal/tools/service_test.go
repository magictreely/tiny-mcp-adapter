package tools

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tiny-rag-mcp-adapter/internal/apperror"
	"tiny-rag-mcp-adapter/internal/config"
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
