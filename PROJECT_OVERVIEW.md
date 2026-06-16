# 项目理解文档

## 文档快照

| 项目项 | 内容 |
|---|---|
| 文档更新日期 | 2026-06-16 |
| 代码版本 | `codex/minimal-request-logging` / `d57811e` / 工作区有未提交改动和未跟踪项 `.idea/`、`mcp_adapter1.zip`、`PROJECT_OVERVIEW.md`、`AGENT_CONTEXT.md` |
| 分析范围 | 静态代码扫描、配置与部署文件扫描、现有测试扫描、Go 模块依赖确认 |
| 验证情况 | 已运行 `go test ./...`，全部通过；已运行 `go version`、`go list -m all`、`git status --short --branch` |
| 新鲜度风险 | MCP 工具 schema、环境变量、上游 `tiny_rag` HTTP contract、结构化日志字段、Prometheus 指标和 Docker 部署参数属于高变更区域 |

## 项目总览

| 项目项 | 内容 |
|---|---|
| 项目名称 | `tiny-rag-mcp-adapter` |
| 一句话说明 | 一个 Go 写的 MCP 适配器，把 MCP tool 调用转成上游 Python `tiny_rag` HTTP API 调用，并把检索证据返回给 MCP 客户端。 |
| 主要技术栈 | Go 1.24、`github.com/modelcontextprotocol/go-sdk`、`github.com/prometheus/client_golang`、Docker / Docker Compose |
| 主要入口 | HTTP 服务：`/mcp`、`/healthz`、`/readyz`、`/metrics`；MCP tools：`rag_search`、`rag_health`；stdout JSON 结构化日志 |
| 整体状态 | Mostly complete |
| 置信度 | High |
| 主要证据 | `cmd/tiny-rag-mcp/main.go`、`internal/mcpserver/server.go`、`internal/httpserver/server.go`、`internal/tools/service.go`、`internal/tinyrag/client.go`、`go.mod`、`docker-compose.yml`、`docs/runbook.md`、`*_test.go` |

事实：本项目只做适配层。它不解析 PDF、不做 embedding、不访问 Qdrant，也不直接读取 `tiny_rag` 的 SQLite 数据；这些边界在 `docs/runbook.md` 中明确说明，并且源码只实现 HTTP client 调用 `tiny_rag`。核心实现位于 `internal/tools/service.go` 和 `internal/tinyrag/client.go`。

推断：项目主要面向内部工具系统或 agent 平台注册为 streamable HTTP MCP server。证据来自 `/mcp` 挂载、MCP tool 注册和 `docs/runbook.md` 的 tinyflow 注册说明。

## 目录与文件夹用途

| 路径 | 用途 | 类型 | 代表性文件 | 证据 / 备注 |
|---|---|---|---|---|
| `cmd/tiny-rag-mcp/` | 进程入口，装配配置、上游 client、工具服务、MCP server、HTTP server | 入口层 | `main.go` | `run()` 调用 `config.LoadFromEnv()`、`tinyrag.NewClient()`、`tools.NewService()`、`mcpserver.NewServer()`、`httpserver.New()` |
| `internal/config/` | 从环境变量加载并校验运行配置，解析 knowledge scope 映射 | 配置层 | `config.go`, `config_test.go` | 包含 `Config`、`Scope`、`LoadFromEnv()`、`ResolveScope()`、`Validate()` |
| `internal/httpserver/` | 组装 HTTP 路由，承载 MCP endpoint 和运维 endpoint | 入口层 | `server.go`, `server_test.go` | 暴露 `/mcp`、`/healthz`、`/readyz`、`/metrics` |
| `internal/mcpserver/` | 注册 MCP tools 与输入输出 schema | 接口层 | `server.go`, `schema.go`, `server_test.go` | 注册 `rag_search` 和 `rag_health` |
| `internal/tools/` | MCP tool 的业务逻辑：输入校验、scope 解析、上游请求、重试、指标、输出格式化 | 业务层 | `service.go`, `service_test.go` | 核心 `Service.RagSearch()` 和 `Service.RagHealth()` |
| `internal/tinyrag/` | 上游 `tiny_rag` HTTP client 与请求/响应 DTO | 适配层 | `client.go`, `types.go`, `client_test.go` | 调用 `/api/v1/search` 和 `/health`，设置 `X-API-Key` |
| `internal/formatting/` | 把上游搜索响应转换为 MCP structuredContent 和文本 fallback | 输出层 | `formatting.go`, `formatting_test.go` | `Normalize()`、`FallbackText()`，包含截断逻辑 |
| `internal/metrics/` | Prometheus 指标 registry 和观测方法 | 运维层 | `metrics.go`, `metrics_test.go` | 指标包括 tool calls、latency、upstream requests、retries、timeouts、inflight |
| `internal/observability/` | 请求 ID 提取/生成、上下文传递、stdout JSON 结构化日志 | 运维层 | `observability.go`, `observability_test.go` | 记录 `mcp_tool_call` 和 `downstream_call` 事件；不记录 query 原文 |
| `internal/retry/` | 上游调用的有限重试策略 | 工具层 | `retry.go`, `retry_test.go` | 对 transport error 和 502/503/504 可重试错误做有限重试 |
| `internal/apperror/` | 统一错误结构 | 工具层 | `error.go` | `Error{Code, Message, HTTPStatus, Details}` |
| `docs/` | 部署和运行说明 | 文档 | `runbook.md` | 包含本地运行、Docker Compose、endpoint、故障排查 |
| 根目录配置 | Go module、Docker 构建、Compose 部署、忽略规则 | 配置 / 部署 | `go.mod`, `Dockerfile`, `docker-compose.yml`, `.gitignore` | Dockerfile 构建 `tiny-rag-mcp`，Compose 映射 `127.0.0.1:18100:8080` |

