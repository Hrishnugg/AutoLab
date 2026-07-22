# Daily Audit Report — 2026-07-22

**Repo:** `github.com/Hrishnugg/AutoLab` @ `a1afd1e` (branch `main`)
**Auditor:** Automated scheduled review (parallel subagents: backend, frontend, migrations, security)
**Test gate:** `go test ./...` PASS · `go vet` PASS · `gofmt -l` clean · `web-test` 91/91 PASS · `web-lint` 22 warnings / 0 errors

---

## Executive Summary

The codebase remains healthy overall — all tests green, no vet or fmt drift, no `TODO`/`FIXME` markers in production code, and recent engineer-v2 and operator-token slices show high quality (careful use of `context`, `crypto/rand`, `subtle.ConstantTimeCompare`, structured logging, and a reverse-then-reapply migration test at `internal/testdb/migrations_test.go`). Frontend adheres to zod-at-boundary conventions in almost all places and route-level ErrorBoundary coverage is in place.

Four concerns rise to **P1**:
- **[SEC]** Admin routes silently fail open when `OPERATOR_ADMIN_TOKEN` is unset (`internal/httpserver/router.go:194-231`). A production deploy that forgets the break-glass env var exposes the entire write surface — including operator-token issuance — to unauthenticated callers.
- **[BE]** Panic race in `internal/mcpserver/signal_bus.go:83-108`: `Release` closes the signal channel outside the lock while `Publish` sends outside the lock. Any MCP tool call racing a session termination can panic the process.
- **[DB]** Two missing indexes on hot join columns — `llm_runs.workflow_run_id` and `experiments.thread_id` — force seq scans on every dashboard tick and manifest rebuild.
- **[FE]** Experiment detail hides the new structured failure diagnostics (`failure_class`, `retryable`, `recommended_operator_action`) that migration 000029 introduced; only the free-form `failure_summary` is rendered. Jobs detail shows them — parity gap.

Recommended immediate action: patch the P1 security regression first, then land the two indexes and the signal-bus fix; the frontend diagnostics surface can go in the same PR as the retry-policy feature suggested below.

---

## Findings by Area

### Security (5 findings)

| Sev | Location | Issue |
|-----|----------|-------|
| P1 | `internal/httpserver/router.go:194-231` | `requireAdminToken` middleware only installed when env token set → admin routes fully open when unset. |
| P2 | `internal/providers/gemini_analysis.go:391,401-412` | API key embedded in URL leaks into `llm_runs.error` on any transport failure. |
| P2 | `internal/api/operator_control.go:235-238` | Artifact content served with attacker-controlled `Content-Type`; no `nosniff`, no `Content-Disposition`. Stored XSS via HTML/SVG artifact. |
| P2 | `internal/api/handlers_admin.go:33-63` | `/client-errors` unauthenticated, unbounded body, logs each request via `slog.Error` → log-flood DoS. |
| P3 | `internal/httpserver/router.go:83-97` | CORS `AllowOriginFunc` ignores scheme; `X-Operator-Token` missing from `AllowedHeaders`. |
| P3 | `internal/httpserver/router.go:180-181` | `/admin/live-stats` + `/admin/metrics` sit outside the admin group and leak pipeline shape / cost totals. |

**Clean:** SQL parameterization (zero string-concat queries found); token single-issuance and sha256 storage in `internal/research/operator_tokens.go`; WebSocket origin allowlist; path-traversal defense in `internal/storage/local.go:68-110`.

### Backend Go (10 findings)

| Sev | Location | Issue |
|-----|----------|-------|
| P1 | `internal/mcpserver/signal_bus.go:83-108` | send-on-closed-channel panic race between `Release` and `Publish`. |
| P2 | `internal/engineer2/dispatcher.go:310-343` | `Stop()` can hang forever on placeholder `done` channel that is never closed on reservation-release. |
| P2 | `internal/providers/modal.go:298-300,458-459,495` | Background goroutines use `context.Background()`; leak on shutdown / lost sandbox. |
| P2 | `internal/providers/modal.go:259` | `BlockNetwork: strings.EqualFold(policy, "restricted")` — network policy fails **open** for empty or typo values. Sandboxes execute LLM-authored code. |
| P2 | `internal/engineer2/dispatcher.go:326-343` | `runSupervisedSession` silently discards its `ctx` argument; violates CLAUDE.md context-propagation convention. |
| P3 | `internal/engineer2/review_builder.go:170-178` | Empty (non-nil) `json.RawMessage` fields cause `json.Marshal` failure and abort the critic review. |
| P3 | `internal/chronicler/service.go:95-171` | One bad candidate aborts the entire chronicler batch. |
| P3 | `internal/providers/openai_analysis.go:481-488` | Transport-retry recursion drops the failed `AnalysisCall` from `llm_runs` audit trail; no backoff. |
| P3 | `internal/cache/ttl.go:53-70` | Panicking loader wedges the cache indefinitely — no `defer` recovery. |
| P3 | `internal/engineer2/supervisor.go:129-146` | Reader goroutines lack an explicit join step; potential leak if `stream.Next()` or `DispatchPendingPrompt` don't honor ctx. |

