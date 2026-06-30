# Daily Audit — 2026-06-30

**Branch:** `claude/happy-franklin-o587yn`
**Base commit:** `a1afd1e` (Merge PR #14 — engineer v2 slice 4c signal lifecycle)
**Scope:** full-repo audit (Go backend, React frontend, SQL migrations) + CI sanity.

---

## CI status

| Gate | Result |
| --- | --- |
| `go test ./...` (44 packages) | pass |
| `go vet` + `gofmt -l` | pass |
| `npm run lint` (web) | 0 errors, 22 warnings (all `react-hooks/exhaustive-deps`) |
| `npx vitest run` (web) | 91/91 pass |

No regressions. The 22 lint warnings cluster in `routes/control-plane`, `routes/experiments`, `routes/llm`, `routes/taste` and all describe the same pattern — `||`-fallback arrays/objects feeding `useMemo`/`useCallback` dep lists. Cleanup item, not a regression.

---

## Findings

Severity scale: **critical** = exploitable now or guaranteed data loss; **high** = data loss / outage under realistic conditions; **medium** = correctness bug or operator-visible bad behaviour; **low** = latent / cosmetic.

### Critical

1. **MCP bearer token never verifies the random secret** — `internal/mcpserver/session.go:44-48`.
   `sessionFromRequest` splits `session:<id>:<opaque>` and accepts any non-empty `parts[2]`. The opaque half is never compared against the value persisted by the dispatcher. Any caller who knows an `engineer_session_id` (returned in plain text by `/api/v1/admin/engineer-sessions` and the operator UI) can hit privileged MCP tools (signals, reads, workspace introspection) as that session by sending `Authorization: Bearer session:<uuid>:anything`.
   **Fix sketch:** persist `sha256(opaque)` on session creation (dispatcher.go:610-616) and constant-time compare in `currentEngineerSessionContext`.

2. **`/api/v1/ws` is unauthenticated and broadcasts every topic** — `internal/api/live.go:21-54`, `internal/httpserver/router.go:114`.
   Mounted outside the admin-token group. Only check is `Origin` against `localhost`/`127.0.0.1`, which a non-browser client can forge and which is satisfied by every loopback co-tenant (sidecars, other local users). Subscribers receive `audit`, `llm`, `council`, `proposals`, etc. with full payloads — including LLM prompts and council reasoning. The operator UI's token plumbing already exists; gate the upgrade behind it (query param or subprotocol so the browser can attach it pre-handshake).

3. **`artifacts.owner_id` has no FK and no plain-column index** — `migrations/000001_initial.up.sql:215-225`, `000004:12-13`.
   The only secondary index is the unique `(owner_kind, owner_id, artifact_kind)`. Hot paths in `internal/research/store_proposals.go:311`, `store_scouts.go:134/263`, `council_votes.go:122`, `scout_candidates.go:34/128`, `operator_control.go:653/714` query `WHERE owner_id = ...` directly and cannot use that leading-`owner_kind` index efficiently. No referential integrity exists, so orphan rows accumulate as parents are deleted. Add a non-unique index on `owner_id` and consider a CHECK + supplementary partial FKs by `owner_kind`.

### High

4. **`local_python.LaunchRun` leaks one timer + cancel per successful run** — `internal/providers/local_python.go:107-115`. The deferred `cancel()` is gated on `err != nil`. On success the function returns without invoking it, and the goroutine in `waitForCompletion` keeps the timeout-derived `runCtx` alive until `spec.Timeout` (default 45m) fires. Every successful local_python launch leaks a context cancel + timer goroutine for that window. The `_ = cancel` line silences `go vet` but doesn't fix the leak. Replace with an unconditional `defer cancel()` after `waitForCompletion` returns, or move ownership of the cancel into the goroutine.

5. **`Dispatcher.runSupervisedSession` drops the caller context** — `internal/engineer2/dispatcher.go:326-343`. Builds `runCtx` from `context.Background()` and discards `ctx` with `_ = ctx`. An admin HTTP call that times out, or an operator who cancels mid-dispatch, has no way to stop the session — `Stop()` is the only escape. The placeholder `cancel` stored under `experimentID` in `reserveExperiment` is also silently overwritten, so the inner cancel is unreachable from `CancelExperiment`. Either thread `ctx` into `runCtx` via `context.WithCancel(ctx)`, or document that dispatch is fire-and-forget and remove the misleading argument.

6. **`Supervisor.Run` leaks the prompt goroutine on context cancel** — `internal/engineer2/supervisor.go:143-146`. The goroutine writes to a 1-buffered `promptErrCh`. If `ctx` cancels and the supervisor returns via `case <-ctx.Done():`, `DispatchPendingPrompt` keeps blocking on opencode I/O. Its eventual send succeeds (buffer is empty) but the goroutine has held opencode state for an arbitrary period after the supervisor "ended."

7. **`live.Broker.Publish` runs `onDrop` while holding the write lock** — `internal/live/broker.go:188-202`. The user-supplied `onDrop` callback is invoked under `b.mu.Lock()`. Any blocking sink (slog with a sync writer, a metrics flush) serializes every publisher behind it — precisely during the incident conditions that triggered the drop. Switch to per-subscriber atomic counters and invoke `onDrop` after `Unlock`.

8. **`sdkModalClient.waitForCompletion` reads `cancelRequested` racily and holds `c.mu` across remote I/O** — `internal/providers/modal.go:458-485`. `CancelRun` writes under `c.mu` (357-360); `waitForCompletion` reads before locking, then takes the lock and calls `syncOutputs` (per-file `readRemoteFile`) while still holding the mutex. Race-detector finding plus a real stall: every other `GetRun`/`CancelRun` blocks on those network round-trips.

9. **000038 down migration silently destroys artifact rows** — `migrations/000038_git_artifact_kinds.down.sql:3-4`. `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')` runs unconditionally with no `RAISE NOTICE`/transaction guard. Reverting one migration removes rows that `experiment_runs` may still reference. The corresponding `000012` up migration that originally expanded `artifact_kind` has no symmetric destructive down either — inconsistency worth fixing before someone rolls back in anger.

10. **`engineer_sessions` lacks indexes for the dispatcher's hot queries** — `migrations/000031_engineer_sessions.up.sql:56`. Only `idx_engineer_sessions_status_created_at` and the UNIQUE on `experiment_id` exist. `engineer_contracts.go:279/333/389` filters `WHERE status IN (...) ORDER BY started_at` (uses `created_at` index, wrong column) and `opencode_session_id` is a natural lookup key with no index at all. Same shape: `thread_backlog_items` polymorphic source FK columns (`source_proposal_id`, etc.) in 000026 have no indexes, so cascade deletes scan the whole table.

11. **API client routes admin-token requests to whatever `VITE_API_URL` resolves to** — `web/src/lib/api-client.ts:64`. `isAdminEndpoint` matches on the relative path, but the actual `fetch` is sent to the absolute URL produced by `new URL(BASE_URL + endpoint, window.location.origin)`. A typo or compromised build env that sets `VITE_API_URL=https://evil.com` exfiltrates the `X-Operator-Token` to that host. Validate that `BASE_URL` is empty or same-origin before attaching the header.

12. **Proposals review buttons render with no handlers** — `web/src/routes/proposals/index.tsx:365-374`. Reject / Request Revision / Approve are inert — no `onClick`, no disabled state, no feature-flag fence. Operators click expecting an action and nothing happens. Either wire the endpoints or hide the buttons behind a clear "coming soon" disabled state.

### Medium

13. **`jobs.Manager.executeMemory` runs handlers with `context.Background()` and no wait group** — `internal/jobs/manager.go:110, 479`. Memory-backed jobs survive `Submit` but get killed mid-flight on shutdown without rollback. Persistent jobs handle this via `RequeueWorkflowRun`; align the two paths.

14. **`writeWSJSON` write deadline races with concurrent ping** — `internal/api/live.go:113-132`. `SetWriteDeadline` is per-connection per-direction; if a ping is queued between deadline-set and `WriteJSON`, the event write inherits the ping's shorter deadline. Under load, large events fail with misleading `i/o timeout` 10s after the ping. Move to a single write path with per-write deadline.

15. **`HydratingWorkspaceManager.excludeVenvFromGit` aborts on missing `.git/info/exclude`** — `internal/engineer2/dispatcher.go:531-548`. `os.ReadFile` returning ENOENT fails the entire `Materialize`. Treat ENOENT as empty contents and continue.

16. **`generateMCPBearerToken` uses the un-trimmed session ID literally** — `internal/engineer2/dispatcher.go:610-616`. Token format relies on `:` as a delimiter; any future session-ID format containing `:` silently breaks `sessionFromRequest`'s `SplitN(token, ":", 3)`. Validate at construction.

17. **`engineer/workspace.materializeWorkspace` joins IDs into paths without rejecting `..`/absolute** — `internal/engineer/workspace.go:72`. IDs are DB-generated UUIDs today; the API boundary doesn't enforce that. Add a `^[a-f0-9-]{36}$` guard before joining.

18. **`workflow_runs.workflow_kind` enum churn re-validates every row** — migrations 000016, 000020, 000021, 000026, 000031. Each `ADD CONSTRAINT ... CHECK` takes an `ACCESS EXCLUSIVE` lock and rescans the table. Switch to `NOT VALID` + `VALIDATE CONSTRAINT` split for future expansions. Same pattern on `proposals_status_check` (000005/000021/000026) and `prompt_versions_role_check` (000022/000031).

19. **`critic_reviews.workflow_run_id` and `.llm_run_id` unindexed** — `migrations/000033_critic_reviews.up.sql`. Both are FKs with cascading actions; deletion of a parent row scans the entire `critic_reviews` table. Same shape on `engineer_iterations.workflow_run_id` (000032:4).

20. **`audit_endpoint` "events recorded" counter shows page-loaded length, not the true total** — `web/src/routes/audit/index.tsx:76`. `items.length.toLocaleString()` after cursor "Load more" gives operators a misleading count of system-wide events. `jobs` and `llm` pages built on the same `useCursorQuery` are likely identical. Either return a total in the envelope or label this as "loaded so far."

21. **Engineer-session detail polling stops at terminal transition** — `web/src/routes/engineer-sessions/$sessionId.tsx:33`. `poll` derives from the session response itself, so the moment a session leaves `running` polling stops — but operators routinely look at the page _during_ that transition. Poll until a terminal status is observed at least once, or always poll cheaply.

22. **`error-boundary` `onReset` invalidates every query** — `web/src/components/error-boundary.tsx:57`. `queryClient.invalidateQueries()` with no key triggers an app-wide refetch storm whenever any boundary recovers. Combined with the single root-layout boundary, one render error in a side panel re-fetches the entire dashboard. Pass a scoped key, or move the boundary nearer the failing route.

23. **`ApiError` extends `Error` without restoring its prototype** — `web/src/lib/api-client.ts:108`. Under the current TS target this can break `error instanceof ApiError` checks, sending `formatApiError` down the generic-string fallback path instead of the structured `code/message`.

### Low

24. **`router.go:35-55` `requireAdminToken` panics on a `nil` handler when `envToken != ""`** — unreachable today; defensive `handler == nil` guard would harden a misconfig.

25. **`api/operator_control.go:222-231` matches storage errors by substring** — couple storage error messages to handler status codes. Define sentinel `errors.Is` targets.

26. **`audit_events` lacks `(target_kind, target_id)` index** — `migrations/000001_initial.up.sql:357`. `operator_control.go:284-329` filters by all three of `actor_kind`, `event_type`, `target_id`; the `target_id`-only path falls back to seqscan.

27. **`idx_experiments_workspace_path` is non-unique** — `migrations/000034_experiments_workspace.up.sql:5-7`. Two experiments can claim the same on-disk workspace silently; `store_experiments.go:586-589` sets it without an upsert/conflict check.

28. **`web/src/lib/schemas/engineer.ts:5,24,69`** — `JsonRecordSchema = z.record(z.string(), z.unknown())` plus `.passthrough()` disables shape enforcement on `metadata`, `feedback`, `input_json`. Downstream `readFeedbackSummary` and the tool-call viewer trust the keys blindly. Lock at least `feedback.summary` / `feedback.next_steps`.

29. **`web/src/components/panels/engineer-session-panel.tsx:168`** — `navigator.clipboard?.writeText(value)` with no success/failure feedback; copies silently fail on non-HTTPS dev or denied permission.

---

## Suggested focus for tomorrow

Three of the criticals are exploitable without an authenticated account:

- The MCP token weakness (#1) plus the visibility of `engineer_session_id` in admin responses gives any loopback caller (or anyone who has scraped a session ID from the UI session storage) full MCP tool access until the session ends.
- The unauthenticated WebSocket (#2) leaks council reasoning, audit events, and LLM payloads to any loopback co-tenant in real time.

Recommend fixing #1 and #2 first as a single PR (`X-Operator-Token` gate on `/api/v1/ws`; sha256-compare on MCP token) — both are small, both close real exposure, and both share the auth plumbing in `httpserver/router.go`.

---

## Proposed major feature: **Cost & Budget Ledger with Engineer-v2 Dispatch Guardrails**

**Why now.** Last week's `feat(engineer2): activate default discovery dispatch` made the engineer pipeline auto-dispatch in production. `thread_allocations.target_budget_cents` already exists but nothing checks it; `/admin/metrics` reports cumulative LLM tokens and `cost_cents` snapshots but offers no per-thread, per-proposal, or per-experiment rollup, and no Modal-vs-local breakdown. The blast radius of "noisy thread chews through budget overnight" just changed and we don't have the seatbelt.

**Problem.** Operators cannot answer "what did this thread cost yesterday?", "which proposal blew the LLM budget?", or "is this experiment about to exceed its allocation?" without ad-hoc SQL. Engineer v2 launches OpenCode sessions that themselves call LLMs, multiplying the surface where uncontrolled cost can hide.

**Sketch.** Add a `cost_ledger` table (`run_id`, `source: llm|compute`, `provider`, `amount_cents`, `tokens`, `ts`, `experiment_id`, `thread_id`, `proposal_id`). Hook writes from `internal/llmtrace` (post-call) and the engineer compute sync loop (Modal billing or local wall-clock × configured rate). Expose `GET /api/v1/control-plane/costs?group_by=thread|proposal|provider|day&since=...`. Wire `thread_allocations.target_budget_cents` into the dispatcher as a soft gate (warn + audit event) at 80% and a hard gate (block dispatch + audit event with `failure_class="budget_exhausted"`) at 100%. Add a `/admin/costs` operator screen with thread × day heatmap and per-experiment cumulative spend.

**Scope.** Backend: ~1 migration, one new service in `internal/costs/`, two new endpoints, two trace hooks, one dispatcher gate. Frontend: one new route, one widget on the control-plane dashboard. **Effort: M / Risk: low** (additive, no schema churn on existing tables).

**Alternative considered.** A proposal-revision loop (close the `revise` verdict) was the other strong candidate from today's review of the roadmap. It is also valuable but lower urgency — `revise` decisions stall but don't burn money. Pick this up next.

---

*Audit run: 2026-06-30 (UTC). Subagent fan-out: backend / frontend / migrations / feature-ideation, ~6 minutes wall-clock.*