未作为主要证据分析：`.gocache/`、`.gomodcache/` 是本地缓存；`.idea/` 是 IDE 配置；`mcp_adapter1.zip` 是二进制压缩包。

## 对外接口

| 接口 | 类型 | 用途 | 输入 | 输出 | 使用者 | 稳定性 | 证据 |
|---|---|---|---|---|---|---|---|
| `/mcp` | HTTP / MCP streamable endpoint | 对 MCP client 暴露工具调用入口 | MCP streamable HTTP 请求 | MCP tool response | MCP client、tinyflow 或 agent 工具系统 | 半公开 | `internal/httpserver/server.go`, `internal/mcpserver/server.go`, `docs/runbook.md` |
| `/healthz` | HTTP 运维接口 | 检查 adapter 进程是否存活 | GET | `{"status":"ok"}` | 运维探针、人工验证 | 稳定 | `internal/httpserver/server.go`, `internal/httpserver/server_test.go` |
| `/readyz` | HTTP 运维接口 | 检查 service 是否配置并调用上游 `tiny_rag /health` | GET | 上游健康结果或 503 错误 | 运维探针、人工验证 | 稳定 | `internal/httpserver/server.go`, `internal/tools/service.go` |
| `/metrics` | HTTP / Prometheus | 暴露 Prometheus 文本指标 | GET | Prometheus metrics | Prometheus 或人工验证 | 稳定 | `internal/httpserver/server.go`, `internal/metrics/metrics.go`, `docs/runbook.md` |
| `rag_search` | MCP tool | 在配置的知识库 scope 中检索证据 | JSON：`query` 必填，`knowledge_scope` 可选 | structuredContent：query、scope、kb/index、检索模式、results；同时有文本 fallback | MCP client / agent | 半公开 | `internal/mcpserver/server.go`, `internal/mcpserver/schema.go`, `internal/tools/service.go` |
| `rag_health` | MCP tool | 通过 MCP 路径检查 adapter 和上游健康 | 空对象 | `adapter_status`、`upstream_status`、base URL、scopes、default scope | MCP client / agent | 半公开 | `internal/mcpserver/server.go`, `internal/mcpserver/schema.go`, `internal/tools/service.go` |
| 环境变量配置 | 配置接口 | 配置上游地址、API key、scope 映射、超时、重试、输出限制、监听地址 | `TINY_RAG_*` 和 `TINY_RAG_MCP_*` | 进程运行配置 | 部署者 / 运维 | 稳定但高变更 | `internal/config/config.go`, `docker-compose.yml`, `docs/runbook.md` |
| Docker image / Compose service | 部署接口 | 构建并运行 adapter 容器 | Docker build args、Compose env、外部网络 `tiny-agent-net` | 运行中的 `tiny_rag_mcp` 服务 | 部署者 / 运维 | 半公开 | `Dockerfile`, `docker-compose.yml`, `docs/runbook.md` |

重要输入限制：`rag_search` 的 MCP schema 只暴露 `query` 和 `knowledge_scope`，不会让调用者直接传 `kb_id`、`index_id`、`retrieval_mode`、`max_results`、`max_chars_per_result`。这一点有 `internal/mcpserver/server_test.go` 覆盖。

## 对内接口

