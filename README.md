# AutoLab

AutoLab is a Go control plane for an automated AI/ML research lab: it discovers papers, triages them, proposes experiments, runs them on Modal or a local Python sandbox, and publishes reports. A React operator UI (`web/`) provides the control surface.

The current state of the repo:

- Go backend in [cmd/lab/](cmd/lab/) + [internal/](internal/) — discovery mesh, scout/architect/reviewer/council/strategic-council/engineer/chronicler services, Postgres+pgvector store, live WebSocket broker, admin-token-gated control plane API.
- React operator UI in [web/](web/) — Vite + TanStack Router/Query, zod validation at the fetch boundary, route-level error boundary, live updates over WebSocket.
- 38 numbered SQL migrations in [migrations/](migrations/), applied in order by `make migrate`.
- Dev fixtures via `make seed` (23 operator-visible tables populated for QA).
- Pinned design docs under [docs/archive/](docs/archive/); historical QA reports in the same folder.

## Quick start

1. Run `make setup-dev` — bootstraps `.env` + `web/.env.local` with a matching admin token (idempotent; safe to re-run).
2. Start Postgres with `make db-up`.
3. Open Adminer at `http://localhost:8082` if you want a DB UI.
4. Apply migrations with `make migrate`.
5. Optionally populate dev fixtures with `make seed` so every operator screen has data.
6. Start the backend with `make run` (loads `.env` safely even when values contain spaces).
7. In another terminal, `cd web && npm install && npm run dev` to serve the operator UI on :5173. Copy the same token value into `web/.env.local` as `VITE_OPERATOR_TOKEN=<token>` so the frontend can call admin routes.

Preview-controlled alternative: all four services (`postgres`, `adminer`, `backend`, `frontend`) are declared in `.claude/launch.json` and can be started via the Claude Preview MCP.

### Admin token

`POST`/`PUT`/`DELETE` to `/api/v1/admin/*` (plus `/experiments/{id}/{cancel,pause,rerun}`) require an `X-Operator-Token: <token>` header. The backend checks active DB-backed operator tokens first, then falls back to `OPERATOR_ADMIN_TOKEN`; the frontend reads `VITE_OPERATOR_TOKEN` (same raw value for the env fallback). If neither a DB token path nor an env fallback is configured, admin routes fail closed with `503 admin_token_not_configured`.

Generate a dev token with:
```bash
TOKEN=$(openssl rand -hex 16)
echo "OPERATOR_ADMIN_TOKEN=$TOKEN" >> .env
echo "VITE_OPERATOR_TOKEN=$TOKEN" > web/.env.local
```
Rotate by regenerating and updating both files; restart the backend and frontend to pick up the change.

### Background Discovery

The app now supports a built-in background discovery loop. When enabled, it will:

- poll Arxiv on `DISCOVERY_INTERVAL`
- create background Scout discovery batches by `source + topic_shard`
- run durable `source_scan`, `corroborate`, `hydrate_paper`, and `merge_candidate` tasks through `workflow_runs`
- keep Browser Use powered web discovery on the slower `WEB_DISCOVERY_INTERVAL` and off by default for automatic batches
- ingest new papers, repos, and models into the inbox
- preserve per-source observations and canonicalize cross-source duplicates into one `research_item`
- accumulate raw `scout_evidence` before producing the public merged Scout output
- generate draft Architect proposals for items Scout escalates
- run Reviewer on new draft proposals
- escalate disputed proposals into Council when needed
- run a separate five-seat strategic Council over threads and portfolio allocation
- dispatch approved proposals into Engineer runs
- sync active experiment runs back into the database
- publish reports for completed experiments
- rebuild the global manifest when new reports land
- embed new paper/report text into retrieval memory

### Most-used env vars

See `.env.example` for the full, authoritative list. The ones you'll touch first:

| Variable | Purpose |
|---|---|
| `DATABASE_URL` | Postgres connection string (defaults to the local compose-provided one). |
| `OPERATOR_ADMIN_TOKEN` | Shared secret for `/api/v1/admin/*` writes; must match `VITE_OPERATOR_TOKEN` on the frontend. |
| `DEFAULT_ANALYSIS_PROVIDER` | `mock` (default), `openai`, `anthropic`, `gemini`, `deepseek`, `kimi`. |
| `DEFAULT_COMPUTE_PROVIDER` | `modal` (default), `local_python`, or `mock`. |
| `ENABLE_BACKGROUND_JOBS` | Toggles the background automation loop. Default `true`. |
| `DISCOVERY_INTERVAL` / `WEB_DISCOVERY_INTERVAL` | Polling cadence for arXiv/etc. and the browser-use web scout. |
| `HTTP_REQUEST_TIMEOUT` | Default 15m to accommodate long LLM calls. |
| `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, `DEEPSEEK_API_KEY`, `KIMI_API_KEY` | Provider credentials. `GEMINI_API_KEY` is also required by the default memory embedding provider. |
| `MEMORY_EMBEDDING_PROVIDER`, `MEMORY_EMBEDDING_MODEL`, `MEMORY_EMBEDDING_VERSION` | Semantic memory embedding provider identity. Defaults to `gemini` / `gemini-embeddings-2` / `text-chunk-v1`. |
| `MODAL_TOKEN_ID`, `MODAL_TOKEN_SECRET`, `MODAL_ENVIRONMENT` | Modal credentials for the compute provider. |
| `SCOUT_RUN_LIMIT`, `ARCHITECT_RUN_LIMIT`, `COUNCIL_RUN_LIMIT`, `ENGINEER_DISPATCH_LIMIT`, `ENGINEER_SYNC_LIMIT` | Per-cycle ceilings for each pipeline stage. |
| `STRATEGIC_COUNCIL_INTERVAL`, `STRATEGIC_PRIMARY_AXIS_WEIGHT`, `STRATEGIC_MOONSHOT_TARGET_PCT`, `STRATEGIC_CORE_TARGET_PCT`, `STRATEGIC_MICRO_TARGET_PCT` | Strategic-council scheduling and portfolio targets. |
| `WORKSPACES_DIR`, `ARTIFACTS_DIR` | Local paths for run workspaces and archived artifacts. |
| `ENGINEER_SESSIONS_ENABLED`, `AUTOLAB_RESEARCH_ROOT`, `OPENCODE_*`, `AUTOLAB_MCP_*` | Engineer v2 authoring runtime, workspace root, OpenCode server, and MCP mount configuration. |
| `CRITIC_PROVIDER`, `CRITIC_MODEL`, `CRITIC_REVISE_RATE_ALERT` | Critic model selection and revise-rate health warning threshold. |

Provider-specific tuning vars (scout reasoning effort, thinking budgets, discovery source toggles, Browser Use worker config, etc.) live in `.env.example` with inline comments.

### Browser Use Web Scout

The web Scout path is a dedicated local Python worker under [workers/browser_use_scout/worker.py](workers/browser_use_scout/worker.py). It is intentionally scoped to logged-in read-only browsing:

- search-engine driven discovery, defaulting to `DuckDuckGo`
- allowlist-based page access via [workers/browser_use_scout/allowlists/default.json](workers/browser_use_scout/allowlists/default.json)
- no write actions, submissions, or account mutations

To enable it locally, install [workers/browser_use_scout/requirements.txt](workers/browser_use_scout/requirements.txt) and run the Browser Use browser install step once:

```bash
uv pip install -r workers/browser_use_scout/requirements.txt
uvx browser-use install
```

### Adminer

The local Compose stack includes Adminer for database inspection.

- URL: `http://localhost:8082`
- System: `PostgreSQL`
- Server: `postgres` from inside the Compose network, or `host.docker.internal` / `localhost` from an external client
- Username: `lab`
- Password: `lab`
- Database: `autolab`

## Docs

- [Product spec](./automated-research-lab-spec.md)
- [Implementation plan](./automated-research-lab-implementation-plan.md)
- [Technical design](./automated-research-lab-technical-design.md)
- [Engineer v2 operator runbook](./docs/operators/engineer-v2-runbook.md)
- Historical design docs, QA reports, and per-build handoffs live under [docs/archive/](docs/archive/).

