# Daily Audit Report — 2026-05-31

**Branch audited:** `claude/happy-franklin-4xl1U` (HEAD: `8f794e7 feat(workspace): add engineer v2 slice 2 scaffolder`)
**Scope:** Full repository (Go backend, React frontend, DB/migrations, CI & dev-ex)
**Method:** Four parallel read-only audit subagents (backend, frontend, data layer, CI/ops). Critical claims spot-verified against source.

---

## Executive Summary

The codebase is in good shape overall: type safety, error envelopes, structured logging, parameterized SQL, and zod boundaries are consistently applied. The pipeline-stage layout matches CLAUDE.md.

Findings cluster in three areas:

1. **Auth / CORS hardening** — `X-Operator-Token` is not in the CORS allowed headers; the admin-token middleware is opt-in based on env config (documented but risky in prod).
2. **Error swallowing** — several `_ = json.Unmarshal(...)` and bare `_ = tx.Rollback(...)` patterns mask data corruption and TX failures silently.
3. **CI / test hygiene** — GitHub Actions duplicates `make ci`, no `t.Parallel()` anywhere in the Go suite, and several tests use raw `time.Sleep` instead of poll-with-retry.

Nothing in this audit is a working-tree regression — most items are pre-existing latent issues.

---

## Findings — Backend (Go)

### Critical

- **CORS allow-list is missing `X-Operator-Token`** — `internal/httpserver/router.go:92`. The header `X-Operator-Token` is required on every gated admin write but not listed in `AllowedHeaders`. Same-origin local dev works, but any browser making a cross-origin preflight will be rejected. Add it: `AllowedHeaders: []string{"Content-Type", "Authorization", "X-Operator-Token"}`.

- **Silent `json.Unmarshal` failure in budget estimator** — `internal/engineer/service.go:1368`. `estimateBudgetCents()` drops the unmarshal error and returns a default of 4000¢ on corrupt `SpecJSON`. A corrupted spec silently consumes the default budget instead of failing loudly. Log + return error.

- **Similar drops in council deliberation, taste config, strategic tier defaults** — `internal/council/deliberation.go`, `internal/taste/{service.go,build4.go}`, `internal/strategic/service.go`. Same pattern; same fix.

- **Modal provider uses `context.Background()` in async wait/sync** — `internal/providers/modal.go:459,495`. `waitForCompletion()` and `syncOutputs()` have no timeout; a hung Modal sandbox keeps the goroutine alive forever. Wrap with a `context.WithTimeout(...)` derived from the run's expected budget.

- **Job manager swallows DB error when persisting failed-job state** — `internal/jobs/manager.go:284`. `_ = m.store.CompleteWorkflowRun(...)` in the "handler not found" branch loses the audit trail if the DB write also fails. Log at `slog.Error`.

### Important

- **Admin routes are unprotected when `OPERATOR_ADMIN_TOKEN` is empty** — `internal/httpserver/router.go:182-185`. CLAUDE.md documents this as intentional for tests/dev. In production it relies on an env var being set correctly. Recommend: fail-start unless a `DEV_MODE=true` (or `APP_ENV=development`) flag is also present.

- **Path traversal not explicitly guarded in workspace materializer** — `internal/engineer/workspace.go:72`. `filepath.Join(root, experiment.ID, run.ID)` is safe **iff** IDs are validated UUIDs. Add a defensive check (`strings.ContainsAny(id, "/\\")` or regex) before joining, since the function is reachable from API handlers.

- **TX rollback uses cancelled parent context** — `internal/research/store_versions.go:152`. `defer func() { _ = tx.Rollback(ctx) }()` — if `ctx` is already cancelled, rollback silently fails. Use `context.Background()` (with a short timeout) for the rollback context.

### Minor

- **Capability validation timeouts lack context** — `internal/engineer/capability.go:66,320`. Wrap timeout errors with the capability name.
- **Modal output sync has no per-file timeout** — `internal/providers/modal.go:487-508`. Add a 5-minute outer timeout.
- **Oversized files** — `internal/api/operator_control.go`, `internal/discoverymesh/agenda_hybrid.go` (both >500 LOC, high cyclomatic complexity). Candidates for split.
- **Test coverage gaps** — `internal/taste/scheduler.go` and `internal/council/deliberation.go` undertested relative to size.