| 内部接口 / 模块 | 职责 | 被谁调用 | 依赖谁 | 抽象级别 | 证据 |
|---|---|---|---|---|---|
| `config.LoadFromEnv()` | 从环境变量构造 `Config` 并启动期校验 | `cmd/tiny-rag-mcp/run()` | `os`, `strconv`, `strings`, `apperror` | 核心配置抽象 | `internal/config/config.go` |
| `config.Config.ResolveScope()` | 把 agent 可见的短 scope 解析成真实 `KBID` / `IndexID` | `tools.Service.validateSearchInput()` | `Config.Scopes` | 核心配置抽象 | `internal/config/config.go`, `internal/tools/service.go` |
| `tools.Service` | 承载 MCP tool 业务逻辑，隔离 MCP SDK | `mcpserver`、`httpserver` | `TinyRAGClient`、`metrics.Registry`、`formatting`、`retry` | 核心业务抽象 | `internal/tools/service.go` |
| `tools.TinyRAGClient` | 上游 tiny_rag 能力接口，便于测试替换 | `tools.Service` | 实现方 `tinyrag.Client` | 内部端口接口 | `internal/tools/service.go`, `internal/tools/service_test.go` |
| `tinyrag.Client` | 调用上游 `/api/v1/search` 和 `/health`，转换错误 | `cmd/tiny-rag-mcp/run()` 创建后注入 `tools.Service` | `net/http`, `apperror`, `retry` | 外部系统适配器 | `internal/tinyrag/client.go` |
| `formatting.Normalize()` | 把上游响应转换为 MCP structuredContent 并截断文本 | `tools.Service.RagSearch()` | `tinyrag.SearchResponse` | 输出转换 | `internal/formatting/formatting.go` |
| `formatting.FallbackText()` | 生成不支持 structuredContent 客户端可读的有界文本 | `tools.Service.RagSearch()` | `formatting.Output` | 输出转换 | `internal/formatting/formatting.go` |
| `metrics.Registry` | 管理独立 Prometheus registry 和指标写入 | `cmd/tiny-rag-mcp/run()`、`tools.Service`、`httpserver` | `prometheus/client_golang` | 运维抽象 | `internal/metrics/metrics.go` |
| `retry.Do()` | 按策略执行有限重试 | `tools.Service.RagSearch()` | `RetryableError`, backoff | 工具抽象 | `internal/retry/retry.go`, `internal/retry/retry_test.go` |
| `apperror.Error` | 提供稳定错误 code/message/status/details | `config`, `tools`, `tinyrag` | 无项目内依赖 | 错误模型 | `internal/apperror/error.go` |

## 数据结构说明

### 核心领域模型

| 结构 | 用途 | 流转范围 | 大小分类 | 证据 |
|---|---|---|---|---|
| `config.Scope` | agent 可见 scope 到真实 `kb_id` / `index_id` 的映射 | `config` -> `tools` -> `tinyrag.SearchRequest` | 小结构，跨模块 | `internal/config/config.go`, `internal/tools/service.go` |
| `tools.Service` | MCP tool 业务服务对象，持有配置、上游 client 和 metrics | `cmd` -> `mcpserver` / `httpserver` | 大结构，跨模块 | `internal/tools/service.go` |

### 请求、响应与 DTO

| 结构 | 用途 | 输入 / 输出方向 | 关联接口 | 证据 |
|---|---|---|---|---|
| `tools.SearchInput` | MCP `rag_search` 输入 | 请求 | `rag_search` | `internal/tools/service.go`, `internal/mcpserver/schema.go` |
| `tools.HealthOutput` | MCP `rag_health` structuredContent 输出 | 响应 | `rag_health`, `/readyz` 间接复用 | `internal/tools/service.go`, `internal/mcpserver/schema.go` |
| `tinyrag.SearchRequest` | 发送给上游 `tiny_rag /api/v1/search` 的内部请求 | 请求 | 上游 HTTP `/api/v1/search` | `internal/tinyrag/types.go`, `internal/tinyrag/client.go` |
| `tinyrag.SearchResponse` | 上游搜索响应中 adapter 需要的字段 | 响应 | 上游 HTTP `/api/v1/search` | `internal/tinyrag/types.go` |
| `tinyrag.SearchResult` | 单条上游检索候选证据 | 响应 | 上游 HTTP `/api/v1/search` -> MCP structuredContent | `internal/tinyrag/types.go`, `internal/formatting/formatting.go` |
| `formatting.Output` | MCP `rag_search` structuredContent | 响应 | `rag_search` | `internal/formatting/formatting.go`, `internal/mcpserver/schema.go` |
| `formatting.Result` | 单条 MCP 检索证据输出 | 响应 | `rag_search` | `internal/formatting/formatting.go` |
| `apperror.Error` | 统一错误载体 | 内部传输 / 错误输出 | 配置、工具、上游 client | `internal/apperror/error.go` |

