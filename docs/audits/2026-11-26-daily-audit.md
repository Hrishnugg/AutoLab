# AutoLab Daily Audit — 2026-11-26

**Reviewer:** Automated daily audit (6 parallel review agents)
**Scope:** Full repo at HEAD of `claude/happy-franklin-9ut861` (latest `a1afd1e` — engineer2 slice4c signal lifecycle merge)
**Code volume reviewed:** 245 Go files (~74k LoC), 110 TypeScript/TSX files, 38 migrations, CI workflows, Python smoke test
**Review dimensions:** Go correctness/security · React/TS frontend · engineer2 deep-dive · DB/schema integrity · Test coverage + DX · Feature/improvement scan

---

## TL;DR

The pipeline has matured substantially in the last 60 days — engineer2 is now the default dispatch path, per-operator tokens shipped, failure diagnostics landed, and the operator UI has gained several drilldowns. **But three critical, exploitable or data-destroying defects are live on main**, and the autonomy-safety story is further ahead of the autonomy-governance story than the spec intends. One class-of-feature recommendation is below.

### Severity rollup

| Severity | Count | Areas |
|---|---|---|
| Critical | 7 | auth bypass, admin UI dead buttons, build-time token leak, orphan+parked engineer2 sessions, migration-rollback brick, smoke not in CI, admin-token DB path untested |
| High | 16 | race conditions, broker lock scope, WS auth gap, provider-run expiry retry, artifact overwrite, missing indexes, e2e disabled in CI |
| Medium | 25 | dispatch TOCTOU, workspace cleanup, zod `.passthrough()` schemas, dashboard query thrash, Modal error path untested, audit indexes |
| Low / Nit | 15 | logging polish, test-flake surface, dead index, doc drift |

**Full details per area in §2–§7. Critical findings reproduced upfront in §1.**

---

## 1 · Critical findings — fix first

### 1.1 MCP bearer-token opaque bytes are never validated — **session-ID auth bypass**
`internal/mcpserver/session.go:44-47` parses `Bearer session:<id>:<opaque>` and sets `sc.SessionID` from parts[1], but the 24-byte opaque (parts[2]) generated at `internal/engineer2/dispatcher.go:610` is never stored or checked server-side. `internal/mcpserver/session_helpers.go:14-35` only consults `sc.SessionID`. Anyone who can reach `/api/v1/mcp/engineer` and guesses/learns an engineer session UUID can call `autolab_declare_ready_for_review`, `autolab_declare_blocked`, and `autolab_request_architect_revision` — which short-circuits the critic loop and pushes falsified "ready" summaries into the research pipeline.
**Fix shape:** hash the opaque at session create, store under the session row; constant-time compare at every MCP call; reject the whole session on mismatch.

### 1.2 Admin token is baked into the production JS bundle
`web/src/lib/api-client.ts:8` reads `import.meta.env.VITE_OPERATOR_TOKEN` at Vite build time and sends it as `X-Operator-Token` on every admin request. Any visitor to the static frontend bundle has full admin-write access. This defeats the purpose of the new `operator_tokens` system — there is no code path in the frontend that uses an operator's own newly-issued token; audit entries all attribute to `"env"`.
**Fix shape:** operator pastes their `op_…` token into the UI once, store in `sessionStorage`, send that header. Remove `VITE_OPERATOR_TOKEN` from the build. Gate `/admin/*` routes on a token being present.

### 1.3 Approve / Reject / Request-Revision buttons on `/proposals` are dead
`web/src/routes/proposals/index.tsx:365-374` — three buttons with `cursor-pointer` styling and **no `onClick`, no `disabled`, no `type="button"`**. The core approval flow this UI exists for is non-functional. An operator clicks "Approve" expecting a council decision; the backend never hears it. Confirm via manual repro on `/proposals/<id>` before patching.

### 1.4 Parked engineer2 sessions can leak forever
`internal/engineer2/supervisor.go:430-433` + `session.go:574-590`. On `launch_full` verdict, `setAwaitingFullRun(true)` **disables the wall-clock budget**. The only exit is a `PostRun` arriving via `submitPostRun`, which is a **non-blocking send into a 4-slot buffer** that returns `ErrPostRunBacklogged` if full. If the compute provider's post-run callback is dropped, duplicated past the buffer, or arrives during a close window, nothing retries. Session sits in the supervisor loop forever: iteration locks held, workspace quota held, MCP signal channel held.
**Fix shape:** persist the `PostRunInput` on `ErrPostRunBacklogged` and let a reconciler re-enqueue; add a parked-state watchdog timeout (configurable, days not minutes) that force-fails the session with `failure_class="post_run_never_delivered"`.