## Engineer v2 / Critic

Engineer v2 is the default approved-proposal authoring path. It uses OpenCode to author code in a per-experiment workspace under `AUTOLAB_RESEARCH_ROOT`, exposes session-scoped MCP tools, asks the Critic to review ready snapshots, and launches reviewed workspaces through the existing compute-provider registry. Disable with `ENGINEER_SESSIONS_ENABLED=false` for legacy v1 fallback.

See [docs/operators/engineer-v2-runbook.md](./docs/operators/engineer-v2-runbook.md) for enablement, debugging, smoke tests, and workspace-retention policy. The full design lives in [engineer-critic-harness-design.md](./engineer-critic-harness-design.md).

## Current API

- `GET /healthz`
- `GET /readyz`
- `GET /api/v1/research-items`
- `GET /api/v1/discovery/batches/{id}`
- `GET /api/v1/discovery/tasks`
- `GET /api/v1/discovery/tasks/{id}`
- `GET /api/v1/scout/findings`
- `GET /api/v1/scout/evidence`
- `GET /api/v1/threads`
- `GET /api/v1/proposals`
- `GET /api/v1/proposals/{id}/manifest`
- `GET /api/v1/reports`
- `GET /api/v1/proposal-reviews`
- `GET /api/v1/council/escalations`
- `GET /api/v1/council/votes`
- `GET /api/v1/strategic-council/sessions`
- `GET /api/v1/strategic-council/sessions/{id}`
- `GET /api/v1/strategic-council/votes`
- `GET /api/v1/allocations/threads`
- `GET /api/v1/allocations/policy`
- `GET /api/v1/taste/backtests`
- `GET /api/v1/taste/backtests/{id}`
- `GET /api/v1/taste/metrics`
- `GET /api/v1/taste/convergence`
- `GET /api/v1/taste/internal-consistency`
- `GET /api/v1/jobs`
- `GET /api/v1/jobs/{id}`
- `GET /api/v1/experiments`
- `GET /api/v1/experiments/{id}`
- `GET /api/v1/experiments/{id}/engineer-session`
- `GET /api/v1/engineer-sessions`
- `GET /api/v1/engineer-sessions/{sessionId}`
- `GET /api/v1/engineer-sessions/{sessionId}/iterations`
- `GET /api/v1/engineer-iterations/{iterationId}/critic-reviews`
- `GET /api/v1/engineer-iterations/{iterationId}/tool-calls`
- `GET /api/v1/discovery`
- `GET /api/v1/memory/search`
- `GET /api/v1/manifests/{id}`
- `GET /api/v1/manifests/current`
- `GET /api/v1/threads/{id}/manifest`
- `POST /api/v1/experiments/{id}/cancel`
- `POST /api/v1/experiments/{id}/pause`
- `POST /api/v1/admin/ingest/arxiv`
- `POST /api/v1/admin/discovery/sync`
- `POST /api/v1/admin/scout/run`
- `POST /api/v1/admin/architect/run`
- `POST /api/v1/admin/review/run`
- `POST /api/v1/admin/council/run`
- `POST /api/v1/admin/council/escalations/{id}/resolve`
- `POST /api/v1/admin/strategic-council/run`
- `POST /api/v1/admin/strategic-council/sessions/{id}/resolve`
- `POST /api/v1/admin/allocations/policy`
- `POST /api/v1/admin/engineer/dispatch`
- `POST /api/v1/admin/engineer/sync`
- `POST /api/v1/admin/chronicler/run`
- `POST /api/v1/admin/taste/backtest`
- `POST /api/v1/admin/taste/convergence/run`
- `POST /api/v1/admin/taste/internal-consistency/run`
- `POST /api/v1/admin/manifests/rebuild`
- `POST /api/v1/admin/memory/embed`
- `POST /api/v1/admin/proposals/{id}/approve`
- `POST /api/v1/admin/research-items/{id}/hydrate-full-text`
- `GET  /api/v1/admin/live-stats` — broker observability (requires `X-Operator-Token`)
- `POST /api/v1/client-errors` — frontend ErrorBoundary telemetry sink (no token)