### 持久化模型

| 结构 / 表 / Schema | 用途 | 存储位置 | 读写方 | 证据 |
|---|---|---|---|---|
| 未发现项目自有持久化模型 | adapter 不写数据库、不读上游 SQLite、不维护文件型业务状态 | 不适用 | 不适用 | `docs/runbook.md`, `internal/tinyrag/client.go` |

### 配置结构

| 配置结构 / 文件 | 用途 | 来源 | 默认值 / 必填项 | 证据 |
|---|---|---|---|---|
| `config.Config` | 统一运行时配置 | 环境变量 | `TINY_RAG_HTTP_BASE_URL`、`TINY_RAG_HTTP_API_KEY` 必填；scope 映射必须可解析；多个超时、重试和长度限制有默认值 | `internal/config/config.go` |
| `TINY_RAG_HTTP_BASE_URL` | 上游 `tiny_rag` base URL | env / Compose | 必填；代码会去掉末尾 `/` | `internal/config/config.go`, `docker-compose.yml` |
| `TINY_RAG_HTTP_API_KEY` | 调上游时设置 `X-API-Key` | env / Compose | 必填；文档只应使用 `<secret>` 占位 | `internal/config/config.go`, `internal/tinyrag/client.go` |
| `TINY_RAG_DEFAULT_SCOPE`, `TINY_RAG_SCOPES`, `TINY_RAG_SCOPE_<SCOPE>_KB_ID`, `TINY_RAG_SCOPE_<SCOPE>_INDEX_ID` | 定义可公开的 knowledge scope 别名和真实知识库 / 索引 ID | env / Compose | 默认 scope 为 `spec`，但真实 KB/Index ID 必须配置 | `internal/config/config.go`, `docker-compose.yml` |
| `TINY_RAG_MCP_*` 限制项 | 控制 retrieval mode、超时、重试、请求大小、query/scope 长度、返回文本长度 | env / Compose | 代码内有默认值与范围校验 | `internal/config/config.go`, `docker-compose.yml` |
| `docker-compose.yml` | 容器运行环境、端口、网络、构建参数 | Compose 文件 | 依赖外部 Docker 网络 `tiny-agent-net`，宿主映射 `127.0.0.1:18100:8080` | `docker-compose.yml`, `docs/runbook.md` |

### 运行时状态、事件与辅助结构

| 结构 | 分类 | 用途 | 生命周期 / 作用域 | 证据 |
|---|---|---|---|---|
| `metrics.Registry` | 运行时状态 | 保存 Prometheus registry 和各指标对象 | 进程级内存状态 | `internal/metrics/metrics.go` |
| `observability.Context` | 运行时状态 | 保存 `trace_id`、`adapter_request_id`、`caller_request_id` 和下游 request ID | 单次 HTTP / tool 调用上下文 | `internal/observability/observability.go`, `internal/tools/service.go` |
| `retry.Policy` | 选项 / 辅助结构 | 定义一次上游调用的最大重试次数与 backoff | 单次 `RagSearch` 调用内使用 | `internal/retry/retry.go`, `internal/tools/service.go` |
| `retry.RetryableError` | 包装结果 | 标记错误允许重试 | 单次错误传播 | `internal/retry/retry.go`, `internal/tinyrag/client.go` |
| `tinyrag.requestIDKey` / `WithRequestID()` | 运行时 context 辅助 | 允许把 request ID 放入 context 并转成上游 `X-Request-ID` | 请求 context | `internal/tinyrag/client.go`, `internal/tinyrag/client_test.go` |

## 状态与生命周期

未发现业务对象级的显式状态机，也未发现数据库或文件持久化状态。项目的主要生命周期是进程启动、单次 MCP tool 调用、上游 HTTP 调用重试、Prometheus 指标累计。

