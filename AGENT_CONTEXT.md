# Agent Context

## Snapshot

- Last updated: 2026-06-16
- Repo state: `codex/minimal-request-logging` / `d57811e` / dirty with logging implementation changes plus untracked `.idea/`, `mcp_adapter1.zip`, `PROJECT_OVERVIEW.md`, and `AGENT_CONTEXT.md`.
- Analysis scope: static source/config/docs scan, test scan, Go module check.
- Validation: `go test ./...` passed; `go version` returned `go1.24.5 windows/amd64`; `go list -m all` completed.
- Freshness risks: MCP schemas, env vars, upstream `tiny_rag` API contract, structured log fields, metrics names/labels, Docker deployment settings.

## Project Purpose

- Purpose: Go MCP adapter that exposes RAG search/health tools and forwards requests to an upstream Python `tiny_rag` HTTP service.
- Current state: Mostly complete.
- Confidence: High.
- Evidence: `cmd/tiny-rag-mcp/main.go`, `internal/mcpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go`, `docs/runbook.md`.

Fact: this adapter does not parse PDFs, run embeddings, talk to Qdrant, or read `tiny_rag` SQLite directly. It only calls upstream HTTP APIs. Evidence: `docs/runbook.md`, `internal/tinyrag/client.go`.

## Tech Stack

| Area | Technology | Evidence |
|---|---|---|
| Language / runtime | Go 1.24 module; verified with Go 1.24.5 on Windows | `go.mod`, command output |
| MCP framework | `github.com/modelcontextprotocol/go-sdk v1.4.0` | `go.mod`, `internal/mcpserver/server.go`, `internal/httpserver/server.go` |
| Metrics | `github.com/prometheus/client_golang v1.23.2` | `go.mod`, `internal/metrics/metrics.go`, `internal/httpserver/server.go` |
| Build / package tools | Go modules, Docker multi-stage build, Docker Compose | `go.mod`, `Dockerfile`, `docker-compose.yml` |
| Test tools | Go `testing`, `httptest`, Prometheus `testutil` | `*_test.go`, `go.mod` |

## Entrypoints

| Entrypoint | Type | Purpose | Evidence |
|---|---|---|---|
| `cmd/tiny-rag-mcp/main.go` | process | Load config, wire dependencies, start HTTP server | `cmd/tiny-rag-mcp/main.go` |
| `/mcp` | HTTP / MCP | Streamable HTTP MCP endpoint | `internal/httpserver/server.go`, `internal/mcpserver/server.go` |
| `/healthz` | HTTP | Adapter liveness | `internal/httpserver/server.go` |
| `/readyz` | HTTP | Adapter readiness plus upstream health | `internal/httpserver/server.go`, `internal/tools/service.go` |
| `/metrics` | HTTP / Prometheus | Metrics endpoint | `internal/httpserver/server.go`, `internal/metrics/metrics.go` |
| `rag_search` | MCP tool | Search configured tiny_rag knowledge evidence | `internal/mcpserver/server.go`, `internal/mcpserver/schema.go`, `internal/tools/service.go` |
| `rag_health` | MCP tool | Check adapter/upstream health through MCP path | `internal/mcpserver/server.go`, `internal/tools/service.go` |

## Run / Build / Test Commands