### 1.5 Orphan engineer2 sessions cannot be re-driven after crash
`internal/engineer2/session.go:874-895` + `dispatcher.go:205-211`. `ensureEngineerSession` rejects any row where `IterationCount > 0` or `OpencodeSessionID != nil`. After a dispatcher crash the row is left `status='running'` with iterations already attached. On restart, `prepareSession` silently returns `ok=false` and the experiment is **permanently wedged**. No startup reconciliation sweep exists.
**Fix shape:** startup sweep marks sessions older than N minutes with no live supervisor as `failed` / `recovered`, releases the slot, and lets normal dispatch proceed.

### 1.6 Migration 000031 down migration bricks a DB that has ever run engineer2
`migrations/000031_engineer_sessions.down.sql:5-47` re-adds `workflow_runs_workflow_kind_check` and `prompt_versions_role_check` **without first clearing rows that reference the dropped values** (`engineer_session`, `engineer_iteration`, `critic_review` kinds; `engineer`, `critic` roles). Compare with `000038_git_artifact_kinds.down.sql` which does `DELETE` first. Any operator who runs engineer2 once and then rolls back lands in a half-migrated schema (`ALTER TABLE ... ADD CONSTRAINT` fails on violation).
**Fix shape:** prepend `DELETE FROM workflow_runs WHERE workflow_kind IN (...); DELETE FROM prompt_versions WHERE role IN (...);` before the constraint recreates. Add a warning comment that this is destructive.

### 1.7 `make smoke-live-planning` + DB-backed admin-token lifecycle have **zero** CI coverage
`scripts/live_planning_smoke.py` (the 670-line end-to-end ingest → scout → architect → review → approve → engineer → chronicler → manifest chain) is wired in `Makefile` but neither `.github/workflows/test.yml` nor `.github/workflows/e2e.yml` invokes it. Separately, `internal/research/operator_tokens_test.go` only tests token-string shape; `internal/api/auth_validator_test.go:11` only exercises the env fallback (with an explicit comment "DB-backed tokens are exercised end-to-end via the live smoke" — except the smoke never runs). The whole per-operator token lookup/issue/revoke/`last_used_at` path is unexercised in CI. A migration renaming `token_hash` or `revoked_at` would merge green.

---

## 2 · Go backend — correctness & security

Beyond §1.1 and §1.4–1.5 above:

- **HIGH — `SignalBus.Publish` panic race on closed channel.** `internal/mcpserver/signal_bus.go:100-112`: `Publish` holds RLock to read the channel, drops it, then sends; `Release` (67-86) acquires Lock, deletes the map entry, unlocks, then `close(ch)`. Any MCP tool call racing session kill hits `send on closed channel` → panic → chi Recoverer returns 500 and the session's verdict workflow is left half-committed.
- **HIGH — `Dispatcher.Stop` deadlocks on candidates stuck in reservation phase.** `internal/engineer2/dispatcher.go:310-318` inserts a placeholder `{cancel: func(){}, done: make(chan struct{})}` into `inFlight` but `done` is **never closed** before `runSupervisedSession` overwrites the entry at 332. `Stop` captures the placeholder, calls no-op cancel, blocks on `<-item.done` until its own ctx fires. Graceful shutdown hangs whenever a candidate is mid-materialize.
- **HIGH — WebSocket endpoint has no admin-token gate.** `/api/v1/ws` is mounted outside the admin group (`internal/httpserver/router.go:114`) and `internal/api/live.go:15-19,134-146` only checks Origin ∈ {localhost, 127.0.0.1, ::1}. On a shared host or cloud VM, any coresident process spoofs Origin and subscribes to `audit`, `llm`, `council`, `proposals`. Non-browser clients forge Origin trivially.
- **HIGH — `Broker.Publish` holds the write lock across `onDrop` callback.** `internal/live/broker.go:183-203`. Slow drop handler extends the critical section over every subscriber on every event; a handler that re-enters the broker self-deadlocks.
- **HIGH — Admin routes fail *open* when `OPERATOR_ADMIN_TOKEN` is unset.** `internal/httpserver/router.go:194-197` installs `requireAdminToken` only when the env var is non-empty, with no startup warning. Prod deploy drift will silently expose admin writes. Prefer fail-closed + explicit `AUTOLAB_DISABLE_ADMIN_AUTH=1` escape hatch, or at minimum a loud `slog.Warn`.
- **MEDIUM — `redactSecrets` does not match the `op_[0-9a-f]{24}` operator-token format** (`internal/api/handlers_admin.go:70-82`). A ReactBoundary stack trace containing the raw header passes to slog unredacted; same tokens are also not redacted when appearing in LLM run audit payloads.
- **MEDIUM — Jobs memory executor uses `context.Background()` (`internal/jobs/manager.go:479`)** — survives graceful shutdown; may write to a freed DB pool.
- **MEDIUM — `runSupervisedSession` drops the caller ctx** (`internal/engineer2/dispatcher.go:326-343`, `_ = ctx`). Per-request deadlines don't bound launched sessions; only `Dispatcher.Stop` or Kill tear them down.
- **MEDIUM — `promptErrCh` goroutine leak** (`internal/engineer2/supervisor.go:143-146`). If `Run` exits via another case while the OpenCode prompt HTTP/SSE call is in flight, the launched goroutine stays parked until that call completes — unbounded if OpenCode is unresponsive.
- **MEDIUM — `cache.SingleValue.Invalidate` leaves stale `loadErr`** (`internal/cache/ttl.go:73-79`). Waiters queued on the next inflight race between the old error and the new one; no re-init at load start.
- **LOW — `assistantMessageError` silently ignores unmarshal failures** (`supervisor.go:569-594`). Malformed assistant-error payloads (precisely what you want to catch) are hidden.
- **LOW — `os.ReadFile(AgentsFile)` and workspace snapshots have no size cap** (`post_run_supervisor.go:123,127`). A runaway build writing a 5 GB AGENTS.md OOMs the supervisor.
- **LOW — `redactSecrets` regex is greedy on URL-ish tokens**: `foo_token=xyz` where `foo_token` is a benign identifier (`csrf_token`, `cancellation_token` in a stack) also gets redacted, hurting diagnosability.
- **NIT — `Session.ObserveTurn(tokensIn, tokensOut, costCents)` ignores the first two args** (`session.go:634-642`).

**Clean categories (zero findings):** direct SQL injection (all `fmt.Sprintf` SQL interpolates compile-time-constant clause fragments only, user input via `$N` placeholders); nil-pointer panics on JSON decode; unchecked map/type assertions outside tests; unclosed `rows.Close` / `resp.Body.Close`.

---

## 3 · engineer2 deep-dive (beyond §1.4 and §1.5)