### Notes on re-verification

The data-layer agent flagged a "premature `Close()` in `metrics.go:57`" but the function returns immediately after, so it's not a real bug — calling `Close()` before `return` is fine. Use of `defer` would still be cleaner. Demoted to a stylistic nit.

---

## Findings — Frontend (React/TS)

### Important

- **Array-index keys in dynamic list** — `web/src/routes/jobs/$jobId.tsx:410`. `steps.map((step, i) => <div key={i} ...>` causes reorder/insertion bugs if the steps array shifts. Use a stable identifier from the step object.

- **`exp!.proposal_id` non-null assertions** — `web/src/routes/experiments/$experimentId.tsx:115,121`. Logically safe (gated by `enabled`) but reads poorly; refactor to dependent queries or narrowing helper.

- **Untyped helpers around manifest payloads** — `web/src/routes/taste/{index,deep-dive}.tsx`. `asRecord()` / `readNumber()` work around zod gaps. Either tighten the zod schema for manifests or move helpers into a shared `lib/parse.ts` with explicit error reporting.

### Minor

- A few query hooks lack explicit `staleTime` (`web/src/routes/llm/index.tsx:109`, `web/src/routes/research/index.tsx:77`) — relies on global default. Specify per route.

### Verified clean

- Zero `as unknown as` patterns or `any` usage.
- All routes wrapped with `ErrorBoundary` (`web/src/root-layout.tsx:14`).
- `formatApiError` used consistently at user-facing error surfaces.
- `VITE_OPERATOR_TOKEN` correctly scoped to admin paths in `web/src/lib/api-client.ts`.
- A11y: keyboard handlers paired with `role="button"`, SVGs `aria-hidden`, nav has labels.
- 20 vitest files for ~21 routes; Playwright golden-path present.

---

## Findings — Data Layer (SQL & pgx)

### Minor

- **Idempotency in numbered migrations** — Some `.up.sql` files (`000018`, `000029`) `DROP CONSTRAINT IF EXISTS` then `ADD CONSTRAINT` without guarding the ADD. Re-running a partially-applied migration can fail. Acceptable today (CI uses fresh DB), but a future operator running `make migrate` after manual surgery will hit it.

### Clean

- All 17 `pgx.BeginFunc()` calls thread `ctx` correctly.
- Zero `SELECT *` in Go code; all queries are parameterized — no SQL injection vectors.
- All temporal columns are `TIMESTAMPTZ`; vector columns are uniformly `vector(1536)`.
- FK constraints and ON DELETE actions in place.
- Seed `TRUNCATE` order respects FK dependencies.
- Indexes cover commonly-filtered columns (status + created_at, scoped uniques on manifests).

---

## Findings — CI / Tests / DevX

### Important

- **`make ci` is not invoked by `.github/workflows/test.yml`** — CI duplicates the gate steps (`go test`, `npm run lint`, etc.) instead of calling the make target, so the local "PR gate" diverges from what runs in CI. Replace the per-step commands with `make ci`.

- **No `t.Parallel()` anywhere in the Go test suite** (38 `_test.go` files). Suite is serial, slow, and won't surface race conditions reliably. Add `t.Parallel()` to non-DB tests in `internal/{api,scout,architect,confidence,cache,llmtrace,...}`.

- **README hard-codes user-specific absolute paths** — `README.md:82-92` references `/Users/hrishihari/...`. Replace with repo-relative paths.

- **E2E uses fixed `sleep` loops to wait for backend/frontend** — `.github/workflows/e2e.yml:101-110,121-132`. Switch to readiness probes with exponential backoff.

### Minor

- **Flakey `time.Sleep` in unit tests** — `internal/providers/local_python_test.go`, `internal/cache/ttl_test.go`, `internal/api/{handlers_test.go,live_test.go}`, `internal/integration/build*_test.go`. Replace with poll-until-condition helpers.

- **Integration tests gated by `AUTOLAB_RUN_DB_INTEGRATION=1` are invisible to CI** — Makefile has the target but no GHA job. Add an optional `integration` job (manual or nightly) so the build4/build5 paths get exercised.

- **`make smoke-live-planning` and `make test-db-integration` exist but aren't in CLAUDE.md** — sync the docs.