| Task | Command | Source Type | Executed | Result | Confidence | Notes | Evidence |
|---|---|---|---|---|---|---|---|
| Run | `go run ./cmd/tiny-rag-mcp` | declared | no | not run | medium | Requires `TINY_RAG_HTTP_BASE_URL`, `TINY_RAG_HTTP_API_KEY`, default scope and KB/index env vars | `docs/runbook.md`, `cmd/tiny-rag-mcp/main.go` |
| Build | `go build ./cmd/tiny-rag-mcp` | inferred | no | not run | medium | Dockerfile builds equivalent package | `Dockerfile`, `go.mod` |
| Docker build | `docker compose build tiny_rag_mcp` | declared | no | not run | medium | Requires Docker and reachable base images | `docker-compose.yml`, `docs/runbook.md` |
| Docker run | `docker compose up -d tiny_rag_mcp` | declared | no | not run | medium | Requires `.env` values and external network `tiny-agent-net` | `docker-compose.yml`, `docs/runbook.md` |
| Test | `go test ./...` | verified | yes | passed | high | All packages passed in current workspace | command output, `*_test.go` |
| Health check | `curl http://127.0.0.1:18100/healthz` | declared | no | not run | medium | Service must be running | `docs/runbook.md`, `internal/httpserver/server.go` |
| Readiness check | `curl http://127.0.0.1:18100/readyz` | declared | no | not run | medium | Service and upstream must be running | `docs/runbook.md`, `internal/httpserver/server.go` |
| Metrics check | `curl http://127.0.0.1:18100/metrics` | declared | no | not run | medium | Service must be running | `docs/runbook.md`, `internal/metrics/metrics.go` |

## Directory Map

| Path | Role | Notes |
|---|---|---|
| `cmd/tiny-rag-mcp/` | entrypoint | Process startup and dependency wiring |
| `internal/config/` | config | Env loading, validation, scope mapping |
| `internal/httpserver/` | HTTP entrypoints | `/mcp`, `/healthz`, `/readyz`, `/metrics` |
| `internal/mcpserver/` | MCP interface | Tool registration and JSON schemas |
| `internal/tools/` | domain/service | Search and health business logic |
| `internal/tinyrag/` | upstream adapter | HTTP client and upstream DTOs |
| `internal/formatting/` | output | structuredContent and fallback text shaping |
| `internal/metrics/` | observability | Prometheus counters, histograms, gauge |
| `internal/observability/` | observability | Request ID extraction/generation and stdout JSON structured logs |
| `internal/retry/` | utility | Bounded retry policy for upstream failures |
| `internal/apperror/` | utility | Stable application error type |
| `docs/` | docs | Deployment/runbook notes |
| `.gocache/`, `.gomodcache/` | generated/cache | Ignored local Go caches |
| `.idea/`, `mcp_adapter1.zip` | non-core | Untracked IDE config and binary archive; not primary evidence |

## Public Interfaces

| Interface | Type | Input | Output | Stability | Evidence |
|---|---|---|---|---|---|
| `/mcp` | HTTP / MCP | MCP streamable HTTP requests | MCP tool responses | semi-public | `internal/httpserver/server.go`, `internal/mcpserver/server.go` |
| `/healthz` | HTTP | GET | JSON `status=ok` | stable | `internal/httpserver/server.go` |
| `/readyz` | HTTP | GET | JSON health output or 503 | stable | `internal/httpserver/server.go`, `internal/tools/service.go` |
| `/metrics` | HTTP / Prometheus | GET | Prometheus text metrics | stable | `internal/httpserver/server.go`, `internal/metrics/metrics.go` |
| `rag_search` | MCP tool | `{query, knowledge_scope?}` | `formatting.Output` plus fallback text | semi-public | `internal/mcpserver/server.go`, `internal/mcpserver/schema.go` |
| `rag_health` | MCP tool | `{}` | `tools.HealthOutput` | semi-public | `internal/mcpserver/server.go`, `internal/mcpserver/schema.go` |
| `TINY_RAG_*`, `TINY_RAG_MCP_*` | config | env vars | runtime config | stable but volatile | `internal/config/config.go`, `docker-compose.yml` |
| Docker Compose service `tiny_rag_mcp` | deployment | build args, env, external network | containerized adapter | semi-public | `docker-compose.yml`, `Dockerfile` |

Do not expose upstream internals in MCP input. `rag_search` intentionally hides `kb_id`, `index_id`, `retrieval_mode`, `max_results`, and `max_chars_per_result`; this is tested in `internal/mcpserver/server_test.go`.

