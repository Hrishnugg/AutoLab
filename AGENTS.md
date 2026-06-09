# AGENTS.md

This file provides guidance to Codex (and other coding agents) when working with code in this repository.

## Build & Development Commands

```bash
make run                  # go run ./cmd/lab via scripts/dev-backend.sh (loads .env, serves :8080)
make build                # go build -o ./bin/lab ./cmd/lab
make test                 # go test ./...
make fmt                  # go fmt ./...
make lint                 # go vet + gofmt diff (fails on unformatted files)
make ci                   # full PR gate: fmt + lint + test + web-lint + web-test
make tidy                 # go mod tidy
make setup-dev            # bootstrap .env + web/.env.local with a matching admin token
make db-up                # docker compose up -d postgres (pgvector:pg17 on :5432)
make db-down              # docker compose down
make migrate              # Apply all migrations/*.up.sql via psql or docker exec
make seed                 # Wipe + reload operator-visible tables with representative fixtures
make smoke-live-planning  # End-to-end integration test (Python, needs running server)
make smoke-engineer2      # Engineer v2 live/e2e smoke; requires opencode + credentials
make engineer2-workspaces-size  # Report per-workspace disk usage under AUTOLAB_RESEARCH_ROOT
make engineer2-workspaces-clean # Prune old .venv dirs only, preserving workspace history/outputs
make web-dev              # cd web && npm run dev (Vite on :5173)
make web-build            # cd web && npm run build
make web-test             # cd web && npx vitest run
make web-lint             # cd web && npm run lint
make web-e2e              # Playwright smoke tests (needs live stack + chromium)
```

Run a single test: `go test ./internal/scout/ -run TestScoutName -v`

Local stack (four services): `postgres` + `adminer` via `docker compose up -d` (or `make db-up` for postgres alone), `backend` via `make run` (:8080), and `frontend` via `make web-dev` (:5173).

DB credentials (local): `postgres://lab:lab@localhost:5432/autolab?sslmode=disable`
Adminer UI: `http://localhost:8082`

## Architecture Overview

AutoLab is a Go control plane that orchestrates an automated ML research lab. It discovers papers, triages them, generates experiment proposals, reviews them, dispatches execution, and publishes results. A React operator frontend under `web/` provides the control surface — dashboards, queue inspection, approval flows, and live updates over WebSocket.

### Pipeline Flow

```
arXiv/OpenAlex/GitHub/HuggingFace/web → Ingest → Discovery Mesh → Scout (triage) → Architect (proposals)
→ Reviewer → Council → Engineer v2 (OpenCode authoring) → Critic (review gate) → Engineer v1 (compute launch + sync)
→ Chronicler (reports) → Manifests (discovery board) → Memory (semantic embeddings)
```

The Engineer stage is now two cooperating systems: **engineer2** authors code agentically by driving an OpenCode session, the **critic** gates each iteration with a fresh-context structured review, and on a "ready" verdict the v1 **engineer** launches the reviewed workspace as a full compute run and syncs it. A **strategic council** plus **taste** self-calibration govern thread allocation across the whole loop.

Each stage is an independent service in `internal/` with its own store interface, orchestrated by a background automation loop (`internal/automation/`) or triggered via admin API endpoints. The operator UI surfaces each stage as its own screen.

### Key Directories

- **`cmd/lab/`** — Entry point. Loads config, bootstraps `app.New()`, runs server + background workers.
- **`internal/app/`** — Wires all dependencies: DB pool, provider registries, services, HTTP server, job manager, discovery loop, and the engineer v2 runtime (OpenCode supervisor + dispatcher + MCP signal bus).
- **`internal/api/`** — Chi HTTP handlers. Main files: `handlers.go` (read routes + most writes), `operator_control.go` (operator-specific admin writes), `live.go` (WebSocket), `errors.go` (`writeError` envelope + error codes).
- **`internal/httpserver/`** — Router, CORS, and admin-token middleware.
- **`internal/config/`** — Env-var-based configuration with typed defaults. All config is environment variables; `.env.example` is the source of truth.
- **`internal/providers/`** — Pluggable backends behind interfaces:
  - **Analysis** (`analysis.go`): LLM calls for Scout/Architect/Reviewer/Council/Strategic/Critic. Implementations: `openai` (GPT-5.4, Responses API with structured outputs), `anthropic`, `gemini`, `deepseek`, `kimi`, `mock`.
  - **Compute** (`compute.go`): Experiment execution. Implementations: `modal` (Modal Labs sandboxes), `local_python` (subprocess), `mock`.