All `/api/v1/admin/*` routes and the `experiments/{id}/{cancel,pause,rerun}` routes require `X-Operator-Token`; non-admin reads remain open. Error responses use the envelope `{code, message, error, details?}` — see [internal/api/errors.go](internal/api/errors.go) for the list of codes.

The list endpoints are wired to Postgres. Use `POST /api/v1/admin/ingest/arxiv` to populate the research inbox from arXiv, then `POST /api/v1/admin/research-items/{id}/hydrate-full-text` to fetch and extract a paper PDF for a promising item. That hydration path now stores both:

- a raw `source_pdf` artifact on local disk
- a readable `full_text` source document in Postgres

Local artifacts are written under `ARTIFACTS_DIR`, which defaults to `.data/artifacts`.

Scout discovery is now split conceptually:

- `POST /api/v1/admin/discovery/sync` now plans a durable Scout mesh batch instead of doing a one-shot source sync
- each batch creates bounded `source_scan` tasks per enabled `source + topic_shard`
- source scans persist canonical items and `research_item_observations`, then write raw `scout_evidence`
- strong paper, repo, and model evidence can trigger one-hop `corroborate` tasks, and strong paper evidence can still trigger `hydrate_paper`
- `merge_candidate` is the only task kind that writes the public merged read model:
  - `scout_findings` with `scout_key = merged__all`
  - `taste_scores`
- strong merged directions now create planner-built multi-source follow-up agendas keyed by `direction_key`
- durable direction watches are exposed at `GET /api/v1/discovery/directions`
- direction watch detail, recent tasks, and queued/succeeded task summaries are exposed at `GET /api/v1/discovery/directions/{direction_key}`
- hybrid discovery plans with baseline, generated, and selected candidates are exposed at `GET /api/v1/discovery/directions/{direction_key}/plans` and `GET /api/v1/discovery/plans/{id}`
- operators can manually set direction watch policy at `POST /api/v1/admin/discovery/directions/{direction_key}/status`
- provider-backed discovery planning now persists `llm_runs`, generated query candidates, and task linkage for strong revisit directions
- optional early-signal discovery surfaces now include `releasefeeds` for official lab/framework feeds and `socialnews` for bounded shadow-mode community/news search
- `POST /api/v1/admin/scout/run` is now a merge-only rerun over already persisted canonical items
- `GET /api/v1/discovery/batches/{id}`, `GET /api/v1/discovery/tasks`, and `GET /api/v1/scout/evidence` expose the batch/task/evidence layer
- `GET /api/v1/scout/findings` still shows the downstream merged recommendations that Architect reads
- merged Scout direction decisions also publish into `GET /api/v1/discovery`
- `POST /api/v1/admin/architect/run` converts `scout_recommendation='propose'` items into draft proposals and seed threads
- `POST /api/v1/admin/review/run` performs the first review panel and either resolves the proposal directly or escalates it to Council
- `POST /api/v1/admin/council/run` resolves `council_required` proposals with a three-seat Council panel
- `POST /api/v1/admin/council/escalations/{id}/resolve` clears `human_gate_required` escalations with a human `approve`, `revise`, or `reject` decision
- `GET /api/v1/council/escalations` and `GET /api/v1/council/votes` expose the escalation queue, round metadata, and member votes; both now support `proposal_id` and `status` filters
- `POST /api/v1/admin/proposals/{id}/approve` performs the first manual approval step and marks a proposal `approved`
- `POST /api/v1/admin/engineer/dispatch` now creates the experiment row first, materializes a per-run workspace under `WORKSPACES_DIR`, stores a `workspace_manifest` artifact, and auto-routes the run to `local_python` or `modal`
- `POST /api/v1/admin/engineer/sync` syncs active runs into metrics, run-summary/stdout/stderr/eval-log artifacts, patch bundles, and discovery entries
- `POST /api/v1/admin/chronicler/run` converts succeeded experiments into published reports and report artifacts
- `POST /api/v1/admin/manifests/rebuild` rebuilds a `global`, `thread`, or `proposal` manifest on demand
- `GET /api/v1/threads/{id}/manifest`, `GET /api/v1/proposals/{id}/manifest`, and `GET /api/v1/manifests/{id}` expose the latest working-memory manifests and their structured payloads
- `GET /api/v1/discovery` shows the discovery board stream, including Engineer results
- `POST /api/v1/admin/memory/embed` chunks and embeds stored paper/report text into `memory_chunks`
- `GET /api/v1/memory/search?q=...` retrieves semantically similar paper chunks plus matching reports

