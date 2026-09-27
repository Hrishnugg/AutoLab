# AutoLab Daily Audit — 2026-09-27

**Branch:** `claude/happy-franklin-kst8gj` (from `main` @ `a1afd1e`)
**Scope:** Full repository — 245 Go files across 37 `internal/` packages, 110 TS/TSX files in `web/`, 38 SQL migrations.
**Method:** Parallel subagent review across four dimensions — backend Go correctness/architecture, frontend contract & UX, database + security posture, recent activity & roadmap.
**Author:** Automated daily audit (Claude Code).

---

## Executive Summary

The repo is in generally healthy shape. Constructor-injection is honored across services, the provider interfaces are clean, the live broker + cache primitives are small and testable, the auth path uses SHA-256 + constant-time compare, and there are literally zero `TODO`/`FIXME` markers under `internal/` — an unusually disciplined state.

Three real concurrency bugs surfaced in this pass, all in code that ships to production today:

1. `SignalBus.Publish` can send on a closed channel (panic under normal engineer2 shutdown).
2. `LocalPythonProvider.GetRun` reads run state outside the mutex that `waitForCompletion` writes it under (`-race` will fire; torn snapshots reach operators).
3. `sdkModalClient.GetRun` has the same shape of unlocked-read race on `run.status`/`failureSummary`/`finishedAt`/`costCents`.

The most operator-visible defect is on the **frontend** — `WorkflowKindSchema` is missing five kinds that the backend actively writes (`engineer_session`, `engineer_iteration`, `critic_review`, `ingest`, `manifest_rebuild`), so `/jobs/$jobId.tsx` throws `contract_violation` for any of those rows. Given engineer2 is the current center of gravity and is default-on in prod, this is likely already biting.

On the data-plane side there are no P1 security holes; the notable P2 is the legacy fail-open behavior when `OPERATOR_ADMIN_TOKEN` is unset (admin routes stay wide open for backward compat).

**Top three fixes for the next PR:**

1. Fix `SignalBus` publish-on-closed-channel (P1, one-package change).
2. Add `WorkflowKindSchema` entries for the five missing engineer2 job kinds (P1, one-file change).
3. Fix the `local_python.go` + `modal.go` unlocked reads on run state (P1, two files).

---

## Backend Findings (Go)

### P1 — Correctness Bugs

- **`internal/mcpserver/signal_bus.go:107-113`** — `SignalBus.Publish` snapshots `ch` under `RLock` (line 100-102), releases the lock, and then does `select { case ch <- sig: ... }`. Concurrent `Release` (`:76-85`) closes that channel, so the select can panic with "send on closed channel". Any `ready_for_review`/`blocked` MCP call during `Kill`/`Release` will crash the MCP request goroutine.
- **`internal/providers/local_python.go:157-204`** — `GetRun` reads `run.status`, `run.failureSummary`, `run.finishedAt`, `run.waitErr`, `run.cancelRequested` without `p.mu`, while `waitForCompletion` (`:303-324`) writes them under lock. `go test -race` will fire; operators see torn status/summary and torn `*time.Time` reads.
- **`internal/providers/modal.go:317-352`** — Same pattern: `sdkModalClient.GetRun` releases `c.mu` at line 320 and then reads `run.status`, `run.failureSummary`, `run.finishedAt`, `run.costCents`, `run.request.WorkspacePath`, all mutated by the wait goroutine (`:458-485`). `syncOutputs` (`:487`) may also race `CancelRun` (`:354`) on `*modal.Sandbox`.

### P2 — Defects / Risks

- **`internal/providers/local_python.go:102-115`** — `context.WithTimeout` `cancel` only fires on the error path, leaking one goroutine + timer per successful run.
- **`internal/jobs/manager.go:468-500`** — `executeMemory` uses `context.Background()` and is not tracked by `Manager.Run`'s `WaitGroup`; shutdown cannot cancel in-flight jobs.
- **`internal/cache/ttl.go:33-70`** — `SingleValue.Get` passes the first caller's `ctx` to `load`; if that caller cancels, every coalesced follower gets `context.Canceled` (500 across every open operator tab).
- **`internal/opencode/supervisor.go:110-148`** — `Stop` unconditionally waits on `stopped`; if `waitProcess`'s `s.cmd == cmd` guard fails after a Start retry, `Stop` blocks forever.
- **`internal/live/broker.go:183-203`** — `Publish` holds the write lock across the fan-out; publish latency scales with subscriber count, and `Subscribe`/`Stats` block behind it. UI freeze + `droppedTotal` bumps under bursts.
- **`internal/api/errors.go:37-55`** + **`internal/api/handlers.go:195-201`** — Fallback `http.Error` after `w.WriteHeader` has already fired; encode failures produce corrupt bodies and duplicate-WriteHeader log noise.
- **`internal/api/handlers_experiments.go:270-285`** and **`internal/api/operator_control.go:422-469, 498-511`** — Audit-event write failure surfaces as 500 *after* the underlying mutation committed; client retries → duplicate action.
- **`internal/automation/discovery.go:149-303`** — `runCycle` returns on the first stage error, so a transient council/reviewer failure skips chronicler, manifest rebuild, and memory embedding for the whole cycle (~30m default lag).