**Clean:** `internal/critic/service.go` (input validation, confidence normalization, llmtrace-before-DB, no goroutines); Chi router/middleware wiring; HTTP handlers uniformly gate on `requireDB` and route errors through `writeError`.

### Frontend (9 findings)

| Sev | Location | Issue |
|-----|----------|-------|
| P1 | `web/src/routes/experiments/$experimentId.tsx:60-83, 242-278` | New failure-diagnostics fields (`failure_class`, `retryable`, `recommended_operator_action`) never rendered on the Execution Runs panel; only `failure_summary` shows. Jobs detail already shows them. |
| P1 | `web/src/routes/experiments/$experimentId.tsx:99-111` (and all call sites) | `useLiveSubscription` re-registers on every parent render because `topics`/`queryKeys` are fresh literals — sends a fresh `subscribe` WS message on every render. |
| P2 | `web/src/lib/use-engineer-session.ts:36` | Engineer-sessions list polls every 5s unconditionally, even when no session is running. |
| P2 | `web/src/components/layout/nav-bar.tsx:21-73` | `/admin/tokens` route registered but not in `NAV_GROUPS`; only reachable by typing the URL, and header context label falls back to "Pipeline". |
| P2 | `web/src/routes/experiments/index.tsx:55-60`; `$experimentId.tsx:116, 122` | Bypasses `fetchApiParsed` + zod at the fetch boundary despite existing `ExperimentListItemSchema`. |
| P2 | `web/src/routes/admin-tokens/index.tsx:88-118` | One-shot secret reveal has no `role="alert"`/`aria-live`; copy-status transitions silent to screen readers. |
| P3 | `web/src/routes/experiments/$experimentId.tsx:185-193` | `invalidateExperimentData` misses `engineer-sessions` and `critic-reviews` after Pause/Cancel/Rerun/Sync. |
| P3 | `web/src/components/ui/live-badge.tsx:47` | "Updated Xs ago" freezes between live events — computed at render time with no ticking timer. |
| P3 | `web/src/components/panels/engineer-session-panel.tsx:342-376` | Duplicates formatting helpers from `web/src/routes/engineer-sessions/utils.ts`; the panel-local `labelize` doesn't handle `null|undefined`. |

**Lint:** `make web-lint` reports 22 warnings (0 errors), all `react-hooks/exhaustive-deps` on the `X = data?.X || []` inline-fallback pattern across council/entities/experiments/llm/taste routes — worth a hygiene sweep.

### Database / Migrations (7 findings)

