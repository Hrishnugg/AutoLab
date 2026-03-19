# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Development Commands

```bash
make run                  # go run ./cmd/lab (starts server on :8080)
make build                # go build -o ./bin/lab ./cmd/lab
make test                 # go test ./...
make fmt                  # go fmt ./...
make tidy                 # go mod tidy
make db-up                # docker compose up -d postgres (pgvector:pg17 on :5432)
make db-down              # docker compose down
make migrate              # Apply all migrations/*.up.sql via psql or docker exec
make smoke-live-planning  # End-to-end integration test (Python, needs running server)
```

Run a single test: `go test ./internal/scout/ -run TestScoutName -v`

DB credentials (local): `postgres://lab:lab@localhost:5432/autolab?sslmode=disable`
Adminer UI: `http://localhost:8082`

## Architecture Overview

AutoLab is a Go control plane that orchestrates an automated ML research lab. It discovers papers, triages them, generates experiment proposals, reviews them, dispatches execution, and publishes results.

### Pipeline Flow

```
arXiv/OpenAlex/GitHub/HuggingFace → Ingest → Scout (triage) → Architect (proposals)
→ Reviewer (council decisions) → Engineer (dispatch + sync) → Chronicler (reports)
→ Manifests (discovery board) → Memory (semantic embeddings)
```

Each stage is an independent service in `internal/` with its own store interface, orchestrated by a background discovery loop (`internal/automation/discovery.go`) or triggered via admin API endpoints.

### Key Directories

- **`cmd/lab/`** — Entry point. Loads config, bootstraps `app.New()`, runs server + background workers.
- **`internal/app/`** — Wires all dependencies: DB pool, provider registries, services, HTTP server, job manager, discovery loop.
- **`internal/api/`** — Chi HTTP handlers. Single large `handlers.go` with all routes.
- **`internal/config/`** — Env-var-based configuration with typed defaults. All config is environment variables, no config files.
- **`internal/providers/`** — Pluggable backends behind interfaces:
  - **Analysis** (`analysis.go`): LLM calls for Scout/Architect/Reviewer. Implementations: `openai` (GPT-5.4, Responses API with structured outputs), `mock`.
  - **Compute** (`compute.go`): Experiment execution. Implementations: `modal` (Modal Labs sandboxes), `local_python` (subprocess), `mock`.
- **`internal/scout/`**, **`architect/`**, **`reviewer/`**, **`engineer/`**, **`chronicler/`** — Domain services implementing each pipeline stage.
- **`internal/research/`** — Data store for research_items, proposals, experiments, reports, threads.
- **`internal/memory/`** — Semantic search via pgvector embeddings (1536-dim).
- **`internal/jobs/`** — Async job queue. Long-running endpoints accept `{"async": true}`.
- **`internal/llmtrace/`** — Full audit trail: prompt versions, LLM request/response logging.
- **`internal/engineer/workspace.go`** — Materializes execution workspaces under `.data/workspaces/{experiment-id}/{run-id}/`.
- **`migrations/`** — Sequential numbered SQL migrations (000001–000013). Applied in sort order by `make migrate`.

### Provider Pattern

All major integrations use interface-based dependency injection:
```go
type AnalysisProvider interface { ... }  // Scout, Architect, Reviewer LLM calls
type ComputeProvider interface { ... }   // LaunchRun, GetRun, CancelRun, PauseRun
```
Constructors accept interfaces → easy to swap `mock` for testing, `openai`/`modal` for production. Set via `DEFAULT_ANALYSIS_PROVIDER` and `DEFAULT_COMPUTE_PROVIDER` env vars.

### Database

PostgreSQL 17 with pgvector extension. Key tables: `research_items`, `source_documents`, `memory_chunks`, `research_threads`, `proposals`, `proposal_reviews`, `experiments`, `experiment_runs`, `reports`, `manifests`, `artifacts`, `prompt_versions`, `llm_runs`, `council_escalations`. Uses `pgx/v5` with connection pooling.

### Critical Environment Variables

- `DEFAULT_ANALYSIS_PROVIDER` — `mock` (default) or `openai`
- `DEFAULT_COMPUTE_PROVIDER` — `modal` (default), `local_python`, or `mock`
- `OPENAI_API_KEY`, `OPENAI_ANALYSIS_MODEL` (default `gpt-5.4`)
- `MODAL_TOKEN_ID`, `MODAL_TOKEN_SECRET`, `MODAL_ENVIRONMENT`
- `ENABLE_BACKGROUND_JOBS` (default `true`), `DISCOVERY_INTERVAL` (default `30m`)
- `HTTP_REQUEST_TIMEOUT` (default `15m`) — long to accommodate LLM calls

## Code Conventions

- **Structured logging**: `log/slog` with JSON output. All services accept a `*slog.Logger`.
- **Context propagation**: All long-running operations take `context.Context` with timeouts.
- **Constructor injection**: `NewService(logger, store, provider)` pattern throughout.
- **Error handling**: Custom types like `PreflightError` for validation; errors wrapped with context.
- **Graceful shutdown**: Signal handling (SIGTERM/SIGINT) with configurable timeout.
- **Module path**: `github.com/Hrishnugg/AutoLab`
- **Go version**: 1.25.5