### P3 — Code Smells

- **`internal/api/live.go:134-146`** — WebSocket handshake hardcoded to `localhost`/`127.0.0.1`/`::1`; any non-local frontend deploy silently 403s.
- **`internal/engineer2/dispatcher.go:326-343`** — `runSupervisedSession` explicitly discards `ctx` and spawns supervision under `context.Background()`. Deliberate but easy to misread; should have a comment.
- **`internal/scout/service.go:180-205`** — Unbounded goroutine fan-out per candidate into the analysis provider; larger `scoutLimit` values hit rate limits in bursts instead of throttling.
- **`internal/jobs/manager.go:397-435`** — `classifyWorkflowFailure` uses `strings.Contains("cancelled")`; substrings in unrelated errors misroute to `operator_cancelled` with `retryable=true`.
- **`internal/providers/modal.go:459`** — `run.process.Wait(context.Background())` cannot be interrupted by `CancelRun`.
- **`internal/engineer2/supervisor.go:129-141`** — Stream reader may drop the second `streamErrCh` send silently.
- Duplicated helpers `firstNonEmpty`, `defaultString`, `defaultInt64` across 15+ packages; each drifts independently.

### Testing Gaps (Backend)

| Package | Concern |
| --- | --- |
| `internal/ingest` | Zero `_test.go`. Front door of the pipeline. |
| `internal/scout` | 72 LOC of tests against 1,079 LOC of service. |
| `internal/strategic` | 1,681 LOC service, one test file. Governance decision path. |
| `internal/discoverymesh` | 2,800 LOC, 2 test files. Corroboration + planner complexity. |
| `internal/manifests` | 802 LOC service, one test file. |
| `internal/mcpserver/signal_bus` | Concurrent Release/Publish race not exercised (would surface P1). |
| `internal/opencode/supervisor` | Double-Start/Stop race not exercised. |
| `internal/postgres` | Zero tests; MinConns clamping is untested. |

### Notable Tech Debt

- `internal/app/app.go` — 1,359-line wiring monolith.
- `internal/research` — 16,905 LOC across 28 files under one package; several files are 1–2k LOC each.
- Parallel `internal/engineer` (1,672 LOC) and `internal/engineer2` implementations still wired as fallbacks (`app.go:344-347`). No documented removal path.
- `internal/api/handlers.go:189-193` returns 501 `Not Implemented` for many *configuration* branches (jobs, engineer detail when `h.engineerRead == nil`) — misleading to clients.

---

## Frontend Findings (React / TS)

### P1 — Contract-drift Bugs

- **`web/src/lib/schemas/jobs.ts:7-24`** — `WorkflowKindSchema` z.enum omits `engineer_session`, `engineer_iteration`, `critic_review`, `ingest`, `manifest_rebuild`. Emitters confirmed at `internal/engineer2/session.go:169,758`, `supervisor.go:306`, `post_run_supervisor.go:33`; enum enumerated in `migrations/000031_engineer_sessions.up.sql:5-33`. Effect: `web/src/routes/jobs/$jobId.tsx:159` `fetchApiParsed` throws `contract_violation` for these rows → "Failed to load job."
- **`web/src/lib/schemas/manifests.ts:10-22`** — `ManifestPayloadSchema` marks `summary/key_facts/risks/open_questions/recent_learnings/next_actions` as required, but pre-migration manifests (seeded fixtures, older Chronicler builds) may lack them. `web/src/routes/manifests/$manifestId.tsx:204` bails to "Failed to load manifest" even though `deriveManifestView` doesn't read those fields.

### P2 — Defects / Risks

