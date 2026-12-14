# Daily Audit — 2026-12-14

**Scope:** full-repo correctness, security, frontend, infra, and feature-gap review.
**Method:** five parallel review forks over Go backend, admin/auth surface, React
frontend, DB/migrations/tests/docs, and feature-opportunity scan. All read-only.
**Repo state:** `claude/happy-franklin-ggkdmk`, clean worktree. Last commits
2026-06-08 (≈6 months idle). 60k LOC Go (154 files, 92 tests), 110 TS/TSX files,
38 migrations.

## Executive summary

- **4 important bugs** that can deadlock, hang shutdown, or leak file descriptors
  in production, plus **1 critical SSRF** and **1 fail-open admin-auth misconfig**.
- **Noticeable doc drift:** CLAUDE.md is 9 migrations behind and omits the entire
  engineer-v2 schema surface (operator_tokens, engineer_sessions, critic_reviews, …).
- **CI coverage regressed**: five consecutive "disable e2e / disable engineer sessions"
  commits on 2026-06-08 left engineer2 covered only by the legacy v1 path in e2e.
- **One recommended feature:** thread-level cost rollup and budget enforcement
  (medium effort, closes a real loop between Strategic Council plans and actual spend).

Severity totals across forks: **6 important**, **9 pre_existing**, **7 nit**.

## Important findings (ranked)

1. **SSRF via `extractPDFURL` → `downloadPDF`** —
   `internal/fulltext/service.go:181,233`. Admin-triggerable
   `POST /api/v1/admin/research-items/{id}/hydrate-full-text` passes
   `metadata.pdf_url` straight to `http.NewRequestWithContext` with the default
   redirect-following client and no scheme/host allowlist. An upstream
   discovery source or doctored import can point at `http://169.254.169.254/...`
   or a public 302 → internal redirect and have the response stored as an
   artifact. **Fix:** pin scheme=https, blocklist RFC1918/metadata IPs, disable
   or validate redirects.

2. **Admin routes fail *open* when `OPERATOR_ADMIN_TOKEN` is empty** —
   `internal/httpserver/router.go:194-197`. The middleware is only installed
   when `adminToken != ""`; the "fail-closed 503" branch inside
   `requireAdminToken` (L38-43) is dead code. Deploying "DB-tokens only"
   silently removes the gate entirely. **Fix:** install the middleware
   unconditionally; let it decide open/closed.

3. **TTL cache deadlock on panic** —
   `internal/cache/ttl.go:57-67`. If `load(ctx)` panics, `inflight` is never
   cleared and `close(ch)` never runs. One panic in the control-plane overview
   loader permanently stalls every future `GetControlPlaneOverview` across all
   operator tabs. **Fix:** `defer` the state restore and channel close.

