# AutoLab Daily Audit — 2026-07-17

Branch reviewed: `claude/happy-franklin-513ohs` (fast-forward with `main` @ `a1afd1e`).
Scope: full-repo code review across backend (Go), frontend (React), migrations & security, and a forward-looking feature scan. Executed by four parallel subagents.

## TL;DR

- **One P1** confirmed by hand: `SignalBus.Publish` can panic on send-to-closed-channel under normal engineer2 session lifecycle.
- **Six P2s** across backend concurrency, admin auth surface, frontend fetch-boundary hygiene, and CORS.
- Test coverage on the new `engineer2` / `critic` subsystems is **effectively zero** without the DB-integration env flag — the highest-risk subsystem is also the least-tested.
- Feature proposal (below): close the outer research loop — wire Chronicler / Critic outcomes back into Architect's `thread_programs` layer, with per-thread budget enforcement.

---

## Severity Legend

- `P1` — crash / data loss / auth bypass
- `P2` — meaningful defect or systemic risk
- `P3` — minor defect, drift, or UX gap

---

## Backend (Go) findings

Subagent focus: recently-changed packages (`engineer2`, `critic`, `opencode`, `mcpserver`, `workspace`) plus a repo-wide sweep for concurrency, context propagation, and silent error swallows.

| # | Sev | Location | Issue |
|---|-----|----------|-------|
| B1 | **P1** | `internal/mcpserver/signal_bus.go:100-112` | `Publish` snapshots the waiter chan under `RLock`, releases, then does `ch <- sig` outside the lock. If `Release` runs in between (both are on the routine session lifecycle — `Release` from `Session.Kill`, `Publish` from MCP HTTP handlers), it deletes the entry and `close(ch)`s — **panic on send to closed channel**. Verified by inspection. Fix: hold `RLock` across the non-blocking send, or add `defer recover()` and treat as `ErrSessionNotListening`. |
| B2 | P2 | `internal/engineer2/dispatcher.go:310-343` | `reserveExperiment` inserts a placeholder `dispatchedSession` whose `done` chan is never closed if `dispatchCandidate` errors before `runSupervisedSession` replaces it. `Stop()` blocks on `<-item.done` and only escapes via caller `ctx.Done()`. Latent shutdown hang. |
| B3 | P2 | `internal/engineer2/dispatcher.go:326-343` | `runSupervisedSession` discards the caller ctx (`_ = ctx`) and uses `context.Background()`. Caller cancellation of `Dispatch` never propagates; only `Stop()` cancels in-flight sessions. |
| B4 | P2 | `internal/mcpserver/session_helpers.go:14-35` + `session.go:44-48` | MCP bearer token parses as `session:<sid>:<opaque>` but the opaque portion is never compared to `generateMCPBearerToken`'s output (`dispatcher.go:610`). Trivially forgeable given a session ID. Mitigated only because MCP binds `127.0.0.1` (`app.go:856-870`); no defense in depth. |
| B5 | P2 | `internal/engineer2/session.go:{193,199,215,221,273,777,818,820}`, `post_run_supervisor.go:{57,75}` | Every cleanup call on error paths uses `_ = store.…(context.Background(), …)`. A briefly-unhealthy DB silently orphans `workflow_runs` / `engineer_sessions` in `running`. At minimum log; ideally retry. |
| B6 | P3 | `internal/opencode/supervisor.go:110,189-200` | Constructor and `Start` both allocate `s.stopped`, and `waitProcess` guards `close(stopped)` on `s.cmd == cmd`. On concurrent Start/Stop cycles the old `waitProcess` may see `s.cmd` reassigned and skip the close — a still-blocked `Stop()` deadlocks until its 5s timer. |
| B7 | P3 | `internal/engineer2/post_run_supervisor.go:14-18` + `supervisor.go:429-443` | `handlePostRun` sets `awaitingFullRun=false` before `checkBudget`, so a `revise` verdict resumes with the full `WallClock` — if the "full run" took hours, it can trip the wallclock immediately and kill the session. |
| B8 | P3 | `internal/mcpserver/tools_readonly.go:399-425` ↔ `internal/workspace/snapshot.go:226-252` | `isBinary` / `truncateUTF8` duplicated across two packages — drift risk. |