Working-memory manifests are now event-driven:

- Architect, Scout, full-text hydration, Reviewer, Council, human approval, Engineer, and Chronicler all schedule persisted `manifest_refresh` jobs
- manifests exist at `global`, `thread`, and `proposal` scope
- proposal- and thread-scoped planning can assemble context manifest-first, then add a smaller retrieval tail for citations and missing evidence

Taste calibration is now a first-class evaluation surface:

- `POST /api/v1/admin/taste/backtest` runs a paper-first historical backtest over OpenAlex snapshots without inserting those examples into `research_items`
- `POST /api/v1/admin/taste/convergence/run` scans recent high-scored items for later directional convergence
- `POST /api/v1/admin/taste/internal-consistency/run` scores downstream experiment/report outcomes against originating paper taste scores
- `GET /api/v1/taste/backtests`, `GET /api/v1/taste/metrics`, `GET /api/v1/taste/convergence`, and `GET /api/v1/taste/internal-consistency` expose the resulting calibration records
- report publication now schedules an internal-consistency refresh automatically, and background jobs can schedule daily convergence runs

For the longer-term Scout architecture, see [docs/archive/scout-mesh-vision.md](docs/archive/scout-mesh-vision.md).

The planning layer now uses a provider-backed structured-analysis interface:

- Scout uses the configured analysis provider to score papers with canonical URL, PDF artifact, and full-text snippet context
- Architect uses the same provider contract to draft thread/proposal content
- Reviewer uses the provider contract to generate proposal-review judgments
- Council now uses three distinct providers in production:
  - chair: OpenAI
  - contrarian: Anthropic
  - resource governor: Gemini
- Council runs one or two rounds:
  - round 2 is triggered for vetoes, high-risk or high-cost cases, no-majority outcomes, or approve/reject splits
  - unresolved second-round cases move proposals into `human_gate_required`
- production Council fails closed if OpenAI, Anthropic, and Gemini are not all configured distinctly; affected escalations move to `blocked_configuration`
- Council uses provider-backed member votes with persisted `council_votes`, round metadata, and escalation state

Long-running planning endpoints support explicit asynchronous execution:

- `POST /api/v1/admin/scout/run`
- `POST /api/v1/admin/architect/run`
- `POST /api/v1/admin/review/run`

Send `{"async": true}` to receive a job handle immediately, then poll `GET /api/v1/jobs/{id}` for status and result payloads. Omitting `async` runs the request synchronously.

Engineer now uses a two-tier execution model:

- `local_python` for fast workspace execution, smoke tests, and lightweight reproductions
- `modal` for heavier runs when the compute estimate exceeds local thresholds
- `mock` remains available for tests

The workspace contract is fixed per run:

- `.data/workspaces/<experiment-id>/<run-id>/manifest.json`
- `.data/workspaces/<experiment-id>/<run-id>/template/`
- `.data/workspaces/<experiment-id>/<run-id>/.venv/`
- `.data/workspaces/<experiment-id>/<run-id>/inputs/`
- `.data/workspaces/<experiment-id>/<run-id>/outputs/`
- `.data/workspaces/<experiment-id>/<run-id>/logs/`
- `.data/workspaces/<experiment-id>/<run-id>/patches/`

Modal is optional in local development. The provider now uses the official SDK/client flow, which reads `MODAL_TOKEN_ID`, `MODAL_TOKEN_SECRET`, `MODAL_ENVIRONMENT`, or `~/.modal.toml`. If Modal auth is not configured, only runs that route to `local_python` will execute successfully.

