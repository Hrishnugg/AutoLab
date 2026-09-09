# AutoLab Daily Audit — 2026-09-09

Automated audit of the AutoLab repo (Go control plane + React operator
frontend). Assembled from four parallel read-only subagent passes covering
backend Go, web frontend, DB / security / CI, and architecture.

- **Repo head:** `a1afd1e` (Merge PR #14 — engineer-v2 slice 4c signal
  lifecycle).
- **Working branch (this audit):** `claude/happy-franklin-jn82wb`.
- **Tracked files:** 490. Migrations: 000001 – 000038. Largest tracked
  file: `engineer-critic-harness-plan.md` (~269 KB); nothing over 500 KB.
- **Recent focus:** Nearly every commit in the current cycle is
  Engineer v2 (dispatcher → supervisor → critic routing → chronicler
  handoff → operator UI) plus a run of Playwright / CI stabilization
  commits.

---

## 1. Build & test status

| Check | Result |
| --- | --- |
| `go build ./...` | ✅ pass |
| `go test ./... -count=1 -timeout 120s` | ✅ pass. 43 packages ok. Longest package: `internal/providers` (~12.8 s). No flakes observed. |
| Backend packages with **no** `_test.go` | `cmd/lab`, `internal/ingest`, `internal/postgres` |
| `npm run lint` (web) | ⚠️ not runnable in this sandbox — `web/node_modules` not populated, ESLint 10 aborts loading `@eslint/js`. Requires `npm ci` before CI can produce a real number. Source scan shows no `TODO`/`FIXME`/`any`, all `console.*` calls gated by `import.meta.env.DEV` or in `lib/telemetry.ts`. |
| `npx tsc --noEmit` (web) | ⚠️ not runnable in this sandbox (same reason). |
| CI: `.github/workflows/test.yml` (backend + frontend) | ✅ last 5 runs all green. |
| CI: `.github/workflows/e2e.yml` | ✅ latest on `main` green; two failures during PR #14 iteration are resolved. |

Note on web deps: `web/package.json` pins `typescript: ~6.0.2` and
`vite: ^8.0.4` — confirm these actually resolve on the CI runner.

---

## 2. Findings

Severities: **HIGH** (fix soon), **MED** (schedule in), **LOW / INFO**
(track, cleanup).

### 2.1 Backend (Go)

1. **HIGH — Admin write routes are unauthenticated when
   `OPERATOR_ADMIN_TOKEN` is unset.**
   `internal/httpserver/router.go:194-197` only installs
   `requireAdminToken` when the env token is non-empty. Documented as
   intentional dev-mode fallback (CLAUDE.md), but any prod deploy that
   forgets the env exposes every `/api/v1/admin/*` write — including
   experiment cancel/pause/rerun and *self-service token issuance*
   (`POST /admin/tokens`). Recommend gating on
   `AppEnv == "development"` instead of "token empty ⇒ no auth".
2. **MED — `internal/httpserver/router_test.go` never exercises the
   admin-token middleware.** No negative tests for missing / invalid
   `X-Operator-Token`, the 503-when-no-auth-path branch, or DB-vs-env
   resolution order. Highest-value backend test to add given #1.
3. **MED — `runSupervisedSession` silently drops the request context.**
   `internal/engineer2/dispatcher.go:326-343` builds
   `context.WithCancel(context.Background())` and ends with `_ = ctx`.
   Session outlives the HTTP request by design, but cancellation /
   deadline hints are also swallowed and there is no timeout on
   `runCtx` outside the session budget wall clock.
4. **MED — Silent `json.Unmarshal` error suppressions on hot paths.**
   All have graceful zero-value fallbacks but hide malformed rows:
   `dispatcher.go:623` (`ComputeEstimateJSON` silently maps to
   `local_python`), `strategic/service.go:847`,
   `taste/service.go:576`, `taste/build4.go:985`,
   `research/taste_calibration.go:1024, :1079`,
   `council/service.go:884`, `council/deliberation.go:266`,
   `engineer/service.go:1488`, `engineer/select.go:39`,
   `providers/openai_compat_chat.go:117`.
5. **MED — "God" files worth splitting.** Rot risk, not defects:
   `internal/research/discovery_mesh.go` (2 105 lines),
   `internal/engineer/service.go` (1 672),
   `internal/strategic/service.go` (1 623),
   `internal/taste/service.go` (1 384),
   `internal/app/app.go` (1 359),
   `internal/engineer2/session.go` (1 063 and growing).