- **`web/src/routes/dashboard/index.tsx:54-57`** — Uses raw `fetchApi<{overview: ControlPlaneOverview}>` instead of `fetchApiParsed`. Backend drift will render wrong numbers silently instead of surfacing a `contract_violation`. Same anti-pattern for experiments/reports/threads on the same page.
- **`web/src/lib/use-engineer-session.ts:36`** — Sets `refetchInterval: RUNNING_REFETCH_INTERVAL_MS` unconditionally with no `refetchIntervalInBackground:false` — 5s wall-clock polling even when idle and backgrounded.
- **`web/src/routes/engineer-sessions/$sessionId.tsx:30`** — `useEngineerSessionDetail(sessionId)` invoked without `poll`, so header/summary tiles never refresh while `status === 'running'` (child queries do).
- **`web/src/routes/jobs/index.tsx:63,131`** — "engineer" KIND filter set = `{engineer_dispatch, engineer_sync, chronicler}`; missing `engineer_session`/`engineer_iteration`/`critic_review`. Same drift bites `WorkflowKindSchema` (P1).
- **`web/src/routes/artifacts/$artifactId.tsx:46`** — Bare `fetch()` bypasses `requestApi`, so it skips base-URL, admin-token, and error-envelope decoding.
- **`web/src/routes/admin-tokens/index.tsx:207`** — Revoke button disabled globally while `revokeMutation.isPending`, and no `onError` — one 500 leaves operator with no feedback and a frozen table.
- **`web/src/routes/audit/index.tsx:76`** — Hero number is `items.length` (loaded pages) but labeled "events recorded". Users read it as total.
- **`web/src/routes/experiments/$experimentId.tsx:73-77,148-149`** — Reads `run.metrics?.primary_metric` / `run.provider_metadata.launch_phase` typed as `Record<string, unknown>`; any silent shape drift renders `NaN`.

### API Contract Drift

- **`WorkflowKindSchema`** vs `internal/engineer2/session.go:169,758` — see P1.
- **`schemas/llm.ts:26-35`** vs `internal/research/store_versions.go:25-34` — `research.PromptVersion` has no `json` tags, so the wire uses PascalCase (`ID`, `Name`, `Role`, `Version`, `Status`, `Template`, `OutputSchemaJSON`, `CreatedAt`). Frontend `normalizePromptVersion` compensates. **Fix at the source** by adding json tags.
- **`schemas/threads.ts:37-45`** vs `internal/research/store_experiments.go:16-31` — same `research.Experiment` PascalCase leak via `ManifestExperimentSummary.Experiment`. Frontend `normalizeLatestExperiment` compensates.
- **`schemas/overview.ts:3-51`** — Strict (no `.passthrough()`); any additive backend field breaks the dashboard.
- **`schemas/manifests.ts`** — see P1 above.

### P3 — Code Smells

- **`web/src/components/ui/page-header.tsx`** — no importers; dead file.
- **`web/src/components/ui/filter-bar.tsx:50`** — `FilterSelect` export has no consumers; half-dead file.
- **`web/src/routes/memory/index.tsx:63-70`** — Search `<input>` has no `id`/`<label>`; buttons missing `type="button"`.

### Testing Gaps (Frontend)

| Area | Concern |
| --- | --- |
| `web/src/routes/admin-tokens` | Issuance / reveal-once / revoke / clipboard: zero vitest. |
| `web/src/routes/engineer-sessions/$sessionId.tsx` | Iteration timeline, critic verdict, tool-call expansion untested. |
| `web/src/lib/use-cursor-query.ts` | Pagination primitive powering jobs / audit / artifacts / LLM. |
| `web/src/lib/api-client.ts` | `isAdminEndpoint`, `fetchApiParsed` error mapping, 401 dev-warn branch. |
| `web/src/lib/telemetry.ts` | 1s rate-limit gate on `reportClientError`. |
| `/engineer-sessions` route | Suppressed in CI via `.github/workflows/e2e.yml:48` `ENGINEER_SESSIONS_ENABLED: "false"` — engineer2 default-on in prod but has **no browser regression gate**. |

---

## Database & Security Findings

### P1 — Security Holes
None found.

### P2 — Security Risks

