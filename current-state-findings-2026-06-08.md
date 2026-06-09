# AutoLab — Current State Findings

**Date:** 2026-06-08
**Branch analyzed:** `main` @ `a1afd1e` (102 commits, single author). Original pass was clean; the follow-up verification saw a dirty worktree with `AGENTS.md`, `CLAUDE.md`, and `README.md` modified and this report untracked.
**Scope:** Whole repo — Go control plane (~71K physical Go LOC across 44 recursive Go packages / 35 top-level `internal/` directories, 246 Go files), React operator frontend (`web/`, ~110 TS/TSX files, 23 operator routes excluding redirects), 38 SQL migrations, CI, infra, and design docs.
**Method:** 15 parallel subsystem deep-reads + a docs-vs-code drift audit + a build/test/vet health run, then synthesized. A follow-up Codex verification used 4 focused subagents plus local build/test checks; corrections from that pass are folded into this document.

This document supersedes older architecture snapshots. Note: the current dirty versions of `CLAUDE.md` and `AGENTS.md` have already been updated for engineer2/critic/opencode/mcpserver/taste/discoverymesh and are much closer to the code than the original audit assumed; see §3.14 for remaining doc drift.

---

## Health snapshot (verified by running it)

| Check | Result | Notes |
|---|---|---|
| `go build ./...` | ✅ Pass | All 42 code packages compile, including engineer2/critic/opencode/mcpserver/taste/discoverymesh |
| `go vet ./...` | ✅ Pass | No diagnostics |
| `go test ./...` | ⚠️ 36/42 packages pass locally | The 6 failing packages (15 tests) fail due to Windows/Python/path assumptions — see §3.12; Linux CI is expected green |
| `gofmt -l .` | ⚠️ Noisy locally | Flags nearly every Go file on this Windows checkout due to CRLF noise; CI checks formatting on its checkout |
| Frontend lint / vitest / `tsc -b` | ⚠️ Not run locally | `web/node_modules` absent; CI runs `npm ci` + eslint + `tsc -b` + vitest on Node 24 |

CI is two GitHub Actions workflows on every PR: `test.yml` (Go vet/gofmt/build/test + `go mod tidy` drift check; web lint/`tsc`/vitest) and `e2e.yml` (full live stack: Postgres service → migrate → seed → real backend binary health-checked on `/healthz` → `vite preview` → Playwright smoke). Backend health is genuinely strong; the local red is host-environment noise, not project defects.

---

# 1. Known / Working Features

The core pipeline is real and substantive: **Discover → Triage → Propose → Review → Govern → Execute → Critique → Report → Remember**, each stage a provider-backed service with persisted LLM audit traces, idempotent stores, and unit tests.

## 1.1 Orchestration, wiring & job queue — *production-ready*

- **Entrypoint.** `cmd/lab/main.go` is a 33-line shell: `config.Load()` → JSON `slog` logger → `app.New(ctx, cfg, logger)` → `application.Run(ctx)`. All composition lives in `internal/app/app.go` (~1360 lines).
- **Composition root.** `app.New` builds the analysis registry (mock always present; openai/anthropic/gemini/deepseek/kimi added only if their API key is set), the compute registry (mock/local_python/modal), every pipeline service, and gates all DB-dependent wiring behind `if db != nil` so partial configs degrade rather than panic.
- **Two execution modes coexist:**
  - A synchronous in-process **DiscoveryLoop** (`internal/automation/discovery.go`) that runs the whole pipeline on a `DISCOVERY_INTERVAL` ticker (default 30m): arXiv sync → discovery-mesh batch/merge (or legacy source-sync + scout) → architect → reviewer → council → engineer dispatch (engineer2 preferred, v1 fallback) → engineer sync → chronicler → memory embed.
  - A DB-persisted **job Manager** (`internal/jobs/manager.go`) with 3 worker goroutines polling the `workflow_runs` table at 1s plus an instant `wakeCh`.
- **Job queue robustness (genuinely strong):** atomic claim via `SELECT … FOR UPDATE SKIP LOCKED LIMIT 1` inside `pgx.BeginFunc` (`internal/research/workflow_runs.go` `ClaimNextWorkflowRun`), `RequeueRunningWorkflowRuns` on startup to recover orphans, requeue-on-shutdown for in-flight cancelled jobs, panic recovery in `executePersisted`, and structured failure classification (`classifyWorkflowFailure` → failure_class/stage/retryable/recommended_action).
- **Graceful shutdown** drains HTTP first, waits on the background `WaitGroup`, then stops the engineer runtime and closes the pool, preserving first-error and giving cancelled jobs a 5s `completionContext` to persist terminal state.
- **Job kinds registered** (19 conditional registrations): `scout`, `discovery_sync`, `web_discovery`, four discovery-mesh task kinds (`scout_source_scan`, `scout_corroborate`, `scout_hydrate`, `scout_merge`), `architect`, `architect_thread_plan`, `strategic_council`, `review`, `council`, `manifest_refresh`, and six `taste_*`.
- **Tested:** `internal/automation/discovery_test.go` (full mock cycle, engineer2-preferred dispatch, dispatch-error propagation, typed-nil guard), `internal/jobs/manager_test.go` (shutdown-requeue logic), `internal/app/app_test.go` (council/strategic assembly, engineer-runtime construction via test seams).

## 1.2 Discovery & triage ingestion — *functional (arXiv production-leaning)*

- **Eight discovery-source adapters** under `internal/discoverysources/`, each implementing `Source.Discover`: `openalex`, `github`, `huggingface`, `semanticscholar`, `paperswithcode`, `releasefeeds`, `websearch`, `socialnews`. arXiv is real but wired separately through `internal/ingest/arxiv`, not as a `discoverysources.Source`.
- **Canonical dedup/identity resolution** (`normalize.go`): the same paper from arXiv + OpenAlex + websearch merges into one `research_item` with multiple per-source observations, keyed `doi:`/`arxiv:`/`url:`/`repo:`/`model:`.
- **Genuinely non-trivial parsing:** OpenAlex inverted-index abstract reconstruction; `internal/fulltext/` geometric PDF line/word reconstruction with hyphenation handling (`reconstructPageText`/`shouldInsertSpace`); a multi-format RSS/Atom/sitemap parser in `releasefeeds`.
- **Scout swarm** (`internal/scout/service.go`): one LLM assessment per source observation (falls back to a keyword heuristic when no analyzer), weight-merged into a single taste score + recommendation (`hydrate`/`propose`/`watch`/`archive`); `hydrate` feeds `fulltext.HydrateResearchItem`.
- **Parallel source/scout work with deterministic re-sort** (WaitGroup + buffered channels). This is not a strict semaphore/worker-pool cap in all paths, but defensive per-task/per-item persistence means many failures increment `Failed` rather than aborting the sync.
- **Tested:** every adapter has a `client_test.go` exercising URL building + response normalization against fixtures/`httptest`; `normalize_test.go`, `scout/service_test.go` (heuristic scoring, repo-no-hydrate rule).

## 1.3 Discovery mesh & manifests — *functional*

- **Discovery mesh** (`internal/discoverymesh/`) is a DAG of crawl tasks (not a graph DB). `PlanBatch` seeds `source_scan` tasks run as `workflow_runs`; each cascades into `merge_candidate`, `corroborate` (re-queries sibling sources for cross-source confirmation), and `hydrate_paper`. High-scoring directions schedule a delayed **revisit** with a hybrid agenda: a deterministic baseline plan augmented by an LLM planner (`agenda_hybrid.go`), gated into auto/shadow/suppressed modes with full audit persistence. Defensive: every LLM-planner failure path falls back to the templated baseline.
- **Manifests** (`internal/manifests/`) are scoped working-memory documents (global/thread/proposal), not the "discovery board." `Rebuild` loads a deterministic bundle from authoritative DB state, calls `AnalysisProvider.ComposeManifest` (falls back to `deterministicSynthesis`), version-bumps only on content change (`jsonEqual`), and writes a markdown artifact + `manifests` row. `AssembleContext` layers proposal→thread→global excerpts under token budgets plus a semantic-search retrieval tail. `PersistedRefresher` debounces rebuilds as deduped `manifest_refresh` jobs.
- **Tested:** `discoverymesh/service_test.go` (546 lines — cascade decisions, agenda selection/suppression) + `corroboration_test.go`; `manifests/service_test.go` (deterministic synthesis, artifact payload).