- **HIGH — No timeout or isolation around the critic call.** `supervisor.go:335` + `post_run_supervisor.go:73` pass the long-lived `runCtx` (from `context.Background()`). A slow critic blocks the entire supervisor select loop — disk sampler stops, signals/post-runs stall, no watchdog fires. A transient critic error → `failSession → killSession("killed:supervisor_error")`, which maps to workflow status **`cancelled`** rather than `failed` (session.go:997-1001). Real failures are silently misclassified.
- **HIGH — Dispatcher reservation is per-process only.** `inFlight` is an in-memory map. Two Go processes (operator rerun in one, discovery in another) can both pass `reserveExperiment`, both pull the same `engineer_sessions` row at 0 iterations, and race to `Start` over the same workspace directory. No DB-level advisory lock.
- **HIGH — Post-run critic failure discards a completed full run.** `post_run_supervisor.go:14-103`. Any error in `buildPostRunCriticReviewRequest` or `ReviewIteration` returns to the supervisor → `killSession`. Full-run metrics (`MetricsJSON`, `CostCents`, workspace outputs) survive only as an error string on the workflow run. No retry queue, no persisted raw `PostRunInput` for replay. Expensive compute vaporizes on a transient blip.
- **HIGH — `routePostRunCriticVerdict` normalizes `launch_full` without aborting OpenCode** (`post_run_supervisor.go:194-201` + `session.go:611-614`). Terminal reason `"completed:conclusive_post_run_launch_full"` begins with `completed:`, so `shouldAbortOpenCodeSession` returns `false`. OpenCode session leaks on the successful post-run completion path. Same leak on `"completed:conclusive"`.
- **MEDIUM — `handlePostRun` drops events silently on backlog** — operators have no visibility; combines with 1.4.
- **MEDIUM — Workspace materialization is not atomic and not cleaned up on failure** (`dispatcher.go:177-220`, `session.go:181-205`). On `Materialize` failure, terminate is called but **no directory removal**; a later retry collides with stale `.git` state.
- **MEDIUM — `SnapshotReady` → `SetExperimentRunGitMetadata` not transactional** (`session.go:330-342`). Iteration persists as `ready_for_review` with no git SHA on the run; inconsistency surfaces downstream in chronicler/report aggregation.
- **MEDIUM — Git diff fallback when the prior-iteration tag is missing is incorrect.** `review_builder.go:48-66`: for `iterationNumber > 1`, missing `iter-N-1-ready` falls back to `git show <readySHA>` — **only the ready commit**, not the full delta from the prior iteration. The critic silently receives an incomplete diff and may approve regressions.
- **MEDIUM — Dispatcher failure-class granularity is coarse.** `markRunFailed` uses `FailureClass: "engineer2_dispatch", FailureStage: "session_start"` only on `Start` failure; several kill reasons (`killed:supervisor_error`, `killed:context_cancelled`) fall to the default generic class. Operator action recommendations are weaker as a result.
- **MEDIUM — Tool-call logging (migration 000037) is not transactional with iteration state.** `opencode.NewIngest` writes `engineer_tool_calls` best-effort inside `handleEvent`; `SnapshotReady` can race pending tool-call writes for the same iteration → chronicler and the critic's prior-verdict context may see a partial set.
- **MEDIUM — `Resume`/`createIteration` are not guarded by `IsClosed`** (`session.go:372-393, 750-803`). Rare in the single-threaded supervisor today, but any future out-of-loop caller has no safety.
- **LOW — Signal registration leak on early `Start` failure.** `signals.Register(sessionRow.ID)` runs after some fallible setup paths that return without release.
- **LOW — `localGitDiffBuilder.gitOutput` uses `CombinedOutput`** and mixes stderr into the diff sent to the critic model — low-fidelity, not wrong.

**Test gaps in engineer2:** no tests for critic returning malformed verdict, critic timeout/hang, `submitPostRun` backlog overflow, orphan-session restart, two concurrent `Dispatch` calls on the same experiment, `SetExperimentRunGitMetadata` failing after `MarkEngineerIterationReady`, or git-diff fallback when prior-iteration tag is missing.

---

## 4 · Database / schema integrity

Beyond §1.6 above:

- **HIGH — Artifact UNIQUE key overwrites across iterations.** `migrations/000004:12-13` + `000038_git_artifact_kinds.up.sql`: the UNIQUE index `(owner_kind, owner_id, artifact_kind)` means exactly one `git_log` / `git_format_patch` per experiment_run. `internal/engineer/reviewed_launch.go:408,411` calls `persistArtifactBytesWithKind(ctx, runID, "git_log", …)` **every iteration with the same `runID`** → `UpsertArtifact` `ON CONFLICT DO UPDATE` silently overwrites prior iterations. Operator opens iteration 1's git_log and sees iteration N's bytes.
  **Fix shape:** add `iteration` to the uniqueness key (owner_kind, owner_id, artifact_kind, iteration), or key artifacts to the iteration row instead of the run.