Not-findings verified: no SQL injection (all `pgx` params); no repo-wide `TODO`s; background workers either use `recover()` (`internal/jobs/manager.go`) or don't spawn goroutines that can panic-on-nil.

### Test coverage — the standout risk

`go test -cover` without `AUTOLAB_RUN_DB_INTEGRATION=1`:

| Package | Coverage | Note |
|---|---|---|
| `internal/research` | **0.4%** | DB-gated |
| `internal/engineer2` | **4.0%** | New / critical subsystem, tests skip without DB |
| `internal/jobs` | 7.8% | |
| `internal/critic` | **10.6%** | New, safety-critical stage |
| `internal/api` | 14.9% | |
| `internal/opencode` | 18.1% | SDK-interaction, hard to unit-test |
| `internal/architect` | 22.6% | |
| `internal/reviewer` | 26.6% | |
| `internal/mcpserver` | 44.0% | Missing the publish-race and token-forge cases |
| `internal/workspace` | 79.4% | Healthiest of the new set |

**engineer2 at 4% while it's the largest and newest orchestration surface is the biggest single risk in the tree.** Signal-bus + supervisor + dispatcher need unit-level tests that don't require a Postgres pool.

---

## Frontend (React) findings

Subagent focus: fetch-boundary hygiene (zod), error surfacing, live-subscription behaviour, a11y, dead code.

| # | Sev | Location | Issue |
|---|-----|----------|-------|
| F1 | P2 | `web/src/routes/experiments/index.tsx:56`, `experiments/$experimentId.tsx:116,122`, `dashboard/index.tsx:56-85`, `council/index.tsx:68-108` | Convention is `fetchApiParsed`; many routes still use `fetchApi<T>` with raw casts. Silent contract-drift risk on the engineer2-facing screens. |
| F2 | P2 | `web/src/routes/experiments/$experimentId.tsx:60-83` | `describeRun` ignores the migration-000029 diagnostics fields (`failure_class`, `failure_stage`, `retryable`, `recommended_operator_action`) — schema exposes them, `/jobs/$jobId` renders them, experiments UI does not. Operator loses the "why did it fail" surface exactly where they look for it. |
| F3 | P2 | `web/src/routes/admin-tokens/index.tsx` | No `*.test.tsx` for the token issuance/revoke screen — only route without one, and it's the auth-management surface. |
| F4 | P2 | `web/src/routes/admin-tokens/index.tsx:53-58` | `revokeMutation` has no `isError` / `onError` branch — failed revokes produce zero operator feedback. Compare `issueMutation.isError` at line 150. |
| F5 | P2 | `web/src/routes/dashboard/index.tsx:54-88` | Dashboard queries destructure only `data`; `isError`/`error` are dropped. On overview failure the page sits on "Loading pipeline status…" (line 242) forever. |
| F6 | P2 | `web/src/routes/experiments/index.tsx:134-142` | Row-as-button lacks `role="button"`, `aria-label`, and Space activation. `dashboard/index.tsx:259-272` has the correct pattern. |
| F7 | P3 | `web/src/lib/use-engineer-session.ts:36` | `refetchInterval: 5_000` unconditional — sibling `useEngineerSessionForExperiment:68-70` correctly gates on `running`. Backgrounded tabs hammer the endpoint. |
| F8 | P3 | `web/src/components/panels/engineer-session-panel.tsx:342-376` | Reimplements `labelize/formatCents/formatInteger/formatBytes/truncateMiddle/readString/readStringArray` already exported from `web/src/routes/engineer-sessions/utils.ts:3-88`. |
| F9 | P3 | `engineer-session-panel.tsx:321`, `engineer-sessions/index.tsx:193`, `engineer-sessions/$sessionId.tsx:415` | `StatusPill` redefined three times with divergent prop names (`status` vs `value`). Belongs in `components/ui/`. |
| F10 | P3 | `web/src/routes/experiments/$experimentId.tsx:110` | `fallbackIntervalMs` toggles `false → 5000` on load, re-firing the poll `useEffect`. Cleanup is correct; wastes one re-subscribe. |

