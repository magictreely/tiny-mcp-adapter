package tinyrag

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tiny-rag-mcp-adapter/internal/apperror"
	"tiny-rag-mcp-adapter/internal/retry"
)

func TestSearchSendsConfiguredBodyAndAPIKey(t *testing.T) {
	var got map[string]any
	var requestID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/search" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "secret" {
			t.Fatalf("missing api key")
		}
		requestID = r.Header.Get("X-Request-ID")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(SearchResponse{Query: "热处理", ResultCount: 0})
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second)
	ctx := WithRequestID(context.Background(), "req-1")
	_, err := client.Search(ctx, SearchRequest{
		KBID:              "kb",
		IndexID:           "idx",
		Query:             "热处理",
		RetrievalMode:     "auto",
		MaxResults:        5,
		MaxCharsPerResult: 1200,
		IncludeFullText:   false,
		IncludeNeighbors:  "snippets",
		Filters:           map[string]any{},
	})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if got["kb_id"] != "kb" || got["index_id"] != "idx" || got["max_results"].(float64) != 5 {
		t.Fatalf("unexpected request body: %#v", got)
	}
	if requestID != "req-1" {
		t.Fatalf("request id = %q", requestID)
	}
}

func TestHealthCallsUpstreamHealth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second)
	status, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("Health() error = %v", err)
	}
	if status != "ok" {
		t.Fatalf("status = %s", status)
	}
}

func TestSearchMapsUpstreamAppError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    "VALIDATION_ERROR",
				"message": "bad query",
				"details": map[string]any{"field": "query"},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second)
	_, err := client.Search(context.Background(), SearchRequest{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected app error, got %T", err)
	}
	if appErr.Code != "VALIDATION_ERROR" || appErr.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("unexpected error: %+v", appErr)
	}
}

func TestSearchMarksRetryableStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"code": "VECTOR_STORE_UNAVAILABLE", "message": "qdrant down"},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second)
	_, err := client.Search(context.Background(), SearchRequest{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var retryable retry.RetryableError
	if !errors.As(err, &retryable) {
		t.Fatalf("expected retryable error, got %T: %v", err, err)
	}
}

func TestSearchRejectsBadSuccessJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "secret", time.Second)
	_, err := client.Search(context.Background(), SearchRequest{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected app error, got %T", err)
	}
	if appErr.Code != "UPSTREAM_BAD_RESPONSE" {
		t.Fatalf("code = %s", appErr.Code)
	}
}