- **`internal/httpserver/router.go:194-197`** — Admin-token middleware only installs when `OPERATOR_ADMIN_TOKEN` env is non-empty. Any deployment that migrates fully to per-operator DB tokens and unsets the env silently strips auth from every `/admin/*` write and `/experiments/{id}/{cancel,pause,rerun}`. CLAUDE.md documents this as intentional back-compat; needs at minimum a loud startup warning.
- **`internal/api/live.go:134-146`** + **`internal/httpserver/router.go:83-97`** — CORS/WS origin allowlist hardcoded to loopback. Widening it while `AllowCredentials: true` is set flips into a CSRF surface.
- **`internal/workspace/hydrate.go:86`** — `git clone --depth=1 <repoURL> <targetDir>` with no `--` separator. `normalizeGitHubRepoURL` sanitizes input, so defense-in-depth only.
- **`internal/engineer/workspace.go:72`** — `filepath.Join(WorkspacesDir, experiment.ID, run.ID)` assumes DB-generated UUIDs; no explicit validation against `..` at the path-construction boundary.

### Migration / Schema Issues

- **`migrations/000001_initial.up.sql:14-388`** — Zero `IF NOT EXISTS` guards on any CREATE TABLE / INDEX / TRIGGER. Partial-failure reruns abort.
- **`migrations/000019_taste_calibration.up.sql`**, **`000020_discovery_mesh.up.sql`**, **`000021_strategic_council_allocator.up.sql`**, **`000029_operator_control_plane.up.sql`** — Same non-idempotency on new tables/indexes/triggers (recent 000031+ migrations already use `IF NOT EXISTS`).
- **`migrations/000021_strategic_council_allocator.up.sql:132-155`** — `INSERT INTO portfolio_policies ... ON CONFLICT DO NOTHING` has no conflict target; PK is a fresh UUID so it never fires, and reruns duplicate the seed row, then the `UNIQUE partial index on active WHERE active` rejects the second run mid-migration.
- **Polymorphic FKs** — `artifacts.owner_id` (`:231-242`), `taste_scores.target_id` (`:145-161`), `audit_events.target_id` (`:312-321`) all use `owner_kind IN (...)` with no FK. Deleting an experiment_run / proposal / report / manifest orphans its artifacts.
- **Unindexed FKs** — `llm_runs.workflow_run_id` and `llm_runs.prompt_version_id` are FKs but neither is indexed (see perf).
- **All 38 up.sql files have matching down.sql** — no drift.

### Query Performance Risks

- **`internal/research/operator_control.go:807-811, 882-886`** — LATERAL `SELECT jsonb_agg(...) FROM llm_runs WHERE workflow_run_id = wr.id` per workflow_run row with no index on `llm_runs(workflow_run_id)`. Add index.
- **`internal/research/operator_control.go:475-501`** — `ListLLMRuns` filters on provider / model / status / role / workflow_kind; only `idx_llm_runs_created_at` exists. Filtered pages seq-scan.
- **`internal/research/operator_control.go:915-943`** — 27-subselect `GetControlPlaneOverview`. Several hit unindexed status/date filters (`experiment_runs.status`, `manifests.status`, `discovery_tasks.status`, `workflow_runs.status`). Cache masks steady-state; cold + post-invalidate fetches thrash.
- **`internal/research/thread_programs.go:246-268`** — `tx.QueryRow(INSERT ... RETURNING ...)` inside a `for _, item := range params.BacklogItems` loop. Classic N+1; multi-row INSERT collapses it.
- **`internal/research/scout_candidates.go:126-160`** — Correlated `LEFT JOIN LATERAL` for latest full_text; no `(research_item_id, content_type, created_at DESC)` composite on `source_documents`.

### Auth & Access Control (Positive)

- Router gates `/api/v1/admin/*` writes AND `/experiments/{id}/{cancel,pause,rerun}` in one group (`internal/httpserver/router.go:194-231`).
- Both DB and env auth paths use `subtle.ConstantTimeCompare` (`internal/api/auth_validator.go:20-41`, `internal/research/operator_tokens.go:143-166`).
- Raw operator tokens returned only at issuance (`internal/api/handlers_admin_tokens.go:62-65`); log entries carry `token_id`/`token_prefix`/`operator_name` only.
- Storage: sha256(raw) as `token_hash`, 8-char `token_prefix`, partial index excludes revoked rows.
- No `dangerouslySetInnerHTML`, `rehype-raw`, `marked`, or `markdown-it` in `web/`.
- `internal/storage/local.go:50-90` `ReadURI` rejects `file://` URIs escaping the artifact root (covered by tests).

---

## Recent Activity Review

### Center of Gravity