6. **LOW — Kill / terminate cleanup paths use `context.Background()`.**
   Correct (must survive parent cancel), but only `killSession` in
   `engineer2/supervisor.go:456` has a 15 s bound; other sites in
   `engineer2/session.go`, `supervisor.go`, `post_run_supervisor.go`,
   and `dispatcher.go` are unbounded, so a stuck DB call can hang
   shutdown.
7. **LOW — `supervisor.go:129` event-stream goroutine can hold `session`
   references briefly after `Run` returns.** Not a leak
   (`defer stream.Close()`; write to size-1 buffered chan), but worth
   knowing before adding new supervisor state.
8. **LOW — `session.go:499` `metadata, _ := json.Marshal(...)`** is
   safe today (primitives only) but silently produces `nil` for a
   future non-marshalable value.
9. **LOW — Two `panic()` calls, both in test helpers**
   (`integration/build3_thread_program_test.go:349`,
   `testdb/testdb.go:287`) — fine as-is.
10. **INFO — Zero `TODO` / `FIXME` / `XXX` / `HACK` markers anywhere
    in `.go` code.** Either the team scrubs comments or plan/spec
    markdowns absorb them.

### 2.2 Frontend (React / TS)

1. **HIGH — Proposal review buttons are dead.**
   `web/src/routes/proposals/index.tsx:365-374` — Reject / Request
   Revision / Approve pills render clickable but have no `onClick`,
   no `type="button"`, no `aria-label`, no disabled state. Either wire
   to the admin proposal endpoints or explicitly disable + label as
   coming-soon.
2. **MED — Zod parsing not applied at the fetch boundary in ~85 % of
   routes.** Only ~6 of ~48 route fetches use `fetchApiParsed`; the
   rest are `fetchApi<HandTypedShape>` casts
   (`dashboard/`, `discovery/`, `council/`, `taste/deep-dive`,
   `entities/`, `manifests/`). Schemas already exist under
   `lib/schemas/*`; prioritise admin-write paths in
   `experiments/$experimentId.tsx` and `council/index.tsx`.
3. **MED — Engineer-sessions routes never use `useLiveSubscription`.**
   `routes/engineer-sessions/index.tsx` and `$sessionId.tsx` rely on
   `lib/use-engineer-session.ts:36` unconditional 5-second polling,
   even when idle. Every other route follows the broker + fallback
   interval pattern; subscribe to an `engineer-sessions` /
   `experiments` topic with `fallbackIntervalMs ≈ 15 s`.
4. **MED — `routes/council/index.tsx` is 750 lines**, mixing header
   cards, session summary, allocations table, and the full override
   editor (cents/dollars conversion, save/clear/replan handlers).
   Split into `override-editor.tsx`, `sessions-summary.tsx`,
   `allocations-table.tsx`.
5. **MED — Duplicated formatting helpers.** `compactTitle`,
   `compactSlug`, `asRecord`, `readString`, `readNumber`,
   `toTitleCase`, `formatCents`, `SectionLabel` each appear 3–7 times
   across `routes/proposals`, `routes/threads`, `routes/taste`,
   `routes/manifests/$manifestId`, `routes/dashboard`, `routes/council`,
   `components/panels/engineer-session-panel`,
   `routes/engineer-sessions/utils`, `experiments-constants`. Consolidate
   into `lib/format.ts` and `components/ui/section-label.tsx`.
6. **MED — a11y: `components/ui/filter-bar.tsx:56-73`** places a
   `<span>`-styled label next to a `<select>` without `htmlFor` /
   wrapping `<label>`; screen readers announce it unlabeled. The
   audit / llm `FilterSelectPill` and council `FormField` do it right.
7. **MED — `manifests/$manifestId.tsx:76-141` and
   `proposals/index.tsx:232-248`** navigate payload fields via
   `asRecord(... as unknown)` chains. `lib/schemas/manifests.ts` already
   exports `ManifestPayloadSchema` / `ManifestRecordSchema`; route through
   `fetchApiParsed`.
8. **LOW — `web/src/main.tsx:22-28` has no ErrorBoundary above
   `RouterProvider`.** The in-route `ErrorBoundary` is nested inside
   `RootLayout`; a router or RootLayout render error leaves the app
   blank.
9. **LOW — `routes/jobs/$jobId.tsx:42-82` `deriveFailure`** encodes ~4
   remediation narratives client-side (substring match on
   `structured output`, `pdf url`, ...). Should collapse to a lookup
   once backend `failure_class` / `recommended_operator_action` are
   authoritative.