Engineer dispatch now also uses a strict run-spec validation layer:

- the agent-facing run spec includes execution mode, base image, command, CPU, memory, GPU, timeout, budget, network policy, secrets, mounts, and expected outputs
- the control plane validates and normalizes that spec before launch
- both the original run spec and the resolved validated run spec are persisted in experiment config / provider metadata
- launch always uses the resolved spec, not the raw requested one
- the shared Modal app remains infrastructure policy; per-run isolation happens at the sandbox level

There is now also a real OpenAI analysis provider behind the same interface. When `DEFAULT_ANALYSIS_PROVIDER=openai` and `OPENAI_API_KEY` is set, Scout/Architect/Reviewer can send structured Responses API requests and attach local `source_pdf` artifacts as Base64 `input_file` parts.

The OpenAI path is now aligned with GPT-5.4 by default:

- default analysis model is `gpt-5.4`
- role-specific defaults:
- Scout reasoning effort `medium`
- Architect reasoning effort `xhigh`
- Reviewer reasoning effort `xhigh`
- role-specific max output token defaults:
- Scout `1500`
- Architect `8000`
- Reviewer `3000`
- default analysis timeout is `10m`
- default HTTP request timeout is `15m`, so long-running GPT-5.4 planning calls are not cut off by the router
- requests use the Responses API with `json_schema` structured outputs
- PDF attachments are sent as `input_file` parts
- `OPENAI_*_REASONING_EFFORT` supports `none`, `low`, `medium`, `high`, or `xhigh` for GPT-5-class models
- `OPENAI_ANALYSIS_REASONING_EFFORT` remains as a legacy default fallback for Architect/Reviewer if per-role values are not set

Every provider-backed Scout, Architect, and Reviewer call now persists trace data in:

- `prompt_versions`
- `llm_runs`
- `proposal_reviews.llm_run_id` for reviewer decisions

### Operator Control Plane APIs

Build 5 now exposes the backend-first operator surface for the future Paper UI:

- `GET /api/v1/control-plane/overview` returns summary cards for inbox, discovery, governance, experiments, cost, manifests, taste, and failures
- `GET /api/v1/jobs` and `GET /api/v1/jobs/{id}` now expose persisted workflow-run details, failure taxonomy, linked discovery and trace refs, and cursor pagination on the list view
- `GET /api/v1/llm-runs`, `GET /api/v1/llm-runs/{id}`, and `GET /api/v1/prompt-versions` expose model traces and prompt lineage
- `GET /api/v1/artifacts`, `GET /api/v1/artifacts/{id}`, and `GET /api/v1/artifacts/{id}/content` expose DB-backed artifacts without leaking raw `file://` paths in JSON responses
- `GET /api/v1/audit-events` lists operator mutation history
- `PUT /api/v1/admin/allocations/threads/{id}/override` and `DELETE /api/v1/admin/allocations/threads/{id}/override` apply and clear manual per-thread allocation overrides on top of strategic allocations
- `POST /api/v1/admin/threads/{id}/replan` schedules an Architect thread-plan run with `human_override`
- `POST /api/v1/experiments/{id}/rerun` launches a child rerun when the experiment has no active run

The backend contract is JSON-only for now. Build 5B, the Paper-designed operator UI, should consume these endpoints directly rather than relying on server-rendered pages.

### Live Smoke Harness

There is now a reproducible live planning smoke harness that exercises the current HTTP surface:

- `healthz`
- `readyz`
- Arxiv ingest
- async Scout, Architect, and Reviewer jobs
- proposal approval
- Engineer dispatch/sync
- Chronicler
- manifest rebuild/current
- control-plane overview, jobs, traces, artifacts, overrides, reruns, and audit feeds when eligible entities exist

Run it with:

```bash
make smoke-live-planning
```

Or with overrides:

```bash
AUTOLAB_BASE_URL=http://localhost:8080 \
SMOKE_ARGS="--planning-limit 3 --ingest-max-results 3 --verbose" \
make smoke-live-planning
```