- **HIGH — Missing index on `critic_reviews(workflow_run_id)`.** `internal/research/store_reports.go:157` joins per chronicler poll (continuous).
- **HIGH — Missing index on `engineer_iterations(workflow_run_id)`.** Nullable FK with `ON DELETE SET NULL` — FK-maintenance seq-scans on every `workflow_runs` delete.
- **HIGH — `engineer_sessions.experiment_id UUID NOT NULL UNIQUE`** (migration 000031:54) hard-blocks rerun. Dispatcher works around it by reusing any pre-existing session even in terminal states — UI reports "running" for a session that will never progress.
- **MEDIUM — Missing index on `workflow_runs(target_kind, target_id)`.** Chronicler candidate filter at `store_reports.go:159-161` scans under the kind-status-created index.
- **MEDIUM — Missing index on `audit_events(target_kind, target_id)`.** Operator UI deep-link scans an append-only table.
- **MEDIUM — Dead index on `proposals_success_criteria`** (`migrations/000036:5-8`). Partial index `WHERE col IS NOT NULL AND col <> '{}'` on a `NOT NULL DEFAULT '{}'` column; no code reader; adds write cost for no readers.
- **MEDIUM — `engineer_tool_calls` lacks `created_at`/`updated_at`** (migration 000037); ON CONFLICT rewinds `started_at` with `LEAST(...)` so insertion time is unrecoverable for audit.
- **MEDIUM — Missing index on `experiment_runs.parent_run_id`** (migration 000012:23), now that `experiment_runs.iteration` (000035) creates chains of child runs.
- **LOW — Migration 000038 down migration is silently destructive** of git_log/git_format_patch artifact bytes with no `audit_events` entry.
- **LOW — `operator_tokens` (000030) has no `updated_at`** — convention drift, nice-to-have.
- **LOW — `workflow_kind='critic_review'`** is permitted by 000031 before `critic_reviews` is created in 000033 — cross-migration coupling, benign in practice because migrations run in a batch.

---

## 5 · Frontend / operator UI

Beyond §1.2 and §1.3 above:

- **HIGH — `useLiveSubscription` re-registers on every render.** `web/src/lib/live-updates.tsx:405-409, 422-435`. `useMemo` deps are caller inline arrays (new ref every render); `normalizedTopics/Refs/QueryKeys` recompute to new arrays; the subscribe-frame `useEffect` on `[subscriptionVersion]` resends a `subscribe` frame on the WebSocket on every tick. Combined CPU + network pressure once several routes are open, plus a subscribe-frame storm against the broker.
- **HIGH — `fetchJobSummary` fans out up to 20 paginated GETs per live invalidation** (`web/src/routes/jobs/index.tsx:77-123`). `invalidateQueries` bypasses `staleTime`; each live `jobs` event re-fetches `/api/v1/jobs?limit=200` × 20 (4,000 records).
- **HIGH — Dashboard queries omit `staleTime`** (`web/src/routes/dashboard/index.tsx:45-67`) while the live subscription invalidates `['experiments']` on 9 topics including `jobs` and `control-plane`. Overview + 5-list + 3-list + `useQueries`-driven detail fetches thrash on busy pipelines.
- **MEDIUM — Revoke-token failures produce no UI feedback** (`web/src/routes/admin-tokens/index.tsx:53-58`). `revokeMutation` has no `onError`; a 401 after revoking your own token is invisible. Also `disabled={revokeMutation.isPending}` on line 207 freezes every row's revoke button during any one revoke.
- **MEDIUM — Schemas use `.passthrough()` liberally** (`web/src/lib/schemas/{experiments,engineer,jobs,manifests,artifacts,proposals}.ts`). Backend renames like `cost_cents → cost` would pass `fetchApiParsed` and surface as `undefined` three screens later. For a control plane that just added `failure_class`/`retryable`/`recommended_operator_action`, strict schemas would catch drift at the fetch boundary.
- **MEDIUM — Memory search input has no accessible name** (`web/src/routes/memory/index.tsx:63-70`). No `aria-label`, no `<label htmlFor>`, placeholder reads like a pre-filled value.
- **MEDIUM — WebSocket connects unauthenticated** (`web/src/lib/live-updates.tsx:237-238`) — connects to `/api/v1/ws` with no token. Combined with §2 broker WS gap, that's anonymous broker-stream read.
- **LOW — Artifacts detail preview uses raw `fetch()`** and loses the server error envelope (`web/src/routes/artifacts/$artifactId.tsx:46-51`).
- **LOW — Raw-token reveal has no auto-hide** on `/admin/tokens`; in DOM until manual Dismiss. Shoulder-surf / screen-record risk.
- **LOW — `search.ts` comment claims `.strict()`; schemas are default-stripping.** Doc drift.
- **NIT — `LiveDuration` setInterval fires every second regardless of tab visibility** (`routes/jobs/index.tsx:66-75`); `document.visibilityState` gate is a one-liner.

Clean categories: no `dangerouslySetInnerHTML` on untrusted input; no `innerHTML` writes of user data; `ErrorBoundary` wraps every route via `RootLayout`; no `z.coerce` abuse.