| 对象 | 状态 / 阶段 | 触发条件 | 下一状态 | 非法 / 失败处理 | 持久化位置 | 证据 |
|---|---|---|---|---|---|---|
| 进程启动 | 加载配置 | `main()` 调用 `run()` | 装配服务 | 配置错误返回并由 `main()` 打印到 stderr 后 `os.Exit(1)` | 不持久化 | `cmd/tiny-rag-mcp/main.go`, `internal/config/config.go` |
| 进程启动 | 装配依赖 | 配置通过 | HTTP `ListenAndServe()` | `ListenAndServe()` 返回错误后进程退出 | 不持久化 | `cmd/tiny-rag-mcp/main.go` |
| MCP tool 调用 | in-flight 增加并确保观测 ID | `RagSearch()` / `RagHealth()` 进入 | 校验 / 调上游 | `defer DecInflight()` 保证退出时减少；结束时输出 `mcp_tool_call` 日志 | Prometheus 内存指标；stdout JSON 日志 | `internal/tools/service.go`, `internal/metrics/metrics.go`, `internal/observability/observability.go` |
| `rag_search` | 输入校验 | MCP client 调用 | 构造上游搜索请求 | 超限或未知 scope 返回 `apperror.Error`，记录 error 指标 | 不持久化 | `internal/tools/service.go`, `internal/tools/service_test.go` |
| 上游搜索请求 | 首次尝试 / 重试尝试 | `retry.Do()` 执行 | 成功或终止失败 | transport error、超时、502/503/504 可按策略重试；其他错误直接失败 | 不持久化 | `internal/retry/retry.go`, `internal/tinyrag/client.go`, `internal/tools/service.go` |
| 输出格式化 | structuredContent / fallback 生成 | 上游搜索成功 | 返回 MCP response | 文本按配置截断，fallback 总长度受限 | 不持久化 | `internal/formatting/formatting.go`, `internal/formatting/formatting_test.go` |

## 项目链路

| 链路 | 类型 | 入口 | 核心模块 | 输出 | 完成度 | 置信度 | 依据 |
|---|---|---|---|---|---|---|---|
| MCP RAG 检索 | 业务能力 | `/mcp` -> `rag_search` | `mcpserver` -> `tools.Service` -> `tinyrag.Client` -> `formatting` | MCP structuredContent 和文本 fallback | Mostly complete | High | `internal/mcpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go`, `internal/formatting/formatting.go`, 测试通过 |
| MCP 健康检查 | 业务能力 | `/mcp` -> `rag_health` | `mcpserver` -> `tools.Service` -> `tinyrag.Client.Health()` | adapter/upstream 状态和配置 scope 列表 | Mostly complete | High | `internal/mcpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go` |
| HTTP 运维探针 | 运维能力 | `/healthz`, `/readyz`, `/metrics` | `httpserver`, `tools.Service`, `metrics.Registry` | JSON health 或 Prometheus metrics | Mostly complete | High | `internal/httpserver/server.go`, `internal/metrics/metrics.go`, `internal/httpserver/server_test.go` |
| 配置加载与 scope 隔离 | 启动能力 | `config.LoadFromEnv()` | `config.Config`, `Scope`, `Validate()` | 已校验配置对象 | Mostly complete | High | `internal/config/config.go`, `internal/config/config_test.go` |
| Docker 部署 | 部署能力 | `Dockerfile`, `docker-compose.yml` | Go build stage、runtime image、Compose env/network | 容器服务 `tiny_rag_mcp` | Mostly complete | Medium | `Dockerfile`, `docker-compose.yml`, `docs/runbook.md`；本次未运行 Docker build |
| 结构化请求日志 | 运维能力 | HTTP middleware 和 tool service | `observability`、`tools.Service` | stdout JSON，不记录 query 原文，不落盘 | Mostly complete | High | `internal/observability/observability.go`, `internal/httpserver/server.go`, `internal/tools/service.go`, `internal/tools/service_test.go` |

## 运行链路与执行路径