- **`internal/scout/`**, **`architect/`**, **`reviewer/`**, **`council/`**, **`strategic/`**, **`engineer/`**, **`engineer2/`**, **`critic/`**, **`chronicler/`** — Domain services implementing each pipeline stage. `engineer2` is the primary OpenCode-driven authoring dispatcher; the v1 `engineer` is demoted to the compute backend — it launches reviewed workspaces via `LaunchReviewedWorkspace` and still owns run dispatch/sync.
- **`internal/engineer2/`** — Supervisor + Dispatcher for agentic code authoring. Drives `opencode serve` sessions, runs plan/build iterations against a hydrated workspace, snapshots git per iteration, and routes each iteration through the critic before handing the reviewed workspace to the v1 engineer for a full compute run.
- **`internal/critic/`** — Fresh-context structured critic. Scores each engineer2 iteration (verdict / confidence / next-steps) and decides ready vs. request-revision; the revise rate is surfaced as an operator health metric.
- **`internal/opencode/`** — Supervises the `opencode serve` subprocess (start/stop, basic auth) and ingests its SDK event stream into `llm_runs` / `engineer_tool_calls`.
- **`internal/mcpserver/`** — Session-scoped MCP server mounted for the agent: exposes read-only tools (research / memory / artifacts) plus `ready` / `blocked` / `request-revision` signals over a `SignalBus`.
- **`internal/workspace/`** — Engineer v2 workspace layout, scaffolding, context hydration, git snapshotting, and disk/quota helpers under `AUTOLAB_RESEARCH_ROOT`.
- **`internal/taste/`** — Self-calibration: backtests, A/B version comparison, convergence + internal-consistency tracking, outcome backfill, and allocation hints that feed the strategic council.
- **`internal/discoverymesh/`** — DAG of crawl tasks with LLM-planned revisit agendas; supersedes the legacy `discoverysources` + `scout` path when enabled.
- **`internal/research/`** — Data store for research_items, proposals, experiments, reports, threads. Also houses `operator_control.go` (control-plane aggregations consumed by the dashboard).
- **`internal/live/`** — WebSocket broker. Publishes `UpdateEvent`s on 17 topics; per-subscriber dropped-event counters exposed via `/api/v1/admin/live-stats`.
- **`internal/cache/`** — Generic TTL-cache + single-flight coalescing (`SingleValue[T]`). Used to cache the ~27-subselect control-plane overview for 15s.
- **`internal/confidence/`** — `Normalize(v) float64` maps LLM-emitted confidence values (either 0..1 or 0..100) into the canonical 0..1 range. Applied at council/strategic emit boundaries.
- **`internal/memory/`** — Semantic search via pgvector embeddings (1536-dim). Default production embeddings use Gemini through `gemini-embeddings-2`; explicit `mock` embeddings are for tests/dev only.
- **`internal/jobs/`** — Async job queue. Long-running endpoints accept `{"async": true}`.
- **`internal/llmtrace/`** — Full audit trail: prompt versions, LLM request/response logging.
- **`internal/engineer/workspace.go`** — Legacy v1 run workspace materializer under `.data/workspaces/{experiment-id}/{run-id}/`.
- **`migrations/`** — Sequential numbered SQL migrations (currently 000001–000042). Applied in sort order by `make migrate`.
- **`web/`** — Operator frontend (Vite + React 19 + TanStack Router/Query, Tailwind 4, glass UI). Client source under `web/src/`. The route tree is **code-defined** in [web/src/router.tsx](web/src/router.tsx) (TanStack Router code-based routing — not file-based discovery); page components live in `web/src/routes/<name>/index.tsx`, with `$paramId.tsx` for detail pages. Shared libs in `web/src/lib/` (api-client, format, live-updates, schemas, telemetry).
- **`scripts/seed.sql`** — Dev fixture script invoked by `make seed`. TRUNCATEs + repopulates 23 operator-visible tables.

### Admin routes and token gate

`/api/v1/admin/*` writes (plus `/experiments/{id}/{cancel,pause,rerun}`) are gated by the `X-Operator-Token` header. Two auth paths, resolved in this order:

1. **Per-operator tokens** stored in `operator_tokens` (migration 000030). Issued / revoked via `/api/v1/admin/tokens` and the `/admin/tokens` operator UI. The middleware hashes the presented token with sha256 and looks it up among active rows; on match it threads `operator_name` onto the request context via `api.WithOperatorName` so handlers can attribute audit events to the real human via `api.OperatorNameFromContext(ctx)`.
2. **Env fallback** via `OPERATOR_ADMIN_TOKEN` (constant-time compare). Resolved operator name is `"env"` so audit trails disambiguate bootstrap/CI calls from real-human calls. Recommended as bootstrap/break-glass, especially before DB-backed operator tokens exist.

Frontend sends `VITE_OPERATOR_TOKEN` as the header on every `/admin/*` request (both writes and the `GET /admin/tokens` list). If neither a DB-backed token path nor `OPERATOR_ADMIN_TOKEN` is configured, admin routes fail closed with `admin_token_not_configured`. See [internal/httpserver/router.go](internal/httpserver/router.go) `requireAdminToken` and [internal/api/auth_validator.go](internal/api/auth_validator.go).

Token format: `op_` + 24 hex chars. Only `sha256(raw)` is stored; the first 8 chars of the raw token are stored in `token_prefix` for UX. The raw token is returned exactly once, at issuance.

Admin diagnostics (gated by `X-Operator-Token`):
- `GET /api/v1/admin/live-stats` — broker subscriber count, published/dropped totals, per-subscriber buffer usage.
- `GET /api/v1/admin/metrics` — queue depth + LLM/experiment cost + latency percentiles + Critic revise-rate snapshot.

Public diagnostics:
- `POST /api/v1/client-errors` — ErrorBoundary telemetry sink; logs via `slog.Error`.

Token management endpoints (gated):
- `GET /api/v1/admin/tokens` — list operator tokens (metadata only, never the raw secret).
- `POST /api/v1/admin/tokens` — issue a new token. Body: `{"operator_name": "..."}`. Response includes the raw token exactly once.
- `POST /api/v1/admin/tokens/{id}/revoke` — soft-delete by id.

Error envelope: every 4xx/5xx response uses `{code, message, error, details?}` — see [internal/api/errors.go](internal/api/errors.go). The `error` field is preserved for backward compat. Frontend maps known codes to human text via [web/src/lib/format.ts](web/src/lib/format.ts) `formatApiError`.

### Provider Pattern

All major integrations use interface-based dependency injection:
```go
type AnalysisProvider interface { ... }  // Scout, Architect, Reviewer, Council, Strategic, Critic LLM calls
type ComputeProvider interface { ... }   // LaunchRun, GetRun, CancelRun, PauseRun
```
Constructors accept interfaces → easy to swap `mock` for testing, `openai`/`modal` for production. Set via `DEFAULT_ANALYSIS_PROVIDER` and `DEFAULT_COMPUTE_PROVIDER` env vars.

When a compute provider can't resolve a previously-launched run (sandbox GC'd, cluster forgot), `GetRun` returns `providers.ErrProviderRunNotFound`. The engineer sync loop catches that sentinel and marks the run failed with `failure_class="provider_run_expired"` / `retryable=true` so operators can rerun cleanly.

### Observability hooks

- `GET /api/v1/admin/live-stats` returns broker counters (subscribers, total published/dropped, per-subscriber buffer state) and is gated by `X-Operator-Token`.
- `GET /api/v1/admin/metrics` returns a point-in-time operator diagnostic snapshot and is gated by `X-Operator-Token`: queue depth by workflow_kind, LLM token sums over 1h/24h/7d windows, per-provider latency percentiles (p50/p95/p99) over the last 24h, experiment cost_cents over 24h/7d windows, and the Critic revise rate (alert threshold via `CRITIC_REVISE_RATE_ALERT`). Shape lives in [internal/research/metrics.go](internal/research/metrics.go) `ControlPlaneMetrics`; frontend schema at [web/src/lib/schemas/metrics.ts](web/src/lib/schemas/metrics.ts).
- `POST /api/v1/client-errors` accepts rendered-error telemetry from the operator UI ErrorBoundary; logs via `slog.Error`.
- The `/api/v1/control-plane/overview` endpoint is backed by a 15s TTL cache that also listens to broker events — any publish on `control-plane`/`proposals`/`experiments`/`jobs`/`discovery`/`manifests`/`reports`/`council` invalidates the cache immediately, so the dashboard reflects pipeline transitions in seconds rather than TTL expiry.

### Database