---

## 6 · Test coverage & CI/DX

Beyond §1.7:

- **CRITICAL — `StartOverviewCacheInvalidator` is untested** (`internal/api/handlers_admin.go:99-137`). Someone drops `experiments` from `overviewCacheInvalidateTopics` → dashboard stale for 15 s, no test fails.
- **CRITICAL — Live-broker drop counter is unexercised.** `internal/live/broker.go:196-199` increments `sub.dropped`/`b.droppedTotal` and calls `onDrop` when the 256-slot buffer overflows; `broker_test.go` publishes one event per sub. `LiveStats` HTTP handler also untested.
- **HIGH — Modal provider's `ErrProviderRunNotFound` path is untested at origin.** `internal/providers/modal.go:322` wraps a sandbox-not-found; only happy paths covered. The failure-classification path flowing from this error is covered via scripted mock in `engineer/service_test.go` — not the real adapter.
- **HIGH — engineer2 live e2e never runs in CI.** `internal/engineer2/e2e_test.go` has `//go:build e2e` + two env-var skips + `opencode`/`uv`/`git` + OpenAI provider; no CI workflow sets any of these.
- **HIGH — Playwright e2e runs with `ENGINEER_SESSIONS_ENABLED=false`** since commit 19dc469. Engineer-sessions UI panel & dispatch flow are outside CI. Backend contract breaks reach prod.
- **HIGH — `MockProvider` is too permissive** (`internal/providers/mock.go:40`). `GetRun` always returns `succeeded`; `CancelRun`/`PauseRun` are nil no-ops. Playwright "cancel"/"pause" flows never prove the provider was called or status transitioned.
- **HIGH — Operator write handlers `CancelExperiment` & `RerunExperiment` have no success-path unit tests** (handlers_experiments.go:246, operator_control.go:472). Only the 409 error branch is covered.
- **HIGH — Flaky time-based tests with no injectable clock** across `api/live_test.go`, `cache/ttl_test.go`, `providers/local_python_test.go`, `engineer2/supervisor_test.go`, `integration/build5_operator_control_plane_test.go`. Combined with Playwright `retries: 2`, real flakes are masked.
- **MEDIUM — Python smoke test self-silences.** `scripts/live_planning_smoke.py:9` and SKIP arms at 13 call sites: a broken `/ingest` or `/approve` endpoint reads as benign SKIP, not FAIL.
- **MEDIUM — Frontend missing tests for 3 load-bearing components.** `web/src/components/error-boundary.tsx` (feeds `/client-errors`), `web/src/routes/admin-tokens/index.tsx` (only UI for issue/revoke/reveal), `web/src/lib/schemas/operator-tokens.ts` (only schema under `lib/schemas/` without a sibling test).

**Supporting observations:** `make ci` runs only fmt + lint + go test + web-lint + web-test — no e2e, no smoke, no `tsc -b`; frontend typecheck exists only in `.github/workflows/test.yml:68`. Recent 5 CI commits are all stabilization patches — the e2e layer is fighting its own dependencies, not catching product bugs.

---

## 7 · Recommended feature / improvement

**Activate a repo-wide Cost Governor — thread-scoped preflight budget caps with kill-switch**

The `budget_policies` table has existed since migration 000001 with `max_run_cost_cents`, `max_thread_cost_cents`, `requires_human_approval`, and `kill_switch_threshold` — `grep` confirms **zero reads or writes** from Go or TSX. `thread_allocations.target_budget_cents` (migration 000021/000029) and the `effective_thread_allocations` view also exist unread. Meanwhile `internal/engineer2/dispatcher.go:189` sets each experiment's `BudgetCents` from a **static config default**, never from the thread's remaining budget. With engineer2 now the default dispatch path and discovery running on a 30-minute loop, an operator stepping away for a weekend can silently burn through intended thread allocations.

**Why this beats the other candidates right now**
1. The audit viewer, per-operator tokens, metrics endpoint, and failure diagnostics already shipped — **cost governance is the remaining autonomy-safety gap** the spec itself calls out (§5.5 of `automated-research-lab-spec.md`, `final-vision-convergence-plan.md` Build 6 prereqs) as resolved-for-v1 but never wired.
2. The last two months of commits are the natural lead-in: session supervisor, budget struct, `cost_cents` on runs/iterations, strategic allocator — every input already lives in Postgres.
3. It unlocks raising autonomy (longer `DISCOVERY_INTERVAL`, more parallel dispatches) without operator babysitting — which is where every other candidate (proposal fork, provider SLO page, interactive sandbox) ultimately wants to end up.

