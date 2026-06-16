# tiny-rag-mcp-adapter 部署文档

## 1. 服务定位

`tiny-rag-mcp-adapter` 是独立 Go 服务，只负责把 MCP tool 调用转成 `tiny_rag` HTTP API 调用。

它不解析 PDF，不做 embedding，不访问 Qdrant，也不直接读取 `tiny_rag` 的 SQLite 数据。检索质量优化仍放在 Python `tiny_rag` 服务内。

## 2. 必填环境变量

`TINY_RAG_HTTP_BASE_URL` 是 adapter 访问 Python `tiny_rag` 的地址。容器网络内推荐使用：

```text
http://tiny_rag:8080
```

`TINY_RAG_HTTP_API_KEY` 必须和 `tiny_rag` 配置里的 `security.api_key` 一致，adapter 会用 `X-API-Key` 请求上游。

`TINY_RAG_DEFAULT_SCOPE=spec` 表示 MCP client 只传 `query` 时默认查规范知识库。

`TINY_RAG_SCOPES=spec` 表示当前只开放 `spec` 这个短别名。

`TINY_RAG_SCOPE_SPEC_KB_ID` 是 `knowledge_scope=spec` 对应的真实知识库 id，例如：

```text
ccs_material_welding_2025
```

`TINY_RAG_SCOPE_SPEC_INDEX_ID` 是 `knowledge_scope=spec` 对应的真实索引 id，例如：

```text
ccs_dense_qwen_v4_1024_clause_20260610_v1
```

agent 不需要知道 `kb_id`、`index_id`、`retrieval_mode`、`max_results`、`max_chars_per_result` 这些内部参数。

## 3. 可选环境变量

`TINY_RAG_MCP_LISTEN_ADDR=:8080` 控制容器内监听地址。

`TINY_RAG_MCP_RETRIEVAL_MODE=auto` 控制上游检索模式。当前也可以设为 `dense`。

`TINY_RAG_MCP_SEARCH_MAX_RESULTS=5` 控制 adapter 向上游请求的最大结果数。

`TINY_RAG_MCP_RESULT_TEXT_MAX_CHARS=1200` 控制每条 structuredContent 证据文本长度。

`TINY_RAG_MCP_FALLBACK_MAX_TOTAL_CHARS=4000` 控制 MCP 文本 fallback 总长度。

`TINY_RAG_MCP_UPSTREAM_MAX_RETRIES=1` 表示上游连接错误、超时、502、503、504 最多重试 1 次。

## 4. 本地开发运行

为了避免 Go 依赖缓存写入 C 盘，可以在 PowerShell 里使用项目内缓存：

```powershell
$env:GOTOOLCHAIN='local'
$env:GOMODCACHE='D:\Code-GoProject2\mcp_adapter\.gomodcache'
$env:GOCACHE='D:\Code-GoProject2\mcp_adapter\.gocache'
```

然后设置运行所需环境变量：

```powershell
$env:TINY_RAG_HTTP_BASE_URL='http://127.0.0.1:18090'
$env:TINY_RAG_HTTP_API_KEY='dev-secret'
$env:TINY_RAG_DEFAULT_SCOPE='spec'
$env:TINY_RAG_SCOPES='spec'
$env:TINY_RAG_SCOPE_SPEC_KB_ID='ccs_material_welding_2025'
$env:TINY_RAG_SCOPE_SPEC_INDEX_ID='ccs_dense_qwen_v4_1024_clause_20260610_v1'
```

启动 adapter：

```powershell
go run ./cmd/tiny-rag-mcp
```

默认 MCP endpoint：

```text
http://127.0.0.1:8080/mcp
```

## 5. 容器部署

adapter、`tiny_rag`、Qdrant 应加入同一个外部 Docker 网络：

```text
tiny-agent-net
```

如果网络不存在，先创建：

```bash
docker network create tiny-agent-net
```

在 `.env` 中填写：

```env
TINY_RAG_HTTP_API_KEY=dev-secret
TINY_RAG_SCOPE_SPEC_KB_ID=ccs_material_welding_2025
TINY_RAG_SCOPE_SPEC_INDEX_ID=ccs_dense_qwen_v4_1024_clause_20260610_v1
```

构建并启动：

```bash
docker compose build tiny_rag_mcp
docker compose up -d tiny_rag_mcp
```

宿主机只暴露：

```text
127.0.0.1:18100
```

其他容器访问 MCP endpoint：

```text
http://tiny_rag_mcp:8080/mcp
```

## 6. HTTP 验证

`/healthz` 只检查 adapter 进程是否存活：

```bash
curl http://127.0.0.1:18100/healthz
```

`/readyz` 会检查配置和上游 `tiny_rag /health`：

```bash
curl http://127.0.0.1:18100/readyz
```

`/metrics` 返回 Prometheus 文本指标：

```bash
curl http://127.0.0.1:18100/metrics
```

## 7. 结构化日志

adapter 会向 stdout 输出 JSON 结构化日志，用于排查 MCP tool 调用和直接下游 `tiny_rag` HTTP 调用。日志默认不记录 `query` 原文、不记录上游完整响应，也不做本地落盘。

每次 tool 调用会记录 `event=mcp_tool_call`，包含 `trace_id`、`adapter_request_id`、`caller_request_id`、`tool`、`status`、`error_code`、`knowledge_scope`、`duration_ms`。

每次直接下游调用会记录 `event=downstream_call`，包含 `trace_id`、`adapter_request_id`、`caller_request_id`、`downstream_service=tiny_rag`、`downstream_endpoint`、`status`、`error_code`、`duration_ms`、`retry`。

如果调用方传入 `X-Request-ID` 或 `X-Correlation-ID`，adapter 会把它作为 `trace_id` 和 `caller_request_id`，并向响应头写回 `X-Request-ID`。如果调用方没有传，adapter 会生成 `mcp-trace-*` 和 `mcp-adapter-*` ID。

## 8. tinyflow 注册

在 tinyflow 工具系统中注册 streamable HTTP MCP 服务：

```text
http://tiny_rag_mcp:8080/mcp
```

当前暴露两个 MCP tools：

```text
rag_search
rag_health
```

`rag_search` 输入只需要：

```json
{
  "query": "热处理有哪些要求"
}
```

需要指定知识范围时可以传：

```json
{
  "query": "热处理有哪些要求",
  "knowledge_scope": "spec"
}
```

## 9. 故障排查

如果 `/readyz` 失败，先确认 `tiny_rag` 容器名是否真的是 `tiny_rag`，并且它和 adapter 是否都在 `tiny-agent-net` 网络。

如果 `rag_search` 返回 `UNKNOWN_KNOWLEDGE_SCOPE`，检查 `TINY_RAG_SCOPES` 和 `TINY_RAG_SCOPE_<SCOPE>_KB_ID`、`TINY_RAG_SCOPE_<SCOPE>_INDEX_ID` 是否匹配。

如果构建镜像时拉取基础镜像超时，可以通过环境变量替换镜像源：

```bash
TINY_RAG_MCP_GO_IMAGE=docker.m.daocloud.io/library/golang:1.24-bookworm
TINY_RAG_MCP_RUNTIME_IMAGE=docker.m.daocloud.io/library/debian:bookworm-slim
```