## Internal Interfaces

| Interface / Module | Responsibility | Called By | Depends On | Evidence |
|---|---|---|---|---|
| `config.LoadFromEnv()` | Build and validate runtime config from env | `cmd/tiny-rag-mcp/run()` | `os`, `apperror` | `internal/config/config.go` |
| `config.Config.ResolveScope()` | Map public scope alias to real KB/index IDs | `tools.Service` | `Config.Scopes` | `internal/config/config.go`, `internal/tools/service.go` |
| `tools.Service` | Tool business logic: validation, retry, metrics, formatting | MCP handlers, `/readyz` | `TinyRAGClient`, `metrics`, `formatting`, `retry` | `internal/tools/service.go` |
| `tools.TinyRAGClient` | Testable upstream port interface | `tools.Service` | implemented by `tinyrag.Client` | `internal/tools/service.go` |
| `tinyrag.Client` | Upstream HTTP client for search and health | `tools.Service` | `net/http`, `apperror`, `retry` | `internal/tinyrag/client.go` |
| `formatting.Normalize()` | Convert upstream response to MCP structured output | `tools.Service.RagSearch()` | `tinyrag.SearchResponse` | `internal/formatting/formatting.go` |
| `formatting.FallbackText()` | Build bounded text fallback | `tools.Service.RagSearch()` | `formatting.Output` | `internal/formatting/formatting.go` |
| `metrics.Registry` | Own Prometheus registry and metric updates | `tools.Service`, `httpserver` | Prometheus client | `internal/metrics/metrics.go` |
| `observability.Context` and logger helpers | Carry trace/request IDs and write JSON logs | HTTP middleware, `tools.Service` | Go `log/slog` | `internal/observability/observability.go` |
| `retry.Do()` | Execute bounded retry for retryable upstream failures | `tools.Service.RagSearch()` | `RetryableError` | `internal/retry/retry.go` |
| `apperror.Error` | Stable error code/message/status/details | config/tools/tinyrag | none | `internal/apperror/error.go` |

## Core Data Models

| Model | Category | Purpose | Scope | Evidence |
|---|---|---|---|---|
| `config.Config` | config | Runtime settings, limits, scope map, retry policy | cross-module | `internal/config/config.go` |
| `config.Scope` | config/domain | Public scope alias to KB/index mapping | cross-module | `internal/config/config.go`, `internal/tools/service.go` |
| `tools.SearchInput` | DTO | MCP `rag_search` input | public boundary | `internal/tools/service.go`, `internal/mcpserver/schema.go` |
| `tools.HealthOutput` | DTO | MCP health output | public boundary | `internal/tools/service.go` |
| `tinyrag.SearchRequest` | DTO | Upstream `/api/v1/search` request | adapter boundary | `internal/tinyrag/types.go` |
| `tinyrag.SearchResponse` / `SearchResult` | DTO | Upstream search response and evidence result | adapter boundary | `internal/tinyrag/types.go` |
| `formatting.Output` / `Result` | DTO | MCP structuredContent for search | public boundary | `internal/formatting/formatting.go` |
| `metrics.Registry` | runtime state | In-memory Prometheus collectors | process-local | `internal/metrics/metrics.go` |
| `observability.Context` | runtime state | `trace_id`, `adapter_request_id`, `caller_request_id`, downstream request ID | request/tool context | `internal/observability/observability.go`, `internal/tools/service.go` |
| `retry.Policy`, `RetryableError` | helper | Retry behavior and retryable error marker | local/cross-module | `internal/retry/retry.go` |
| `apperror.Error` | helper/error | Stable application error envelope | cross-module | `internal/apperror/error.go` |

No repository-owned persistence model was found. Adapter state is in memory only; upstream persistence belongs to `tiny_rag`.

## State Machines / Lifecycles

No explicit business state machine was found. Important implicit lifecycles:

| Object | States / Phases | Transitions | Persistence | Confidence | Evidence |
|---|---|---|---|---|---|
| Process startup | config load -> dependency wiring -> HTTP serving | `main()` calls `run()`; config errors exit | none | high | `cmd/tiny-rag-mcp/main.go`, `internal/config/config.go` |
| MCP tool call | ensure observability IDs -> in-flight -> validate -> upstream -> format -> observe metric -> JSON log -> return | `Service.RagSearch()` / `RagHealth()` with deferred inflight decrement | Prometheus in-memory metrics and stdout JSON logs | high | `internal/tools/service.go`, `internal/metrics/metrics.go`, `internal/observability/observability.go` |
| Upstream call | attempt -> optional retry -> success/failure | retryable transport/timeout/502/503/504 errors retry per policy | none | high | `internal/retry/retry.go`, `internal/tinyrag/client.go` |

## Runtime Flows

| Flow | Execution Path | Error Handling | Cleanup | Evidence |
|---|---|---|---|---|
| Startup | `main` -> `config.LoadFromEnv` -> metrics -> upstream client -> service -> MCP server -> HTTP mux -> `ListenAndServe` | errors print to stderr and exit | no graceful shutdown found | `cmd/tiny-rag-mcp/main.go` |
| Search | HTTP middleware adds IDs -> `/mcp` -> MCP SDK -> `searchHandler` -> `Service.RagSearch` -> validate -> resolve scope -> `tinyrag.Client.Search` with retry -> `formatting.Normalize`/`FallbackText` | stable `apperror` codes; metrics and JSON logs observe success/error | `DecInflight` defer; HTTP response bodies closed in client | `internal/httpserver/server.go`, `internal/observability/observability.go`, `internal/mcpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go`, `internal/formatting/formatting.go` |
| Health | `/mcp` `rag_health` or `/readyz` -> `Service.RagHealth` -> `tinyrag.Client.Health` | upstream errors surface and metrics observe error; `/readyz` returns 503 | `DecInflight` defer; HTTP response bodies closed | `internal/httpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go` |
| Metrics | service methods call `metrics.Registry` -> `/metrics` promhttp handler | nil registry is no-op | process-local metric registry | `internal/metrics/metrics.go`, `internal/httpserver/server.go` |

## Project Workflows

| Workflow | Status | Confidence | Path | Evidence |
|---|---|---|---|---|
| RAG search through MCP | Mostly complete | high | `/mcp` -> `rag_search` -> service -> upstream `/api/v1/search` -> structured output | `internal/mcpserver/server.go`, `internal/tools/service.go`, `internal/tinyrag/client.go`, tests |
| Health/readiness | Mostly complete | high | `/healthz` or `/readyz` or `rag_health` -> service/upstream health | `internal/httpserver/server.go`, `internal/tools/service.go`, tests |
| Config and scope isolation | Mostly complete | high | env -> `Config` -> scope map -> hidden KB/index details | `internal/config/config.go`, `internal/mcpserver/server_test.go` |
| Observability with metrics | Mostly complete | high | service observes tool/upstream calls -> Prometheus `/metrics` | `internal/metrics/metrics.go`, tests |
| Minimal structured request logging | Mostly complete | high | HTTP middleware IDs -> tool/downstream JSON logs to stdout | `internal/observability/observability.go`, `internal/httpserver/server.go`, `internal/tools/service.go`, tests |
| Container deployment | Mostly complete | medium | Dockerfile build -> Compose service -> external network | `Dockerfile`, `docker-compose.yml`, `docs/runbook.md`; Docker not run this pass |

## External Dependencies