**Shape of the work (medium, ~1.5–2 weeks)**
- Activate `budget_policies` (scope: global | thread | proposal) with CRUD endpoints under `/api/v1/admin/budget/policies`; keep `thread_allocations.target_budget_cents` as the soft cap and add `max_thread_cost_cents` + `max_run_cost_cents` as hard caps.
- New `internal/budget/governor.go` with `CanDispatch(ctx, threadID, estCents) (Allow|Warn|Block, reason)` joining policies with a rolling-window spend view over `experiment_runs.cost_cents` (24h and lifetime, grouped via `experiments.thread_id`). Reuse existing 24h/7d cost sums in `internal/research/metrics.go:29-30,120-121`.
- Hook `Dispatcher.dispatchCandidate` to call `CanDispatch` BEFORE `EnsureExperiment`; on `Block` write audit event `experiment.dispatch_blocked`, mark the proposal `cost_blocked` (not `failed`), emit on a new `cost_governance` live topic, short-circuit so retry on top-up is one-click.
- In-process cost-watcher in engineer2 supervisor: on live LLM/run cost deltas re-evaluate soft/hard caps; cross soft → `cost_governance.warn`, cross hard mid-run → `cost_governance.pause_requested` (advisory for v1).
- New `/budget` operator route: policy list + edit, per-thread used/target/hard bars with live updates; dashboard red/yellow/green "threads over soft cap" tile; `GET /api/v1/admin/budget/status` snapshot endpoint for the UI.
- Expose `dispatches_blocked_24h` + `threads_over_soft_cap` on `/api/v1/admin/metrics`.
- Tests: governor allow/warn/block table-driven unit; dispatcher integration asserting block path writes audit + emits topic; route tests + zod schemas; extend `build5_operator_control_plane_test.go` fixture to assert a policy-enforced block.

**Explicitly out of scope for v1**
- Mid-run forced termination of running engineer2 sessions (advisory only; actual kill needs further supervisor work).
- Multi-tenant / org-level budgets and operator-role RBAC — the token system stays single-tier.
- Reconciliation of recorded `cost_cents` against actual Modal/provider billing — uses whatever the compute provider reports.

**Key file references**
- `/home/user/AutoLab/internal/engineer2/dispatcher.go:177-245` (dispatch hook point)
- `/home/user/AutoLab/internal/engineer2/budget.go` (session-scoped cap today)
- `/home/user/AutoLab/migrations/000001_initial.up.sql:299-310` (unused `budget_policies`)
- `/home/user/AutoLab/migrations/000029_operator_control_plane.up.sql:19` (`effective_thread_allocations` view)
- `/home/user/AutoLab/internal/research/metrics.go:29-30,120-121` (spend-window helpers)
- `/home/user/AutoLab/web/src/routes/council/index.tsx:130-194` (allocation-edit UI pattern to mirror)
- `/home/user/AutoLab/automated-research-lab-spec.md:555,571`, `/home/user/AutoLab/automated-research-lab-technical-design.md:536` (spec intent)

---

## 8 · Suggested remediation order

1. **Immediate (today):** 1.1 MCP opaque validation · 1.2 token out of bundle · 1.3 wire approval buttons · 1.6 fix 000031 down migration
2. **This week:** 1.4 parked-session watchdog + persist dropped PostRuns · 1.5 orphan-session startup sweep · 4.HIGH artifact-per-iteration key fix · 2.HIGH SignalBus panic + Dispatcher.Stop deadlock
3. **Next sprint:** 1.7 smoke + admin-token DB tests into CI · engineer2 untested paths (critic timeout, dispatch TOCTOU, git-diff fallback, PostRun backlog) · live-broker drop counter test · zod schemas tightened
4. **Feature track:** §7 Cost Governor (medium, 1.5–2 weeks)

---

_Report generated by 6 parallel audit subagents coordinated by the daily automated audit routine. Transcripts are under the session scratchpad; this report is the durable record._
