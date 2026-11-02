# AutoLab Daily Code Review — 2026-11-02

**Generated:** Mon 2026-11-02 13:39 UTC
**Branch audited:** `main` (via `claude/happy-franklin-g4h4mp`), HEAD `a1afd1e`
**Scope:** full-repo audit across backend Go, frontend React, database/migrations, test coverage, docs/ops, feature opportunities.
**Method:** four parallel subagents, each focused on one slice. Findings consolidated below.

---

## Executive summary

The repo is in good overall shape following the engineer v2 landing (slices 1–4c plus failure diagnostics in #14). The merge brought real LLM authoring + compute dispatch into the critical path, and the audit surfaces a predictable cluster of early-maturity risks around that new code: an unverified MCP bearer token, an unbounded in-memory map in the opencode ingest buffer, a Dispatcher.Stop() that can hang on a reservation placeholder, and the engineer-v2 e2e harness being effectively unrun in CI. None of these block today's operation but each would turn into an incident at scale.

The non-engineer surfaces are healthy. Operator-token auth is correctly implemented (sha256 + ConstantTimeCompare), pgx `Rows.Close()` discipline is near-perfect across 80+ queries, broker-driven cache invalidation is working, and the frontend has a clean single-funnel API wrapper with zod boundaries. The two highest-signal frontend findings are a non-functional proposal-approval button cluster and a confidence-scale drift that likely renders every proposal as `Low (0%)`.

**Feature opportunity (detailed in §7):** per-thread and per-provider budget enforcement at dispatch, closing the biggest trust gap unlocked by engineer v2 shipping. Medium effort, ~6–9 person-days.

---

## 1. Critical / high-severity findings (act this week)

| # | Severity | Area | Finding | Location |
|---|----------|------|---------|----------|
| 1 | **High (sec)** | Backend | MCP bearer-token opaque suffix is generated but never validated — anyone who can reach `/api/v1/mcp/engineer` and learn a session ID can impersonate it (writable: `ready_for_review`, `blocked`, `request_architect_revision`). | `internal/mcpserver/session.go:44-48`, `internal/engineer2/dispatcher.go:610-615` |
| 2 | **High (correctness)** | Backend | `Dispatcher.Stop` can hang on a reservation placeholder whose `done` channel is never closed; a Stop() between `reserveExperiment` and `runSupervisedSession` blocks until the outer ctx deadline. | `internal/engineer2/dispatcher.go:316` |
| 3 | **High (correctness)** | Frontend | Proposal Approve / Reject / Request Revision buttons render with no `onClick` / `type="submit"` — the UI advertises an action it cannot perform. | `web/src/routes/proposals/index.tsx:366-374` |
| 4 | **High (correctness)** | Frontend | `risk_assessment.confidence` compared against 70/55 thresholds, but the value is normalized to 0..1 at council/strategic emit — likely every proposal renders `Low (0%)`. | `web/src/routes/proposals/index.tsx:70-74` |
| 5 | **High (resource)** | Backend | `opencode.Ingest.assistantMessages` grows unbounded — entries only flush on matching `session.idle`; abandoned sessions leak forever. | `internal/opencode/ingest.go` (grep `assistantMessages`) |
| 6 | **High (correctness)** | Data | UNIQUE `idx_artifacts_owner_kind_owner_id_artifact_kind` means each engineer-v2 iteration's `git_log` + `git_format_patch` clobbers the previous iteration's. Needs an `iteration` column in the uniqueness tuple. | `migrations/000004_research_item_pdf_artifacts.up.sql`; writer at `internal/engineer/reviewed_launch.go:408-411` |
| 7 | **High (ops)** | CI | `.github/workflows/e2e.yml:46` sets `ENGINEER_SESSIONS_ENABLED: "false"` — the entire engineer-v2 slice has **no** e2e coverage in CI. Combined with #8, the 812-line `internal/engineer2/e2e_test.go` is also gated behind two env flags that CI never sets. | `.github/workflows/e2e.yml:46`, `internal/engineer2/e2e_test.go` |

---

## 2. Medium-severity findings

### Backend
- **HTTP server missing full timeout set** (`ReadTimeout`/`WriteTimeout`/`IdleTimeout`). Only `ReadHeaderTimeout: 5s` is set; `middleware.Timeout` doesn't protect the socket. `internal/app/app.go:670-679`.
- **CORS `AllowedHeaders` omits `X-Operator-Token`**. Non-wildcard preflights will fail. `internal/httpserver/router.go:93-94`.
- **`requireAdminToken` panics on nil handler with non-empty env token**. `internal/httpserver/router.go:38-45`.
- **`materializeWorkspace` has no explicit path-traversal guard**; safe today (server-minted UUIDs) but one bad caller changes that. `internal/engineer/workspace.go:67-87`.
- **`jobs.Manager.executeMemory` uses `context.Background()`** and isn't tracked by the shutdown WaitGroup. `internal/jobs/manager.go:468-500`.
- **`live.Broker.Publish` fires its drop handler inside the write lock**, extending lock hold on slow consumers. `internal/live/broker.go:188-203`.
- **Reviewer `extractConfidence` doesn't call `confidencepkg.Normalize`** — works today only because LitePolicy threshold is 60 (0..100 scale), but inconsistent with critic/council/strategic. `internal/reviewer/service.go:548-556`.
- **`ErrProviderRunNotFound` sentinel is Modal-only** — `local_python` and `mock` providers never emit it, so the engineer sync-loop recovery path can't trigger there.
- **`opencode.Supervisor.Stop` ignores shutdown ctx** during its 5 s SIGTERM→SIGKILL wait.

### Frontend
- **Dashboard overview query bypasses its zod schema** — `fetchApi<{ overview: ControlPlaneOverview }>` while `lib/schemas/overview.ts` already defines a matching schema. Silent backend drift. `web/src/routes/dashboard/index.tsx:54-58`.
- **Artifact preview bypasses the typed wrapper** (direct `fetch(...)`, no `BASE_URL`, no error envelope). `web/src/routes/artifacts/$artifactId.tsx:46-50`.
- **`setFilter` includes a per-render `filters` object as dep** — identity changes every render. `web/src/routes/experiments/index.tsx:32-45` and `routes/jobs/index.tsx:193-210`.
- **`as unknown` casts strip validated schema types** then resume defensive parsing. Defeats the schema. `routes/manifests/$manifestId.tsx:61`, `routes/threads/index.tsx:186-190`, `routes/proposals/index.tsx:240`.
- **Experiment "Sync" button hits an admin route with no token-presence gating** — users without a token get an opaque 401. `web/src/routes/experiments/$experimentId.tsx:356-363`.
- **NavBar dropdown lacks keyboard + ARIA affordances** — no `aria-expanded`/`haspopup`/`controls`, no Escape-to-close. `web/src/components/layout/nav-bar.tsx:79-149`.
- **`ErrorBoundary.reset` invalidates every TanStack Query** with no filter — thundering herd on multi-query routes. `web/src/components/error-boundary.tsx:57`.

### Data
- **000038 down migration silently `DELETE`s all `git_log` / `git_format_patch` rows on rollback** — surprising destructive rollback. `migrations/000038_git_artifact_kinds.down.sql:3-4`.
- **New indexes created inline (no `CONCURRENTLY`)** — harmless today, will lock when `experiment_runs` / `workflow_runs` grow.
- **`audit_events` filtered by `target_kind`/`target_id`/`actor_kind` in operator UI but only `(event_type, created_at)` indexed.** `internal/research/operator_control.go:293-329`.
- **`llm_runs` filtered by `model_provider`/`model_name`/`status` but only `(created_at)` indexed** — fastest-growing table + hottest UI query.
- **Engineer sync seq-scans `experiment_runs`** on every tick: `status IN (…) AND provider_run_id IS NOT NULL ORDER BY updated_at`. `internal/research/store_experiments.go:482-488`.
- **`scripts/seed.sql` doesn't populate engineer-v2 tables** (sessions / iterations / critic_reviews / engineer_tool_calls) added in 000031–000037 — `/engineer-sessions` renders empty in dev.
- **`proposals.success_criteria_json` seeded as `{}`** — partial index `idx_proposals_success_criteria_present` is dead in dev.

### Docs / ops
- **CLAUDE.md:68 says "currently 000001–000029"** — actual count is 38. `AGENTS.md` and `README.md` already updated; only CLAUDE.md trails.
- **CLAUDE.md "Key Directories" omits** `internal/engineer2/`, `internal/critic/`, `internal/opencode/`, `internal/workspace/`, `internal/mcpserver/`.
- **Top-level spec/design/plan trio** still describes pre-v2 Engineer; no mention of Critic / OpenCode. Add a redirect preamble.
- **`operator-qa-report-2026-04-17.md`** lives at repo root while the 2026-04-16 sibling is correctly archived in `docs/archive/`. Misfiled.
- **`.env.example` missing** six `LOCAL_CAPABILITY_*` vars and `TASTE_OUTCOME_BACKFILL_INTERVAL` that the loader reads with defaults.

---

## 3. Low-severity findings & tech debt

- `copyDir` follows symlinks blindly (templates are repo-controlled, so low risk).
- `mustJSON` is misleadingly named — returns `{}` on error, does not panic.
- `Session.ObserveTurn(tokensIn, tokensOut, costCents)` is only called in tests, and its two first params are unused even in the body (`internal/engineer2/session.go:634-642`). Candidate for pruning.
- No `TODO` / `FIXME` / `XXX` / `HACK` markers anywhere in `internal/` or `cmd/`. (Positive — the repo isn't leaving land-mines for future readers.)
- `useEngineerSessionsList` polls every 5 s unconditionally — other hooks in the same file correctly use conditional `refetchInterval`. `web/src/lib/use-engineer-session.ts:25-38`.
- `fetchJobCatalog` fans out up to 20 pages × 200 rows per invalidation for a dashboard tile. Push summary into backend.
- `LiveDuration` opens one `setInterval(1000ms)` per visible running row (`web/src/routes/jobs/index.tsx:66-75`); hoist a single global tick.
- Dashboard fans out 5 experiment-detail + 3 thread-detail calls on first paint — ask backend for a single aggregate.
- Admin-tokens banner has no `role="alert"`/`aria-live`; raw-token stays in state until manual dismiss (no auto-dismiss).
- Only one global `ErrorBoundary` in `root-layout.tsx:14` — a single detail-page crash blanks the viewport.

---

## 4. Test-coverage gaps (ranked)

1. **engineer-v2 e2e not run anywhere** — both `.github/workflows/e2e.yml:46` disables sessions and `internal/engineer2/e2e_test.go` requires `AUTOLAB_RUN_DB_INTEGRATION` + `AUTOLAB_RUN_ENGINEER_E2E`, neither set in CI.
2. **Admin-tokens page has no vitest file at all** — critical operator surface.
3. **Experiment-detail test covers only empty + 5xx** — the cancel/pause/rerun action buttons have no click-path coverage.
4. **Proposals test validates fetch envelope but not action buttons** — a working test would have caught finding #3.
5. **`web/e2e/golden-path.spec.ts` skips every write path.**
6. **`internal/postgres` has 0 tests** (pool bootstrap).
7. **`internal/manifests` and `internal/ingest` each have 1 test for 2 source files**; manifest-index-cleanup from 000027 is uncovered.
8. **`internal/mcpserver` has 3 tests for 6 source files** — `session.go`, `session_helpers.go`, `signal_bus.go` have no direct tests (external surface).

Build-health side-notes:
- `make ci` runs lint + test + web-lint + web-test but no `tsc -b` or `web-build`; a dev running `make ci` locally misses the TS typecheck CI enforces.
- `go test ./...` runs in CI without `-race`.

---

## 5. Security / credential scan

- **No committed secrets.** `.gitignore` is correct; `lab:lab` is the only in-tree credential and is the documented local-dev default.
- **Operator-token auth is correctly implemented**: sha256(raw) stored, `subtle.ConstantTimeCompare` on the env fallback, first-8 prefix for UX, raw returned exactly once at issuance.
- **Frontend token header scoped to `/api/v1/admin/*` plus the three experiment-control endpoints**; `/api/v1/client-errors` and `/control-plane/overview` do not receive it. Telemetry payload posts `window.location.pathname` only (no query-string leakage). Token never appears in `console.*`.
- **Known limitation (acceptable, documented):** `VITE_OPERATOR_TOKEN` is inlined into the client bundle at build time. Any user who can load the SPA can `grep` the token out of the JS. The per-operator DB-backed tokens from migration 000030 don't reduce this surface unless the frontend switches to prompt-for-token / sessionStorage.

---

## 6. Positive highlights

- Operator-token validator uses sha256 + `ConstantTimeCompare` correctly.
- pgx `Rows.Close()` discipline is near-perfect across 80+ queries.
- Jobs shutdown-requeue logic is well-crafted.
- Broker observability counters are solid; per-subscriber drop counters exposed via `/admin/live-stats`.
- Confidence normalization applied at critic / council / strategic emit boundaries (reviewer is the one holdout — see §2).
- All five real analysis providers match the mock's 8-method surface — zero drift.
- `lib/api-client.ts` is a tight single-funnel wrapper with sensible error envelope, DEV-only 401 diagnostics, and admin-token header scoped by endpoint.
- `lib/live-updates.tsx` handles throttling, hidden-tab buffering, exponential-backoff reconnect, visibility & offline listeners, and query-key dedup in one coherent provider with clean teardown.
- `fetchApiParsed` adoption is widespread (`experiments`, `proposals`, `manifests`, `engineer-sessions`, admin-tokens).
- Round-trip reversibility test for 000031–000038 in `internal/testdb/migrations_test.go` — rare and valuable.
- Partial indexes used correctly (`operator_tokens_active`, `idx_experiments_workspace_path`, `idx_experiment_runs_failure_class_updated_at`).
- No `TRUNCATE` in any migration — only in `scripts/seed.sql`.
- Every 2026-era `ADD COLUMN` uses `IF NOT EXISTS … NOT NULL DEFAULT` (PG11+ fast-path, no table rewrite).
- Failure diagnostics (migration 000029) are wired end-to-end to the jobs UI; operator-token auth is correctly DB-primary with env break-glass; broker-driven cache invalidation shortens dashboard staleness from 15 s to ms; the engineer-v2 runbook accurately matches code.

---

## 7. Feature opportunity — Thread & provider budget enforcement

### Motivation

Engineer v2 just landed (slices 1–4c, failure diagnostics, operator-token UI). It is now running real LLM authoring + Modal sandbox compute on the critical path — the exact point in a system's life where "what if it runs away" becomes the dominant trust question. Today:

- `strategic_council_sessions` and `thread_allocations.target_budget_cents` record *targets*, but **no code enforces them at dispatch**.
- Engineer v2 only checks a per-experiment cap.
- A single hot thread with many proposals can burn its allocation across many engineer-v2 dispatches with no circuit breaker; a single misconfigured OpenAI prompt loop could spend the daily budget before an operator sees the dashboard tile.
- The `audit_events` and `llm_runs` ledgers *already contain* the ground-truth cost data — enforcement is a read-plus-reserve layer away.

This is the biggest observable "trust gap" unlocked by shipping engineer v2 to real compute.

### Scope (what shipping looks like)

1. **Ledger-backed per-thread hard cap at dispatch.** On every engineer-v2 session launch and architect proposal generation, consult `SUM(llm_runs.cost_cents) + SUM(experiment_runs.cost_cents) WHERE thread_id = $1 AND created_at > window_start` versus the thread's effective target (allocation + overrides). Block with new failure class `budget_exceeded` if over.
2. **Per-provider rolling 24 h budget** (middleware in `internal/providers/analysis.go` wrapper, keyed on `DEFAULT_ANALYSIS_PROVIDER` + concrete model). Caps configured via `BUDGET_<PROVIDER>_DAILY_CENTS` env vars with sensible defaults.
3. **Dashboard tile + per-thread detail panel** showing spend vs cap vs projected-at-current-rate.
4. **Operator-override path**, reusing existing `thread_allocation_overrides` so a human can approve a one-off overshoot without touching env.
5. **`budget_exceeded` failure class wired through the existing failure-diagnostics UX** (migration 000029 pattern) so the retry flow and "recommended operator action" fields already surface it correctly.

### Implementation sketch

- New service: `internal/budgets/` with a store interface + an enforcer middleware that both the engineer-v2 dispatcher and the architect service call before launching work.
- New migration (`000039_budget_reservations.sql`): `budget_reservations` ledger table so concurrent dispatches don't race the SELECT-sum.
- Hook into `internal/providers/analysis.go` wrapper for the provider ceiling (per-call pre-check, post-call reconcile).
- Operator UI: `web/src/routes/budgets/index.tsx` (list) and tile on dashboard; reuse glass-UI patterns and `fetchApiParsed`.
- Audit: emit `audit_events` on each block and each operator override.
- Tests: `internal/budgets/*_test.go` + a vitest for the new route + at least one e2e that triggers the block.

### Effort estimate

**M, roughly 6–9 person-days** split across backend service (3–4 d), migration + schema (0.5 d), provider middleware (1 d), frontend tile + route (1.5–2 d), tests + runbook (1 d).

### Operator impact

Closes the single biggest "runaway" trust gap in the engineer-v2 landing. Lets the lab run unattended overnight because the operator knows the cap holds. Gives a first-class place to make per-model cost tradeoffs (today they are implicit in the `OPENAI_ANALYSIS_MODEL` env choice).

---

## 8. Suggested follow-up actions this week

Ordered by cost-to-value:

1. **Validate the MCP bearer suffix** (finding #1) — a few lines, closes a real auth hole.
2. **Fix proposal-approval buttons + confidence scale drift** (findings #3, #4) — small UI patch, restores a central operator workflow.
3. **Close the `Dispatcher.Stop` placeholder channel** (finding #2) — one-line fix, prevents shutdown hangs.
4. **Flip `ENGINEER_SESSIONS_ENABLED` to `true` in e2e workflow and unlock the gated engineer2 e2e** (finding #7, test-coverage item 1).
5. **Add indexes on `audit_events(target_kind, target_id, actor_kind)` and `llm_runs(model_provider, model_name, status, created_at)`** (data findings) — single migration, keeps the UI fast as those tables grow.
6. **Patch CLAUDE.md migration count + Key Directories; relocate `operator-qa-report-2026-04-17.md` into `docs/archive/`** (docs findings) — pure housekeeping, five minutes.
7. **Begin the budget-enforcement feature** (§7) if the week has capacity.

---

*Produced by four parallel audit subagents on 2026-11-02. Raw per-area reports preserved in the session scratchpad.*