The last ~25 commits are almost entirely **Engineer v2 / OpenCode critic harness** — session runtime, workspace scaffolder, MCP read-only + signal tools, critic service, post-run supervisor, chronicler handoff, and the `/engineer-sessions` operator screens. The most recent five commits are CI stabilization for the resulting Playwright suite.

### Half-Finished / Regression Risk

- Five consecutive CI-only fixups on the e2e workflow (`bf5258f → e2d4045 → 2622c0c → 19dc469 → 4d7f69f`) rewriting the same lines in `.github/workflows/e2e.yml` and `web/playwright.config.ts` — classic thrash signature.
- Engineer sessions e2e intentionally suppressed in CI via `ENGINEER_SESSIONS_ENABLED: "false"` (`.github/workflows/e2e.yml:48`), but engineer2 is **default-on in prod** (`internal/config/config.go:547`). No browser regression gate on the primary path.
- Live engineer2 e2e (`internal/engineer2/e2e_test.go:45-48`) is gated behind both `AUTOLAB_RUN_DB_INTEGRATION=1` and `AUTOLAB_RUN_ENGINEER_E2E=1` — skipped even on `make test`.
- `internal/api/operator_control.go:88` still has a `notImplemented(w, "prompt versions")` fallback branch — `/api/v1/prompt-versions` degrades to 501 when `h.research` is nil.
- Two prior P2 bugs from `operator-qa-report-2026-04-16.md` remain unresolved: `/audit` renders `[object Object]` for structured payloads; `/llm` "Load more" increases loaded count without expanding the visible table. Nothing in the last 30 commits touches those routes.

### Test Discipline

Strong on the backend. Every meaningful Engineer v2 commit ships a matching `_test.go` — `session_test.go` (535 lines), `supervisor_test.go` (943 lines), plus dispatcher, post_run, review_builder, critic, opencode client/ingest/supervisor, workspace snapshot/hydrate/scaffolder, MCP tools tests, and a full db-backed integration test in `internal/integration/engineer2_chronicler_handoff_test.go`. The gap is **browser regression** on the new `/engineer-sessions` route — Vitest component tests exist, but it's excluded from the Playwright gate.

---

## Feature Proposal — Thread Allocation Enforcement

_(Turn strategic Council decisions into dispatch gates.)_

### Problem

The strategic Council and operator overrides both write `target_budget_cents`, `max_parallel_experiments`, `dispatch_policy`, and `queue_priority` into `thread_allocations` (see `internal/strategic/service.go:843-911` and `internal/api/operator_control.go:282`), and the `/council` UI already exposes an override editor. But **nothing consumes them at dispatch time** — a `grep` of `internal/engineer/` and `internal/engineer2/` for `MaxParallelExperiments` or `target_budget_cents` returns zero hits, and `internal/engineer2/dispatcher.go:605` picks its per-run budget from env config (`EngineerTotalCostCents` / `EngineerDollarsPerExperiment`) instead of the thread's allocation.

The result: the strategic Council is decorative for the actual execution loop. `docs/archive/spec-feature-parity-audit.md` calls this out explicitly ("cost governance is still below spec", "no strategic allocation authority"). The plumbing — the `TopicAllocations` broker topic (`internal/live/broker.go:26`), the override table, the audit_events flow — is already in place; only enforcement is missing.

### Proposed Slice (v1)

- **New package `internal/engineer2/allocation`** (or extend `budget.go`) exposing `Gate(ctx, threadID, proposedBudgetCents) → (admit | defer{reason, retryAfter}, effectiveAllocation)`.
- **Enforcement hook in `engineer2/dispatcher.go`** right before workspace launch: read the thread's allocation + in-flight experiments (`experiments.status in ('queued','launched','running')`, plus 24h/7d `sum(cost_cents)` over `experiment_runs`), defer launch when projected total would breach `target_budget_cents` or when in-flight count already hits `max_parallel_experiments`.
- **Migration 000039** adds an indexed materialized function `thread_allocation_usage(thread_id) → (spent_24h_cents, spent_7d_cents, inflight_cents, inflight_experiments, available_budget_cents, available_slots)`. No new tables.
- **Deferred dispatch loop** — on gate rejection, insert `workflow_runs` of kind `engineer_dispatch_deferred` with `run_at = now() + backoff` and a payload citing the blocking allocation snapshot. Automation loop re-picks it up on `TopicExperiments` publish (broker fan-out already invalidates the cache).
- **New admin endpoints:**
  - `GET /api/v1/admin/thread-allocations/{threadId}/usage` — snapshot above.
  - `GET /api/v1/admin/dispatch/deferred` — currently deferred experiments + reason + next attempt.