| 执行路径 | 步骤 | 关键文件 / 模块 | 错误处理 | 清理 / 关闭 | 证据 |
|---|---|---|---|---|---|
| 进程启动 | `main()` -> `run()` -> 加载 env -> 创建 metrics registry -> 创建 tiny_rag client -> 创建 tools service -> 创建 MCP server -> 创建 HTTP handler -> `ListenAndServe()` | `cmd/tiny-rag-mcp/main.go`, `internal/config/config.go`, `internal/metrics/metrics.go`, `internal/tinyrag/client.go`, `internal/tools/service.go`, `internal/mcpserver/server.go`, `internal/httpserver/server.go` | `run()` 返回错误；`main()` 打印 stderr 并退出 | 未实现 graceful shutdown；依赖进程退出 | `cmd/tiny-rag-mcp/main.go` |
| MCP `rag_search` | HTTP middleware 注入观测 ID -> MCP SDK dispatch -> `searchHandler()` -> `Service.RagSearch()` -> 输入校验 -> scope 解析 -> 构造上游 SearchRequest -> `retry.Do()` 调上游 -> normalize -> fallback -> 返回 | `internal/httpserver/server.go`, `internal/observability/observability.go`, `internal/mcpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go`, `internal/formatting/formatting.go` | 输入错误、未知 scope、上游错误返回稳定 error；记录 Prometheus 指标和 stdout JSON 日志 | `defer DecInflight()`；上游 response body 由 client 关闭 | `internal/tools/service.go`, `internal/observability/observability.go` |
| MCP `rag_health` | MCP SDK dispatch -> `healthHandler()` -> `Service.RagHealth()` -> 上游 `/health` -> 返回 scope 与状态 | `internal/mcpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go` | 上游错误返回 error；记录指标 | `defer DecInflight()` | `internal/tools/service.go` |
| HTTP `/readyz` | HTTP mux -> 调 `Service.RagHealth()` -> JSON 编码 | `internal/httpserver/server.go`, `internal/tools/service.go` | service nil 或上游错误返回 503 | 无特殊清理 | `internal/httpserver/server.go`, `internal/httpserver/server_test.go` |
| 上游 HTTP 调用 | 构造 request -> 设置 `Content-Type` / `X-API-Key` / 可选 `X-Request-ID` -> `http.Client.Do()` -> 状态码和 JSON 解码 | `internal/tinyrag/client.go` | transport error 分类为 unavailable/timeout；非 2xx 解码上游 error envelope；部分错误包装为 retryable | `defer resp.Body.Close()` | `internal/tinyrag/client.go`, `internal/tinyrag/client_test.go` |

## 运行与验证入口

| 操作 | 命令 / 接口 | 来源类型 | 是否已执行 | 执行结果 | 置信度 | 用途 | 前置条件 | 依据 |
|---|---|---|---|---|---|---|---|---|
| 启动 | `go run ./cmd/tiny-rag-mcp` | 项目声明 | 未执行 | 未运行 | Medium | 本地启动 adapter | 必须设置上游地址、API key、scope KB/Index 等环境变量 | `docs/runbook.md`, `cmd/tiny-rag-mcp/main.go` |
| 构建 | `go build ./cmd/tiny-rag-mcp` | 工具链推断 / Dockerfile 等价 | 未执行 | 未运行 | Medium | 本地构建二进制 | Go 1.24 工具链和依赖可用 | `Dockerfile`, `go.mod` |
| Docker 构建 | `docker compose build tiny_rag_mcp` | 项目声明 | 未执行 | 未运行 | Medium | 构建容器镜像 | Docker 可用，网络/镜像源可访问 | `docker-compose.yml`, `docs/runbook.md` |
| Docker 启动 | `docker compose up -d tiny_rag_mcp` | 项目声明 | 未执行 | 未运行 | Medium | 容器部署运行 | `.env` 配置、外部网络 `tiny-agent-net`、上游服务可达 | `docker-compose.yml`, `docs/runbook.md` |
| 全量测试 | `go test ./...` | 实际运行 | 已执行 | 通过 | High | 验证当前 Go 包测试 | Go 1.24.5 windows/amd64；依赖已可用 | 命令输出，`*_test.go` |
| Go 版本 | `go version` | 实际运行 | 已执行 | `go version go1.24.5 windows/amd64` | High | 记录本次验证工具链 | Go 已安装 | 命令输出 |
| 依赖图确认 | `go list -m all` | 实际运行 | 已执行 | 通过，确认主要依赖含 MCP SDK v1.4.0 和 Prometheus client v1.23.2 | High | 确认选中模块图 | Go module 可解析 | 命令输出，`go.mod` |
| 存活检查 | `curl http://127.0.0.1:18100/healthz` | 项目声明 | 未执行 | 未运行 | Medium | 检查容器或本地进程存活 | 服务正在监听 | `docs/runbook.md`, `internal/httpserver/server.go` |
| 就绪检查 | `curl http://127.0.0.1:18100/readyz` | 项目声明 | 未执行 | 未运行 | Medium | 检查 adapter 配置和上游健康 | 服务和上游 `tiny_rag` 可达 | `docs/runbook.md`, `internal/httpserver/server.go` |
| 指标检查 | `curl http://127.0.0.1:18100/metrics` | 项目声明 | 未执行 | 未运行 | Medium | 查看 Prometheus 指标 | 服务正在监听且 registry 已装配 | `docs/runbook.md`, `internal/httpserver/server.go`, `internal/metrics/metrics.go` |

## 依赖与外部系统