Not-findings: no `as unknown as` / `@ts-ignore` / `any` escape hatches (only guarded `asRecord` uses). `web/package.json` is duplicate-free.

---

## Migrations, DB & Security findings

Subagent focus: migrations 000029–000038, admin/auth surface, config, transactional integrity of research writers.

| # | Sev | Location | Issue |
|---|-----|----------|-------|
| S1 | P2 | `internal/httpserver/router.go:94` | CORS `AllowedHeaders` omits `X-Operator-Token` while `web/src/lib/api-client.ts:81` sends exactly that header. Cross-origin browser preflights from `:5173 → :8080` will 403 every admin write in a stricter deployment. |
| S2 | P2 | `internal/api/operator_control.go:337-350`, `handlers_experiments.go:270-321`, `handlers_strategic.go:195`, `handlers_discovery.go:183`, `handlers_taste.go:556` | Middleware resolves the operator via `WithOperatorName` but only `handlers_admin_tokens.go` reads it via `OperatorNameFromContext`. Every other write hardcodes `ActorRef: "human"`, and `PutThreadAllocationOverride` trusts client-supplied `request.CreatedBy/UpdatedBy`. Audit trail is client-spoofable — per-operator token infrastructure is wasted. |
| S3 | P2 | `internal/httpserver/router.go:195-197` | `if adminToken != ""` gates whether `requireAdminToken` is installed. A DB-only deployment that issues `operator_tokens` rows but forgets `OPERATOR_ADMIN_TOKEN` leaves every `/admin/*` write open with no warning. |
| S4 | P2 | `migrations/000032_engineer_iterations.up.sql:5`, `000033_critic_reviews.up.sql:5,15` | Missing FK indexes on `ON DELETE SET NULL` columns (`workflow_run_id`, `llm_run_id`). Parent deletes full-scan the child. |
| S5 | P3 | `internal/config/config.go:578` vs `.env.example:37` / `CLAUDE.md` | `DEFAULT_COMPUTE_PROVIDER` defaults to `"mock"` in code, but docs say `modal`. Deployments that forget the env var silently run on mock compute. |
| S6 | P3 | `migrations/000029_operator_control_plane.up.sql:29,35-39,45`; `000030_operator_tokens.up.sql:6,25` | Bare `CREATE TRIGGER`/`CREATE INDEX`/`CREATE TABLE` (no `IF NOT EXISTS`) — inconsistent with the rest of the batch; partial-failure rerun errors. |
| S7 | P3 | `migrations/000038_git_artifact_kinds.down.sql:3-4` | Silently `DELETE`s all `git_log` / `git_format_patch` artifacts on rollback. |
| S8 | P3 | `migrations/000031_engineer_sessions.down.sql:5-18` | The reverted `workflow_kind` CHECK omits the three kinds this migration added — any existing `engineer_session`/`engineer_iteration`/`critic_review` row makes `ADD CONSTRAINT` fail. Requires manual cleanup, undocumented. |
| S9 | P3 | `internal/research/operator_tokens.go:157-159` | `ValidateOperatorToken` swallows DB errors as `("", false)` — a connection outage surfaces to operators as 401 "invalid token". Bad triage signal. |
| S10 | P3 | `internal/research/store_experiments.go:173-302` vs `migrations/000009` | `EnsureExperiment` does SELECT-then-INSERT inside a tx at READ COMMITTED — concurrent duplicates race the UNIQUE(proposal_id) constraint. Should be `ON CONFLICT ... DO NOTHING RETURNING`. |

---

## Recommended fix ordering (top 5, next 24h)

