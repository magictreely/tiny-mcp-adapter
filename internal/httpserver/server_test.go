package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tiny-rag-mcp-adapter/internal/config"
	"tiny-rag-mcp-adapter/internal/observability"
	"tiny-rag-mcp-adapter/internal/tinyrag"
	"tiny-rag-mcp-adapter/internal/tools"
)

func TestHealthzDoesNotCallUpstream(t *testing.T) {
	app := New(nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	app.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestReadyzWithoutServiceIsUnavailable(t *testing.T) {
	app := New(nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()

	app.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestReadyzDoesNotLogMCPToolCall(t *testing.T) {
	var buf bytes.Buffer
	observability.SetLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{})))
	t.Cleanup(func() {
		observability.SetLogger(nil)
	})

	service := tools.NewService(testConfig(), fakeReadyzUpstream{}, nil)
	app := New(nil, service, nil)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()

	app.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	logs := decodeJSONLogs(t, buf.String())
	for _, item := range logs {
		if item["event"] == "mcp_tool_call" {
			t.Fatalf("readyz should not log mcp_tool_call: %#v", logs)
		}
	}
	if len(logs) != 1 || logs[0]["event"] != "downstream_call" {
		t.Fatalf("unexpected logs: %#v", logs)
	}
}

type fakeReadyzUpstream struct{}

func (fakeReadyzUpstream) Search(ctx context.Context, req tinyrag.SearchRequest) (tinyrag.SearchResponse, error) {
	return tinyrag.SearchResponse{}, nil
}

func (fakeReadyzUpstream) Health(ctx context.Context) (string, error) {
	return "ok", nil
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
