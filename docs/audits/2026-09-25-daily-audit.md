# AutoLab Daily Audit — 2026-09-25

**Branch:** `claude/happy-franklin-ezp17r`
**Head commit:** `a1afd1e` (Merge PR #14 — engineer2 slice 4c signal + lifecycle)
**Method:** four parallel subagents auditing backend Go, React frontend, DB/CI/infra, and product-vision drift. `make test` was run (green, ~15s); `-race` was not.

---

## Executive summary

The Engineer v2 authoring path — the newest, default-on surface — has landed
several correctness-critical concurrency bugs alongside a real
authentication regression in its MCP bridge. On the operator UI the biggest
regression is that the Proposal Review screen's Approve / Request-Revision /
Reject buttons are visually rendered but wired to nothing. On the
infrastructure side, `CLAUDE.md` is stale by eight migrations, `.env.example`
is missing seven live config knobs, and two of the newest migrations are not
idempotent even though `scripts/migrate.sh` re-applies every `.up.sql`.

Recommended priority order for follow-up work:

1. **Backend #1 (`SignalBus.Publish` send-on-closed panic)** — process-crashing.
2. **Backend #4 (MCP bearer opaque half never validated)** — auth bypass.
3. **Frontend #1 (dead Approve/Reject buttons)** — user-visible primary action broken.
4. **Backend #2 (`Dispatcher.Stop` hangs on placeholder `done`)** — shutdown regression.
5. **Backend #3 (`localPythonRun`/`modalRun` data races)** — status flapping.
6. **Infra #1 (idempotency + `IF NOT EXISTS` on migrations 000029/000030)** — blocks `make migrate` after any partial apply.
7. **Backend #8 (audit-actor plumbing)** — per-operator token system exists but audit rows still say `human`.
8. **Frontend #2/#4 (over-fetch on jobs summary + dashboard waterfalls)** — hot paths under live-invalidation.
9. **Infra #2 (CLAUDE.md drift, `.env.example` drift, CI Postgres gap)** — hygiene.
10. **Product proposal #1 (wire engineer2 cancel through the API)** — closes the runbook's biggest documented gap.

---

## 1. Backend (Go) findings

Full detail: `scratchpad/audit-backend.md`.

### High severity

1. **Send-on-closed-channel panic in `SignalBus.Publish`** —
   `internal/mcpserver/signal_bus.go:100-113`. `Publish` copies the waiter
   channel under `RLock`, releases the lock, then sends. `Session.Kill →
   signals.Release` closes that same channel under the write lock. Any
   in-flight MCP tool call landing between the RUnlock and the send crashes
   the goroutine (and, because chi's Recoverer is not wrapping the MCP
   handler mount, potentially the process). Trigger: killing an authoring
   session while an MCP client is signalling. **Fix:** keep `RLock` across
   the send, or `recover` around the send site.

2. **`Dispatcher.Stop` can block forever on a placeholder `done`** —
   `internal/engineer2/dispatcher.go:310-343`. `reserveExperiment`
   installs a placeholder `inFlight` entry with a fresh `done` channel and
   a no-op cancel. `runSupervisedSession` overwrites the entry, but never
   closes the placeholder `done`. If `Stop` snapshots the map between
   those two steps it waits on a channel that never closes, unblocking
   only when the caller's ctx expires. **Fix:** install real cancel/done
   at reservation time, or close the placeholder when swapping.

3. **Data race on `localPythonRun` / `modalRun` status fields** —
   `internal/providers/local_python.go:157-204, 299-325` and
   `internal/providers/modal.go:317-352`. `waitForCompletion` writes
   `status`, `finishedAt`, `waitErr`, `failureSummary` under the mutex,
   but `GetRun` / `CancelRun` read those fields after releasing the lock
   (they only lock long enough to fetch the map pointer). Concurrent
   read + write on the same fields → data race and mis-sequenced status
   flips. **Fix:** return a copy under the lock, or hold the lock through
   the entire read.

4. **MCP bearer token opaque half is never validated** —
   `internal/mcpserver/session_helpers.go:14-35` and
   `internal/mcpserver/session.go:29-49`. The MCP layer accepts
   `Bearer session:<sessionID>:<anything>` and looks the session up by
   `<sessionID>` alone. The opaque secret generated in
   `internal/engineer2/dispatcher.go:610` is dropped. Anyone who can reach
   the MCP HTTP handler and knows a session UUID can drive that session
   (signal `blocked`, `ready_for_review`, …). Localhost-only in dev, but
   the "opaque bearer" contract is defeated. **Fix:** persist a
   `sha256(token)` hash on session create and compare in
   `currentEngineerSessionContext`.

### Medium severity

5. Nil-pointer risk in `requireAdminToken` if `handler == nil && envToken != ""` — `internal/httpserver/router.go:35-56`.
6. `LocalPythonProvider.LaunchRun` leaks the `WithTimeout` cancel (`local_python.go:102-115`). Success path never calls `cancel()`; deadline runs to full 45-minute default.
7. `cache.SingleValue` follower path returns the leader's error verbatim even when the follower's own ctx has already expired (`internal/cache/ttl.go:33-70`).
8. **Audit-actor attribution ignores authenticated operator name.** 20+ admin handlers hard-code `ActorKind: "human"`, `ActorRef: "human"` instead of `api.OperatorNameFromContext(ctx)` — see `handlers_experiments.go:270-278, 315-320`, `operator_control.go:337-350, 378-389, 422-433, 455-467, 498-511`, `handlers_discovery.go:180-190`, `handlers_strategic.go:192-201`, `handlers_taste.go:553-562`, `handlers_proposals.go:316-323`. The DB-backed per-operator token system (added 2026-04-17) is not visible in the audit trail. **Fix:** helper `operatorRef(ctx, fallback)` used consistently.
9. `live.Broker.Publish` runs `onDrop` under the write lock (`internal/live/broker.go:183-203`). Low blast radius today; note if a metrics-emitting drop handler is ever installed.
10. `POST /api/v1/client-errors` is unauthenticated and logs every payload at `slog.Error` — inflatable log surface on a shared host (`handlers_admin.go:33-63`).

### Low / nits

- WebSocket allowed origins are hard-coded to `localhost` (`internal/api/live.go:16-19`).
- `decodeJSONBody` treats `r.Body == nil` as success (`handlers.go:172-187`).
- `context.Background()` compensating writes on failure paths in `engineer2` — add a bounded timeout.
- `IssueAdminToken` doesn't close `r.Body` and returns generic 500 on unique-collision.

### Test-coverage gaps

- Concurrent `Publish` × `Release` on the signal bus.
- Provider run status under `-race`.
- `Dispatcher.Stop` racing `reserveExperiment`.
- Nil-handler path in the admin-token middleware.
- Follower-error propagation in `cache.SingleValue`.

---

## 2. Frontend (React/TanStack) findings

Full detail: `scratchpad/audit-frontend.md`. Vitest and ESLint could not run — `web/node_modules` is empty and the offline npm cache is missing `vitest` / `@eslint/js`.

### High severity

1. **Dead Approve / Request Revision / Reject buttons** —
   `web/src/routes/proposals/index.tsx:365-374`. Buttons render but carry no
   `onClick`, no `type="button"`, no `aria-*`. Operators cannot execute the
   proposal review screen's primary action. Screen-reader users are also
   told these actions are available when they aren't.
2. **`fetchJobSummary` walks up to 4 000 rows client-side** — `web/src/routes/jobs/index.tsx:77-123`. Refires on every pipeline action and every live event on `jobs`/`audit`. Move to a server-side summary endpoint (or reuse `/admin/metrics` queue depth).
3. **`useEngineerSessionsList` polls every 5s unconditionally** — `web/src/lib/use-engineer-session.ts:20-38`. Mirror the "only-when-running" pattern already present in `useEngineerSessionForExperiment`.
4. **`useCursorQuery` omits `filters` from its query key** — `web/src/lib/use-cursor-query.ts:16`. Latent cache-mixing hazard.

### Medium severity

- Dashboard fires N+M waterfall queries via `useQueries` — `web/src/routes/dashboard/index.tsx:74-104`. Ask API to include `latest_run_cost_cents` and thread slug on list items.
- `buildDisplayAllocations` recomputed twice per render — `web/src/routes/council/index.tsx:126-129`.
- Entities-page clickable rows lack `role="button"` and ignore Space — `web/src/routes/entities/index.tsx:213-220,289-295`.
- Audit hero `<h1>` count reflects loaded pages, not total — `web/src/routes/audit/index.tsx:75-77`.
- **Revoke fires with no confirmation** — `web/src/routes/admin-tokens/index.tsx:204-211`.
- `<LiveBadge compact={!live.isLive}>` inverts the natural affordance — `web/src/routes/dashboard/index.tsx:169`.
- Hand-rolled `asRecord/readString/readNumber` duplicated across four routes (`proposals`, `taste/deep-dive`, `threads/*`, `engineer-session-panel`) — extract to `lib/json-navigate.ts` or, better, back the payloads with zod schemas.
- `experiments/$experimentId.tsx:170-175` assumes `objective` is a non-empty string; guard.

### Accessibility / UX

- Mobile-nav trigger lacks `aria-expanded`, `aria-haspopup`, ESC-to-close (`nav-bar.tsx:103-109`).
- `/admin/tokens` route is not in `NAV_GROUPS`.
- `LiveBadge` "Updated Ns ago" freezes between updates — no re-render timer.
- Form inputs in `council/index.tsx` have `outline-none` reset without a `focus:ring-*` replacement.
- `admin-tokens/index.tsx:99-101` displays the raw token unmasked — hide behind a reveal button.

---

## 3. Infrastructure / DB / CI findings

Full detail: `scratchpad/audit-infra.md`.

### Migrations

- **`CLAUDE.md` drift**: the doc says "currently 000001–000030" and cites 000029 as the newest; actual state is 000001–000038 (38 up + 38 down, no gaps or dupes). `CLAUDE.md:129, 158`.
- **Non-idempotent DDL in 000029/000030**: `CREATE TABLE thread_allocation_overrides`, its trigger (`000029_operator_control_plane.up.sql:13, 27`), and `CREATE TABLE operator_tokens` / `CREATE INDEX operator_tokens_active` (`000030_operator_tokens.up.sql:6, 23`) omit `IF NOT EXISTS`. Migrations 000031–000037 do use `IF NOT EXISTS` — house-style regression. Because `scripts/migrate.sh` has no `schema_migrations` ledger and re-applies every `.up.sql` per `make migrate`, this will fail on any partial re-apply.
- **Missing FK-column indexes** (Postgres does not auto-index FKs):
  - `engineer_iterations.workflow_run_id` (`000032:4`)
  - `critic_reviews.workflow_run_id` and `critic_reviews.llm_run_id` (`000033:3, 13`)
  All three are `ON DELETE SET NULL` — parent deletes will table-scan the child.
- Destructive but scoped down-migration on `000038_git_artifact_kinds.down.sql:3-4` (DELETE from `artifacts`) — acceptable, worth flagging.

### CI/CD

- `.github/workflows/test.yml` runs fmt/vet/tidy/build/test, but never provisions Postgres. `internal/integration/` (four suites) and `internal/testdb/migrations_test.go` are gated behind `AUTOLAB_RUN_DB_INTEGRATION=1` and therefore never run in CI. The `e2e.yml` workflow already carries the pgvector-service recipe to copy.
- `test.yml` still uses `actions/checkout@v4` / `actions/setup-node@v4` while `e2e.yml` moved to `@v5`.
- `Makefile:29` `ci` target does not include `go build` or `web-build`.

### Env-var drift (.env.example vs internal/config/config.go)

Missing from `.env.example`:
`TASTE_OUTCOME_BACKFILL_INTERVAL`, `LOCAL_CAPABILITY_AUTO_DETECT`,
`LOCAL_CAPABILITY_GPU_CLASSES`, `LOCAL_CAPABILITY_MAX_BUDGET_CENTS`,
`LOCAL_CAPABILITY_MAX_CPU`, `LOCAL_CAPABILITY_MAX_MEMORY_MIB`,
`LOCAL_CAPABILITY_MAX_RUNTIME`.

### Seed / integration tests

- `scripts/seed.sql` does not populate the Engineer v2 tables added in 000031–000033 and 000037 (`engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`) or the new columns (`workspace_path`, `git_sha`, `iteration`, `success_criteria_json`). Operator UI screens for the engineer harness likely render empty after `make seed`.
- `internal/testdb/migrations_test.go` exercises down→up for 000031–000038, but the test is skipped in CI.

### Recommendations

1. Update `CLAUDE.md` migration references (000030 → 000038; refresh migration-000029 callouts).
2. Add `IF NOT EXISTS` to 000029/000030 DDL, or add a real migration ledger.
3. Add FK indexes as a follow-up migration (000039).
4. Add the 7 missing env vars to `.env.example`.
5. Extend `test.yml` (or add a new job) with a pgvector service and run `AUTOLAB_RUN_DB_INTEGRATION=1 go test ./internal/testdb ./internal/integration`.
6. Bump `test.yml` actions to `@v5`.
7. Extend `scripts/seed.sql` with a small Engineer v2 fixture.

---

## 4. Feature proposal — wire Engineer v2 session cancellation through the operator control plane

Full detail: `scratchpad/feature-proposal.md`. Two proposals surfaced; the
primary one is called out here because it addresses an active runbook
promise that the code cannot keep, and because Engineer v2 is now the
default dispatch route.

### Problem

The v2 runbook (`docs/operators/engineer-v2-runbook.md`, §"Stuck Session
Triage" and §"Human Feedback") prescribes "cancel the experiment" as the
recovery for a wedged authoring session. In practice
`POST /api/v1/experiments/{id}/cancel` calls `engineer.Service.Cancel`,
which requires `latestActiveRun` on `experiment_runs` and returns
`409 no_active_run` while the session is still authoring — the compute
provider hasn't been asked for a run yet. The OpenCode process,
session-scoped MCP bearer, `.venv`, and per-workspace disk all keep
running until the operator restarts the backend.

### Rough shape

1. Add `Cancel(ctx, experimentID, reason)` on `internal/engineer2/Dispatcher` that looks up the in-flight session in the existing `d.inFlight` map (keyed by `experimentID`, `dispatcher.go:311-333`) and invokes `session.Kill` (already terminal-safe, `session.go:395`).
2. In `internal/api/handlers_experiments.go:CancelExperiment`, try engineer2 first via a new `engineer2Control` collaborator wired in `internal/app/app.go`; if no v2 session is active, fall through to the legacy `engineer.Service.Cancel` path unchanged.
3. Add `POST /api/v1/admin/engineer-sessions/{sessionId}/cancel` for direct session control from the drilldown and a "Cancel session" button in `web/src/routes/engineer-sessions/$sessionId.tsx`. Emit an `audit_events` row with `actor_ref = api.OperatorNameFromContext(ctx)` and publish on `TopicEngineerSessions` (or `TopicExperiments`) so `useLiveSubscription` invalidates open pages.
4. Extend `engineer2/dispatcher_test.go` with a cancel-mid-authoring case; add a Playwright smoke that clicks the button on a seeded running session.

### Why now

Engineer v2 is default-on and recent commits (`activate default discovery
dispatch`, `add sessions operator drilldown`, `add experiment operator
panel`) show real operator surfaces landing on top of it. The one thing
operators cannot do from the UI is the exact recovery the runbook tells
them to perform. Every wedged dogfood session ties up an OpenCode process,
budget, and disk with no clean exit besides a full backend restart.

### Size / risks

Small-to-medium: one dispatcher method, one handler route, one UI button,
tests. Main risk: racing `session.Kill` with a self-terminating session —
mitigated by the existing `closed` sentinel in `Session.Kill`. Attribution
must come from `api.OperatorNameFromContext`, not the workflow-supervisor
path that already emits `engineer_session_terminated`, so it dovetails with
Medium finding #8 above.

A companion Proposal 2 (**Idle-session watchdog for Engineer v2**) is
worth queueing behind this one — see `scratchpad/feature-proposal.md` for
the full write-up. It's deliberately deferred until the manual cancel path
exists.

---

## Appendix — what was NOT done

- `go test -race ./...` — recommended given findings #1 and #3.
- `make ci` — the vitest/eslint half is blocked by an empty `web/node_modules`
  and an offline npm cache; run locally before merging fixes.
- `make smoke-live-planning` — requires a running server; not exercised.
- No source files were modified as part of this audit.