## 1.4 Proposal generation (Architect) — *functional, near-prod for the generation path*

- `internal/architect/` runs two modes: **seed mode** (per-paper `DraftProposal` → thread + draft proposal) and **thread-plan mode** (`PlanThreadProgram` → objectives, milestones, continue/stop criteria, a backlog, plus proposal *revisions* that supersede prior proposals with proper lineage: `parent_proposal_id`/`supersedes_proposal_id`/`revision_number`).
- **True structured output enforcement:** server-side JSON Schema with `additionalProperties:false`, decoded into typed structs; the schema even emits machine-evaluable `success_criteria_spec` (name/threshold/direction `gte|lte|eq`/unit/baseline) for the downstream critic.
- **Two-layer idempotency:** DB active-proposal lookup in `CreateProposal`, plus a thread-program fingerprint diff (`sameThreadProgramState`) that skips unchanged re-plans.
- **Graceful degradation** to deterministic heuristic templates when no analyzer is configured; full `llm_runs` audit per call.
- **Tested:** `success_criteria_test.go` (normalization/dedup/extraction/persistence), `thread_program_test.go` (fingerprint diff), `service_test.go` (slug stability, GPU-class normalization).

## 1.5 Decision-making: Reviewer / Council / Strategic Council — *functional*

- **Three escalating tiers.** Reviewer (`internal/reviewer/`) runs three fixed profiles (feasibility/novelty/strategic_fit) then a `LitePolicy` decides auto-finalize vs escalate. Council (`internal/council/`) convenes per-seat analyzers, runs round one concurrently, conditionally a round two (on veto / no majority / approve-reject split / high-risk/cost), and flips to `human_gate_required` on deadlock. Strategic Council (`internal/strategic/`) is a separate portfolio-governance loop that scores threads on weighted axes and votes on lifecycle/dispatch actions.
- **Operator overrides done right at the DB layer:** the `effective_thread_allocations` view (migration 000029) `COALESCE`s a manual override over the strategic allocation, so override-wins semantics are enforced uniformly across engineer dispatch, proposals, and threads queries — clearing the override transparently falls back.
- **Robust partial-failure handling:** both council and strategic persist successful seats and re-queue the escalation/session as `pending` with merged retry evidence and a retry-round counter rather than losing work or double-voting.
- **Provider-diversity guard** (`requiredDistinctNonMockProviders`) blocks a "council" that is secretly one model / all-mock with `blocked_configuration`.
- **Confidence normalization** (`internal/confidence/Normalize`): NaN/Inf/≤0 → 0, >1 treated as percentage (÷100), clamp to 1; applied at council/strategic emit boundaries.
- **Tested (strong on pure logic):** `confidence_test.go`, `policy_test.go` (all four escalation reasons), `deliberation_test.go` (second-round triggers, human-gate), `council/service_test.go` (parallel seats, partial-round-failure → pending, retry-evidence merge), `strategic/service_test.go` (weighted scoring, moonshot-minimum allocation, taste-rollup human-gating). Operator override end-to-end in `internal/integration/build5_operator_control_plane_test.go`.

## 1.6 Execution: Engineer v1 (compute) + Engineer v2 (agentic) + Critic — *functional → near-prod*

This is the most active recent area. It was missing from older docs, but the current dirty `CLAUDE.md`/`AGENTS.md` now document the engineer2/critic/opencode/MCP shape.