4. **Discovery loop advertises `manifest_published=true` without rebuilding
   manifests** — `internal/automation/discovery.go:107,269`. `manifestRebuild`
   is a required dependency but never invoked inside `runCycle`. Operators
   trust stale manifests indefinitely. **Fix:** wire `manifestRebuild` into the
   final cycle stage (and add a unit test that fails if it's unreferenced).

5. **Workspace copy leaks fds** —
   `internal/engineer/workspace.go:287-304`. `copyDir` uses
   `defer sourceFile.Close()` / `defer targetFile.Close()` inside the `WalkDir`
   callback; deferred closes accumulate until the whole walk returns. Copying
   a template with thousands of files hits ulimit mid-copy, aborting workspace
   materialization. **Fix:** inline the close or hoist copy into a helper that
   returns per-file.

6. **Dispatcher shutdown hang** —
   `internal/engineer2/dispatcher.go:316,146-152`. `reserveExperiment` creates
   a `done` channel that only `runSupervisedSession`'s goroutine closes; an
   error between reservation and launch racing `Stop(ctx)` leaves Stop blocked
   on a channel nobody closes. **Fix:** close `done` in the reservation
   unwind path, or tie it to the reservation lifetime with `defer`.

7. **Broker drop-handler deadlock** —
   `internal/live/broker.go:149-156,198-200`. `onDrop` is invoked while
   `Publish` holds the write mutex; any drop handler that calls back into
   `b.Stats()` or `Subscribe` deadlocks the broker. **Fix:** release the lock
   before calling user handlers (or run them on a goroutine).

8. **Engineer2 e2e disabled wholesale** —
   `.github/workflows/e2e.yml:48` sets `ENGINEER_SESSIONS_ENABLED: "false"`.
   The 5,501-LOC newest feature surface (engineer2) is covered by e2e only via
   the legacy v1 path. **Fix:** re-enable in a dedicated e2e job with the
   Chromium headless-shell fixtures the recent CI commits introduced.

## Pre-existing / notable

**Backend**
- `internal/jobs/manager.go:468-500` — no panic recovery around `executeMemory`;
  a handler panic pins the job at `StatusRunning` forever.
- `internal/engineer/reviewed_launch.go:420-442` and
  `internal/workspace/hydrate.go:86` — subprocess calls (`git clone`,
  `git log`, `git format-patch`) pass DB/feed-derived args without a `--`
  terminator. A SHA or repo URL beginning with `-` is parsed as a flag
  (overlaps with security SSRF/arg-smuggling family).
- `internal/engineer2/supervisor.go:143-146` — `promptErrCh` goroutine's
  `DispatchPendingPrompt(ctx)` is never waited on at shutdown; orphaned
  prompt dispatches race restart on the same session.
- `internal/engineer2/session.go:634-642` — `ObserveTurn(tokensIn, tokensOut, …)`
  ignores both token params; future token-based budget caps have nothing to
  read from `BudgetState`.
- `internal/automation/discovery.go:221-275` — any single stage error returns
  early; downstream stages skipped for the whole interval. No circuit-breaker.
- `internal/api/handlers.go:172-187` — `decodeJSONBody` has no
  `http.MaxBytesReader` cap: multi-GB JSON OOMs the process.
- `internal/research/operator_control.go:1107-1118` —
  `appendCreatedCursorClause` fmt-sprintf's column names into SQL. Current
  callers pass literals; the pattern invites a future SQLi on refactor.

**Security / auth**
- `internal/api/live.go:21-45` — `/api/v1/ws` has no admin-token gate; any
  localhost process can subscribe to all 17 broker topics. Payloads are
  ID-only so severity is bounded, but gating is the right posture.
- `internal/api/auth_validator.go:36-37` — env-fallback token logs as
  operator name `"env"`; audit trail can't distinguish bootstrap/CI from a
  human abusing a leaked shared secret.
- `GET /api/v1/artifacts/{id}/content` is unauthenticated
  (`internal/httpserver/router.go:160-162`). Fine single-node; a data-exposure
  bug the first time this ships behind a shared host.
- `internal/opencode/supervisor.go:88-91,202-212` — child stdout/stderr piped
  through `slog.Debug`. If opencode ever echoes env at startup, the password
  leaks into debug logs. Prefer credential file or stdin.
- `internal/httpserver/router.go:84-97` — CORS allow-list matches hostname
  only, not port. Fine for dev, worth tightening.

**Frontend**
- `web/src/routes/dashboard/index.tsx:56`,
  `web/src/routes/manifests/index.tsx:40`,
  `web/src/routes/council/index.tsx:68` — `/api/v1/control-plane/overview`
  fetched via `fetchApi<T>` despite `ControlPlaneOverviewSchema` existing
  (`web/src/lib/schemas/overview.ts:3`). Schema boundary is bypassed; shape
  drift becomes a silent `undefined` read.
- `web/src/lib/format.ts:84-94` — `formatApiError` maps ~9 codes; backend
  emits >50. Operators see raw codes for revoke/token/pause/dispatch errors.
- No per-route `errorComponent`; `web/src/router.tsx` relies solely on the
  top-level `ErrorBoundary`. One bad search param kills the shell.
- `web/src/routes/admin-tokens/index.tsx:206` — revoke fires on first click,
  no confirmation; same page renders the raw issued token under an
  `amber` card with no `role="dialog"` / focus trap.
- `web/src/routes/admin-tokens/index.tsx:24` throws a plain `Error` instead
  of `ApiError`; `formatApiError` can't map it.
- Engineer-sessions routes use `refetchInterval: 5_000` with no
  `useLiveSubscription` and no `engineer-sessions` broker topic exists.
- `web/e2e/golden-path.spec.ts` covers 7 old surfaces; **zero** e2e for
  `/experiments`, `/experiments/$`, `/engineer-sessions`,
  `/engineer-sessions/$`, `/proposals/$`, `/admin/tokens`, `/discovery`.
- CLAUDE.md claims 17 live topics; broker actually publishes 16
  (no engineer-sessions / engineer-iterations topic).

**DB / migrations**
- `migrations/000038_git_artifact_kinds.down.sql` deletes all
  `git_log` / `git_format_patch` artifact rows on rollback — silently
  destructive. Unique pattern vs. every other down.
- `migrations/000031_engineer_sessions.down.sql` narrows CHECK constraints
  back to the 000030 vocabulary without first removing rows that violate the
  narrowed set; rollback fails hard once data exists. Not documented.
- 7 env vars read in `internal/config/` but undocumented in `.env.example`
  (`LOCAL_CAPABILITY_*`, `TASTE_OUTCOME_BACKFILL_INTERVAL`).
- `internal/integration/*` tests skip without `AUTOLAB_RUN_DB_INTEGRATION=1`;
  `.github/workflows/test.yml:48-49` doesn't set it. Postgres is wired for
  e2e but not for Go integration tests.
- ~9,200 LOC in `internal/research/{discovery_mesh,manifest_context,
  strategic_council,thread_programs,taste_build4,taste_calibration,
  operator_control}.go` have no companion `_test.go`. Exercised only
  indirectly via the integration suite that doesn't run in CI.
- Engineer2 modules without unit tests: `budget.go`, `review_builder.go`,
  `post_run_supervisor.go`.

**Docs drift**
- `CLAUDE.md` line 68: "migrations 000001–000029". Reality: 000038.
- `CLAUDE.md` line 76: "operator_tokens (migration 000030)" — needs a
  confirmation pass against the actual 000030 content; omits engineer_sessions,
  engineer_iterations, critic_reviews, engineer_tool_calls entirely from
  "Key tables."
- `operator-qa-report-2026-04-17.md` sits at repo root; its sibling
  `operator-qa-report-2026-04-16.md` is in `docs/archive/`.
- `.env.example` exposes `AUTOLAB_ADMIN_DATABASE_URL` but no Go code reads
  it (only `scripts/migrate.sh`). Flag it as a script-only var.

## Nits (don't block anything)

- `migrations/000036_proposals_success_criteria.up.sql:5-7` partial index
  predicate `success_criteria_json IS NOT NULL` is dead-weight (column is
  NOT NULL with default `'{}'`).
- `critic_reviews` and `engineer_tool_calls` lack `updated_at` while every
  other post-29 table has one.
- No `make verify-migrations` target; nothing enforces matched up/down or
  roundtrip apply.
- `internal/engineer2/session.go:1015-1023` — `mustJSON` swallows marshal
  errors and returns `{}`; audit payloads can silently blank.
- `web/src/lib/api-client.ts:155-161` — `fetchApiParsed` rewrites every
  shape-mismatch into a 400 `contract_violation`, losing real HTTP status.
- `web/src/lib/api-client.ts:79-81` — `X-Operator-Token` sent on diagnostic
  GETs (`/admin/live-stats`, `/admin/metrics`) that ignore it. Scope it down.
- `web/src/routes/admin-tokens/index.tsx:60-68` — `handleCopy`'s error state
  never auto-clears, only the success state does.

## Patterns to watch

- **Panic safety is spotty across async surfaces** (TTL cache, in-memory
  jobs, supervisor side-goroutines). A project-wide `go` helper that wraps
  work in `defer recover()` + structured log would catch future instances.
- **Subprocess invocations rarely use `--`** before DB- or feed-derived
  values (`git clone`, `git log`, `git format-patch`, `nvidia-smi`, `sysctl`).
  A one-off lint or helper would make the safe shape the default.
- **"Required but never called" dependencies.** `manifestRebuild` is the
  clearest — the nil-check pattern obscures dead wiring. A test that holds a
  mock and asserts it was invoked per cycle would catch this family.
- **`context.Background()` on cleanup paths** means shutdown cannot interrupt
  long terminations. `jobs.completionContext` is the right pattern — generalize.
- **Reserve → run → release ladders** repeat with subtly different unwind
  paths across dispatchers; invites future off-by-one leaks.
- **Zod boundary is adopted inconsistently.** Several high-traffic routes
  still take raw generics instead of calling `fetchApiParsed`.

## Feature recommendation

### Thread-level cost rollup and budget enforcement

**Why now.** Strategic Council already writes `target_budget_cents`,
`max_parallel_experiments`, and `dispatch_policy` to `thread_allocations`,
and experiment runs faithfully record `cost_cents`. But the loop closes
nowhere: `/api/v1/threads` and `ThreadDetail`
(`internal/research/thread_programs.go:146`) expose the *target* budget with
no *actual spent*, no remaining, no burn rate. The engineer2 session budget
guard (`internal/engineer2/budget.go`) only enforces per-session caps;
`target_budget_cents` from the allocation is never consulted before launch.
With engineer2 now default-dispatched (commit `a29e868`) and session cost
steadily growing, this is the cheapest next step that both improves operator
value and tightens autonomy safety — the "cross-cutting prerequisite" the
convergence plan flags before pushing autonomy further.

**Shape.**

- **Data:** add a `thread_cost_rollups` SQL view (or materialized view
  refreshed by the automation loop) joining `experiment_runs` →
  `experiments` → `research_threads`, exposing
  `(thread_id, lifetime_cents, 7d_cents, 24h_cents, last_run_at)`. Include
  engineer2 `engineer_sessions.total_cost_cents` in the sum so the number
  matches reality.
- **API:** extend `ListThreads` and `ThreadDetail` payloads
  (`internal/api/handlers_threads.go`, `internal/research/thread_programs.go`)
  with `spent_cents`, `budget_used_percent`, `budget_remaining_cents`; add
  `GET /api/v1/admin/budgets/portfolio` for the dashboard.
- **Enforcement:** pre-launch guard in the engineer dispatcher
  (`internal/engineer2/dispatcher.go` + `internal/engineer/service.go`) that
  rejects launches when `spent >= target_budget_cents` and marks the thread's
  effective `dispatch_policy` as `hold` with a new
  `failure_class="thread_budget_exhausted"`. A periodic sweeper in
  `internal/automation/` emits an audit event and `live` broker signal when
  a thread crosses 80% / 100%.
- **UI:** progress bars on `web/src/routes/threads/index.tsx`; a "Budget
  health" strip on the dashboard. The existing `thread_allocation_overrides`
  endpoint already gives operators the unstick path — wire a "raise budget"
  affordance into the thread detail page.

**Risks / open questions.** Historical runs predating engineer2 may not
have accurate `cost_cents` — ship a one-shot backfill or treat anything
below threshold as zero. Portfolio tiers have no default budget — needs a
seed migration with sane defaults (moonshot/core/micro). Hard-pause
behavior needs an operator kill-switch env flag during rollout.

**Effort:** Medium. One migration + view, ~300 lines of Go
(rollup + guard + sweeper), ~200 lines of TSX, modest test surface.
Deliverable in roughly one focused week.

## Suggested next actions

1. **Today-sized:** patch SSRF (#1), fail-open admin gate (#2), and TTL
   cache deadlock (#3). All three are small, isolated, and high-value.
2. **This week:** wire `manifestRebuild` into the discovery cycle (#4) and
   re-enable engineer2 e2e (#8). The CI regression masks the newest surface
   area entirely.
3. **Housekeeping:** refresh `CLAUDE.md` migration list + Key tables, move
   `operator-qa-report-2026-04-17.md` to `docs/archive/`, add
   `make verify-migrations`.
4. **Medium-term:** start the thread-level cost rollup feature (above).

---

*Generated by the daily audit routine. Prior reports live under
`docs/audits/`. Source transcripts for each review fork are in the session's
scratchpad.*