10. **LOW — Inlined base64 chevron SVG duplicated three times**
    (`filter-bar.tsx:65`, `llm/index.tsx:437`, `audit/index.tsx:245`).
11. **LOW — `admin-tokens/index.tsx:60-68`** — clipboard `handleCopy`
    sets `Copy failed` on catch but only clears the message on the
    success path, so a failure leaves the button stuck.

### 2.3 DB / security / CI / hygiene

- **Migrations 000034 – 000038** are all round-trip clean;
  `IF NOT EXISTS` / `IF EXISTS` guards on both sides, indexes dropped
  before columns/tables. 000038's `down` explicitly deletes
  newly-legal artifact kinds before restoring the tighter CHECK.
- FK-index coverage is good on the hot path
  (`engineer_iterations.session_id`, `critic_reviews.iteration_id`,
  `engineer_tool_calls.iteration_id`,
  `experiment_runs (experiment_id, iteration)`).
  Minor gap: `engineer_iterations.workflow_run_id`,
  `critic_reviews.workflow_run_id`, `critic_reviews.llm_run_id` are FK
  columns with `ON DELETE SET NULL` and **no dedicated index** — fine
  today (queries flow iteration → reviews), worth adding if reverse
  lookups grow.
- **CORS** (`internal/httpserver/router.go:83-97`) is safe:
  `AllowOriginFunc` restricts to `localhost | 127.0.0.1 | ::1` with
  `AllowCredentials: true`. Non-loopback origins will be blocked —
  confirm intentional for any real prod deploy.
- **SQL injection surface:** 0 `fmt.Sprintf(... SELECT|INSERT|UPDATE|
  DELETE|FROM|WHERE ...)` hits, 0 `db.Query(... + ...)` string-concat
  patterns. `pgx.ErrNoRows` handled with `errors.Is` and mapped to
  404 in 52 sites across 21 files — no silent swallowing.
- **Hardcoded credential scan:** ~48 file hits on
  `api_key|apikey|secret|password`, every literal I inspected sits in
  a `_test.go` file (e.g. `engineer2/e2e_test.go`,
  `internal/app/app_test.go`). No production credential literals.

**Doc freshness**

- **[Contradiction] CLAUDE.md line 68** says "Sequential numbered SQL
  migrations (currently 000001 – 000029)". Actual highest is
  **000038**; AGENTS.md line 74 has the right range. Two docs
  disagree. **→ fix.**
- **[Stale]** Both CLAUDE.md line 115 and AGENTS.md line 121 still
  headline "Migration 000029 introduced structured failure
  diagnostics" — nothing about 000030 – 000038 (operator tokens,
  engineer sessions/iterations, critic reviews, experiments
  workspace, engineer tool calls, git artifact kinds).
- **README.md** already says "38 numbered SQL migrations" — consistent.

**Env vars**

- `.env.example` carries **163** unique keys; every env var named in
  CLAUDE.md is present. `VITE_OPERATOR_TOKEN` lives (correctly) in
  `web/.env.local`; a comment in `.env.example` pointing at
  `web/.env.local` would help onboarding.

**Repo hygiene**

- Working tree clean, HEAD on the PR #14 merge.
- **`web/test-results/.last-run.json`** (45 bytes, Playwright
  bookkeeping) is tracked. Suggest adding `web/test-results/` to
  `.gitignore` and removing from index.
- Repo root still carries ~5 large design docs
  (`automated-research-lab-*.md`, `engineer-critic-harness-*.md`,
  `operator-qa-report-2026-04-17.md`). Candidates for `docs/archive/`
  if no longer actively edited.

---

## 3. Missing coverage snapshot

**Backend packages without `_test.go`:** `cmd/lab`, `internal/ingest`,
`internal/postgres`.

**Frontend routes without a vitest spec:** `admin-tokens/index.tsx` —
this is a write path (issue / revoke tokens), so at minimum happy-path
+ 401 assertions warranted.

**Shared web modules with no unit tests** (only integration surface
today): `lib/api-client.ts`, `lib/schemas/search.ts`,
`lib/use-cursor-query.ts`, `lib/query-keys.ts`, `lib/telemetry.ts`,
`components/error-boundary.tsx`, `components/ui/filter-bar.tsx`,
`components/ui/cursor-pagination.tsx`,
`components/ui/live-badge.tsx`, `components/ui/status-dot.tsx`,
`components/ui/empty-state.tsx`, `components/ui/page-header.tsx`,
`components/layout/nav-bar.tsx`, `components/layout/root-layout.tsx`,
`routes/engineer-sessions/utils.ts`.