- **Engineer v2** (`internal/engineer2/`, ~5.5K LOC) is the new agentic stage and the **primary dispatcher for the background discovery loop**. The manual/admin `/api/v1/admin/engineer/dispatch` path still calls the v1 engineer dispatcher. `Dispatcher` ensures an experiment + `engineer_sessions` row, materializes a per-experiment git workspace (optional uv venv, generated `AGENTS.md`, `opencode.json` with a session-scoped MCP bearer token), and starts an OpenCode session via SDK. `Supervisor` runs a single `select` loop multiplexing: OpenCode SDK events (ingested into `llm_runs`/`engineer_tool_calls`), session-scoped MCP signals (`ready_for_review`/`blocked`/`request_architect_revision`), post-run callbacks, and a disk-sampling ticker.
- **Verdict routing.** On `ready_for_review` it commits + tags the workspace (`iter-N-ready`) and calls the Go-native `internal/critic/` (a fresh-context structured LLM call comparing the git diff + outputs against pre-registered success criteria). Verdicts route as: `revise` (resume new iteration with feedback injected), `launch_full` (hand the reviewed git SHA to v1's `LaunchReviewedWorkspace` for real compute), `block`/`escalate_to_architect`/`conclusive` (terminate). After a full run, v1's `enqueuePostRunCritic` re-enters the session for a post-run critique.
- **Budget enforcement** with hard kills mapping to structured `failure_class`: iteration cap, total turns, cost cents, wall-clock, disk hard-quota.
- **OpenCode integration** (`internal/opencode/`) supervises the `opencode serve` subprocess and maps assistant turns → `llm_runs`, tool parts → `engineer_tool_calls` with cost/token rollups (iteration → session → experiment).
- **Session MCP server** (`internal/mcpserver/`) exposes read tools (`search_memory`, `fetch_proposal_context`, `get_prior_experiments`, `get_critic_feedback`) and the three write/signal tools.
- **Engineer v1** (`internal/engineer/`) is *not* legacy — it's the compute-execution backend. It owns the Dispatch (skipped when v2 wired), Sync, Cancel/Pause/Rerun, layered launch fallback (local↔modal promotion/demotion), workspace materialization under `.data/workspaces/{experiment-id}/{run-id}/`, `createPatchBundle` provenance, and the `ErrProviderRunNotFound` → `provider_run_expired` handling.
- **Tested (deep):** `engineer2/supervisor_test.go` (943 lines — verdict routing, signal handling, budget breaches, kill paths), `session_test.go` (535 lines), `critic/service_test.go`, `opencode/ingest_test.go`, `mcpserver/tools_signals_test.go`/`tools_readonly_test.go`; v1↔v2 handoff in `engineer/service_test.go` including the expired-run case. The full closed loop (`engineer2/e2e_test.go`, "Fisher 1936" reproduction, 812 lines) is double-skip-gated behind a live OpenCode binary + integration DB.

## 1.7 Self-evaluation (Taste) — *functional*

- `internal/taste/` (~3K LOC + ~2.4K store) measures *how good the lab's judgment is*. Four offline analyses against historical OpenAlex papers: **backtest** (re-score papers from 2–3 years ago, compare predicted top-decile against a citation/adoption/derivative outcome score; report precision@top-decile, recall, nDCG, calibration error), **comparison** (A/B two scoring versions, pick a winner by composite delta), **convergence** (did the lab call a direction before the field, and with what lag), **internal consistency** (did high-taste items produce successful experiments).
- Rolls outcomes up per thread into `taste_thread_rollups` with an **allocation hint** (recommended priority/budget/tier). `internal/strategic/applyTasteRollup` is the one place taste actually steers the pipeline — folding the hint into allocation and forcing a human gate on tier changes.
- Wired into `app.go` with daily convergence/outcome-backfill tickers; routed under `/api/v1/taste/*` (12 read endpoints) and `/api/v1/admin/taste/*` (5 runners).
- **Tested:** `service_test.go`/`build4_test.go`/`direction_test.go` (9 tests — outcome normalization, allocation-hint gating, rollup bounding, direction-key stability, backtest date-window, convergence filtering).

## 1.8 Reporting (Chronicler) — *functional*

- `internal/chronicler/` turns succeeded experiments into published reports: pulls candidates (`ListChroniclerCandidates`), builds a Markdown + JSON report from the selected run, saves both as checksummed artifacts, inserts a `reports` row, writes a discovery-board "insight." Selection prefers reviewed engineer2 full runs, then latest updated provider runs; it is not metric-best ranking.
- **Strong idempotency** (dual-guard: candidate exclusion + transactional re-select on partial unique index `idx_reports_active_experiment_unique`).
- **Rich engineer2 lineage** threaded into output: `source_run_kind`, `parent_authoring_run_id`, `reviewed_git_sha`, `iteration`, final critic verdict/confidence; the candidate `LATERAL` join deliberately prefers reviewed-workspace runs over plain provider runs.
- **Tested:** `service_test.go` covers `buildReportArtifacts` (legacy provider run + full engineer2 reviewed run).

## 1.9 Research data store — *production-ready*

- `internal/research/` (18.5K LOC, the largest package) is a single `Store` over `*pgxpool.Pool` + optional `*live.Broker`, 39 Go files of typed methods.
- **Discipline:** `ON CONFLICT … DO UPDATE` upserts + active-row lookups make the pipeline safely re-runnable; every multi-statement write is in a `pgx.BeginFunc` tx with cross-table invariants kept consistent; `pgx.ErrNoRows` mapped to sentinels; `rows.Err()` checked after every iteration; real keyset pagination (created_at+id tuple, not OFFSET) clamped to 100.
- **Candidate queries** drive the pipeline (`ListProposalReviewCandidates`, `ListEngineerDispatchCandidates/SyncCandidates`, `ListChroniclerCandidates`) via correlated `LEFT JOIN LATERAL … LIMIT 1` + `NOT EXISTS` guards.
- **Control plane:** `operator_control.go` `GetControlPlaneOverview` (one query of ~28 correlated subselects feeding the dashboard) and `metrics.go` `GetControlPlaneMetrics` (queue depth, LLM token sums over 1h/24h/7d, `PERCENTILE_CONT` latency p50/p95/p99 per provider, experiment cost).
- **Live fan-out:** `publishLiveUpdate` routes entity mutations to broker topics/refs, which is what invalidates the 15s overview cache instantly.
- **Tested:** integration tests against real Postgres via `internal/testdb` (`store_reports_test.go` chronicler ranking, `metrics_integration_test.go`, engineer/MCP contract tests) plus pure-unit status-derivation/normalization tests.

## 1.10 HTTP surface: API / WebSocket / cache / auth — *functional → production-ready*

- Chi router (`internal/httpserver/router.go`) mounts roughly 65 API GET routes and 33 write routes under `/api/v1`, plus `/healthz`, `/readyz`, `/ws`, and an optional MCP handler (`/api/v1/mcp/engineer`). Reads are in a request-timeout group; `/admin/*` writes (and experiment cancel/pause/rerun) sit behind `requireAdminToken` only when `OPERATOR_ADMIN_TOKEN` is configured (see §3.3).
- **Two-path admin auth** (`internal/api/auth_validator.go`): DB-backed `operator_tokens` (sha256-only storage, `op_`-prefixed, raw token returned exactly once, soft-delete revoke) win over a constant-time `OPERATOR_ADMIN_TOKEN` env compare; resolved operator name threaded onto request context for audit attribution.
- **Error envelope** (`internal/api/errors.go`): `{code, message, error, details?}` with a backward-compat duplicate `error` field; codes map to human text in `web/src/lib/format.ts`.
- **WebSocket broker** (`internal/live/broker.go`): 17 topics, 256-deep per-subscriber buffers, never blocks publishers (overflow events are dropped and counted globally + per-subscriber, surfaced via `GET /admin/live-stats`). The WS path is hardened (64 KiB read limit, write deadlines, ping/pong keepalive, subscription topic/ref filtering).
- **Cache** (`internal/cache/ttl.go`): generic `SingleValue[T]` TTL + single-flight coalescing; `StartOverviewCacheInvalidator` bridges 8 broker mutation topics to immediate cache invalidation.
- **Tested:** `handlers_test.go` (24 tests), `handlers_engineer_test.go` (12), `live_test.go`, `broker_test.go`, `ttl_test.go` (TTL hit/refresh, concurrent-miss coalescing, invalidate), `redact_test.go`, `router_test.go` (MCP mount).

## 1.11 Provider integrations — *production-ready (OpenAI + Modal spine)*

- Two interface families: `AnalysisProvider` (8 methods: scout/architect/reviewer/critic/manifest/strategic-council/thread-program/discovery-agenda) and `ComputeProvider` (LaunchRun/GetRun/CancelRun/PauseRun + Capabilities).
- **True structured outputs** on the three first-class vendors from one canonical schema source (`openai_analysis.go`) with per-vendor sanitizers: OpenAI strict `json_schema` (Responses API, per-role reasoning-effort policy, `gpt-5.4`→`gpt-5.4-mini` planner fallback, transport + incomplete retries), Anthropic `output_config.format.json_schema`, Gemini `responseSchema`.
- **Real Modal SDK integration** (`modal.go`, `modal-labs/libmodal/modal-go v0.7.2`): creates sandbox, uploads workspace, venv + pip, `sandbox.Exec`, streams stdout/stderr, polls output bundle, GPU-class mapping, secret resolution. Emits `ErrProviderRunNotFound` when a sandbox id isn't tracked.
- **Real local subprocess runner** (`local_python.go`): venv/pip/`exec.CommandContext`, SIGTERM cancel, timeout→`timed_out`.
- **Uniform audit:** every provider populates `AnalysisCall` (request/response payloads, tokens, latency, request-id) and threads it into errors via `WrapAnalysisCallError` so failures are still traced.
- `mock` is a substantial heuristic stand-in (the default and per-role fallback), not a no-op.
- **Tested:** `openai_analysis_test.go` (9 tests — planner fallback, transport-error-carries-call, incomplete-retry), `local_python_test.go` (real subprocess success/failure/cancel), `mock_*_test.go`.

## 1.12 Operator frontend — *functional*

- Vite + React 19 SPA, **code-defined** TanStack Router tree (`web/src/router.tsx` — *not* file-based as CLAUDE.md implies), TanStack Query, Tailwind 4 glass design system. 23 routes across 18 groups including `dashboard`, `experiments`, `engineer-sessions`, `proposals`, `council`, `taste` (+ deep-dive), `discovery`, `manifests`, `memory`, `admin-tokens`, `audit`, `jobs`, `llm`, `artifacts`.
- **Production-grade live layer** (`lib/live-updates.tsx`, 518 lines): one WebSocket multiplexing per-page topic/ref subscriptions, React Query invalidation on matching events, throttling + 500ms flush batching, hidden-tab queueing, jittered exponential reconnect, polling fallback.
- **Zod-validated fetch boundary** (`fetchApiParsed` throws `contract_violation` on shape mismatch), per-route `ErrorBoundary` posting telemetry to `/api/v1/client-errors`, rate-limited (1/s) client-error reporting.
- **Richest screens:** `experiments/$experimentId.tsx` (cancel/pause/rerun/sync fully wired to admin endpoints with pending/error state), `engineer-sessions/$sessionId.tsx` (iteration timeline, critic verdicts, tool-call inspector, 5s polling while running), `dashboard` (pipeline overview, 8 live topics), `admin-tokens` (one-time raw-token reveal, copy, revoke).
- **Tested:** 27 vitest files — strong infra tests (`live-updates.test.tsx`, schema contract tests) + a smoke test per route (renders on empty payload, doesn't crash on 5xx, one happy-path). One Playwright e2e (`e2e/golden-path.spec.ts`, 7 route-smoke assertions against a seeded backend).

## 1.13 Database & migrations — *production-ready*

- PostgreSQL 17 + pgvector (`pgvector/pgvector:pg17`). 38 sequenced up/down pairs. `000001_initial` lays 21 tables in one shot with durable conventions reused everywhere (UUID PKs, `TIMESTAMPTZ`, JSONB payloads, `TEXT … CHECK (… IN (…))` enums, shared `set_updated_at()` trigger).
- **Feature waves:** council escalations (013/014/017), discovery observations + mesh (016/020), taste calibration (019/028), strategic allocator (021), discovery direction planning (023–025), architect thread programs (026), operator control plane + failure diagnostics (029), operator tokens (030), engineer2/critic/opencode slice (031–033/037), git-based execution (034–036/038).
- **Custom applier** (`scripts/migrate.sh`) is unusually mature: a `schema_migrations` checksum table (editing an applied file hard-fails), `pg_advisory_xact_lock` per migration, baseline reconciliation, and an `audit` mode that `pg_dump`-diffs a clean rebuild against live (`make migrate-audit`).
- Every up has a real down; FKs use deliberate `ON DELETE` semantics (CASCADE/RESTRICT/SET NULL); "one active X" invariants enforced with partial unique indexes.
- **Tested:** `internal/testdb/migrations_test.go` verifies the engineer2 slice (031–038) down-all then up-all, asserting table presence, column counts, and CHECK-constraint contents.

## 1.14 Build, config & CI — *functional*

- All config is env vars parsed once into a ~170-field `Config` (`internal/config/config.go`) with typed validation (range checks, reasoning-effort enum, `MOONSHOT_*`→`KIMI_*` aliasing). `.env.example` (177 lines) is the documented source of truth, though one default differs from code (see §3.16).
- `Makefile` has 25 phony targets (build/test/fmt/lint/ci/tidy, db-up/down, migrate/migrate-audit, seed, setup-dev, web-*, web-e2e, engineer2 smoke).
- CI gates effectively for what they cover: `go mod tidy` drift fails the build, concurrency groups cancel superseded runs, the e2e workflow boots the real compiled backend against real Postgres + seeded fixtures and asserts on rendered UI copy. `mock` providers + `ENABLE_BACKGROUND_JOBS=false` let CI run deterministically with no API keys.
- **Tested:** `config_test.go` (defaults/overrides/rejection, aliasing, engineer-harness config).

---

# 2. Pending New Features & Vision Parity

The ambitious spec (`automated-research-lab-spec.md`) describes a self-improving, self-governing autonomous research org. The **core internal loop is genuinely real and well-tested**; the gaps are in the "self-improving" and "scale-out" pillars. The internal `docs/archive/spec-feature-parity-audit.md` (dated 2026-03-29) self-estimates ~74–78% of final vision — roughly fair for loop mechanics, optimistic given the items below.

## 2.1 Self-improvement loop — *not implemented (0%)*

A spec headline pillar. Only the *primitives* exist (`prompt_versions`, `llm_runs` for version/run tracking). There is **no benchmark suite, no staging environment, no rollout gate, and no rollback flow** — confirmed by the absence of any such code and corroborated by `spec-feature-parity-audit.md:61`. The lab cannot yet measure-and-promote its own prompt/model changes.

## 2.2 Multi-vendor compute mesh — *single-vendor only*

The spec's infra layer (`automated-research-lab-spec.md:85–88`) names Modal / **Prime Intellect** / **Together AI** / HuggingFace Spaces. Reality: only `modal`, `local_python`, and `mock` compute providers exist. Grep for `PrimeIntellect|together_ai` returns nothing — those integrations have no code.

## 2.3 Taste calibration loop — *measures but does not auto-act*

The taste subsystem computes weight/threshold *suggestions* (`suggestWeightAdjustments`/`suggestThresholdChanges`) and emits them in the report, but **nothing automatically creates a new `taste_score_version`** from them. The calibration loop still requires a human to act on the suggestion. A/B comparison picks a winner version, but promotion is manual.

## 2.4 Long-lived Architect research-program ownership — *partial*

Thread-plan mode (programs, backlogs, milestones, continue/stop criteria, proposal revisions) is implemented and substantive — a real step beyond per-paper proposing. Still missing vs the spec's vision: autonomous ablation loops and the Architect *owning* a research program across many revisions with its own escalation/revision automation. `escalate_to_architect` from engineer2 currently routes to a human gate rather than an automated architect-revision loop.

## 2.5 Critic provider coverage — *partial (3 of 6)*

`ReviewCritique` is implemented only for `openai`, `anthropic`, and `mock`. `deepseek`, `gemini`, and `kimi` return "not yet implemented," so `CRITIC_PROVIDER` is narrower than the analysis-provider list implies. DeepSeek/Kimi also only get true structured output on OpenAI-native inherited methods; their one override (`ReviewStrategicCouncil`) downgrades to free-text chat + fragile JSON scraping.

## 2.6 Semantic memory — *plumbing real, model unimplemented*

pgvector storage, 1536-dim column, ivfflat cosine index, chunking, and the `Embedder`/`Searcher` interfaces are all real and correctly wired — but the embedder itself is a placeholder (see §3.1). The intent (1536 dims matches OpenAI `text-embedding-3-small`) is clearly to swap in a real embedder; that work is pending.

## 2.7 Operator governance UI — *partially wired*

The Proposal Review screen's write actions are not yet connected (see §3.2). Execution/experiment control, admin-token management, and most read surfaces are complete; the proposal approve/reject/request-revision loop is the notable unfinished operator flow.

## 2.8 Engineer agent isolation — *best-effort, hardening pending*

By design (per the harness runbook), there is no container/VM boundary around the OpenCode agent, `opencode.json` is generated with `DenyNetworkTools: false`, and the spec's §13 network allowlist is not enforced in code. Mid-session human-feedback injection is also unimplemented (the runbook says cancel + re-dispatch). These are acknowledged deferrals for trusted internal use, pending before untrusted execution. (The §3.8 hardening pass closed the session-token validation and per-iteration budget-enforcement gaps; the container/network deferrals above are what remain.)

## 2.9 Deploy / release story — *absent*

There is **no application Dockerfile and no deploy/release workflow** — `docker-compose.yml` covers only Postgres + Adminer for local dev. There is no reproducible production artifact or CD path yet.

---

# 3. Known Issues & Bugs

Ordered roughly by impact. File references are from the read passes; line numbers are approximate where noted.

## 3.1 Semantic memory is a stub masquerading as real — *addressed in current hardening pass*

`internal/memory/service.go` `embedText` is **not a learned embedding** — it is a deterministic FNV-hash bag-of-tokens projected into 1536 dims with sign bits and L2-normalized. "Semantic search" is therefore hashed token-overlap: two paraphrases with no shared tokens score ~0. There is no LLM/embedding-API call anywhere in the embed path. This is invisible to operators (the UI is labeled "Deep Memory" semantic search). Swapping in a real embedder will require a full re-embed of all chunks (no dimension/version guard on stored vectors), and `embeddingDimensions` in Go is not a shared source of truth with the DB's hardcoded `vector(1536)`.

Status: addressed in this worktree. The production memory embed/search path now uses an explicit embedding provider contract instead of the local FNV hash function. The default configured provider is `gemini` with model `gemini-embeddings-2`, 1536 output dimensions, and version `text-chunk-v1`; the old hash vectorizer exists only as an explicitly configured `mock` provider for tests/dev. If `MEMORY_EMBEDDING_PROVIDER=gemini` is selected without `GEMINI_API_KEY`, memory embed/search is disabled rather than silently falling back to fake embeddings.

Migration `000039_memory_embedding_versioning` adds provider/model/dimension/version/source-checksum metadata to `memory_chunks`. Candidate selection now requeues a source document whenever the current embedding identity or source checksum is missing/mismatched, and search filters to chunks matching the active provider/model/dimension/version plus current source-document checksum. This prevents legacy hash vectors and Gemini vectors from being ranked together.

Verification for this pass:
- `go test ./internal/providers -run TestGeminiEmbeddingProvider -count=1 -v`
- `go test ./internal/embeddings ./internal/memory ./internal/research ./internal/config ./internal/app ./internal/api ./internal/manifests ./internal/mcpserver ./internal/automation -count=1`
- `npx vitest run src/routes/memory src/lib/schemas/memory.ts`
- `AUTOLAB_RUN_DB_INTEGRATION=1 AUTOLAB_TEST_ADMIN_DATABASE_URL=postgres://lab:lab@localhost:5432/postgres?sslmode=disable go test ./internal/research -run TestMemoryEmbeddingIdentityRequeueAndSearchFilter -count=1 -v`
- `AUTOLAB_RUN_DB_INTEGRATION=1 AUTOLAB_TEST_ADMIN_DATABASE_URL=postgres://lab:lab@localhost:5432/postgres?sslmode=disable go test ./internal/research ./internal/testdb -count=1`
- `go test ./... -run TestDoesNotExist`
- `go test ./internal/httpserver -count=1`
- `go build ./...`

Known unrelated verification noise: a full `go test ./internal/providers` still fails in pre-existing Windows/environment-sensitive tests for local file URI parsing and missing `python` for the local Python compute provider. The new Gemini embedding provider tests pass directly.

## 3.2 Proposal Review UI is non-functional governance theater — *addressed in current hardening pass*

Original finding in `web/src/routes/proposals/index.tsx`:
- The **Approve / Reject / Request Revision buttons had no `onClick` handlers** — they were decorative. The governance action loop was not wired in the UI.
- The displayed "Council Review" **scores were fabricated client-side** (`buildReviewCards`: base 72/61/45 plus ad-hoc ±adjustments and `clamp`ed confidence) along with invented summary prose, instead of rendering actual backend reviewer/council output. Operators saw invented numbers presented as council decisions.

Status: addressed in this worktree with a conservative backend-contract-only fix. The proposal page now renders "Reviewer Signals" from real `/api/v1/proposal-reviews` records only: axis, recommendation, reviewer role, provider/model, and timestamp. It no longer fabricates scores, confidence percentages, or summary prose. `Approve` now posts to `POST /api/v1/admin/proposals/{id}/approve`. `Reject` and `Request Revision` now post to `POST /api/v1/admin/council/escalations/{id}/resolve` when an active council escalation exists; without an active escalation, those two controls are disabled rather than inventing direct proposal rejection/revision behavior. Live smoke also surfaced and fixed a proposal-detail schema mismatch where backend experiment refs use Go field names (`ID`, `Name`, `Status`) rather than lowercase JSON tags.

Remaining product decision before expanding this further: whether non-escalated proposals should get direct reject/request-revision endpoints and whether request-revision should require/persist an operator note.

Verification for this pass:
- `npm test -- proposals.test.tsx`
- `npx tsc -b --pretty false`
- `npm run lint` (passes with 22 pre-existing warnings outside the changed proposal files)
- `npm test`
- `npm run build`
- Browser smoke on a migrated/seeded temporary Postgres database (`autolab_codex_ui_smoke`) with backend `:18080` and Vite `:5174`: proposal detail loaded, real reviewer signals rendered, no fabricated confidence text, Approve action changed the seeded proposal to `Approved`, and browser console had no errors. The temporary database was dropped afterward.

## 3.3 Admin gate is open-by-default — *addressed in current hardening pass*

Original finding: `requireAdminToken` middleware was only installed when `adminToken != ""`. If `OPERATOR_ADMIN_TOKEN` was unset, **every `/admin/*` write and the experiment cancel/pause/rerun routes were unauthenticated.** The diagnostic endpoints `GET /admin/live-stats` and `GET /admin/metrics` also sat *outside* the token group regardless of config, exposing subscriber/buffer internals and cost/token/latency data with no auth.

Status: addressed in this worktree. The router now always installs `requireAdminToken` for `/api/v1/admin/*` routes and experiment cancel/pause/rerun routes. The token validator still resolves DB-backed `operator_tokens` first and the `OPERATOR_ADMIN_TOKEN` env fallback second, but when neither path is configured the middleware fails closed with `503 admin_token_not_configured`. `GET /admin/live-stats` and `GET /admin/metrics` now live inside the same token-protected admin group.

Related operator-API sharp edge also addressed: CORS now allows `X-Operator-Token`, matching the header the frontend sends on admin requests.

Verification for this pass:
- `go test ./internal/httpserver`
- `go test ./internal/api`
- `go test ./internal/research`
- `go test ./internal/api -run TestValidateOperatorTokenEnvFallback`

## 3.4 No rate limiting or retry/backoff in any discovery adapter — *addressed in current hardening pass*

Confirmed zero `Limiter`/`backoff`/`429`/`Retry-After` handling across the eight discovery-source clients plus the separate arXiv ingest client. arXiv (which requests a ~3s delay), GitHub search (30 req/min unauthenticated), and OpenAlex/S2 (which return 429) can fail individual tasks on throttle; any non-200 generally returns `unexpected status code: N`. Nuance: `discoverysources.Service` records many per-task failures and keeps going, and the higher discovery loop logs source-sync errors and continues in some paths, so throttling is not always a whole-cycle abort.

Status: addressed for all direct HTTP discovery/ingest clients. Added `internal/resilienthttp`, a shared bounded retry/rate-limit wrapper with exponential backoff, jitter, retryable transport errors, retryable HTTP statuses (`408`, `425`, `429`, `500`, `502`, `503`, `504`), `Retry-After` support, body drain/close before retry, and context-aware sleeps. Wired it into OpenAlex, GitHub, Hugging Face, Semantic Scholar, PapersWithCode/HF daily papers, ReleaseFeeds, and the arXiv ingest client. Source-specific minimum request spacing is now configured at client construction (`3s` arXiv, `2s` GitHub, `1s` Semantic Scholar, smaller spacing for lower-risk sources). Browser-use `websearch`/`socialnews` adapters are still worker-process based rather than direct HTTP adapters; they keep their existing timeout/error behavior so missing Python or worker configuration does not get retried as if it were an upstream throttle.

Verification for this pass:
- `go test ./internal/resilienthttp ./internal/discoverysources ./internal/discoverysources/github ./internal/discoverysources/huggingface ./internal/discoverysources/openalex ./internal/discoverysources/paperswithcode ./internal/discoverysources/releasefeeds ./internal/discoverysources/semanticscholar ./internal/ingest/arxiv -count=1`

Known unrelated verification noise: `go test ./internal/discoverysources/...` still fails on this Windows host in `socialnews` and `websearch` because the Python worker executable is unavailable. The direct HTTP adapters touched by this pass pass explicitly.

## 3.5 Confidence scale conflation — *addressed in current hardening pass*

`confidence.Normalize` produces 0..1, but the reviewer→council `LitePolicy` (`internal/council/policy.go`) compares confidence against a **0..100 threshold (60)** and only accepts reviewer confidence "if `0 <= Confidence <= 100`." Reviewer evidence confidence comes from un-normalized 0..100 taste scores, so the lite policy implicitly runs on a 0..100 scale while council votes are normalized to 0..1. If a normalized 0..1 confidence ever reaches the lite policy it always reads as "low confidence" (< 60) and over-escalates. The two scales coexist without a single source of truth.

Status: addressed in this worktree. `LitePolicy` now normalizes proposal and reviewer confidence through `confidence.Normalize` at the policy boundary, and `DefaultLitePolicy` uses the canonical `0.6` threshold. Legacy 0..100 confidence values from taste/reviewer evidence still work because they normalize to 0..1 before comparison, while future 0..1 values no longer over-escalate.

Verification for this pass:
- `go test ./internal/confidence ./internal/council ./internal/reviewer -count=1`

## 3.6 Modal run state is in-memory only — *medium*

`sdkModalClient.runs` is an in-memory map. A control-plane restart loses all tracked sandboxes, so every in-flight run resolves to `ErrProviderRunNotFound` → forced rerun. There is no reconnection to existing Modal sandboxes by id. (The sentinel handling downstream is correct — `provider_run_expired`/`retryable=true` — but the data loss is avoidable.) Workspace upload also walks files one-by-one over the SDK (slow/fragile for large workspaces), and cost is a crude `budgetCents/2` estimate, not actual Modal billing.

Status: addressed in this worktree. `experiment_runs` now carries typed provider observation fields (`provider_observed_state`, observation time, exit code, reconcile attempts, last error) plus cost provenance (`cost_source`, `cost_observed_at`). The Modal provider is wired to the research store, uses deterministic sandbox names/tags for run attribution, recovers existing sandboxes by id/name instead of treating every restart as expiration, and only returns `ErrProviderRunNotFound` for true Modal not-found cases. Workspace upload now sends a tar bundle that excludes transient workspace directories, and Modal cost is labeled as `modal_resource_estimate` rather than pretending to be exact billing.

Verification for this pass:
- `go test ./internal/providers -run 'TestModal|TestCreateWorkspaceBundle|TestShellRunScript|TestEstimateModal' -count=1`
- `go test ./internal/engineer -run 'TestSync|TestCancelMarksExpiredProviderRunRecoverable' -count=1`
- `go test ./internal/api -run TestGetExperiment -count=1`
- `AUTOLAB_RUN_DB_INTEGRATION=1 AUTOLAB_TEST_ADMIN_DATABASE_URL=postgres://lab:lab@localhost:5432/postgres?sslmode=disable go test ./internal/research ./internal/testdb -run 'TestProviderRunStatePersistenceAndSyncCandidates|TestModalRunReconciliationMigrationReverseAndReapply' -count=1 -v`
- `go test ./... -run TestDoesNotExist`
- `go build ./...`
- `cd web && npx tsc -b --pretty false`
- `npx vitest run src/lib/schemas/experiments.ts src/routes/experiments`
- `cd web && npm run build`
- `cd web && npm run lint` (passes with the repo's existing 22 React hook warnings)
- `git diff --check` (no whitespace errors; only CRLF conversion warnings on Windows)

## 3.7 Reports are fully templated and success-only — *medium*

`internal/chronicler/buildReportArtifacts` does **no LLM synthesis** — summary, conclusions, "open questions," and "next steps" are deterministic string formatting, and the latter two are the *same two hardcoded sentences for every report* regardless of content. The candidate filter is `e.status='succeeded'` and the summary hardcodes "completed successfully," so **failed or inconclusive experiments never produce a report** (a real loss of signal for a research lab). Reports are always created `status="published"` directly — the `draft`/`superseded` lifecycle states exist in schema but are never used; there is no human review gate before publish.

Status: addressed in this worktree. Chronicler now uses an optional provider-backed report synthesis contract (`ReportComposer`) implemented by OpenAI-compatible, Anthropic, Gemini, and mock analysis providers. The default app wiring passes the configured analysis provider into Chronicler, persists Chronicler LLM traces, and falls back to deterministic draft synthesis if provider synthesis fails. Candidate selection now includes terminal non-success provider runs (`failed`, `timed_out`, `cancelled`) while still excluding Engineer2 authoring-only runs. Generated reports are created as `draft` instead of auto-published; `POST /api/v1/admin/reports/{id}/publish` publishes a reviewed report, records an audit event, emits live updates, inserts the chronicler discovery entry, and schedules the existing manifest/taste/strategic/architect follow-ups. Manifest/thread-program/memory report lookups now consume published reports only, so drafts do not contaminate working memory. The operator entities UI shows draft and published report counts and exposes a draft-only Publish action.

Verification for this pass:
- `go test ./internal/providers -run 'TestMockAnalysisProviderComposeReportFailedRun|TestDoesNotExist' -count=1`
- `go test ./internal/chronicler ./internal/research ./internal/api ./internal/app ./internal/automation -count=1`
- `go test ./... -run TestDoesNotExist`
- `go build ./...`
- `cd web && npx tsc -b --pretty false`
- `cd web && npx vitest run src/routes/entities src/routes/dashboard src/lib/schemas/entities.ts`
- `cd web && npm run build`
- `cd web && npm run lint` (passes with the repo's existing 22 React hook warnings)
- `git diff --check` (no whitespace errors; only CRLF conversion warnings on Windows)

## 3.8 Engineer2 agent auth/isolation weaknesses — *largely addressed in current hardening pass; container isolation remains a deliberate deferral*

Original findings:
- The session MCP **bearer token's random suffix is generated but not persisted/validated** — session-bound tool auth effectively trusts only the `session:<id>:` prefix. This is a real weakness, but bounded: read tools still require an existing engineer session row, and signal delivery requires a live registered session listener.
- No container/VM boundary + `DenyNetworkTools: false` means a confused agent retains full host blast radius (§2.8).
- Per-turn token cap and per-iteration turn cap from the design are **not supervisor-enforced** — only aggregate caps (iteration count, total turns/cost, wall-clock, disk) are checked; turns-per-iteration lives only in the advisory `AGENTS.md`. Usage/budget rollups happen on OpenCode `session.idle`, so enforcement is not immediate per turn.

Status: token auth and budget enforcement addressed in this worktree.
- Migration `000041_engineer_session_mcp_token` adds `engineer_sessions.mcp_token_sha256`. The engineer2 dispatcher persists `sha256(full token)` right after generating it, and the MCP server now constant-time-compares the full presented bearer token against the stored hash for every read tool and signal (sessions created before the column existed have no hash and keep the legacy session-id-only check). The hash field carries `json:"-"` so it can never leak into MCP tool responses.
- `ENGINEER_TURNS_PER_ITERATION` and `ENGINEER_TOKENS_PER_ITERATION` are now supervisor-enforced: `Budget`/`BudgetState`/`Check` gained `TurnsPerIteration`/`TokensPerIteration` and current-iteration usage (`iteration_turns`/`iteration_tokens` breach reasons), refreshed at the same `session.idle` + disk-tick checkpoints as the aggregate caps. The new reasons map to `engineer_budget_exceeded` in both the engineer2 session metadata and the v1 engineer classifier, guarded by a round-trip contract test. `ENGINEER_TOKENS_PER_TURN` remains advisory: usage rolls up on `session.idle`, so a per-turn check would fire at the same checkpoint the per-iteration token cap already covers.
- Still deferred by design (per the harness runbook, for trusted internal use only): container/VM boundary, `DenyNetworkTools: false`, the spec §13 network allowlist, and mid-session human-feedback injection (cancel + re-dispatch is the documented workaround). These remain prerequisites before untrusted execution.

Verification for this pass:
- `go test ./internal/mcpserver ./internal/engineer2 ./internal/research ./internal/app -count=1`
- DB-gated: `TestDispatcherStartsEngineerSessionWithLiteralMCPToken` now also asserts the stored hash matches the literal token written into `opencode.json` (see §3.13 verification run)

## 3.9 Fail-fast loops with no per-stage isolation — *addressed in current hardening pass*

Original finding — three loops aborted the entire batch on the first error rather than isolating one bad item:
- `DiscoveryLoop.runCycle` (`internal/automation/discovery.go`): any stage error (e.g. one architect LLM failure) aborted the whole cycle and skipped all downstream stages until the next tick.
- `architect.runSeedMode`: any per-candidate error (draft/marshal/ensure-thread/create-proposal) returned immediately, so one bad candidate blocked the rest.
- `chronicler.Run`: every step returned `RunResult{}, err`, so one scheduler failure blocked all subsequent candidates and discarded partial progress.

(The persisted job queue mitigated this for admin-triggered work, but the automatic loops had no such isolation.)

Status: addressed in this worktree.
- `runCycle` now records each failed stage (`failStage` + `errors.Join`) and keeps executing downstream stages; only context cancellation aborts early. The joined error is still returned, so callers and the existing dispatch-error test see failures, and the cycle summary logs a `failed_stages` count. Source/web sync keep their pre-existing log-and-continue severity.
- `architect.runSeedMode` and `chronicler.Run` extract the per-candidate body into `seedCandidate`/`draftCandidateReport`; a candidate failure increments `Failed`, appends to `Errors` on the `RunResult`, logs, and continues. Candidate-list (infrastructure) failures still abort.

Verification for this pass:
- `go test ./internal/automation ./internal/architect ./internal/chronicler ./internal/api -count=1` (includes the new `TestDiscoveryLoopRunCycleContinuesPastFailedStages`, asserting engineer sync / chronicler / memory embedding still run after an engineer2 dispatch failure while the error still surfaces)

## 3.10 Brittle string-matching where sentinels belong — *addressed in current hardening pass*

Original findings:
- `engineer.classifyExperimentFailure` is a prioritized `Contains`/prefix cascade over free-text failure summaries; an upstream wording change silently reclassifies failures into the `execution` default.
- `api.GetArtifactContent` classifies errors via `strings.Contains` on error text rather than sentinel errors.
- `openai_compat_chat.go` extracts JSON via fence-stripping + first-`{`/last-`}` (`extractJSONObjectString`) and sends no `response_format` — structured correctness depends entirely on the model obeying a prose instruction.

Status: addressed in this worktree.
- `internal/storage` now exports `ErrUnsupportedScheme` / `ErrArtifactPathMissing` / `ErrArtifactEscapesRoot`; `api.GetArtifactContent` classifies via `errors.Is` against those plus `fs.ErrNotExist` (the old `"no such file or directory"` substring never matched on Windows, so missing artifacts misclassified as 500s there).
- The engineer2→engineer reason-string contract is now guarded by `TestBudgetTerminationReasonsClassifyStructurally`: every budget/timeout reason the supervisor can produce must classify to a specific `engineer_*` class in **both** the engineer2 session metadata and the v1 engineer classifier — wording drift on either side fails the test instead of silently degrading diagnostics. The prose `Contains` matching for provider-emitted failure summaries (Modal/local_python text) remains, since that text is inherently free-form; it is now bounded to genuinely external strings.
- `runOpenAICompatStructuredChat` (DeepSeek/Kimi) now sends `response_format: {"type": "json_object"}`, making JSON output a server-side guarantee; `extractJSONObjectString` is retained as a defensive fallback.

Verification for this pass:
- `go test ./internal/storage ./internal/api ./internal/engineer ./internal/engineer2 -count=1`

## 3.11 Schema redundancy & operational sharp edges — *partially addressed in current hardening pass; rest are documented deferrals*

Original findings:
- **Overlapping score tables:** `taste_scores` and `scout_evidence` carry very similar novelty/bridging/tractability/impact-style dimensions, while `scout_findings` has a narrower relevance/novelty/urgency/confidence shape. This is accreted redundancy, not a clean model, but the three tables are not identical.
- The `workflow_runs_workflow_kind` and `proposals_status` CHECK constraints are dropped-and-readded wholesale in nearly every migration (016/018/020/026/028/031…). Each down must reconstruct the exact prior enum set by hand; an omitted value silently narrows the constraint. No single source of truth for these enum lists.
- `memory_chunks.embedding` uses ivfflat (not HNSW) with no `lists` tuning and no documented `ANALYZE`/reindex step — recall/perf will degrade as the table grows.
- `effective_experimentStatus` derives experiment status from the latest run at read time *and* writes it back via `syncExperimentStatusToLatestRun`, so the stored `experiments.status` column can diverge from what `GetExperimentDetail` returns (two sources of truth).
- The hand-written SQL + manual scan-ordering (no sqlc) is repetitive and brittle: the report list SELECT appears ~3× and a column added in one place must be matched by a `Scan` arg in lockstep.

Status: two items fixed, three explicitly deferred.
- Migration `000042_memory_hnsw_index` swaps the `memory_chunks.embedding` index from untuned ivfflat to HNSW (cosine); down restores ivfflat.
- `internal/research/enums.go` is now the canonical source for `WorkflowRunKinds` and `ProposalStatuses`; the DB-gated `internal/testdb/constraint_enums_test.go` compares the live `pg_get_constraintdef` literal sets against those lists and fails on any divergence. With §3.13's CI step, a migration that narrows either constraint now fails the PR.
- Deferred (each needs a product/architecture decision, not a mechanical fix): consolidating the three score tables (data-model decision with backfill implications), choosing a single owner for `experiments.status` vs derived status (read- vs write-side contract change), and sqlc adoption (tooling/codegen decision across 18.5K LOC of hand SQL).

Verification for this pass:
- `make migrate` against local Postgres (applies 000041–000042), then the §3.13 DB-gated suite including both constraint guard tests

## 3.12 Windows-host portability gaps — *addressed in current hardening pass (python-dependent tests remain host-env)*

Original findings, surfaced by running the test suite locally on Windows:
- `internal/storage/local.go` constructs storage URIs via `"file://" + targetPath` and resolves them with `url.Parse`. On Windows the drive letter (`C:\…`) makes `url.Parse` fail with "invalid port." The same pattern is exercised by the anthropic/gemini/openai PDF-attachment paths. It works on Linux/Modal but is a genuine portability gap (not just a test-fixture issue).
- `internal/workspace` tests pass hardcoded Unix paths (`/research/autolab`) that `filepath.IsAbs` rejects on Windows; one test creates a symlink (Windows privilege error).
- `local_python`/`socialnews`/`websearch` need a Python interpreter not present on the box.
- Anthropic/Gemini HTTP clients use a bare `http.Client{Timeout}` without the tuned transport (dialer/TLS-handshake timeouts) and retry logic that OpenAI gets via `newProviderHTTPClient` — less robust under flaky networks.

Status: addressed in this worktree.
- New `internal/storage/uri.go` (`FileURIFromPath` / `PathFromFileURI`) renders and parses `file://` URIs without `url.Parse`, handling Windows drive letters and all legacy persisted forms (`file:///data/x`, `file://C:\x`, `file://C:/x`). On Linux the canonical output is byte-identical to the old format, so persisted URIs are unaffected. All producers (`LocalStore.Save`, engineer workspace materializer, engineer2 dispatcher, reviewed-workspace launch) and consumers (`resolveURI`, providers attachment `filePathFromURI`, both `workspacePathFromURI` copies) now go through the helpers.
- `internal/workspace` tests derive absolute roots from `t.TempDir()` and the snapshot test skips (Windows-only) when symlink creation lacks privileges. The `internal/opencode` client tests (one of the original six failing packages, via hardcoded `/tmp/workspace` against the client's `filepath.Abs` normalization) now use `t.TempDir()` + `normalizeDirectory` and pass on Windows.
- Anthropic and Gemini analysis providers now build their HTTP clients via `newProviderHTTPClient` (dialer + TLS-handshake timeouts, keep-alive), matching OpenAI.
- Remaining, by design: `local_python`/`socialnews`/`websearch` tests still require a host Python interpreter — an environment prerequisite, not a code defect. Linux CI installs none of these either; those packages' python-dependent tests are the only remaining Windows-local failures.

Verification for this pass:
- `go test ./internal/storage ./internal/workspace ./internal/engineer ./internal/engineer2 -count=1` (all pass on this Windows host; `internal/workspace` and the storage URI tests failed before this pass)
- `go test ./internal/providers -count=1` (only the three pre-existing `TestLocalPython*` python-missing failures remain; the PDF-attachment URI tests now pass on Windows)

## 3.13 CI coverage gaps — *addressed for the database gap in current hardening pass*

Original findings:
- `make ci` / `test.yml` **never touch a database** — `internal/integration/*` tests are gated behind `AUTOLAB_RUN_DB_INTEGRATION=1` and only run via the manual `make test-db-integration`, so DB-backed store logic is not covered by the main PR unit workflow. The separate `e2e.yml` workflow does run Postgres, migrations, seed, a compiled backend, and Playwright smoke.
- The engineer2/critic/opencode harness has **no CI coverage** — its smoke (`smoke-engineer2.sh`) needs a real `opencode` binary + OpenAI credentials and never runs in Actions.
- The frontend e2e depends on system Chrome (`PLAYWRIGHT_USE_SYSTEM_CHROME=1`) after several CI commits fighting the browser/video setup, indicating the harness is still somewhat fragile.

Status: the database gap is addressed in this worktree. The `test.yml` backend job now runs a `pgvector/pgvector:pg17` service container and an explicit step:
`AUTOLAB_RUN_DB_INTEGRATION=1 AUTOLAB_TEST_ADMIN_DATABASE_URL=postgres://lab:lab@localhost:5432/postgres?sslmode=disable go test ./internal/integration ./internal/research ./internal/testdb ./internal/engineer2 -count=1`
so the DB-backed store/contract/migration/constraint-guard tests run on every PR (the engineer2 OpenCode e2e remains double-gated and skips without an `opencode` binary). Still manual/fragile, unchanged: the opencode live smoke (`make smoke-engineer2`, needs binary + credentials) and the system-Chrome Playwright dependency.

Running the suite immediately paid for itself: it surfaced two integration tests silently broken by earlier hardening passes (never run since) — `TestBuild5OperatorControlPlane` assumed pre-§3.3 open-by-default admin routes (fixed: the test router now configures an env-fallback operator token and sends `X-Operator-Token`), and `TestBuild3ThreadProgramLifecycle` / `TestEngineer2ChroniclerHandoffReportsReviewedFullRun` assumed pre-§3.7 auto-published reports (fixed: assert drafted, then `PublishReport`). A related Windows-only artifact-content 500 (when `filepath.Rel` cannot relate an escaping path across drive roots) now maps to `ErrArtifactEscapesRoot` → 400.

Verification for this pass:
- YAML validated (`yaml.safe_load`); the exact step command run locally against Dockerized Postgres (see verification log at the end of §3.16) — all four packages pass

## 3.14 Documentation drift — *low (partly fixed in the current dirty tree)*

The original pass found `CLAUDE.md`, `AGENTS.md`, and `README.md` materially behind the code. A follow-up verification saw local edits already correcting many of those items:
- Current dirty `CLAUDE.md`/`AGENTS.md` now document `engineer2`, `critic`, `opencode`, `mcpserver`, `taste`, `discoverymesh`, and `strategic`.
- Current dirty docs now say migrations are **000001–000038**, seed repopulates **23** tables, and frontend routing is code-defined in `web/src/router.tsx`.
- The prior `AGENTS.md` bad find/replace (`Codex.ai/code`, `.Codex/launch.json`) is fixed in the dirty worktree.
- The prior README macOS-path and broken `scout-mesh-vision.md` link claims are fixed in the dirty worktree.

Remaining drift (original):
- README still references `.claude/launch.json`, but the repo only has `.claude/settings.local.json`.
- The README/router admin-token mismatch is addressed by the §3.3 hardening pass.
- `docs/archive/spec-feature-parity-audit.md` is internally inconsistent (line 55 says strategic governance is implemented; line 84 says it is still missing) and predates engineer2/critic entirely.

Status: addressed in this worktree. The README `.claude/launch.json` sentence is replaced with the real `docker compose up -d` + `make run`/`make web-dev` flow; `docs/archive/spec-feature-parity-audit.md` carries an explicit archive banner naming its inconsistency and pointing at this document; `CLAUDE.md`/`AGENTS.md` migration ranges updated to 000001–000042 (they had already drifted to "000038" once the §3.1/§3.6 migrations landed).

## 3.15 Branch hygiene — *verified against GitHub; deletion left to the operator*

Original finding: local remote-tracking refs show **43 stale `origin/claude/happy-franklin-*` agent branches** plus `origin/main`. The `codex/*` branches referenced in recent merge commits are not present locally. This was not refreshed from GitHub during verification, so treat it as a local-ref hygiene finding.

Status: re-checked with `git fetch --prune origin` in this pass — nothing was pruned, so the **44 `claude/*` branches are live branches on GitHub**, not stale local refs. Deleting remote branches is an outward-facing destructive action and is deliberately not done by automation; recommended operator cleanup: `git push origin --delete claude/happy-franklin-…` (or GitHub's stale-branch UI) after confirming none hold unmerged work.

## 3.16 Config/default mismatches — *addressed in current hardening pass*

- Code defaults both `DEFAULT_ANALYSIS_PROVIDER` and `DEFAULT_COMPUTE_PROVIDER` to `mock`, while `.env.example` sets `DEFAULT_COMPUTE_PROVIDER=modal`. That is fine as a sample production-ish env, but it is not the runtime default. Status: `.env.example` now carries an explicit comment that the code default is `mock` and the sample opts into Modal.
- CORS/header mismatch from §3.3 is addressed in this worktree by allowing `X-Operator-Token`.

Verification log for the §3.8–§3.16 pass (commands run on this Windows host):
- `go build ./...`, `go vet ./...`
- `go test ./internal/mcpserver ./internal/engineer2 ./internal/engineer ./internal/research ./internal/app ./internal/automation ./internal/architect ./internal/chronicler ./internal/api ./internal/storage ./internal/workspace -count=1`
- `go test ./internal/providers -count=1` (3 pre-existing python-missing `TestLocalPython*` failures only)
- DB-gated (Dockerized Postgres): `AUTOLAB_RUN_DB_INTEGRATION=1 AUTOLAB_TEST_ADMIN_DATABASE_URL=postgres://lab:lab@localhost:5432/postgres?sslmode=disable go test ./internal/integration ./internal/research ./internal/testdb ./internal/engineer2 -count=1`
- `git fetch --prune origin` (no refs pruned)

---

## Appendix: Repository facts

- **Go:** 1.25.5, module `github.com/Hrishnugg/AutoLab`. 246 Go files, ~71K physical Go LOC, 92 test files, 44 recursive Go packages / 35 top-level `internal/` directories.
- **Largest packages:** `research` (18.5K), `providers` (7.7K), `api` (6.2K), `engineer2` (5.5K), `discoverysources` (4.8K), `engineer` (4.5K), `discoverymesh` (3.4K), `taste` (3.0K).
- **Frontend:** ~110 TS/TSX files, 23 operator routes excluding redirect-only routes, 27 vitest files + 1 Playwright e2e.
- **DB:** 42 migrations (000001–000042 after the hardening passes), PostgreSQL 17 + pgvector.
- **Git:** 102 commits, single author. Original snapshot was clean; follow-up verification saw a dirty worktree (`AGENTS.md`, `CLAUDE.md`, `README.md` modified; this report untracked). Open PR/issue counts were not reverified without network.
- **No inline debt markers:** repo-wide grep for `TODO/FIXME/HACK/XXX` returns zero hits in Go/TS source — debt is tracked in design docs, not code comments.
