package observability

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareUsesCallerRequestID(t *testing.T) {
	var got Context
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	req.Header.Set("X-Request-ID", "caller-req-1")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if got.TraceID != "caller-req-1" {
		t.Fatalf("TraceID = %q, want caller request id", got.TraceID)
	}
	if got.CallerRequestID != "caller-req-1" {
		t.Fatalf("CallerRequestID = %q", got.CallerRequestID)
	}
	if got.AdapterRequestID == "" {
		t.Fatalf("AdapterRequestID was empty")
	}
	if got.DownstreamRequestID != "caller-req-1" {
		t.Fatalf("DownstreamRequestID = %q", got.DownstreamRequestID)
	}
	if rec.Header().Get("X-Request-ID") != got.TraceID {
		t.Fatalf("response X-Request-ID = %q", rec.Header().Get("X-Request-ID"))
	}
}

func TestMiddlewareGeneratesIDsWithoutCallerRequestID(t *testing.T) {
	var got Context
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if got.TraceID == "" {
		t.Fatalf("TraceID was empty")
	}
	if got.CallerRequestID != "" {
		t.Fatalf("CallerRequestID = %q", got.CallerRequestID)
	}
	if got.AdapterRequestID == "" {
		t.Fatalf("AdapterRequestID was empty")
	}
	if got.DownstreamRequestID != got.TraceID {
		t.Fatalf("DownstreamRequestID = %q, want trace id %q", got.DownstreamRequestID, got.TraceID)
	}
}
