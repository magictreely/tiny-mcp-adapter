package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type contextKey struct{}

// Context carries request identifiers used by logs and downstream calls.
type Context struct {
	TraceID             string
	AdapterRequestID    string
	CallerRequestID     string
	DownstreamRequestID string
}

var (
	loggerMu sync.RWMutex
	logger   = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{}))
)

// SetLogger replaces the package logger. Passing nil restores the default stdout JSON logger.
func SetLogger(next *slog.Logger) {
	loggerMu.Lock()
	defer loggerMu.Unlock()
	if next == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{}))
		return
	}
	logger = next
}

// Middleware extracts or creates request IDs and stores them on the request context.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		obs := NewContextFromRequest(r)
		w.Header().Set("X-Request-ID", obs.TraceID)
		next.ServeHTTP(w, r.WithContext(WithContext(r.Context(), obs)))
	})
}

// NewContextFromRequest creates request identifiers for one inbound HTTP request.
func NewContextFromRequest(r *http.Request) Context {
	callerID := firstHeader(r, "X-Request-ID", "X-Correlation-ID")
	traceID := callerID
	if traceID == "" {
		traceID = newID("mcp-trace")
	}
	adapterID := newID("mcp-adapter")
	return Context{
		TraceID:             traceID,
		AdapterRequestID:    adapterID,
		CallerRequestID:     callerID,
		DownstreamRequestID: traceID,
	}
}

// WithContext attaches observability IDs to a context.
func WithContext(ctx context.Context, obs Context) context.Context {
	return context.WithValue(ctx, contextKey{}, obs)
}

// EnsureContext returns a context carrying a stable observability ID set.
func EnsureContext(ctx context.Context) context.Context {
	if _, ok := ctx.Value(contextKey{}).(Context); ok {
		return ctx
	}
	return WithContext(ctx, FromContext(ctx))
}

// FromContext returns observability IDs or generates process-local fallback IDs.
func FromContext(ctx context.Context) Context {
	if obs, ok := ctx.Value(contextKey{}).(Context); ok {
		return obs
	}
	traceID := newID("mcp-trace")
	return Context{
		TraceID:             traceID,
		AdapterRequestID:    newID("mcp-adapter"),
		DownstreamRequestID: traceID,
	}
}

// DownstreamRequestID returns the ID to forward to downstream HTTP services.
func DownstreamRequestID(ctx context.Context) string {
	return FromContext(ctx).DownstreamRequestID
}

// LogToolCall writes one structured log for a completed MCP tool call.
func LogToolCall(ctx context.Context, tool string, status string, errorCode string, scope string, duration time.Duration) {
	obs := FromContext(ctx)
	attrs := baseAttrs(obs)
	attrs = append(attrs,
		slog.String("event", "mcp_tool_call"),
		slog.String("tool", tool),
		slog.String("status", status),
		slog.String("error_code", errorCode),
		slog.String("knowledge_scope", scope),
		slog.Int64("duration_ms", duration.Milliseconds()),
	)
	currentLogger().InfoContext(ctx, "mcp tool call", attrs...)
}

// LogDownstreamCall writes one structured log for a completed downstream call.
func LogDownstreamCall(ctx context.Context, service string, endpoint string, status string, errorCode string, duration time.Duration, retry bool) {
	obs := FromContext(ctx)
	attrs := baseAttrs(obs)
	attrs = append(attrs,
		slog.String("event", "downstream_call"),
		slog.String("downstream_service", service),
		slog.String("downstream_endpoint", endpoint),
		slog.String("status", status),
		slog.String("error_code", errorCode),
		slog.Int64("duration_ms", duration.Milliseconds()),
		slog.Bool("retry", retry),
	)
	currentLogger().InfoContext(ctx, "downstream call", attrs...)
}

func baseAttrs(obs Context) []any {
	return []any{
		slog.String("trace_id", obs.TraceID),
		slog.String("adapter_request_id", obs.AdapterRequestID),
		slog.String("caller_request_id", obs.CallerRequestID),
	}
}

func currentLogger() *slog.Logger {
	loggerMu.RLock()
	defer loggerMu.RUnlock()
	return logger
}

func firstHeader(r *http.Request, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(r.Header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func newID(prefix string) string {
	var data [16]byte
	if _, err := rand.Read(data[:]); err != nil {
		return prefix + "-" + hex.EncodeToString([]byte(time.Now().UTC().Format("20060102150405.000000000")))
	}
	return prefix + "-" + hex.EncodeToString(data[:])
}