- **No matrix on Go/Node versions** — single-pinned (`1.25.5` / `24.x`). Add a secondary matrix entry to catch compatibility breaks.

- **`.env.example` has ~179 keys but `make setup-dev` only seeds the admin token** — Document required vs. optional vars at the top of `.env.example`, and emit a setup-dev warning if obvious required keys (e.g. provider API keys) are missing.

### Smoke / E2E gaps worth filling

- Operator token lifecycle (issue → use → revoke) is not exercised end-to-end.
- Live WebSocket disconnect/reconnect path has no e2e.
- No e2e for batch operations on proposals/threads.
- No negative-path e2e (401 / 403 / 404 / 500).

---

## Proposed Major Feature — **Operator Cost & Budget Dashboard with Forecast + Cap Enforcement**

### Why now

1. The platform already tracks the right signal but doesn't aggregate it into a control surface:
   - `experiments.cost_cents` (per run, per pipeline stage)
   - `llm_runs.input_tokens + output_tokens` (per provider, per model)
   - Modal sandbox usage in `internal/providers/modal.go`
2. `GET /api/v1/admin/metrics` already exposes 24h/7d token sums and 24h/7d cost windows — the raw data is one query away from a forecast.
3. Several today-flagged bugs (silent budget defaults in `estimateBudgetCents`, unbounded modal contexts) directly feed into **runaway cost risk**. A budget cap would catch what code review didn't.
4. Operators have no current way to answer "are we trending hot this week?" or "is this one thread dominating LLM spend?" before getting the cloud bill.

### Shape of the feature

**Backend (`internal/cost/`)**
- New domain service `cost.Service` aggregating `experiments`, `llm_runs`, and a future `compute_usage` table into a unified `CostPoint{stage, provider, thread_id, time_bucket, cents, tokens}`.
- New routes:
  - `GET /api/v1/cost/overview` — rollups by day / week / month, broken down by stage, provider, thread.
  - `GET /api/v1/cost/forecast` — simple linear / EMA forecast over the last 14 days, plus a "burn rate vs budget" projection.
  - `POST /api/v1/admin/cost/budgets` — per-scope cap (global, per-thread, per-provider). Body: `{scope, scope_id?, period: 'day'|'week'|'month', cents_cap, action: 'warn'|'block'}`.
- Cap enforcement hook in `engineer.LaunchRun` and `architect.SubmitPlan`: when `block` action is set and projected cost would exceed the cap, return a structured error (`code: "BUDGET_EXCEEDED"`) that the operator UI maps to a clear modal.

**Frontend (`web/src/routes/cost/`)**
- `index.tsx` — stacked bar / line chart of spend by stage & provider (today, 7d, 30d).
- `forecast.tsx` — projection card with confidence band, plus a per-thread leaderboard.
- `budgets.tsx` — operator-token-gated CRUD for caps; live "you'll hit cap in N days at current burn".
- Real-time updates via existing `useLiveSubscription` on `experiments` / `llm-runs` topics.

**Schema**
- New migration `000031_cost_budgets.up.sql` introducing `cost_budgets(id, scope, scope_id, period, cents_cap, action, created_by, created_at)` and `cost_budget_events(...)` for audit.
- View `v_cost_daily_rollup` to keep aggregation cheap (or a materialized view refreshed by a job in `internal/jobs/`).

### Why this is worth the work

- Directly mitigates a documented risk surfaced in this audit (silent budget defaults, unbounded sandbox waits).
- Reuses all existing infrastructure: zod schemas, admin-token gating, live broker topics, the 15s control-plane cache pattern, slog audit trail.
- Operator-facing — gives humans a steering wheel on the most expensive part of an automated lab.
- Incremental scope: a v0 that just shows today's spend is shippable in a single PR; budgets + enforcement can land next.

---

## Suggested follow-up PRs (ordered)

1. **`fix(security): allow X-Operator-Token via CORS + log unmarshal failures`** — small, high-signal.
2. **`fix(modal): bound async wait/sync with explicit timeouts`** — prevents goroutine leaks.
3. **`ci: route GitHub Actions through `make ci` and enable t.Parallel`** — cuts CI time + catches races.
4. **`feat(cost): operator cost & budget dashboard (v0 — read-only rollups)`** — biggest user value.