- **Live events** — publish on `TopicAllocations` when usage changes and on `TopicJobs` when a dispatch defers.
- **Frontend:**
  - Extend the thread-allocation table on `web/src/routes/council/index.tsx` with a "Utilization" column (spent / in-flight / budget cap; parallel slots used / cap) + a warning glyph at >90%.
  - "Deferred by allocation" section on `web/src/routes/jobs/index.tsx` with jump-to-thread links.
  - Badge on `/experiments/$experimentId` when launch was deferred, showing the gating reason.
- **Audit trail** — emit `dispatch_deferred` (per gate rejection) and `dispatch_admitted` (tight but passed) rows in `audit_events`.

### Why Now

Engineer v2 just started **actually launching** reviewed OpenCode workspaces in the last two weeks (`ce08de3`, `8ef9f63`, `a29e868`). For the first time, real thread-level spend accumulates fast enough to matter. Strategic Council + operator overrides are already producing `target_budget_cents` and `max_parallel_experiments` values — connecting the last wire is now the smallest change that turns the strategic Council from advisory into authoritative.

### Effort Estimate

**Medium — ~1 focused week for one engineer.**

- 1–2d: allocation gate + usage query + migration + gate unit tests.
- 1d: deferred-dispatch loop + `workflow_runs` wiring + event-driven wakeup on `TopicExperiments`.
- 1d: two admin endpoints + schema updates + live-event publish.
- 1–2d: frontend utilization column, deferred-jobs list, badge, tests.
- 1d: integration test end-to-end (thread hits cap → new proposal defers → completing experiment unblocks it).

### Risks & Open Questions

- **Source of truth for spend** — `experiment_runs.cost_cents` (post-hoc actual) vs `experiments.compute_estimate.budget_cents` (pre-launch estimate). Recommendation: reserve against estimate at admit time, reconcile on completion.
- **Ad-hoc reruns** (`POST /experiments/{id}/rerun`) may lack a thread — either bypass the gate with an audit event, or attach reruns to parent's thread.
- **Deferral starvation** — a thread with `max_parallel_experiments=1` whose single experiment is stuck. Cap deferral count then fail loudly with `provider_allocation_stuck` (reuses the 000029 diagnostics schema).
- **Interaction with `queue_priority` and `dispatch_policy`** — v1 should honor `dispatch_policy='paused'` as unconditional block; leave true priority-aware scheduling to v2.

---

## Prioritized Punch List (Actionable Tomorrow)

| Rank | Item | Where | Cost |
| ---: | --- | --- | --- |
| 1 | Fix `SignalBus.Publish` send-on-closed race | `internal/mcpserver/signal_bus.go:107-113` | XS |
| 2 | Add missing enum entries to `WorkflowKindSchema` | `web/src/lib/schemas/jobs.ts:7-24` | XS |
| 3 | Add mutex around run-state reads in `local_python.go` and `modal.go` `GetRun` | `internal/providers/{local_python,modal}.go` | S |
| 4 | Migrate `dashboard/index.tsx` fetches onto `fetchApiParsed` | `web/src/routes/dashboard/index.tsx:54-57` | S |
| 5 | Add index on `llm_runs(workflow_run_id)` | new migration | XS |
| 6 | Relax `ManifestPayloadSchema` required fields (or backfill migration) | `web/src/lib/schemas/manifests.ts:10-22` | S |
| 7 | Fix `context.WithTimeout` cancel leak on success path | `internal/providers/local_python.go:102-115` | XS |
| 8 | Fix broker `Publish` holding write lock across fan-out | `internal/live/broker.go:183-203` | S |
| 9 | Emit startup log warning when admin auth is fail-open | `internal/httpserver/router.go:194-197` | XS |
| 10 | Fix `portfolio_policies` seed with proper `ON CONFLICT` target | `migrations/000021_strategic_council_allocator.up.sql:132-155` | XS |
| 11 | Add `json` tags to `research.PromptVersion` and `research.Experiment` | `internal/research/store_versions.go`, `store_experiments.go` | S (touches web schemas too) |
| 12 | Un-gate `/engineer-sessions` in Playwright CI | `.github/workflows/e2e.yml:48` | S |

---

_End of report._