1. **B1** — `SignalBus.Publish` panic. One-line fix (send inside RLock or `defer recover()`). Ship today.
2. **S1** — CORS `X-Operator-Token` allow-list. Zero risk, unblocks any deploy where CORS is enforced.
3. **S2** — thread `OperatorNameFromContext` through every admin write handler; stop trusting `request.CreatedBy`. The audit-attribution feature is currently a placebo.
4. **F2** — render `failure_class`/`failure_stage`/`retryable`/`recommended_operator_action` in `experiments/$experimentId.tsx`. Data is already fetched; ~30 lines of JSX.
5. **B4** — validate the opaque half of MCP bearer tokens. Even with `127.0.0.1` binding, this is a one-`hmac.Equal` fix that closes a real bypass class.

The engineer2 unit-test buildout (B-coverage note) is bigger, but it's the right thing to schedule next — start with `SignalBus`, `dispatcher.reserveExperiment`/`Stop`, and `supervisor.checkBudget` so the P1/P2s above get regression tests as they land.

---

## Feature proposal — Close the outer research loop

**Title:** Build 3 — Architect research-program iteration driven by Engineer v2 outcomes.
**Size:** L (~6–8 weeks including operator UI).

### Why now

The convergence plan (`docs/archive/final-vision-convergence-plan.md`) explicitly names this as the next system-level step: Build 1 (strategic Council + allocator) and Build 2 (planner-driven Scout) landed; Build 3 is on deck. Meanwhile the last quarter of work (session supervisor, iterations, critic reviews, failure diagnostics, Chronicler reporting from reviewed engineer2 runs) has turned Engineer v2 into a *high-signal outcome pipe*: every run now yields Critic reviews, structured failure classes, iteration timelines, and Chronicler reports. Those signals currently stop at the discovery board — nothing systematically feeds them back into revised proposals, ablations, or thread-program updates.

Scaffolding already exists but is not wired end-to-end:

- Migration `000026_architect_thread_programs`
- `internal/research/thread_programs.go`
- `internal/architect/thread_program.go` (807 lines, with backlog items, objectives/milestones, continue/stop criteria, and a `ProposalRevisions` path)
- Trigger kinds `experiment_transition` and `report_published` declared but under-exercised

There is **no operator surface** for thread programs today — `web/src/routes` has no `thread-programs` or `backlog` route, so the whole layer is invisible.

### Scope sketch

- Wire post-Chronicler / post-Critic hooks (`report_published`, `experiment_transition`, `critic_revise_requested`) to auto-schedule Architect `thread_plan` runs with the concrete outcome payload as context.
- Add an **ablation / variant planner** on top of the existing backlog: given an approved-and-run proposal + result, emit systematic follow-up backlog items (hyperparameter / dataset / architecture axes) with priority derived from taste + strategic tier.
- Add a **proposal revision loop**: revisions carry `parent_proposal_id` lineage so Reviewer / Council see the diff against the prior version rather than treating each revision as a fresh proposal.
- Enforce strategic `target_budget_cents` at Engineer dispatch (currently only `max_parallel_experiments` is enforced in `store_proposals.go:555`); add per-thread cost rollup (compute + LLM) so backlog scheduling and revisions respect the budget.
- Operator surface: `/threads/$id/program` route showing program state (objectives, milestones, continue/stop), backlog with kind/priority/lineage, proposal-revision history, and per-thread cost-vs-budget.

### Acceptance bar

An approved proposal that runs, gets a Critic review, produces a Chronicler report, and *automatically* results in either a revised proposal or a new backlog ablation item on the same thread, with the change visible in the UI and gated by the strategic thread budget.

### Companion (S–M)

Per-thread cost accounting + `target_budget_cents` enforcement is worth doing as a standalone spike if the full Build 3 is deferred — it plugs a real cost/reliability hole opened by Engineer v2 becoming default dispatch.

---

*Audit generated 2026-07-17 by parallel subagents (backend Go, frontend React, DB+security, feature scan). All findings cite file:line — verify before acting on any P1/P2. `SignalBus.Publish` (B1) confirmed by direct inspection of `internal/mcpserver/signal_bus.go`.*