| 依赖 | 类型 | 用途 | 配置来源 | 是否必须 | 证据 |
|---|---|---|---|---|---|
| Go 1.24 | 语言 / 运行时 | 构建、测试、运行 adapter | `go.mod`, Dockerfile base image | 必须 | `go.mod`, `Dockerfile`, `go version` |
| `github.com/modelcontextprotocol/go-sdk v1.4.0` | 第三方 SDK | 创建 MCP server、注册 tool、streamable HTTP handler | `go.mod` / `go list -m all` | 必须 | `go.mod`, `internal/mcpserver/server.go`, `internal/httpserver/server.go` |
| `github.com/prometheus/client_golang v1.23.2` | 第三方 SDK | Prometheus metrics registry 和 HTTP handler | `go.mod` / `go list -m all` | 必须 | `go.mod`, `internal/metrics/metrics.go`, `internal/httpserver/server.go` |
| 上游 Python `tiny_rag` 服务 | 外部 HTTP API | 执行实际检索和健康检查 | `TINY_RAG_HTTP_BASE_URL`, `TINY_RAG_HTTP_API_KEY` | 必须 | `internal/tinyrag/client.go`, `internal/config/config.go`, `docs/runbook.md` |
| `tiny_rag /api/v1/search` | 外部 HTTP API | 知识库检索 | 上游 base URL + API key | `rag_search` 必须 | `internal/tinyrag/client.go`, `internal/tinyrag/types.go` |
| `tiny_rag /health` | 外部 HTTP API | 就绪检查和 MCP 健康工具 | 上游 base URL + API key | `/readyz` 和 `rag_health` 必须 | `internal/tinyrag/client.go`, `internal/tools/service.go` |
| Docker / Docker Compose | 系统工具 | 容器构建和部署 | `Dockerfile`, `docker-compose.yml` | 部署时必须 | `Dockerfile`, `docker-compose.yml`, `docs/runbook.md` |
| 外部 Docker 网络 `tiny-agent-net` | 网络依赖 | 让 adapter、`tiny_rag`、Qdrant 等容器互通 | Docker network | 容器部署时必须 | `docker-compose.yml`, `docs/runbook.md` |
| Qdrant / SQLite / embedding 服务 | 上游间接依赖 | 由 Python `tiny_rag` 使用，adapter 不直接访问 | 不在 adapter 配置中 | adapter 直接运行不需要，完整检索链路间接需要 | `docs/runbook.md` |

## 风险与缺口

| 风险 / 缺口 | 类型 | 影响 | 建议 | 完成度 | 置信度 | 依据 |
|---|---|---|---|---|---|---|
| 日志不持久化、不可直接检索 | 运维可观测性边界 | 只能依赖容器 stdout 或平台日志采集；adapter 本身不提供审计存储 | 如需要审计，接入集中日志系统并定义保留周期 | Not applicable | High | `internal/observability/observability.go`, `docs/runbook.md` |
| 仍不记录 query 原文和上游完整响应 | 隐私与排障取舍 | 可以定位请求链路和错误，但不能通过 adapter 日志复盘具体用户问题文本 | 若未来确需记录 query，新增显式配置、截断和脱敏策略 | Not applicable | High | `internal/tools/service_test.go`, `internal/observability/observability.go` |
| 未实现 graceful shutdown | 运行生命周期缺口 | 进程收到终止信号时不能主动 `Shutdown()` HTTP server 或等待 in-flight 请求结束 | 在 `main` 中监听 OS signal，使用 `http.Server.Shutdown(ctx)` | Likely planned | Medium | `cmd/tiny-rag-mcp/main.go` |
| 没有通用 HTTP access log 和 `/mcp` body size limiter | 运维与保护缺口 | 当前日志聚焦 tool 调用和直接下游调用；HTTP path/status/remote_addr 级别访问日志仍未覆盖 | 如需要入口访问审计，再补 HTTP access middleware 和 request body max bytes | Unclear | Medium | `internal/httpserver/server.go`, `internal/tools/service.go` |
| Docker 构建和运行未在本次验证 | 验证缺口 | Go 测试通过不代表容器镜像构建或网络部署一定可用 | 在目标环境运行 `docker compose build tiny_rag_mcp` 和 `/readyz` | Not applicable | Medium | 本次只运行 Go 测试；`Dockerfile`, `docker-compose.yml` |
| `docs/runbook.md` 示例里包含开发用 API key 字符串 | 敏感信息习惯风险 | 虽像示例值，但文档读者可能复制为真实凭据或误把真实值写入文档 | 后续文档示例统一使用 `<secret>` / `<api-key>` 占位 | Not applicable | Medium | `docs/runbook.md` |

## 推荐阅读路径

