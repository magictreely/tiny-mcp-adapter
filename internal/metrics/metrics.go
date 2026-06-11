package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Registry 集中持有 adapter 暴露给 /metrics 的 Prometheus 指标。
type Registry struct {
	registry         *prometheus.Registry
	toolCalls        *prometheus.CounterVec
	toolLatency      *prometheus.HistogramVec
	upstreamRequests *prometheus.CounterVec
	upstreamLatency  *prometheus.HistogramVec
	upstreamTimeouts *prometheus.CounterVec
	upstreamRetries  *prometheus.CounterVec
	inflightRequests prometheus.Gauge
}

// NewRegistry 创建独立 registry，避免污染默认全局指标。
func NewRegistry() *Registry {
	r := &Registry{
		registry: prometheus.NewRegistry(),
		toolCalls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "tiny_rag_mcp_tool_calls_total",
			Help: "Total MCP tool calls handled by the adapter.",
		}, []string{"tool", "status", "error_code", "knowledge_scope"}),
		toolLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "tiny_rag_mcp_tool_latency_seconds",
			Help:    "MCP tool call latency in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"tool", "knowledge_scope"}),
		upstreamRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "tiny_rag_mcp_upstream_requests_total",
			Help: "Total upstream tiny_rag HTTP requests.",
		}, []string{"endpoint", "status", "error_code"}),
		upstreamLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "tiny_rag_mcp_upstream_latency_seconds",
			Help:    "Upstream tiny_rag HTTP request latency in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"endpoint"}),
		upstreamTimeouts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "tiny_rag_mcp_upstream_timeouts_total",
			Help: "Total upstream timeout errors.",
		}, []string{"endpoint"}),
		upstreamRetries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "tiny_rag_mcp_upstream_retries_total",
			Help: "Total upstream retry attempts.",
		}, []string{"endpoint", "reason"}),
		inflightRequests: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "tiny_rag_mcp_inflight_requests",
			Help: "Current in-flight MCP tool calls.",
		}),
	}
	r.registry.MustRegister(
		r.toolCalls,
		r.toolLatency,
		r.upstreamRequests,
		r.upstreamLatency,
		r.upstreamTimeouts,
		r.upstreamRetries,
		r.inflightRequests,
	)
	return r
}

// HandlerRegistry 返回给 promhttp 使用的底层 registry。
func (r *Registry) HandlerRegistry() *prometheus.Registry {
	return r.registry
}

// ObserveToolCall 记录一次 MCP tool 调用结果和耗时。
func (r *Registry) ObserveToolCall(tool string, status string, errorCode string, scope string, duration time.Duration) {
	if r == nil {
		return
	}
	r.toolCalls.WithLabelValues(tool, status, errorCode, scope).Inc()
	r.toolLatency.WithLabelValues(tool, scope).Observe(duration.Seconds())
}

// ObserveUpstream 记录一次上游 HTTP 调用结果和耗时。
func (r *Registry) ObserveUpstream(endpoint string, status string, errorCode string, duration time.Duration) {
	if r == nil {
		return
	}
	r.upstreamRequests.WithLabelValues(endpoint, status, errorCode).Inc()
	r.upstreamLatency.WithLabelValues(endpoint).Observe(duration.Seconds())
}

// IncTimeout 记录一次上游超时。
func (r *Registry) IncTimeout(endpoint string) {
	if r == nil {
		return
	}
	r.upstreamTimeouts.WithLabelValues(endpoint).Inc()
}

// IncRetry 记录一次上游重试。
func (r *Registry) IncRetry(endpoint string, reason string) {
	if r == nil {
		return
	}
	r.upstreamRetries.WithLabelValues(endpoint, reason).Inc()
}

// IncInflight 增加当前正在处理的 MCP tool 调用数量。
func (r *Registry) IncInflight() {
	if r == nil {
		return
	}
	r.inflightRequests.Inc()
}

// DecInflight 减少当前正在处理的 MCP tool 调用数量。
func (r *Registry) DecInflight() {
	if r == nil {
		return
	}
	r.inflightRequests.Dec()
}
