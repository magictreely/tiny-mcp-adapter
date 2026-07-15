# tiny-rag-mcp-adapter

`tiny-rag-mcp-adapter` 是一个用 Go 实现的 MCP adapter。它把 MCP tool 调用转换成下游 `tiny_rag` HTTP API 调用，让 agent / workflow 系统可以通过标准 MCP endpoint 使用 RAG 检索能力。

这个项目只做适配层：不解析 PDF、不做 embedding、不直接访问 Qdrant 或 SQLite。检索、向量库和知识库管理仍由下游 `tiny_rag` 服务负责。

## 架构

```text
tinyflow / MCP client
        |
        | Streamable HTTP MCP
        v
tiny-rag-mcp-adapter
        |
        | HTTP + X-API-Key + X-Request-ID
        v
tiny_rag /api/v1/search
```

主要入口：

```text
/mcp       MCP streamable HTTP endpoint
/healthz   adapter 存活检查
/readyz    adapter + 下游 tiny_rag 就绪检查
/metrics   Prometheus 指标
```

当前暴露两个 MCP tools：

```text
rag_search
rag_health
```

## 功能亮点

- MCP Streamable HTTP server，适合被 agent 工具系统或 tinyflow 这类上游系统调用。
- 通过 `knowledge_scope` 隔离真实 `kb_id` / `index_id`，避免把下游内部参数暴露给调用方。
- 对下游 `tiny_rag` 调用做 timeout、有限重试和稳定错误分类。
- 输出 structuredContent，同时提供文本 fallback，兼容不同 MCP client。
- stdout JSON 结构化日志，记录 tool 调用和下游调用，不记录 query 原文。
- 暴露 Prometheus metrics，用于观察调用量、延迟、重试、超时和并发。
- 提供 mock 下游和 MCP 压测脚本，方便本地演示和故障场景验证。

## 快速开始

先启动 mock 下游：

```powershell
go run ./scripts/mock_tinyrag_server.go -addr :18090 -delay 100ms -results 3
```

再启动 adapter：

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

检查服务：

```powershell
curl http://127.0.0.1:8080/healthz
curl http://127.0.0.1:8080/readyz
curl http://127.0.0.1:8080/metrics
```

运行一次本地 MCP 压测：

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

更多压测场景见 [docs/load-test.md](docs/load-test.md)。

## 配置

必填环境变量：

| 变量 | 说明 |
|---|---|
| `TINY_RAG_HTTP_BASE_URL` | 下游 `tiny_rag` HTTP base URL |
| `TINY_RAG_HTTP_API_KEY` | 调用下游时使用的 `X-API-Key` |
| `TINY_RAG_DEFAULT_SCOPE` | 默认知识范围，例如 `spec` |
| `TINY_RAG_SCOPES` | 允许暴露给 MCP caller 的 scope 列表 |
| `TINY_RAG_SCOPE_<SCOPE>_KB_ID` | scope 对应的真实知识库 ID |
| `TINY_RAG_SCOPE_<SCOPE>_INDEX_ID` | scope 对应的真实索引 ID |

常用可选变量：

| 变量 | 默认值 | 说明 |
|---|---:|---|
| `TINY_RAG_MCP_LISTEN_ADDR` | `:8080` | adapter 监听地址 |
| `TINY_RAG_MCP_TIMEOUT_SECONDS` | `60` | 下游 HTTP timeout |
| `TINY_RAG_MCP_UPSTREAM_MAX_RETRIES` | `1` | 下游可重试错误的最大重试次数 |
| `TINY_RAG_MCP_UPSTREAM_RETRY_BASE_MS` | `100` | 重试基础等待时间 |
| `TINY_RAG_MCP_UPSTREAM_RETRY_MAX_MS` | `300` | 重试最大等待时间 |
| `TINY_RAG_MCP_SEARCH_MAX_RESULTS` | `5` | 向下游请求的最大结果数 |
| `TINY_RAG_MCP_RESULT_TEXT_MAX_CHARS` | `1200` | 单条结果文本最大长度 |

完整部署说明见 [docs/runbook.md](docs/runbook.md)。

## Prometheus 指标

核心指标：

```text
tiny_rag_mcp_tool_calls_total
tiny_rag_mcp_tool_latency_seconds
tiny_rag_mcp_upstream_requests_total
tiny_rag_mcp_upstream_latency_seconds
tiny_rag_mcp_upstream_retries_total
tiny_rag_mcp_upstream_timeouts_total
tiny_rag_mcp_inflight_requests
```

设计思路：

- `tool_calls_total` 看 MCP tool 调用量、成功率和错误分类。
- `tool_latency_seconds` 看调用方感受到的整体延迟。
- `upstream_requests_total` 看 adapter 到下游 `tiny_rag` 的请求量和错误。
- `upstream_latency_seconds` 用来判断慢在 adapter 还是下游。
- `upstream_retries_total` 和 `upstream_timeouts_total` 用来观察下游不稳定和重试放大。
- `inflight_requests` 看当前正在处理的 tool 调用数量。

`request_id`、query 文本这类高基数字段不会放进 metrics label。单次请求排查应该使用结构化日志或后续接入 trace。

## 本地压测示例

以下结果来自本机开发环境，目标是展示压测方法和观测思路，不代表生产容量。

| 场景 | mock 下游参数 | workers | target QPS | actual QPS | success | failure | avg | p95 | p99 |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 稳定下游 | `-delay 100ms -jitter 0 -fail-every 0` | 10 | 50 | 49.66 | 1490 | 0 | 121ms | 189ms | 265ms |
| 抖动 + 间歇失败 | `-delay 100ms -jitter 180ms -fail-every 15` | 10 | 50 | 25.54 | 772 | 0 | 356ms | 837ms | 2.039s |

这两组对照能说明：

- 稳定下游时，adapter 可以接近打满目标 50 QPS。
- 下游加入 jitter 和 503 后，adapter 重试保护了部分成功率，但会明显放大 p95/p99 并降低实际吞吐。
- 压测时需要同时看客户端结果、adapter `/metrics` 和结构化日志。比如不稳定场景中，`/metrics` 观察到了 `tiny_rag_mcp_upstream_retries_total` 增长。

粗略估算吞吐时可以用：

```text
最大 QPS ≈ workers / 平均请求耗时秒数
```

## 开发验证

```powershell
go test ./...
go vet ./...
```

本地辅助脚本：

```text
scripts/mock_tinyrag_server.go  模拟下游 tiny_rag
scripts/load_mcp_search.go      通过 MCP 调用 rag_search 做本地压测
```

## 项目边界

这个 adapter 不负责：

- PDF 解析
- embedding 生成
- 向量数据库读写
- RAG 排序质量优化
- 请求日志本地落盘和长期保存

这些能力应由下游 `tiny_rag`、日志平台、Prometheus、Trace 系统或部署环境承担。
