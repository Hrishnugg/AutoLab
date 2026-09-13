# AutoLab Daily Audit — 2026-09-13

**Baseline commit:** `a1afd1e` (Merge PR #14: engineer-v2-slice4c-signal-lifecycle)
**Reviewer:** Automated daily audit routine
**Audit scope:** Full repository — backend Go, React operator UI, infrastructure & data model, roadmap.

---

## 1. Executive summary

Build health is **green**: `go vet`, `gofmt`, `go test ./...` (40 packages), `make web-lint`, `make web-test`
(91 tests) all pass on the current `main`. No secrets are committed and no `TODO/FIXME` markers exist in
`internal/` or `cmd/`.

Three areas need attention before the next merge window:

1. **Backend: shutdown/panic safety in the newly-activated `engineer2` dispatcher.** A goroutine with no
   `recover` and a `Stop()`-vs-reservation race can either crash the whole process or wedge shutdown until
   OS socket close. Highest-priority fix.
2. **Frontend: stale session detail + refetch storms on the experiment detail page.** The engineer sessions
   drilldown never refetches the session record; the experiment detail page fans out an invalidate on every
   unrelated experiment/proposal/thread/audit event.
3. **Docs & env drift.** `CLAUDE.md` still claims migrations end at 000029 (actual: 000038) and 13 seed
   tables (actual: 23); `README.md`'s "admin fails closed with 503" statement contradicts the router; seven
   `LOCAL_CAPABILITY_*` / `TASTE_OUTCOME_BACKFILL_INTERVAL` env vars read by config are absent from
   `.env.example`.

Details, along with a proposed major feature (**Portfolio Cost Governance**), follow.

---

## 2. Build & test status

| Check | Command | Result |
| --- | --- | --- |
| Go vet | `go vet ./...` | ✅ pass |
| Go format | `gofmt -l .` | ✅ pass (no diff) |
| Go tests | `go test ./...` | ✅ 40/40 packages, ~15s |
| Web lint | `make web-lint` | ⚠ 0 errors, **22 warnings** (all `react-hooks/exhaustive-deps`) |
| Web tests | `make web-test` | ✅ 27 files, 91 tests, Vitest 4.1.4 |
| Migrations | `ls migrations/*.up.sql` | ✅ 38 sequential (000001–000038), each paired with a down file |

Notes:
- `make lint` cold-starts trip the Go 1.25.5 module download; running `go vet` + `gofmt -l .` directly is
  <60s and equivalent.
- `make web-lint` / `make web-test` do not `npm ci` if `web/node_modules` is missing — first invocation from a
  clean checkout errors on ESM resolution. Consider an install-if-missing guard.

---

## 3. Backend Go findings (`internal/`, `cmd/`)

### 3.1 Critical

1. **`Dispatcher.Stop()` can hang on an in-flight reservation placeholder.**
   `internal/engineer2/dispatcher.go:316`, `:146-152`. `reserveExperiment` inserts a
   `dispatchedSession{cancel: no-op, done: make(chan struct{})}` placeholder. If `Stop()` runs between the
   reservation and the placeholder being overwritten by `runSupervisedSession` (line 332), `Stop` reads the
   placeholder, calls the no-op `cancel`, then blocks on a `done` channel that nothing closes — shutdown
   deadlines get silently consumed.
2. **`go func` in `runSupervisedSession` has no `recover`.**
   `internal/engineer2/dispatcher.go:335-341`. Any panic in `Supervisor.Run` (nil-deref, OOB, ingest handler
   type assertion) crashes the entire backend process. Compare with `internal/jobs/manager.go:301`, which
   wraps every job handler in `defer func() { recover() ... }`. This is the highest-risk single line given
   how new/large `engineer2/supervisor.go` is (594 lines, event-driven, `sync.Mutex` + channels).
3. **Detached `context.Background()` compounds (1).**
   `internal/engineer2/dispatcher.go:327,342`. The goroutine intentionally decouples from the request ctx
   (`_ = ctx`). If the placeholder race in (1) fires, the goroutine has no upstream cancellation and
   survives indefinitely.

### 3.2 Notable warnings

- **`fmt.Sprintf` with no verbs** — `internal/engineer2/post_run_supervisor.go:266`. Strict `printf` linting
  will flag it.
- **`err == pgx.ErrNoRows` (not `errors.Is`)** — `internal/research/engineer_contracts.go:571`. If the
  driver error is ever wrapped, `scanEngineerSessionOperatorSummary` silently returns "found" with a zero
  row. Grep across `internal/research/` for other sites.
- **Fragile error-message match** — `internal/engineer/service.go:504`:
  `strings.Contains(err.Error(), "no active run found")` inside `Rerun`. Any text change breaks Rerun in a
  way tests don't catch. Introduce `var ErrNoActiveRun = errors.New(...)`.
- **`Rerun` assumes `detail.Runs[0]` is newest** — `internal/engineer/service.go:528-529`. Ordering not
  confirmed in `GetExperimentDetail`; if ever reversed, `ParentRunID` ancestry is inverted.
- **WebSocket read goroutine can wedge on a blocking send** — `internal/api/live.go:78`. The second
  `subscriptionUpdates <- subscription` after the drain-then-send block is unguarded; if the outer loop has
  already returned via `r.Context().Done()`, the send blocks until deferred `conn.Close()` unblocks
  `ReadJSON` — but if the goroutine is past ReadJSON, the send leaks until OS socket close.
- **Manual row-iterator close** — `internal/research/metrics.go:59,65,103,113`. Correct today, but any
  future early return between `Scan` and manual `Close()` leaks a connection. Prefer `defer`.
- **Middleware assumes `handler != nil`** — `internal/httpserver/router.go:45`. The pre-check on line 38
  only fires when both envToken is empty AND handler is nil; a future rewire with a nil handler nil-derefs.
- **`RecordClientError` never closes `r.Body`** — `internal/api/handlers_admin.go:46`. Chi's timeout
  middleware normally reaps it, but `defer r.Body.Close()` is the standard.
- **No test for `Dispatcher.Stop` racing with an in-flight `Dispatch`** —
  `internal/engineer2/dispatcher_test.go` only exercises the happy Dispatch path.

### 3.3 Positive observations

- Zero SQL string interpolation of user-supplied values; every sampled `s.db.Query` uses bind params.
- `defer rows.Close()` used at ~55 of 57 iterator sites.
- Per-operator token auth uses `subtle.ConstantTimeCompare` for env fallback and `sha256(raw)` for stored
  tokens; raw returned exactly once from `IssueAdminToken`.
- `redactSecrets` in `handlers_admin.go` scrubs bearer/api-key/password patterns from telemetry.
- `live.Broker.Publish` uses non-blocking sends under lock with a `dropped` counter — a stalled subscriber
  cannot back up producers.
- `Session.submitPostRun` uses `select { case ch <- x: default: ErrPostRunBacklogged }` — correct
  backpressure.
- Consistent structured `slog` with typed key/value pairs; no `fmt.Println` or bare `log.Printf` in
  production paths.
- No `TODO/FIXME/XXX/HACK` anywhere in `internal/` or `cmd/`.

---

## 4. Frontend findings (`web/src/`)

### 4.1 Critical

1. **Stale engineer-sessions detail page.** `web/src/routes/engineer-sessions/$sessionId.tsx:29-33` plus
   `web/src/lib/use-engineer-session.ts:40`. `useEngineerSessionDetail(sessionId)` refetches only when
   `poll` is true; the caller derives `poll` from `session?.status === 'running'`, but the session record
   itself is frozen after first fetch and has no `useLiveSubscription`. Session completing on the backend
   never propagates; if it was already `completed` at first paint, subsequent live changes never appear.
2. **Un-caught `navigator.clipboard.writeText`.**
   `web/src/components/panels/engineer-session-panel.tsx:168` —
   `onClick={() => void navigator.clipboard?.writeText(value)}`. `void` doesn't swallow rejection; insecure
   origins or denied permissions escape to `window.onunhandledrejection` and can flood `POST /client-errors`
   if it loops. Mirror the `try/catch` in `admin-tokens/index.tsx:60-68`.
3. **Un-validated inline fetches on experiment detail.**
   `web/src/routes/experiments/$experimentId.tsx:114-125`. Raw `fetchApi<{proposal:{proposal:{title...}}}>`
   with no zod. Shape drift crashes at `proposalData.proposal.proposal.title` (line 167-179) with no
   route-level ErrorBoundary funneling into `formatApiError`. Move onto `fetchApiParsed` + a schema and
   collapse the duplicated `proposal.proposal` wrappers.
4. **Refetch storm from over-broad live subscription.**
   `web/src/routes/experiments/$experimentId.tsx:99-111` subscribes to `experiments`, `proposals`, `threads`,
   `artifacts`, `audit` plus an experiment ref. `registrationMatchesUpdate`
   (`web/src/lib/live-updates.tsx:476`) short-circuits on any topic match, so every unrelated
   experiment/proposal/thread/audit event invalidates this experiment's cache. Under many concurrent
   experiments this causes a refetch storm.

### 4.2 Notable warnings

- Admin token is sent on `/api/v1/admin/*` but artifact content is opened via `<a target="_blank">`
  (`web/src/routes/artifacts/$artifactId.tsx:121-128`), which sends no header. If artifact content is
  admin-gated it 401s; if not, the auth story is inconsistent. Decide and document.
- On socket `onopen`, `web/src/lib/live-updates.tsx:242-252` invalidates every active subscription's query
  keys directly. Combined with (4), a routine reconnect ripples across every mounted route. Consider
  `queueQueryKeys` (which dedupes/throttles) instead of `invalidateQueryKeys`.
- Fresh `filters` object per render is used as `useCallback` dep + react-query `queryKey` at
  `web/src/routes/experiments/index.tsx:32-45`, `audit/index.tsx:33`, `llm/index.tsx:73`,
  `taste/index.tsx`, `entities/index.tsx`, `council/index.tsx`, `artifacts/index.tsx` — the 22 lint
  warnings. `useMemo` sweep would clear them in one PR.
- Table rows on `experiments/index.tsx:133-141` handle `Enter` but not `Space`, and `<tr>` lacks
  `role="button"`. Screen readers announce it as a table row.
- `admin-tokens/index.tsx:36-70` has no `useLiveSubscription` — sibling operators' issues/revokes stay
  stale until manual refetch. `revealedToken.token` has no auto-dismiss; a 60-second timer would tighten
  the exposure window.
- Remaining `as unknown` casts bypassing zod: `web/src/routes/manifests/$manifestId.tsx:61`,
  `threads/index.tsx:186,190`, `proposals/index.tsx:240`.
- Every `web/src/lib/schemas/engineer.ts:5-24` schema uses `.passthrough()` — looser boundary than other
  domains; new server fields sneak through untyped.
- Cleanup-effect lint warning at `web/src/lib/live-updates.tsx:319-322` — copy
  `delayedEntryTimersRef.current` into a local variable inside the effect for robustness.

### 4.3 Positive observations

- `fetchApiParsed` + `ApiError.code === 'contract_violation'` funnel is well-formed.
- `web/src/lib/live-updates.tsx` throttle-and-batch pipeline, hidden-tab visibility flush, exponential
  backoff with jitter, and stable `connectRef` are careful and correct.
- Operator-tokens page never re-fetches the raw token (matches `/lib/schemas/operator-tokens.ts:20-23`).
- No `dangerouslySetInnerHTML`, `as any`, `@ts-ignore`, or stray `console.log` in `web/src`.
- Telemetry (`web/src/lib/telemetry.ts:15-23`) rate-limits to 1/sec — contains ErrorBoundary render loops.
- Route-level `ErrorBoundary` captures `componentStack`, forwards to `formatApiError`, and reset triggers
  `queryClient.invalidateQueries()`.

---

## 5. Infrastructure & data-model findings

### 5.1 High

1. **`CLAUDE.md:68` migration count stale.** Claims "000001–000029"; actual highest is
   `000038_git_artifact_kinds`. `AGENTS.md:74` and `README.md:9` correctly say 000038 / "38 numbered SQL
   migrations". Bump the range and refresh the "Migration 000029" prose to mention 000030–000038
   (operator tokens, engineer sessions/iterations/tool_calls, critic reviews, workspace/git-sha columns,
   success criteria, git-artifact kinds).
2. **`README.md:24` contradicts code on admin-token gating.** Claims admin routes "fail closed with
   `503 admin_token_not_configured`" when no token is set. `internal/httpserver/router.go:194-197`
   installs `requireAdminToken` only when `adminToken != ""`; empty token → admin group runs with **no**
   middleware and writes are open. As a secondary issue, the 503 branch inside `requireAdminToken`
   (`router.go:38-43`) is unreachable via the standard router path. Real operational-security surprise.
3. **Env-var drift — 7 vars read by `internal/config/config.go` are absent from `.env.example`:**
   `LOCAL_CAPABILITY_AUTO_DETECT`, `LOCAL_CAPABILITY_GPU_CLASSES`, `LOCAL_CAPABILITY_MAX_BUDGET_CENTS`,
   `LOCAL_CAPABILITY_MAX_CPU`, `LOCAL_CAPABILITY_MAX_MEMORY_MIB`, `LOCAL_CAPABILITY_MAX_RUNTIME`,
   `TASTE_OUTCOME_BACKFILL_INTERVAL`. All optional but undiscoverable via the canonical env surface.

### 5.2 Medium

4. **`CLAUDE.md:78` seed-fixture count stale.** Claims 13 tables; actual TRUNCATE list is 23. `README.md:10`
   is correct.
5. **No `CREATE INDEX CONCURRENTLY` anywhere in 38 migrations.** Non-issue on fresh boots, but
   `000034_experiments_workspace`, `000035_experiment_runs_git_iteration`,
   `000036_proposals_success_criteria`, `000037_engineer_tool_calls` build indexes on existing tables and
   take `ACCESS EXCLUSIVE` locks. `scripts/migrate.sh:191-203` wraps each migration in a txn, which is
   incompatible with `CONCURRENTLY`. Track the trade-off.
6. **`make ci` ≠ CI job.** `.github/workflows/test.yml` also runs `go mod tidy` (fails on drift),
   `go build ./...`, and `npx tsc -b` for the frontend; `make ci` skips all three. A green local `make ci`
   can still fail CI on a missing tidy or TS type error. Add `tidy-check` and `web-typecheck` targets.

### 5.3 Low

7. `.env.example` duplicates KIMI_* and MOONSHOT_* aliases with the same effective value; config prefers
   `MOONSHOT_*` first. Comment or drop one to reduce confusion.
8. CI action pins diverge: `test.yml` uses `@v4/@v5/@v4`; `e2e.yml` uses `@v5/@v6/@v5`. Align, or add a
   `dependabot.yml` grouping.
9. `e2e.yml` depends on `google-chrome` shipping in `ubuntu-latest`. If the runner image drops Chrome, the
   job fails without a fallback. Add a step gated on `google-chrome --version` exit code.

### 5.4 Positive observations

- Numbering is clean: all 38 up files pair 1:1 with down files; no gaps.
- No unsafe DDL: no `DROP TABLE/COLUMN/INDEX/CONSTRAINT/TYPE/FUNCTION/VIEW` without `IF EXISTS`; no
  `DROP COLUMN` at all.
- Every `ADD COLUMN … NOT NULL` carries an explicit `DEFAULT` (18 sites checked in 000012, 000016, 000017,
  000018, 000019, 000020, 000026, 000029, 000036…).
- `.env.example` is placeholder-only — every `*_KEY/*_TOKEN/*_SECRET/*_PASSWORD` (including
  `OPERATOR_ADMIN_TOKEN`) is empty; no `.env` tracked in git.
- `scripts/migrate.sh` is solid: SHA-256 checksummed migration tracking (`schema_migrations`),
  advisory-lock (26041936) around apply, and a `migrate audit` mode that dumps a fresh-build canonical
  schema and diffs against live.
- `internal/config/config.go` parse helpers validate ranges (`parsePositiveInt`,
  `parseOptionalPositiveInt64`, `parseOpenAIReasoningEffort`, `DB_MIN_CONNS <= DB_MAX_CONNS` on line
  211-213).
- 17 live topics claim in `CLAUDE.md:61` is accurate (`TopicControlPlane`…`TopicMemory` in
  `internal/live/broker.go:15-31`).

---

## 6. Recommended next-day follow-ups (ranked)

1. Wrap the `runSupervisedSession` goroutine in `defer func(){ recover() }()`
   (`internal/engineer2/dispatcher.go:335`). One-line change, largest safety win.
2. Fix the placeholder / `Stop()` race — either two maps (reservations vs running) or a placeholder whose
   `done` is already closed and a `session != nil` check in `Stop`. Add
   `TestDispatcherStopDuringInitialization`.
3. Doc PR: update `CLAUDE.md` migration count (000038), seed-fixture count (23), and refresh the
   README admin-token paragraph to match reality.
4. Append the 7 missing env vars to `.env.example` under a commented `LOCAL_CAPABILITY_*` / `TASTE_*`
   block.
5. Add `useLiveSubscription` (or a visibility-gated `refetchInterval`) to
   `engineer-sessions/$sessionId.tsx` and `admin-tokens/index.tsx`.
6. Narrow the experiment-detail live subscription to refs-only to stop the invalidate fan-out; convert the
   two inline `fetchApi<{proposal…}>` / `fetchApi<{thread…}>` calls to `fetchApiParsed`.
7. `useMemo` sweep across the 22 `react-hooks/exhaustive-deps` warning sites.
8. Add `tidy-check` and `web-typecheck` targets to `Makefile`, fold into `make ci` so local ≡ CI.
9. Migrate `err == pgx.ErrNoRows` to `errors.Is`; introduce `var ErrNoActiveRun = errors.New(...)` and
   replace the `strings.Contains` check in `Rerun`.
10. Guard `make web-lint` / `make web-test` with `npm ci` when `web/node_modules` is missing.

---

## 7. Feature proposal — **Portfolio Cost Governance**

Enforce the strategic Council's `target_budget_cents` per thread as a real, gate-inducing budget.
Add a rolling `thread_cost_ledger` summing LLM + compute cost per thread/portfolio tier, block or human-gate
dispatch when a thread breaches its soft/hard cap, surface live "budget burn" in the operator UI, and route
persistent overruns back into a strategic Council session as a first-class trigger. Ship as one coherent
slice: ledger → enforcement → surface → override.

### Why now
- Convergence plan's "Immediate Next Steps" #1 literally says *"improve run cost accounting, remote
  artifact sync, and operator controls"* and lists *"stronger cost accounting"* as the cross-cutting
  prerequisite before Build 3 (Architect autonomy) or Build 6 (self-improvement).
- The recent commit stream (`a1afd1e`, `efbcd96`, `2702d85`, `8ef9f63`) just activated `engineer2` as the
  default authoring path. It runs OpenCode sessions, iterative Critic loops, and Modal sandbox launches —
  meaning the system now *actually spends real money on real experiments*, not mocks.
- All primitives exist and are wired but disconnected:
  - Migration `000029` gave `thread_allocation_overrides.target_budget_cents`; `effective_thread_allocations`
    already coalesces override/strategic budgets.
  - `strategic/service.go` and `research/strategic_council.go` persist per-thread budget decisions.
  - `experiment_runs.cost_cents` is populated; `/api/v1/admin/metrics` already aggregates 24h/7d snapshots
    (`internal/research/metrics.go`).
- What's missing is the loop:
  `grep -rE "target_budget_cents" internal/engineer* internal/engineer2/ internal/automation/ internal/strategic/scheduler.go`
  returns **zero hits**. Only the per-run `budget_cents` in `internal/engineer/policy.go` is enforced.
  `engineer2/session.go` recognizes a `budget_exceeded` status but nothing feeds it thread aggregates.
- `internal/api/operator_control.go` still returns `notImplemented(w, "prompt versions")` and the operator
  UI has no cost/budget screen despite 17 routes shipped — cost is the last thick gap in the operator
  control plane.

### Sketch of shape
- **Migration 000039**: `thread_cost_ledger` (`thread_id`, `window_start`, `llm_cost_cents`,
  `compute_cost_cents`, `run_count`, `updated_at`) with a covering `(thread_id, window_start desc)` index,
  plus a `budget_events` audit table for cap-hit / gate / override actions.
- **`internal/costledger/`** new package: rollup writer driven by the engineer sync loop
  (`internal/engineer/service.go`, `engineer2/post_run.go`) and the `llmtrace.Persist` boundary. Publishes
  on the live broker under a new 18th topic `thread-costs` so the dashboard cache invalidates in seconds.
- **Enforcement**: preflight in `engineer2/dispatcher.go` and `engineer/reviewed_launch.go` calls
  `costledger.EvaluateThread(threadID) → {ok | soft_warn | hard_block}`. Hard-block emits
  `failure_class="thread_budget_exhausted"` (reusing the taxonomy from Migration 000029) and appends to
  `budget_events`. Soft-warn writes a discovery entry and increments a metric.
- **Council escalation**: automation adds a scheduler that, when a thread crosses hard cap, calls
  `strategic.SchedulePortfolioReview("budget_overrun")` — reusing the round-two-capable Strategic Council
  to decide *raise budget / kill thread / shift budget*. Directly satisfies the "Council can rebalance
  budget across threads" acceptance bar from Build 1 that is still hanging.
- **API + UI**: `GET /api/v1/admin/thread-costs` (paged) and `GET /api/v1/threads/{id}/cost-timeline`;
  new `web/src/routes/costs/` screen (burn-down per thread, portfolio-tier stacked chart, top-spend
  experiments) plus a "Budget" tile on `dashboard` and `threads/$threadId`. Reuse `useLiveSubscription` on
  `thread-costs`. Zod schemas in `web/src/lib/schemas/costs.ts`.
- **Operator override**: `POST /api/v1/admin/threads/{id}/budget-override` (admin-token gated, threads
  `operator_name` into `budget_events`). One-click "raise +50%" and "freeze".
- **Kill-switch**: `BUDGET_HARD_STOP_CENTS` env cap that hard-blocks all engineer dispatch when total 24h
  spend exceeds it — the actual break-glass for real-money runaway.

### Risks / open questions
- **Cost attribution accuracy**: Modal cost reporting lags. Book a pessimistic estimate at launch and
  reconcile on sync (ledger row supports both).
- **LLM cost per thread**: `llm_runs` isn't uniformly tagged by thread today. Some scout/architect calls
  belong to a direction, not a thread. Small backfill via proposal / `workflow_run` parent lineage, and a
  "shared overhead" bucket for direction-scoped LLM cost.
- **False-positive blocks**: an early hard-cap on a moonshot thread could kill it before Council reviews.
  Ship soft-warn first, add hard-block behind `BUDGET_ENFORCEMENT=advisory|block` with `advisory` as the
  two-week default.
- **UI charting**: no chart library is loaded in `web/` today. Either inline SVG spark bars (cheap) or pin
  a small library — align with the glass-UI system in `styles/globals.css`.

### Rough size
**M–L.** ~2 migrations, one new Go package, targeted edits across
engineer/engineer2/automation/strategic, one new UI screen + two tiles, and a Council-trigger wire-up.
Bounded because every primitive already exists — this is a "close the loop" build, not greenfield. Bigger
than the recent one-slice engineer2 tasks; smaller than Build 3 architect-program-ownership.

---

_Report generated by the daily audit routine at 2026-09-13T13:07Z._