**E2E:** only `web/e2e/golden-path.spec.ts` exists.

---

## 4. Notable / risky changes this cycle

- **Engineer v2 harness reached end-to-end** — dispatcher launches
  background supervised sessions that **outlive the HTTP request** by
  design (`dispatcher.go:327`). The only backpressure outside
  `Dispatcher.Stop(ctx)` is `App.Shutdown()`; verify `App.Shutdown`
  calls `Dispatcher.Stop` before closing the DB pool, otherwise
  in-flight cleanup writes will error on process exit.
- **CI e2e now runs against system Chrome with engineer sessions
  disabled** (commits `19dc469`, `2622c0c`, `4d7f69f`). Engineer2's
  live path is only covered by `internal/engineer2/e2e_test.go` gated
  behind a 12-minute timeout. Confirm the operator readiness runbook
  (`docs/operators/engineer-v2-runbook.md`) reflects the invariants
  the tests now enforce.
- The **admin-token env fallback (§2.1 #1)** is the single largest
  security-surface item today.

---

## 5. Recommended follow-ups (ranked)

| # | Item | Where | Effort |
| --- | --- | --- | --- |
| 1 | Require admin auth in prod (env or `AppEnv == "development"` gate, not "token empty ⇒ open") | `internal/httpserver/router.go` | S |
| 2 | Add negative-path tests for admin-token middleware | `internal/httpserver/router_test.go` | S |
| 3 | Wire proposal Approve / Reject / Request-Revision buttons or disable them | `web/src/routes/proposals/index.tsx` | S |
| 4 | Update CLAUDE.md migration range 000029 → 000038 and refresh notable-recent-change bullet | `CLAUDE.md`, `AGENTS.md` | XS |
| 5 | Move engineer-sessions routes to `useLiveSubscription` with fallback interval | `web/src/routes/engineer-sessions/*`, `web/src/lib/use-engineer-session.ts` | S |
| 6 | Route the remaining ~42 route fetches through `fetchApiParsed` | `web/src/routes/*` | M |
| 7 | Add `web/test-results/` to `.gitignore` and remove `.last-run.json` from the index | `.gitignore`, `web/test-results/` | XS |
| 8 | Consolidate duplicated web helpers (`formatCents`, `SectionLabel`, `asRecord`, ...) into `lib/format.ts` / shared UI | `web/src/lib`, `web/src/components/ui` | S |
| 9 | Wrap `<RouterProvider>` in `web/src/main.tsx` with an outer ErrorBoundary that calls `reportClientError` | `web/src/main.tsx` | XS |
| 10 | Add `_test.go` files to `internal/ingest` and `internal/postgres` | those packages | S |

---

## 6. Feature proposal: **Budget-aware cost governance + pipeline kill-switch (make `budget_policies` real)**

### The gap
The `budget_policies` table has existed in
`migrations/000001_initial.up.sql` (`max_run_cost_cents`,
`max_thread_cost_cents`, `kill_switch_threshold`, `enabled`) since day
one, but **no code reads or enforces it** — only migrations and design
docs reference it. Meanwhile the discovery loop is default-on
(`ENABLE_BACKGROUND_JOBS=true`), Engineer v2 dispatches OpenCode
sessions that hit real LLM providers plus Modal sandboxes, and Council
in prod requires OpenAI + Anthropic + Gemini simultaneously. Today the
only cost signal is `/api/v1/admin/metrics` returning 24h/7d totals;
an operator watching a runaway loop has no in-app lever short of
`docker compose down` or unsetting env vars. `engineer2/budget.go`
enforces per-session caps (good) but nothing enforces global / thread /
proposal spend, and nothing pauses the automation loop when a
threshold trips.

### Proposal
Wire the existing `budget_policies` table end-to-end and add a global
pipeline pause switch that the automation loop, jobs manager, and
engineer dispatchers respect.

**Store + policy engine (`internal/budget/` — new package)**
- `Evaluator` loads active policies (global → thread → proposal
  precedence), consumes rolling spend snapshots from
  `experiments.cost_cents`, `engineer_iterations.cost_cents`, and
  `llm_runs` (needs `input_cost_cents` / `output_cost_cents` computed
  via a per-model price table in a new
  `internal/providers/pricing.go`), and returns
  `Decision{Allow|Warn|Block, Reason, PolicyID}`.
- `AutomationState` single-row table via new migration 000039:
  `paused_at`, `paused_by`, `paused_reason`, `resumed_at`. The
  kill-switch flips this row.

**Enforcement points**
- `internal/automation/discovery.go#runCycle` — first line checks
  `automation_state.paused_at`; skip the cycle when paused. Then call
  `budget.Evaluator.CheckGlobal(ctx)` before the Architect / Council /
  Engineer stages so an over-budget global policy short-circuits the
  expensive stages first.
- `internal/jobs/manager.go#executePersisted` — before invoking a
  handler, ask the evaluator for the workflow_kind's stage. Blocked →
  mark the run `blocked_budget` with `failure_class="budget"` (reuses
  the failure-taxonomy plumbing from migration 000029), lighting up
  existing operator UIs.
- `internal/engineer2/dispatcher.go` and `internal/engineer/service.go`
  — evaluate the resolved thread and proposal policies before
  launching. Denials become `preflight_error` responses matching the
  existing `PreflightError` pattern.
- `internal/providers/{openai,anthropic,gemini,...}_analysis.go` —
  after each call, persist per-run cost via a new `llm_runs.cost_cents`
  column, computed from the price table.

**Operator API + UI**
- `POST /api/v1/admin/pause` and `POST /api/v1/admin/resume`
  (admin-token gated, emit `audit_events` with actor from
  `api.OperatorNameFromContext`).
- `GET/POST/PUT /api/v1/admin/budget-policies` CRUD, plus
  `GET .../{id}/utilization` returning
  `{spent_cents, cap_cents, window, projected_burn_rate_cents_per_hour}`.
- Broker topic `budget` (add to `internal/live/broker.go`) — publish on
  threshold-cross so the dashboard flashes a banner within seconds.
- New web route `web/src/routes/budgets/index.tsx` (list + edit form),
  plus a persistent "Pipeline paused" banner in `routes/__root.tsx`
  driven by `useLiveSubscription("budget")`.
- Dashboard tile: `cost_last_24h / daily_cap` burn-rate gauge in
  `routes/dashboard/index.tsx`.

**Migration surface**
- 000039: `automation_state` singleton; `llm_runs.cost_cents BIGINT`;
  `budget_policies` gets `window_seconds`, `soft_limit_cents`,
  `hard_limit_cents`, and an index on `(scope, scope_ref, enabled)`.
- `scripts/seed.sql`: one representative global policy
  (`hard_limit_cents = 50000` weekly, `enabled=false` by default so
  tests are unaffected).

### Impact
- Operators can set a daily / weekly spend ceiling and stop worrying
  about a bad prompt-loop turning into a $500 overnight bill; the
  loop pauses itself.
- One-click emergency pause replaces `docker compose down` — safer,
  auditable, resumable, and it flows into `audit_events` so
  post-mortems have a real trace.
- Turns existing `cost_cents` + `llm_runs` telemetry into a control
  surface instead of a passive dashboard, and unblocks per-thread
  quotas that Strategic Council can later target automatically.

### Rough effort
**M — ~1.5 weeks.** Enforcement points are already well-isolated (jobs
manager, discovery loop, engineer dispatch), the DB schema mostly
exists, and the operator-token / audit-event / live-broker plumbing is
reusable. Bulk of the work is the price table, the policy evaluator
with test coverage, and one new operator screen.

### Non-goals
- Not a full FinOps allocation model (per-user chargeback, cost
  forecasting, ML-based anomaly detection).
- Not renegotiating provider pricing or adding new compute providers.
- Not auto-tuning thread allocation from budget signals (Strategic
  Council follow-up).
- Not intercepting mid-flight LLM streams to abort — enforcement is at
  pre-dispatch + post-run rollup boundaries only.

### Alternatives considered
1. **OpenTelemetry tracing across the pipeline** — OTel spans from
   ingest → scout → architect → reviewer → engineer2 → chronicler so
   operators can view a single Gantt for one paper's lifecycle. Closes
   an observability gap but does not stop runaway spend.
2. **Reviewer-owned reproducibility gate on published reports** —
   automatic re-run of a completed experiment in a second isolated
   workspace with a hash-diff on `outputs/eval.json` before Chronicler
   publishes. Touches `internal/chronicler/` +
   `internal/engineer/reviewed_launch.go`.
3. **Structured cost forecast for pending proposals** — Architect
   emits an estimated `cost_forecast_cents` on proposal draft based on
   prior experiments in the same thread; Council uses it to weight
   approval; operator UI shows a proposals-to-be-approved-this-week $
   commitment.

---

*Auto-generated daily audit. Source subagent passes: backend Go,
web frontend, DB / security / CI, architecture. Read-only —
no source files were modified during the audit itself.*
