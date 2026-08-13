# AutoLab Daily Repo Audit — 2026-08-13

Auditor: automated (Claude Code, opus 4.7) via 5 parallel subagents (backend Go, frontend web, DB/migrations, CI/tests, docs/architecture).

Repo state at audit time:
- Branch: `claude/happy-franklin-hkhjkt` (in sync with `origin/main`, working tree clean)
- Last commit: `a1afd1e` (Merge PR #14, Land Engineer v2 critic harness) — 2026-06-08
- No commits in the last ~66 days; repo has been quiet since Engineer v2 landed.
- Code footprint: 245 `.go` files (~74 k LOC), 110 `.ts`/`.tsx` files, 38 migration pairs.

## Executive Summary

- Overall health: **stable but drifting**. Zero incidents observed in code; risks are concentrated in three places — provider concurrency, engineer2 dispatcher shutdown, and doc/code alignment.
- **6 P1 findings** span three areas:
  1. Provider layer (`local_python`, `modal`): a `context.CancelFunc` leak on every successful launch and unsynchronised reads on `run.status` / `run.finishedAt` / `run.costCents`. Both would fail `go test -race`; the second lets `GetRun` return torn snapshots that the engineer sync loop then persists as truth.
  2. Migration `000026`'s `.down.sql` re-adds a `UNIQUE` index that its `.up.sql` deliberately removed to allow rerun/ablation experiments. Rollback against any DB that has used the feature (including `make seed` output) will `duplicate key value` mid-migration.
  3. Frontend proposal governance UI (`web/src/routes/proposals/index.tsx`): Approve / Reject / Request-Revision buttons render without `onClick`. An operator sees a live-looking control that does nothing.
  4. TypeScript `strict` mode is off in `web/tsconfig.app.json`; every "safe" pattern relies on discipline, not the compiler.
  5. Dashboard route treats query failures as `0` and empty lists — a control-plane outage looks healthy in the operator UI.
  6. `CLAUDE.md` is materially stale — migration count (29 vs actual 38), seed table count (13 vs 23), pipeline diagram (pre-Critic), and half of `internal/` missing from the "Key Directories" block. `AGENTS.md` is more current; the two are drifting.
- **CI does not run `make ci`**; the workflow re-implements the steps inline, and `make ci` itself calls `go fmt` (mutating) before the lint step that checks gofmt — so `make ci` can never fail locally on formatting. Integration tests are gated behind `AUTOLAB_RUN_DB_INTEGRATION=1`, which no workflow sets, so all 4 `internal/integration/*` suites plus `testdb`-backed tests are dark in CI.
- **Trust boundary**: admin-token middleware correctly threads a resolved operator name onto the request context via `WithOperatorName`, but admin write handlers still attribute audit rows to the *client-supplied* `updated_by` / `resolved_by` fields — undermining the per-operator token feature that migration 000030 was built for.
- Positive: broker, cache, admin-token model (sha256 + constant-time compare), FK cascade discipline, seed script vs live UI parity, `LiveUpdatesProvider` frontend design, and 38/38 migration up/down pairing are all in good shape.

## P1 Findings (act on soon)

| # | Area | File / Ref | Claim | Failure |
|---|------|------------|-------|---------|
| 1 | Backend | `internal/providers/local_python.go:102-115` | `context.WithTimeout` `cancel` is only invoked from a deferred closure guarded by `if err != nil`, but `err` is always nil at that point (subsequent `err :=` shadows). | Every successful `LaunchRun` leaks the timer/context until the full `spec.Timeout` elapses; slow drain of timers/goroutines under load. |
| 2 | Backend | `internal/providers/modal.go:317-352`, `internal/providers/local_python.go:157-224` | `GetRun` / `CancelRun` release `c.mu` and then read `run.status`, `run.finishedAt`, `run.costCents` while `waitForCompletion` writes them under the lock. | Data race; `GetRun` can return `finished_at` inconsistent with `status`, engineer sync persists it as truth. |
| 3 | DB | `migrations/000026_architect_thread_programs.down.sql:1` | Down migration unconditionally re-adds `CREATE UNIQUE INDEX idx_experiments_proposal_unique ON experiments (proposal_id)` that its `.up.sql` deliberately removed to allow rerun/ablation. | Any DB that has used the feature (including `scripts/seed.sql` fixtures) errors `duplicate key value` on rollback; migration table half-applied. |
| 4 | Frontend | `web/src/routes/proposals/index.tsx:366-374` | Approve / Reject / Request-Revision buttons render with no `onClick`, `type`, or `aria-disabled`. | Operator clicks, nothing happens, no feedback — council decisions cannot be recorded through the UI. |
| 5 | Frontend | `web/tsconfig.app.json:1-28` | No `strict`, `strictNullChecks`, `noImplicitAny`, or `noUncheckedIndexedAccess`. | Every optional-field access silently type-checks; backend/TS shape drift surfaces only as runtime null crashes. |
| 6 | Frontend | `web/src/routes/dashboard/index.tsx:54-71` | `overviewData`, `experimentsData`, `reportsData` are destructured without checking `isLoading` / `isError`. | Control-plane 500 renders as `0`, `$0.00`, "no active experiments" — an outage looks healthy in the operator UI. |
| 7 | Docs | `CLAUDE.md:68,70,42-45,49-70,115` | Migration count "000001–000029" (actual: 000038), seed table count "13" (actual: 23), pipeline flow pre-Critic, ~15 `internal/` directories missing from Key Directories. `AGENTS.md` is more current. | New contributor following CLAUDE.md will pick colliding migration numbers, miscount seed tables, and misunderstand the Engineer v2/Critic loop. |

## P2 Findings (near-term)

Grouped by area. Full details per subagent report — highlights only here.

- **Backend**
  - `engineer2/dispatcher.go:310-343` — `reserveExperiment` inserts a placeholder `dispatchedSession` whose `done` channel is never closed if `prepareSession` / `buildWorkspaceSeedFiles` / `Start` fails; `Stop()` can hang until an outer ctx cancels.
  - `api/operator_control.go:337-350`, `handlers_council.go:160` — audit `ActorRef` built from client-supplied `updated_by`/`resolved_by` instead of `OperatorNameFromContext(r.Context())`. Any operator with a valid token can attribute writes to another operator.
  - `engineer/service.go:502-506` — `strings.Contains(err.Error(), "no active run found")` used for control flow; should be a `var ErrNoActiveRun` sentinel.
  - `httpserver/router.go:35-55` — `requireAdminToken` panics if constructed with `handler == nil` and `envToken != ""`.

- **DB**
  - `migrations/000003_source_document_identity.up.sql:3-7` — destructive `DELETE FROM source_documents ... USING newer WHERE created_at <` with no restore path in `.down.sql`.
  - `migrations/000007_active_proposal_source_unique.up.sql:4` — partial-unique index active-status list (`draft/under_review/approved/scheduled`) went stale when 000013/000026 added `revision_requested`, `human_gate_required`, `council_required`. "At most one active proposal per source" invariant no longer holds.
  - `migrations/000001_initial.up.sql:329-330` — `ivfflat` index on empty table with default `lists`; recall degrades until manual `REINDEX`. HNSW would be the safer default.
  - `migrations/000004_research_item_pdf_artifacts.up.sql:12-13` — unique index `(owner_kind, owner_id, artifact_kind)` forbids multiple figures / logs per run.

- **Frontend**
  - `web/src/lib/api-client.ts:3-8` — `VITE_OPERATOR_TOKEN` is inlined into the browser bundle at build time; shared frontend + lax network auth = full admin write leak. Document + rotate on every deploy; consider moving to server-side session.
  - Multiple routes (`dashboard`, `council`, `discovery`, `memory`, all `useCursorQuery` callers) bypass the zod `fetchApiParsed` boundary and hand-cast raw JSON.
  - `web/src/main.tsx:22-28` — no top-level ErrorBoundary above `<RouterProvider>`; router-throw yields a blank page.
  - `status-dot`, `nav-bar` menu, `memory` search input — a11y gaps (color-only status, missing role/label, no ESC-to-close).
  - Duplicate type sources: `web/src/types/*` and `web/src/lib/schemas/*` — schema layer should own types; `@/types` should re-export.

- **CI / Tests**
  - `.github/workflows/test.yml` re-implements `make ci` inline; `make ci` runs `go fmt` (mutating) before `lint` (gofmt-check). Local `make ci` cannot fail on formatting but CI can.
  - Integration tests (`internal/integration/*`, all `testdb.New` callers, engineer2 e2e) are gated behind `AUTOLAB_RUN_DB_INTEGRATION=1`, never set in any workflow.
  - GitHub-Actions majors mismatched between `test.yml` (v4/v5/v4) and `e2e.yml` (v5/v6/v5).
  - Last 5 commits are all `ci:` fixes for Playwright install/browser churn; no browser cache in `e2e.yml`.
  - `internal/live/broker` and `internal/jobs/manager` have coverage only for helpers, not the drop-on-full-buffer or requeue-on-shutdown paths that are the reason those services exist.
  - `internal/api/auth_validator_test.go` only exercises the env-fallback path; the DB-backed path — the production hot path — is covered only by the live smoke.

- **Docs**
  - `README.md` has 4 absolute `/Users/hrishihari/...` links and one broken `scout-mesh-vision.md` root reference (now under `docs/archive/`).
  - `CLAUDE.md` "Key Directories" claims `handlers.go` is the catch-all; the API is now split into 14+ `handlers_*.go` files.
  - Repo root polluted: `engineer-critic-harness-plan.md` (268 KB, harness has shipped), `operator-qa-report-2026-04-17.md`, three `automated-research-lab-*.md` vision docs — all belong under `docs/`.
  - README env-var table misses `REVIEW_RUN_LIMIT`, `STRATEGIC_COUNCIL_LIMIT`, `MEMORY_EMBED_LIMIT`, `DISCOVERY_TOPIC_SHARDS`, `MOONSHOT_*`, `AUTOLAB_ADMIN_DATABASE_URL`, `DB_MAX_CONNS`/`DB_MIN_CONNS`.
  - No security / incident-response / backup runbooks; only `docs/operators/engineer-v2-runbook.md` exists.

## Structural Observations

- **`internal/engineer/` vs `internal/engineer2/` coexist.** Both have their own dispatcher, sync path, and post-run supervisor, wired conditionally in `automation/discovery.go`. Failure-classification logic is nearly duplicated between them. Sunset plan for v1 is overdue.
- **Provider lifecycle is under-abstracted.** `local_python` and `modal` each maintain their own goroutine + mutex + map of runs, with subtly different guarantees. A shared `providers/runstate` helper with a single locking policy would eliminate the P1 race in both places at once.
- **Two admin-auth paths, one context key, two consumers.** DB-backed and env-fallback both land in `WithOperatorName`, but only the two `handlers_admin_tokens.go` sites read it. Every admin write handler should pick that value up (fixing the F4 spoof).
- **17 broker topics, 3 broker tests.** Topic constants are exercised only through the 2–3 strings that appear in tests. The drop-on-full-buffer path — the reason `/admin/live-stats` exists — is untested.
- **CI is the source of truth; the Makefile is a developer convenience.** Either rename `make ci` to `make dev-check` or have CI actually call the target.
- **`AGENTS.md` is more accurate than `CLAUDE.md`** on migration count, `internal/` layout, and env vars. Promote AGENTS.md to source-of-truth for the shared blocks and reduce CLAUDE.md to `See AGENTS.md` for them, or add a `make docs-check` that fails on divergence.

## Positive Notes

- Every `rows.Next()` call site in `internal/research/` and `internal/api/` is paired with both `defer rows.Close()` and a checked `rows.Err()`. No unchecked-error SQL footguns.
- Admin-token model is thoughtful: sha256 of raw token, only 8-char prefix retained, constant-time env compare, per-operator context attribution.
- Every route under `web/src/routes/` has a colocated `*.test.tsx`; zod schemas have their own tests.
- `LiveUpdatesProvider` (`web/src/lib/live-updates.tsx`) is unusually well engineered — exponential backoff with jitter, hidden-tab coalescing, per-registration throttle, dev-only warnings for empty subscriptions.
- `scripts/migrate.sh` implements checksummed idempotent migrations with an advisory lock, an audit mode that diffs a fresh migrations build against the live DB, and baselining for existing schemas. Real infrastructure, not `for f in *.sql; do psql; done`.
- All 38 migration pairs are complete (`.up.sql` + `.down.sql`); numbering is dense from 000001 to 000038.
- FK cascade policy is deliberate and consistent (content → `CASCADE`, pointers → `SET NULL`, load-bearing parents → `RESTRICT`).
- Redaction regex on `/api/v1/client-errors` telemetry (`handlers_admin.go:70-82`) shows the same care as the token model.
- `engineer.Service`'s recovery-friendly classification of `providers.ErrProviderRunNotFound` → `failure_class="provider_run_expired" retryable=true` is exactly what an operator UI needs.

## Suggested Priorities (next 1–2 weeks, if returning to active development)

1. Fix the two provider concurrency defects (P1 #1, #2) — small blast radius, quick wins, `-race` would catch regressions.
2. Wire the proposal-governance buttons or hide them behind a feature flag (P1 #4). Right now they are worse than absent.
3. Turn on TypeScript `strict` (P1 #5) and let the compiler catch the drift zod isn't catching.
4. Refresh `CLAUDE.md` from `AGENTS.md` (P1 #7) — 10-minute fix, high leverage for every future assistant session.
5. Fix migration `000026`'s down migration (P1 #3) or add a `scripts/migrate.sh audit` gate that blocks releases with broken rollbacks.
6. Add a Postgres-backed integration workflow that actually runs `internal/integration/*`.

---

## Proposed Major Feature — Autonomous Cost & Budget Guardrails

**One-line pitch:** an admin-configurable budget policy that automatically throttles or pauses the discovery loop when LLM + compute spend approaches operator-set thresholds, with a "budget board" screen in the operator UI.

**Why this, why now.** AutoLab is an autonomous research lab: it makes LLM calls on a discovery interval (default 30 min), dispatches compute (Modal / local Python) whose per-run cost can vary by orders of magnitude, and — critically — is designed to run without a human in the loop. The current `/api/v1/admin/metrics` endpoint (`internal/research/metrics.go` `ControlPlaneMetrics`) already exposes LLM token sums over 1h/24h/7d windows and experiment `cost_cents` over 24h/7d. But nothing consumes those numbers to *act*. If Modal price signals drift, if a provider misclassifies a model as `mini`, if the discovery loop hits a pathological topic that keeps spawning proposals — spend is uncapped. For an "eyes-off" system, this is the single biggest operational risk not currently addressed.

The wiring for this already exists in three places, so implementation is additive rather than architectural:

1. `budget_policies` table exists (referenced by seed script and truncated by `scripts/seed.sql`) but is not consumed by any active service.
2. `internal/cache` + broker invalidation gives us a natural "budget-changed → recompute" pathway with 15s TTL and topic-scoped invalidation.
3. Discovery loop (`internal/automation/discovery.go`) has clean stage boundaries where a budget-check preflight can gate stage entry.

**Scope (v1 — probably 3–4 slices):**

- **Slice A — Budget policy model + admin CRUD**
  - New service `internal/budget/` with `Policy{name, window (24h|7d|30d), llm_dollar_cap, compute_dollar_cap, action ("throttle"|"pause"|"alert_only"), notify_email?}`.
  - Reuse the existing `budget_policies` table; add a `single_active` partial-unique index (mirroring `portfolio_policies` pattern from migration 000021).
  - Admin endpoints: `GET /api/v1/admin/budgets`, `POST /api/v1/admin/budgets`, `POST /api/v1/admin/budgets/{id}/activate`, `POST /api/v1/admin/budgets/{id}/deactivate`.
  - Token-gated, audit-attributed via `OperatorNameFromContext` (this simultaneously exercises the F4 fix).

- **Slice B — Live budget evaluator + broker publish**
  - `internal/budget/evaluator.go` periodically (every 30 s) queries the same aggregates `ControlPlaneMetrics` uses and publishes `TopicBudget` events on state transitions: `ok → warn (80%) → throttle (100%) → paused (120%)`.
  - Publishes into the broker so the frontend can react without polling.

- **Slice C — Discovery loop enforcement**
  - Before each stage in `automation/discovery.go`, check the current budget state.
    - `warn`: log and continue.
    - `throttle`: skip stages whose expected cost > per-stage headroom (scout stays on, architect/reviewer/engineer gate).
    - `paused`: skip the entire cycle, log a single line per cycle.
  - Preserve manual override: `POST /api/v1/admin/budgets/{id}/override` lets an operator un-pause for N minutes with a required reason (audit-logged).

- **Slice D — Operator UI: `/budgets` screen**
  - Live-updating cards for each active window (24h / 7d / 30d): spent vs cap with a proper bar, ETA-to-cap projection, breakdown by provider + by stage.
  - Policy editor form with the schema above.
  - Recent budget events timeline (throttle/pause/override, with actor attribution).
  - Live-subscribes to `TopicBudget` + `TopicJobs` for real-time updates.

**Fits the existing shape:** the `budgets` service mirrors the `taste`, `manifests`, and `strategic` service patterns (constructor injection, `*slog.Logger`, store interface, broker publish); the UI screen mirrors `admin-tokens` and `manifests` route conventions.

**Estimated effort:** ~800 LOC Go + one migration + ~400 LOC React. Achievable in a focused week.

**Non-goals for v1:** per-thread or per-topic sub-budgets, cross-cluster reconciliation with Modal invoices, chargeback / accounting export. These fall out of a natural v2 once the primary control loop is proven.

**Risk of not doing this:** the single most likely way this system embarrasses its operator is a runaway spend event during an unattended weekend. The QA snapshot in `docs/archive/operator-qa-report-2026-04-16.md` already shows `Run Cost $53.68` on the dashboard, growing organically. Without an enforcement layer, no amount of dashboard beauty prevents a bad discovery cycle from being expensive.

---

*Audit produced 2026-08-13. Sources: 5 parallel subagent reports (backend, frontend, DB, CI/tests, docs).*