| 目标 | 阅读顺序 | 说明 |
|---|---|---|
| 快速理解项目 | `docs/runbook.md` -> `cmd/tiny-rag-mcp/main.go` -> `internal/tools/service.go` | 先看服务定位和运行方式，再看依赖装配和核心业务逻辑 |
| 理解主链路 | `internal/mcpserver/server.go` -> `internal/tools/service.go` -> `internal/tinyrag/client.go` -> `internal/formatting/formatting.go` | 覆盖 MCP 注册、tool 调用、上游 HTTP、输出格式化 |
| 修改公开接口 | `internal/mcpserver/schema.go` -> `internal/mcpserver/server_test.go` -> `internal/tools/service_test.go` | schema 变更要同步测试和业务校验 |
| 修改配置 | `internal/config/config.go` -> `internal/config/config_test.go` -> `docker-compose.yml` -> `docs/runbook.md` | 环境变量需要代码、部署和文档一致 |
| 调试上游失败 | `internal/tinyrag/client.go` -> `internal/retry/retry.go` -> `internal/tools/service.go` -> `/metrics` | 看错误分类、重试条件和指标维度 |
| 理解日志能力 | `internal/observability/observability.go` -> `internal/httpserver/server.go` -> `internal/tools/service.go` -> `internal/tools/service_test.go` | 先看 ID 注入，再看 tool/downstream 日志调用 |

## 术语表

| 术语 | 含义 | 来源 / 证据 | 备注 |
|---|---|---|---|
| MCP | Model Context Protocol，本项目通过 MCP tool 暴露 RAG 检索能力 | `go.mod`, `internal/mcpserver/server.go` | 使用官方 Go SDK |
| Adapter | 适配层，把 MCP 调用转换成 `tiny_rag` HTTP API 调用 | `docs/runbook.md`, `internal/tools/service.go` | 不承担检索质量优化 |
| `tiny_rag` | 上游 Python RAG 服务，实际负责检索和健康状态 | `docs/runbook.md`, `internal/tinyrag/client.go` | adapter 通过 HTTP 调用 |
| `knowledge_scope` | 对 MCP client 暴露的短别名，用来映射真实 KB / Index | `internal/config/config.go`, `internal/tools/service.go` | 默认 `spec`，可配置多个 |
| `kb_id` / `index_id` | 上游 `tiny_rag` 真实知识库和索引标识 | `internal/tinyrag/types.go`, `internal/config/config.go` | 不直接暴露给 MCP 输入 |
| structuredContent | MCP tool 的结构化输出 | `internal/mcpserver/server.go`, `internal/formatting/formatting.go` | `rag_search` 同时提供文本 fallback |
| fallback text | 给不支持 structuredContent 的客户端显示的文本证据摘要 | `internal/formatting/formatting.go` | 总长度和每条 snippet 都有限制 |
| Prometheus metrics | `/metrics` 暴露的指标 | `internal/metrics/metrics.go`, `internal/httpserver/server.go` | 是指标，不是请求日志 |
| structured log | stdout JSON 结构化日志，记录 `mcp_tool_call` 和 `downstream_call` | `internal/observability/observability.go`, `internal/tools/service.go` | 默认不记录 query 原文 |

## 开放问题

| 问题 | 为什么无法确认 | 需要谁确认 / 需要什么证据 |
|---|---|---|
| 生产环境是否要求审计每次 MCP 请求？ | 当前实现只输出 stdout JSON，不做落盘和保留策略 | 运维 / 产品确认日志保留周期、字段、存储位置 |
| 上游 `tiny_rag /api/v1/search` contract 是否稳定？ | adapter 内有 DTO 和测试，但上游仓库不在本次分析范围内 | 上游 OpenAPI、测试环境联调或 tiny_rag 仓库代码 |
| 是否需要 graceful shutdown？ | 当前没有实现，但也没有部署平台要求说明 | 部署环境和运维 SLO |

## 后续建议

| 建议 | 优先级 | 依据 | 预期收益 |
|---|---|---|---|
| 接入集中日志采集 | 中 | adapter 只写 stdout JSON | 让 tool/downstream 日志可查询、可告警 |
| 明确 query 文本日志策略 | 中 | 当前刻意不记录 query 原文 | 在确有排障需求时再增加可控、脱敏、截断的 query 日志 |
| 增加 HTTP access middleware | 低 | 当前只记录 tool/downstream 事件，不记录 HTTP path/status/remote | 统一记录 method/path/status/duration/remote/request_id |
| 增加 graceful shutdown | 中 | `ListenAndServe()` 直接返回，未处理 signal | 降低部署滚动更新时的中断风险 |
| 在 CI 或部署机验证 Docker build 和 `/readyz` | 中 | 本次只运行 Go 测试 | 发现镜像源、网络、环境变量等部署问题 |