| Dependency | Type | Purpose | Required | Config Source | Evidence |
|---|---|---|---|---|---|
| Upstream `tiny_rag` service | external HTTP API | Actual search and health checks | yes | `TINY_RAG_HTTP_BASE_URL`, `TINY_RAG_HTTP_API_KEY` | `internal/tinyrag/client.go`, `internal/config/config.go` |
| `tiny_rag /api/v1/search` | external API | Search evidence | yes for `rag_search` | upstream base URL and API key | `internal/tinyrag/client.go`, `internal/tinyrag/types.go` |
| `tiny_rag /health` | external API | Readiness and health tool | yes for `/readyz` and `rag_health` | upstream base URL and API key | `internal/tinyrag/client.go`, `internal/tools/service.go` |
| Docker / Docker Compose | system tool | Container build/run | deployment only | `Dockerfile`, `docker-compose.yml` | `Dockerfile`, `docker-compose.yml` |
| Docker network `tiny-agent-net` | network | Container-to-container connectivity | deployment only | Compose external network | `docker-compose.yml`, `docs/runbook.md` |
| Qdrant / SQLite / embedding stack | indirect external systems | Used by upstream `tiny_rag`, not by adapter directly | indirect | upstream-owned | `docs/runbook.md` |

## Risks and Gaps

| Risk / Gap | Impact | Suggested Action | Confidence | Evidence |
|---|---|---|---|---|
| Logs are stdout-only, not persisted by adapter | Operators need container/platform log collection for search and retention | Ship stdout JSON logs to the platform log backend if audit/search is required | high | `internal/observability/observability.go`, `docs/runbook.md` |
| Query text and full upstream responses are intentionally not logged | Logs identify timing/status/scope but cannot replay exact user input | Add a separate redacted/truncated query logging option only if required | high | `internal/tools/service_test.go`, `internal/observability/observability.go` |
| No graceful shutdown | Rolling deploys may terminate in-flight requests | Add signal handling and `http.Server.Shutdown` | medium | `cmd/tiny-rag-mcp/main.go` |
| Docker build/runtime not verified in this pass | Go tests passing does not prove container deployment works | Run Compose build/up and `/readyz` in target environment | medium | `Dockerfile`, `docker-compose.yml`; no Docker commands run |
| No generic HTTP access log or body size limiter | Current logs focus on tool/downstream events, not method/path/status/remote address | Add middleware only if endpoint-level access auditing is required | medium | `internal/httpserver/server.go`, `internal/tools/service.go` |

## Read First

| Goal | Files |
|---|---|
| Understand the project | `docs/runbook.md` -> `cmd/tiny-rag-mcp/main.go` -> `internal/tools/service.go` |
| Understand the main runtime path | `internal/mcpserver/server.go` -> `internal/tools/service.go` -> `internal/tinyrag/client.go` -> `internal/formatting/formatting.go` |
| Change MCP interface | `internal/mcpserver/schema.go` -> `internal/mcpserver/server.go` -> `internal/mcpserver/server_test.go` |
| Change config/deployment | `internal/config/config.go` -> `docker-compose.yml` -> `docs/runbook.md` -> `internal/config/config_test.go` |
| Debug upstream failure | `internal/tinyrag/client.go` -> `internal/retry/retry.go` -> `internal/tools/service.go` -> `/metrics` output |
| Understand request logs | `internal/observability/observability.go` -> `internal/httpserver/server.go` -> `internal/tools/service.go` -> `internal/tools/service_test.go` |

## Open Questions

| Question | Why It Is Unclear | Needed Evidence |
|---|---|---|
| Should query text ever be logged? | Current implementation intentionally avoids query text | Maintainer decision on privacy/redaction and logging fields |
| Is a persistent audit trail required for every MCP request? | Current code provides metrics and stdout JSON logs only, not local persistent records | Product/ops requirement for fields, retention, and storage |
| Is upstream `/api/v1/search` contract stable? | Upstream code was not in this repo analysis | Upstream API docs/tests or integration test |
| Does production require graceful shutdown? | No signal handling in code, no deployment SLO in repo | Runtime platform requirements |
