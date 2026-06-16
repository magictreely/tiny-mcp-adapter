package httpserver

import (
	"encoding/json"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"tiny-rag-mcp-adapter/internal/metrics"
	"tiny-rag-mcp-adapter/internal/observability"
	"tiny-rag-mcp-adapter/internal/tools"
)

// New 组装 /mcp、/healthz、/readyz、/metrics 四类 HTTP 入口。
func New(mcpHandler http.Handler, service *tools.Service, registry *metrics.Registry) http.Handler {
	mux := http.NewServeMux()
	if mcpHandler != nil {
		mux.Handle("/mcp", mcpHandler)
	}
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if service == nil {
			http.Error(w, `{"status":"unavailable","error":"service not configured"}`, http.StatusServiceUnavailable)
			return
		}
		out, err := service.Health(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable", "error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	if registry != nil {
		mux.Handle("/metrics", promhttp.HandlerFor(registry.HandlerRegistry(), promhttp.HandlerOpts{}))
	}
	return observability.Middleware(mux)
}

// StreamableHandler 创建 MCP streamable HTTP handler，统一挂载到 /mcp。
func StreamableHandler(server *mcp.Server) http.Handler {
	return mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true})
}
