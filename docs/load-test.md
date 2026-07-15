# MCP Adapter 本地压测说明

这个目录下有两个开发辅助脚本，用来在本地快速验证 adapter 的完整调用链路：

```text
load_mcp_search -> mcp_adapter /mcp -> mock_tinyrag_server
```

它的目标是做 smoke test 和轻量压测，适合学习、演示、面试说明。它不是对真实 `tiny_rag` 服务或向量数据库的完整容量基准测试。

## 1. 启动 mock tiny_rag

在终端 1 里运行：

```powershell
go run ./scripts/mock_tinyrag_server.go -addr :18090 -delay 100ms -results 3
```

常用参数：

```text
-addr         监听地址，默认 :18090
-delay        固定响应延迟，比如 100ms 或 1s
-jitter       额外随机延迟，比如 200ms
-results      返回的模拟搜索结果数量
-fail-every   每 N 次搜索请求返回一次错误；0 表示不主动失败
-fail-status  主动失败时使用的 HTTP 状态码，默认 503
```

mock 服务暴露两个接口：

```text
GET  /health
POST /api/v1/search
```

## 2. 启动 adapter

在终端 2 里运行：

```powershell
$env:TINY_RAG_HTTP_BASE_URL = "http://127.0.0.1:18090"
$env:TINY_RAG_HTTP_API_KEY = "dev-secret"
$env:TINY_RAG_DEFAULT_SCOPE = "spec"
$env:TINY_RAG_SCOPES = "spec"
$env:TINY_RAG_SCOPE_SPEC_KB_ID = "mock-kb"
$env:TINY_RAG_SCOPE_SPEC_INDEX_ID = "mock-index"
$env:TINY_RAG_MCP_LISTEN_ADDR = ":8080"

go run ./cmd/tiny-rag-mcp
```

adapter 的健康检查和指标接口：

```text
http://127.0.0.1:8080/healthz
http://127.0.0.1:8080/readyz
http://127.0.0.1:8080/metrics
```

## 3. 运行 MCP 压测脚本

在终端 3 里运行：

```powershell
go run ./scripts/load_mcp_search.go `
  -endpoint http://127.0.0.1:8080/mcp `
  -duration 30s `
  -workers 10 `
  -qps 50 `
  -timeout 5s `
  -query "heat treatment requirements" `
  -scope spec
```

`-qps` 表示所有 worker 加起来的目标总 QPS。脚本内部会为每个 worker 创建一个 MCP session，然后把目标 QPS 分摊到这些 worker 上，所以最终实际 QPS 是近似值。

如果要尽量压满本机和 adapter，可以设置：

```powershell
go run ./scripts/load_mcp_search.go -qps 0
```

## 常见场景

正常本地链路：

```powershell
go run ./scripts/mock_tinyrag_server.go -addr :18090 -delay 100ms -results 3
go run ./scripts/load_mcp_search.go -duration 30s -workers 10 -qps 50
```

模拟慢下游：

```powershell
go run ./scripts/mock_tinyrag_server.go -addr :18090 -delay 1s -jitter 500ms
go run ./scripts/load_mcp_search.go -duration 30s -workers 20 -qps 40 -timeout 5s
```

模拟下游间歇性失败：

```powershell
go run ./scripts/mock_tinyrag_server.go -addr :18090 -delay 100ms -fail-every 5 -fail-status 503
go run ./scripts/load_mcp_search.go -duration 30s -workers 10 -qps 50 -v
```

模拟超时压力：

```powershell
$env:TINY_RAG_MCP_TIMEOUT_SECONDS = "1"
go run ./scripts/mock_tinyrag_server.go -addr :18090 -delay 2s
go run ./scripts/load_mcp_search.go -duration 20s -workers 10 -qps 20 -timeout 3s -v
```

## 观察什么

压测脚本输出：

```text
success / failure / connect fail
actual qps
latency avg / min / p50 / p95 / p99 / max
```

adapter 日志：

```text
mcp_tool_call
downstream_call
request_id
upstream_request_id
tool
knowledge_scope
status
error_code
duration_ms
```

Prometheus 指标从 `/metrics` 查看：

```text
tiny_rag_mcp_tool_calls_total
tiny_rag_mcp_tool_latency_seconds
tiny_rag_mcp_upstream_requests_total
tiny_rag_mcp_upstream_latency_seconds
tiny_rag_mcp_upstream_retries_total
tiny_rag_mcp_upstream_timeouts_total
tiny_rag_mcp_inflight_requests
```

当前还没有单独的 `tiny_rag_mcp_rejected_total`。如果要看下游拒绝或下游错误，可以先看：

```promql
sum by (endpoint, error_code) (
  rate(tiny_rag_mcp_upstream_requests_total{status="error"}[5m])
)
```

如果下游返回的是 401、403、429、503 这类错误，adapter 会把错误码记录在 `error_code` 里。这个方式已经能看出下游错误趋势，但如果想在面试或 dashboard 里更直观，也可以再加一个专门的 rejected counter，比如：

```text
tiny_rag_mcp_upstream_rejected_total{endpoint, error_code}
```

不建议把 `request_id` 放进 Prometheus label，因为每个请求都不同，会造成高基数问题。请求级别排查应该靠结构化日志和 request_id，聚合趋势才放在 Prometheus 里。

## 面试里可以怎么解释

- 上游调用方：`tinyflow`，或者本地的 `load_mcp_search.go` 压测脚本。
- adapter：这个仓库里的 MCP server，负责把 MCP tool 调用转换成 tiny_rag HTTP 调用。
- 下游服务：`tiny_rag`，本地压测时用 `mock_tinyrag_server.go` 模拟。
- Prometheus 不一定要和上游强联动。更常见的做法是每个服务暴露自己的 `/metrics`，Prometheus 统一 scrape。
- 如果要串起一次请求的完整链路，应该使用 `request_id` 日志关联，或者后续引入 OpenTelemetry trace。
- Metrics 适合回答“最近 5 分钟错误率多少、延迟 p95 多少、并发多少”；日志和 trace 更适合回答“某一次请求为什么失败”。

## 注意事项

Go 的 Prometheus client 本身支持并发安全的指标写入。adapter 代码仍然需要注意 label 设计，避免把用户输入、query、request_id 这类高基数字段放进 label。

这个本地压测脚本刻意保持简单。真正做容量评估时，还需要压真实 `tiny_rag`、真实数据、真实向量库，并观察 CPU、内存、连接数、下游饱和情况、重试次数和超时数量。
