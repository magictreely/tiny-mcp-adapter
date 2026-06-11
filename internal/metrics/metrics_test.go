package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestRegistryRecordsToolCall(t *testing.T) {
	registry := NewRegistry()
	registry.ObserveToolCall("rag_search", "success", "", "spec", time.Millisecond)

	count, err := testutil.GatherAndCount(registry.HandlerRegistry(), "tiny_rag_mcp_tool_calls_total")
	if err != nil {
		t.Fatalf("GatherAndCount() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("metric count = %d", count)
	}
	if got := testutil.CollectAndCount(registry.toolCalls); got != 1 {
		t.Fatalf("collect count = %d", got)
	}
}

func TestRegistryExposesRetryMetric(t *testing.T) {
	registry := NewRegistry()
	registry.IncRetry("/api/v1/search", "timeout")
	problems, err := testutil.CollectAndLint(registry.upstreamRetries)
	if err != nil {
		t.Fatalf("CollectAndLint() error = %v", err)
	}
	if len(problems) > 0 {
		t.Fatalf("lint warnings: %v", problems)
	}
	metric := registry.upstreamRetries.WithLabelValues("/api/v1/search", "timeout")
	if got := testutil.ToFloat64(metric); got != 1 {
		t.Fatalf("retry metric = %f", got)
	}
}