PostgreSQL 17 with pgvector extension. Key tables: `research_items`, `research_item_observations`, `scout_findings`, `scout_evidence`, `source_documents`, `memory_chunks`, `research_threads`, `proposals`, `proposal_reviews`, `experiments`, `experiment_runs`, `reports`, `manifests`, `artifacts`, `prompt_versions`, `llm_runs`, `council_escalations`, `strategic_council_sessions`, `portfolio_policies`, `thread_allocations`, `thread_allocation_overrides` (resolved via the `effective_thread_allocations` view), `thread_program_plans`, `thread_backlog_items`, `engineer_sessions`, `engineer_iterations`, `engineer_tool_calls`, `critic_reviews`, the `taste_*` cluster (`taste_scores`, `taste_score_versions`, `taste_backtest_runs`/`_examples`, `taste_comparison_runs`/`_examples`, `taste_convergence_events`, `taste_internal_consistency_events`, `taste_outcome_signals`, `taste_thread_rollups`, `taste_metric_snapshots`), `operator_tokens`, `workflow_runs`, `audit_events`. Uses `pgx/v5` with connection pooling. Migration 000029 introduced structured failure diagnostics (`failure_class`, `failure_stage`, `retryable`, `recommended_operator_action`) plus operator-owned allocation overrides; migrations 000030–000038 added operator tokens, the engineer v2 session/iteration/tool-call and critic-review tables, workspace + git-iteration columns on experiments/runs, and git artifact kinds; migrations 000039–000042 added memory embedding identity/version metadata, Modal run reconciliation fields, the engineer session MCP token hash, and the HNSW memory embedding index.

### Critical Environment Variables

- `DEFAULT_ANALYSIS_PROVIDER` — `mock` (default) or `openai`, `anthropic`, `gemini`, `deepseek`, `kimi`
- `DEFAULT_COMPUTE_PROVIDER` — `modal` (default), `local_python`, or `mock`
- `OPERATOR_ADMIN_TOKEN` — shared secret for admin writes; set matching `VITE_OPERATOR_TOKEN` in `web/.env.local`
- `OPENAI_API_KEY`, `OPENAI_ANALYSIS_MODEL` (default `gpt-5.4`)
- `GEMINI_API_KEY`, `MEMORY_EMBEDDING_PROVIDER`, `MEMORY_EMBEDDING_MODEL` (default `gemini-embeddings-2`) — semantic memory embeddings
- `MODAL_TOKEN_ID`, `MODAL_TOKEN_SECRET`, `MODAL_ENVIRONMENT`
- `ENABLE_BACKGROUND_JOBS` (default `true`), `DISCOVERY_INTERVAL` (default `30m`)
- `ENGINEER_SESSIONS_ENABLED` — Engineer v2 is default-on; set `false` to fall back to legacy v1 authoring
- `AUTOLAB_RESEARCH_ROOT`, `AUTOLAB_MCP_ENABLED`, `AUTOLAB_MCP_MOUNT_PATH` — engineer v2 workspace root + session-scoped MCP mount
- `OPENCODE_BINARY`, `OPENCODE_VERSION_PIN`, `OPENCODE_SERVER_*` — OpenCode subprocess supervision
- `ENGINEER_PLAN_PROVIDER`, `ENGINEER_PLAN_MODEL`, `ENGINEER_BUILD_PROVIDER`, `ENGINEER_BUILD_MODEL` — authoring model split
- `CRITIC_PROVIDER`, `CRITIC_MODEL`, `CRITIC_REVISE_RATE_ALERT` — critic gate + health alert threshold
- `HTTP_REQUEST_TIMEOUT` (default `15m`) — long to accommodate LLM calls

Full list in `.env.example`.

## Code Conventions

- **Structured logging**: `log/slog` with JSON output. All services accept a `*slog.Logger`.
- **Context propagation**: All long-running operations take `context.Context` with timeouts.
- **Constructor injection**: `NewService(logger, store, provider)` pattern throughout.
- **Error handling**: Custom types like `PreflightError` for validation; errors wrapped with context. HTTP errors go through `writeError(w, status, code, message)`.
- **Graceful shutdown**: Signal handling (SIGTERM/SIGINT) with configurable timeout.
- **Module path**: `github.com/Hrishnugg/AutoLab`
- **Go version**: 1.25.5
- **Frontend**: React 19 functional components, TanStack Query + Router, zod validation at the fetch boundary (`fetchApiParsed`), route-level `ErrorBoundary`, `formatApiError` for user-facing error text, `useLiveSubscription` for WebSocket-driven cache invalidation.