| Sev | Location | Issue |
|-----|----------|-------|
| P1 | `migrations/000001_initial.up.sql:128-143` | `llm_runs.workflow_run_id` unindexed; consumed by lateral join in `internal/research/operator_control.go:807-811` on every dashboard tick. |
| P1 | `migrations/000001_initial.up.sql:197-209` | `experiments.thread_id` unindexed; `getLatestExperimentForThread` seq-scans on every manifest rebuild. |
| P2 | `scripts/seed.sql:14-38` | Drift: missing `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `council_escalations`, `council_votes`, `operator_tokens` from the truncate list and from fixtures. Multiple operator screens render empty after seed despite CLAUDE.md's claim. |
| P2 | `migrations/000014_council_votes.up.sql:20`; `000021_strategic_council_allocator.up.sql:67` | `confidence` columns declared `NUMERIC(5,2)` / `NUMERIC(6,3)` with no CHECK — permit `> 1` values silently. `critic_reviews` (000033) uses `NUMERIC(5,4) CHECK (0..1)`; standardize. |
| P3 | `migrations/000012_engineer_workspaces_and_artifacts.up.sql:23` | Self-FK `experiment_runs.parent_run_id` unindexed. |
| P3 | `migrations/000001_initial.up.sql:329-330` | ivfflat index on `memory_chunks` has no explicit `lists` parameter; no post-load ANALYZE. Poor recall / planner ignoring the index at scale. |
| P3 | `migrations/000001_initial.up.sql:357-358` | `audit_events` indexed by `(event_type, created_at DESC)` only — `target_id`-only filter used in `operator_control.go:305-307` seq-scans. |

**Clean:** All 38 up/down pairs present; recent slice (000031–000038) has a reverse+reapply test; pgvector dimension consistent between schema and `internal/memory/service.go`.

---

## Test & Lint Summary

| Check | Result |
|-------|--------|
| `go test ./...` | 41 packages, all PASS (12.5s longest: providers) |
| `go vet ./...` | clean |
| `gofmt -l .` | clean |
| `npx vitest run` (web) | 27 files, 91 tests, all PASS |
| `npm run lint` (web) | 0 errors, 22 warnings (react-hooks/exhaustive-deps) |

No failing tests. No formatting drift. Web lint warnings all cluster on one anti-pattern.

---

## Suggested Major Feature: **Failure-Class-Driven Auto-Retry Policy Engine**

### Why now

Migration 000029 introduced structured failure diagnostics — `failure_class`, `failure_stage`, `retryable`, `recommended_operator_action` — and the pipeline already tags common failures (e.g. `provider_run_expired` on a Modal sandbox GC → `retryable: true`, `recommended_operator_action: "rerun"`). But retry is still an **entirely manual** operator action: they open `/experiments/{id}`, notice the failed run, understand the failure class, and click Rerun. There is no policy layer. Two consequences:

1. **Toil.** Every `provider_run_expired` — a routine, benign failure — currently requires a human click. As the pipeline scales, this becomes the single largest source of operator interruption.
2. **Diagnostic waste.** The structured fields the reviewer added were designed for machines to act on. Today no machine reads them.

Meanwhile, today's audit also surfaced a P1 in the frontend — the Execution Runs panel doesn't even show these fields — which suggests the field team is aware the story is incomplete.

### Proposed shape

Add a small `retry_policies` table and a `retry_policy_service` under `internal/engineer/` (co-located with the existing sync loop, since that's where `ErrProviderRunNotFound` is already translated into `failure_class`).

**Schema (`migrations/000039_retry_policies.up.sql`):**
```sql
CREATE TABLE retry_policies (
  id UUID PRIMARY KEY,
  failure_class TEXT NOT NULL,            -- 'provider_run_expired', 'rate_limited', ...
  workflow_kind TEXT,                     -- optional scope: 'experiment_run', 'chronicler', NULL = all
  action TEXT NOT NULL,                   -- 'rerun', 'requeue', 'escalate', 'ignore'
  max_attempts INT NOT NULL DEFAULT 3,
  backoff_seconds INT NOT NULL DEFAULT 60,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

**Runtime:** In the engineer sync loop, whenever a run transitions to `failed` with a `failure_class`, look up the matching policy. If action is `rerun` and the run's attempt count is below `max_attempts`, enqueue a new run after `backoff_seconds` (exponential). Every retry decision writes an `audit_event` with `event_type = 'retry_policy_applied'` and the resolved policy id, so the operator sees what fired and why. Attempt count lives on `experiment_runs` (already tracked via `parent_run_id`).

**Operator UI:** New `/admin/retry-policies` screen behind the token gate — CRUD for policies, plus a "Recent auto-retries" panel driven by the audit-events feed. Existing failure diagnostic display on the Experiment detail (fix the P1 above at the same time) gets a small badge: "will auto-retry in 45s" driven by the policy match.

**Guardrails:**
- Hard cap on total auto-retries per workflow_run (`max_attempts` clamped at `MAX_AUTO_RETRIES`, env-configurable, default 5) to prevent runaway loops.
- Cost gate: skip auto-retry if the workflow_run has already burned above `AUTO_RETRY_COST_CENTS_CEILING`.
- Always audit-log; never silently retry.
- Feature-flagged (`ENABLE_AUTO_RETRY`, default off in prod) so the operator opts in per-deploy.

### Impact estimate

- Removes ~60–80% of routine rerun clicks based on the shape of the current `failure_class` distribution (provider_run_expired dominates).
- Turns the failure_class metadata from a display field into a real control signal — completing the loop the migration started.
- Sets up the architecture for a natural next step: **cost circuit breaker** (which today's audit noted is absent — no `BUDGET` / `circuit` / `pause_pipeline` machinery exists yet).

### Complexity

~2–3 days for a first version: one migration, ~400 LoC service, one admin screen, one integration test. Piggy-backs on existing audit-event infra, existing job queue, and existing failure-class taxonomy. No new provider dependencies. Reuses the `X-Operator-Token` gate.

### If not this, then…

Alternative worth considering: **cost budget guardrails + circuit breaker.** The system tracks `cost_cents` and surfaces LLM/experiment totals through `/admin/metrics`, but there is no automated pause when daily/monthly spend crosses a threshold. Given the pipeline runs autonomously against real LLM and Modal APIs, this is a small-blast-radius-away-from-a-large-blast-radius kind of gap. Complexity is comparable. If operators are already tolerant of manual retries but nervous about cost runaway, invert the priority.

---

## Follow-ups Filed

- [ ] Security P1: close admin fail-open gap in `router.go`.
- [ ] Backend P1: fix signal_bus close/send race.
- [ ] DB P1: add `llm_runs.workflow_run_id` and `experiments.thread_id` indexes (migration 000039).
- [ ] Frontend P1: render `failure_class` / `recommended_operator_action` on experiment detail.
- [ ] Consider auto-retry policy engine (proposed feature above).
