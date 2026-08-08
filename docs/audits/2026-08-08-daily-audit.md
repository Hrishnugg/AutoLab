# Daily Repo Audit — 2026-08-08

Author: automated review (Claude Code scheduled routine)
Branch reviewed: `claude/happy-franklin-q0mzte` (parity with `main` HEAD `a1afd1e`)
Prior full audit on record: [`docs/archive/operator-qa-report-2026-04-16.md`](../archive/operator-qa-report-2026-04-16.md) / [`operator-qa-report-2026-04-17.md`](../../operator-qa-report-2026-04-17.md) (both operator-flow QA rather than full code review).

## Scope

- Static code review across `internal/` (Go backend), `web/src/` (React operator UI), `migrations/`, and top-level docs.
- Baseline gates run locally: `make lint`, `go test ./...`, `npx vitest run`, `npm run lint`.
- No servers were started; no destructive changes made; the working tree is unchanged apart from this document.
- Coverage was fan-out via four parallel subagents (backend correctness, frontend correctness, migrations+DB, recent-commits+doc drift), plus targeted verification of P1 findings against source.

## Severity legend

- **P1** — real defect with active exploit path or process-crashing failure mode; fix immediately.
- **P2** — meaningful operator-facing defect or hidden data-integrity risk; queue for the next commit round.
- **P3** — minor defect, race, or performance foot-gun; batch with related work.
- **P4** — informational note; consider when touching the file for other reasons.

## Baseline gates

| Gate | Result | Notes |
|---|---|---|
| `make lint` (go vet + gofmt diff) | ✅ clean | No unformatted files, no vet flags. |
| `go test ./...` | ✅ 43/43 packages pass | Longest package: `internal/providers` ~11.8 s; three packages have no test files (`cmd/lab`, `internal/ingest`, `internal/postgres`). |
| `npx vitest run` (web unit tests) | ✅ 91/91 tests across 27 files | Duration ~12 s. |
| `npm run lint` (eslint) | ✅ 0 errors, ⚠️ 22 warnings | All warnings are `react-hooks/exhaustive-deps` on the `foo ?? []` idiom — no runtime consequence in current uses, but the pattern will bite if any of those arrays get mutated in place. |
| `grep -rE 'TODO\|FIXME\|XXX\|HACK' internal/ cmd/` | ✅ 0 hits | Notably clean; a rare finding for a repo this size. |

Repo shape today: 154 Go source files (60,291 LoC) + 92 Go test files; 17 web routes; 20 zod schema modules; 38 migrations. Zero open pull requests. HEAD is 2026-06-08; the tree has been quiet for ~2 months of wall-clock time (though the CLAUDE.md `currentDate` used for this run is 2026-08-08).

## Findings — most-severe first

### P1 — MCP bearer token is not actually a secret

- **Where:** [`internal/mcpserver/session.go:29-49`](../../internal/mcpserver/session.go) parses `Authorization: Bearer session:<sessionID>:<opaque>` but throws the `<opaque>` component away — only `sessionID` is stored. [`internal/mcpserver/session_helpers.go:19-33`](../../internal/mcpserver/session_helpers.go) then looks up the session by ID alone.
- **What's wrong:** [`internal/engineer2/dispatcher.go:610`](../../internal/engineer2/dispatcher.go) mints a real random `<opaque>` at session start and hands it to the spawned OpenCode subprocess — but the server never remembers or compares it. The `/api/v1/mcp/engineer` mount ([`internal/httpserver/router.go:241`](../../internal/httpserver/router.go)) sits **outside** the `requireAdminToken` middleware, so anyone who can reach that URL and knows a session UUID (session IDs appear in `/api/v1/admin/engineer-sessions`, workflow-run payloads, `audit_events.details`, and error messages) can call every session-scoped tool.
- **Blast radius:** the write-tools `autolab_declare_ready_for_review`, `autolab_declare_blocked`, and `autolab_request_architect_revision` can be forced on somebody else's in-flight experiment — prematurely committing/tagging the workspace, enqueueing a Critic review, or escalating to the Architect. Read tools leak partial workspace state.
- **Fix sketch:** persist the opaque secret alongside the session row (already have `engineer_sessions`), have `sessionFromRequest` return it, and have `session_helpers.currentEngineerSessionContext` require `constant-time` match against the stored value. Alternatively, mount the MCP router behind an equivalent middleware that resolves the token via a dedicated `engineer_session_tokens` table (mirrors the `operator_tokens` sha256 pattern).

### P1 — SignalBus race can send on a closed channel

- **Where:** [`internal/mcpserver/signal_bus.go:100-112`](../../internal/mcpserver/signal_bus.go).
- **What's wrong:** `Publish` acquires the read lock, resolves the subscriber channel, releases the lock at L102, and then does `case ch <- sig:` at L108. `Release` (called from the dispatcher on terminal transitions) takes the write lock and closes the same channel. If those two goroutines interleave — supervisor tears the session down while an in-flight MCP tool call is between the RUnlock and the send — the send hits a closed channel and panics. `handleToolCall` has a `recover`, so the panic is swallowed, but each occurrence pollutes logs, aborts the tool response mid-write, and any panic that escapes the recovery kills the whole process.
- **Repro under `-race`:** `TestSignalBusPublishAndRelease` only covers sequential Publish→Release; a concurrent variant will flag every run.
- **Fix sketch:** replace the direct send with a `select { case ch <- sig: case <-releasedCh: }`, where `releasedCh` is closed atomically by `Release` before it closes the value channel; or wrap the send in `defer func(){ recover() }()` combined with a per-subscription mutex.

### P2 — Migration 000012 down migration is broken on any historical DB

- **Where:** [`migrations/000012_engineer_workspaces_and_artifacts.down.sql:18-27`](../../migrations/000012_engineer_workspaces_and_artifacts.down.sql).
- **What's wrong:** the down re-adds `artifacts_artifact_kind_check` **without** the `'source_pdf'` value that was in the allowlist since migration 000004. Any DB that ever ran the scout pipeline (which writes `owner_kind='research_item', artifact_kind='source_pdf'` — see `store_scouts.go:135-137`) has rows the recreated constraint immediately rejects: `check constraint "artifacts_artifact_kind_check" is violated by some row`. The down aborts mid-flight and leaves the schema half-rolled.
- **Blast radius:** silent as long as nobody actually rolls back — but the whole point of a `.down.sql` is that recovery is unblocked. Today, recovery is not.
- **Fix sketch:** re-include the pre-existing kinds (`source_pdf`, `figure`, `notebook`, `workspace`, `report`) in the recreated constraint, matching the state after 000004.

### P2 — Migration 000026 down re-creates a unique index that seed data already violates

- **Where:** [`migrations/000026_architect_thread_programs.down.sql:1-2`](../../migrations/000026_architect_thread_programs.down.sql).
- **What's wrong:** unconditionally `CREATE UNIQUE INDEX ... ON experiments (proposal_id)`, undoing the whole point of 000026 (which explicitly dropped that index because backlog items produce multiple experiments per proposal). Any DB with legitimate multi-experiment data — including anything freshly seeded via `scripts/seed.sql:114-119` — fails the down with a duplicate-key error.
- **Fix sketch:** either drop the index recreation entirely (living with a lost invariant is acceptable for a down migration), or wrap it in a guard that dedupes / logs the violating rows first.

### P2 — Admin routes are silently wide-open when `OPERATOR_ADMIN_TOKEN` is unset

- **Where:** [`internal/httpserver/router.go:194-197`](../../internal/httpserver/router.go). The `requireAdminToken` middleware is only installed when `adminToken != ""`; otherwise the entire `/api/v1/admin/*` tree (including token issuance, allocation overrides, Chronicler kicks, thread-program writes) plus `/experiments/{id}/{cancel,pause,rerun}` runs unauthenticated. `CLAUDE.md:79-80` documents this as "legacy behavior"; `AGENTS.md:85` mirrors it; **`README.md:27` contradicts both** and claims it fails closed. A misconfigured deploy silently exposes control-plane writes.
- **Fix sketch:** delete the `if adminToken != ""` guard, keep the `admin_token_not_configured` 503 branch, add a bootstrap log-line when no token is present. Update all three docs to agree. Set a matching value in `web/.env.local` for the frontend.

### P2 — Dispatcher `Stop` can deadlock on the placeholder `done` channel

- **Where:** [`internal/engineer2/dispatcher.go:316-343`](../../internal/engineer2/dispatcher.go) (placeholder `done` in `reserveExperiment` around L194; wait on it in `Stop` at L148).
- **What's wrong:** `reserveExperiment` stores a placeholder `dispatchedSession{cancel: func(){}, done: make(chan struct{})}`. `runSupervisedSession` later replaces it after `prepareSession`/`buildWorkspaceSeedFiles`/`CreateExperimentRun`/`Start`. If `Stop(ctx)` runs during that window, it snapshots the placeholder, calls the no-op cancel, and waits on the never-closed `done`. On shutdown paths that pass `context.Background()` (there are a few in `cmd/lab`), the process hangs forever.
- **Fix sketch:** close the placeholder `done` on any early-exit path in `reserveExperiment` / `releaseExperiment`, or replace the placeholder with a real cancel-func immediately when the run goroutine starts and use `context.WithCancel` end-to-end.

### P2 — Audit-page event-type filter matches values the backend never emits

- **Where:** [`web/src/routes/audit/audit-constants.ts:9-19`](../../web/src/routes/audit/audit-constants.ts) vs the real `audit_events.event_type` values used by handlers.
- **What's wrong:** every option (`approve`, `resolve`, `override`, `cancel`, `rerun`, `replan`, `status_change`, `policy`) is a short label with no matching backend key. Real values are dotted (`experiment.cancelled`, `experiment.rerun_requested`, `thread_allocation_override.upserted`, ...). Backend does exact-match on `event_type`; the UI returns "No events match your filters" for every non-empty selection.
- **Fix sketch:** replace the option values with actual event_type prefixes and swap the backend WHERE clause to `event_type LIKE $1 || '%'`, or centralize the enum in a Go source of truth exported to zod.

### P2 — `/experiments` status filter silently drops `pending` and `paused`

- **Where:** [`web/src/lib/schemas/search.ts:100-102`](../../web/src/lib/schemas/search.ts) reuses `JobStatusValues` (queued/running/succeeded/failed/cancelled) for experiment search. The Experiments page pill row offers `paused` and `pending`, which `validateSearch` strips as invalid.
- **Fix sketch:** define an `ExperimentStatusValues` union that mirrors the DB state and use it in both the pill definitions and the search schema.

### P2 — LLM Observability leans on ad-hoc case-conversion because `prompt_versions` JSON is PascalCase

- **Where:** [`internal/research/store_versions.go:25-34`](../../internal/research/store_versions.go) has no JSON struct tags → `/api/v1/prompt-versions` returns `ID`, `Name`, `Role`, etc. [`web/src/routes/llm/index.tsx:39-48, 330-353`](../../web/src/routes/llm/index.tsx) manually maps PascalCase → snake_case in `normalizePromptVersion`, and the corresponding zod schema in [`web/src/lib/schemas/llm.ts`](../../web/src/lib/schemas/llm.ts) declares snake_case fields. Routing this response through `fetchApiParsed` today would zero out every card.
- **Fix sketch:** add `json:"..."` tags on the Go struct and delete the frontend alias.

### P2 — Admin-tokens Revoke button has no failure UI

- **Where:** [`web/src/routes/admin-tokens/index.tsx:53-58, 202-212`](../../web/src/routes/admin-tokens/index.tsx). `revokeMutation` lacks an `onError` and per-row feedback; on a 401 / 404 / 500 the button just re-enables silently. Operators will click Revoke repeatedly assuming the API is slow.
- **Fix sketch:** thread a `formatApiError` toast plus a row-level `errorMessage` state, matching the pattern used on `/experiments/$id`.

### P2 — `NextManifestVersion` + `CreateManifest` race can lose a rebuild

- **Where:** [`internal/research/store_manifests.go:40-58`](../../internal/research/store_manifests.go) reads `MAX(version)+1` in its own single-shot query; the service then writes an artifact to disk; only then does `CreateManifest` open a fresh tx to insert. Two concurrent rebuilds for the same `(scope, thread_id)` compute the same version, both write different-checksum artifacts to disk, and one insert fails on the unique index. Loser bubbles up as a 500 with an **orphaned artifact on disk**.
- **Fix sketch:** wrap the version + insert in a single tx with `SELECT … FOR UPDATE` on the parent row (thread / scope), or add a retry loop with `ON CONFLICT DO NOTHING RETURNING` and delete the losing artifact.

### P3 — `revision_requested` bypasses the active-proposal uniqueness invariant

- **Where:** [`internal/research/store_proposals.go:148`](../../internal/research/store_proposals.go) treats `revision_requested` as an active status, but `idx_proposals_active_source_unique` (last touched in migration 000017) doesn't include it. Concurrent scout/architect passes on the same `source_research_item_id` while a proposal sits in `revision_requested` can both succeed the preflight and both INSERTs succeed. Two "active" proposals per research item is exactly what the index was created to prevent.
- **Fix sketch:** add `revision_requested` to the partial-index predicate in a new migration (000039), and add a covering `SELECT … FOR UPDATE` in the preflight.

### P3 — Supervisor event-stream goroutine leaks when `runCtx` isn't cancelled on Run return

- **Where:** [`internal/engineer2/supervisor.go:127-141`](../../internal/engineer2/supervisor.go) reading a `runCtx` created via `context.WithCancel(context.Background())` in [`internal/engineer2/dispatcher.go:326-343`](../../internal/engineer2/dispatcher.go). The dispatcher does `defer d.releaseExperiment(...)` but never `cancel()`s the ctx. If the event-stream goroutine is blocked on `case eventCh <- event:` while `Run` exits via a terminal verdict, `stream.Close()` doesn't unblock the sender and `ctx.Done()` never fires. The goroutine pins the SSE body, iterator, and per-event allocations for the process lifetime.
- **Fix sketch:** defer `cancel()` alongside `releaseExperiment`; add a small select on `runCtx.Done()` in the sender branch.

### P3 — `handleSessionIdle` returns early without deleting already-persisted snapshots

- **Where:** [`internal/opencode/ingest.go:185-196`](../../internal/opencode/ingest.go). Given three buffered assistant messages, if the DB call in `flushAssistantMessage` for message #2 fails (transient pgx / deadline), message #1 has already inserted rows into `llm_runs` and added to `engineer_session_usage`/`engineer_iteration_usage`, but the loop returns at L188 before the delete at L191-195. A subsequent `session.idle` re-emits `CreateLLMRun` for message #1 — duplicating cost, tokens, and turn counts. `CreateLLMRun` has no `ON CONFLICT`, so duplicates persist silently.
- **Fix sketch:** move the delete into a `defer` that runs before the return, or batch all inserts + deletes into one tx.

### P3 — `LocalPythonProvider.GetRun` reads mutating state without holding `p.mu`

- **Where:** [`internal/providers/local_python.go:157-203`](../../internal/providers/local_python.go) reads `run.status`, `run.cancelRequested`, `run.failureSummary`, `run.waitErr`, `run.finishedAt` without the mutex `waitForCompletion` writes under (L299-325). Race detector will flag it; on real hardware you can observe torn strings and stale `status` bleeding into `ApplyExperimentRunSync`.
- **Fix sketch:** promote the read path into a small method that acquires `p.mu.RLock()`.

### P3 — `/jobs` hero stats stop being true above 4,000 workflow runs

- **Where:** [`web/src/routes/jobs/index.tsx:77-101, 103-123`](../../web/src/routes/jobs/index.tsx). `fetchJobSummary` walks `fetchJobCatalog` capped at 20 pages × 200 records. On a busy control plane, total / running / failed / queued / succeeded / success-rate silently understate the queue.
- **Fix sketch:** ship a dedicated `GET /api/v1/jobs/summary` that runs the aggregate in SQL and add it to the control-plane cache-invalidation topics.

### P3 — Row `<tr>` "buttons" on Experiments and Entities pages don't respond to Space

- **Where:** [`web/src/routes/experiments/index.tsx:134-141`](../../web/src/routes/experiments/index.tsx) and [`web/src/routes/entities/index.tsx:212-220, 287-294, 351-355`](../../web/src/routes/entities/index.tsx). `tabIndex={0}` + `onClick` + `onKeyDown` for Enter only, no `role="button"`, no `aria-label`. Keyboard-only operators hit Space and nothing happens; screen readers say "row" not "button".
- **Fix sketch:** copy the pattern from [`web/src/routes/jobs/index.tsx:341-354`](../../web/src/routes/jobs/index.tsx) which handles this correctly.

### P3 — Store methods on `operator_tokens.go` are missing the `s.db == nil` guard

- **Where:** [`internal/research/operator_tokens.go:70, 85, 113, 149, 164`](../../internal/research/operator_tokens.go). Inconsistent with every other store method. On a Store constructed without a live DB (tests, ops CLIs, early boot), any admin-token call nil-derefs and panics — hitting the `requireAdminToken` middleware turns a benign 503 into a process crash.
- **Fix sketch:** copy the `if s.db == nil { return ..., ErrDatabaseUnavailable }` guard from `store_manifests.go:41`.

### P3 — N+1 query in `ListDiscoveryDirectionPlans`

- **Where:** [`internal/research/discovery_mesh.go:1067-1117`](../../internal/research/discovery_mesh.go) (esp. L1106). Outer plans query is scanned in a `rows.Next()` loop that calls `s.listDiscoveryDirectionPlanCandidates(plan.ID)` inline — one extra query per plan, each forcing a second pool acquisition while the outer cursor is held. Default `Limit=10` ⇒ 1 + 10 queries per invocation.
- **Fix sketch:** pull all candidates in one query grouped by plan id, then join in-memory.

### P3 — `syncExperimentStatusToLatestRun` has no row lock

- **Where:** [`internal/research/store.go:49-75`](../../internal/research/store.go). Under READ COMMITTED (pgx default), two concurrent `ApplyExperimentRunSync` / `UpdateExperimentRunLaunch` calls for different runs of the same experiment can each read a different "latest" run and race on `UPDATE experiments.status`. Last writer wins with a stale view; correctness of the dashboard depends on eventual reconciliation.
- **Fix sketch:** `SELECT id FROM experiments WHERE id = $1 FOR UPDATE` inside the caller's tx before the read.

### P3 — Experiments detail live-invalidation omits engineer-session keys

- **Where:** [`web/src/routes/experiments/$experimentId.tsx:99-111, 185-193`](../../web/src/routes/experiments/$experimentId.tsx). `useLiveSubscription` lists experiments/proposals/threads/artifacts/audit but not the engineer-session query keys, and `invalidateExperimentData` (Pause/Cancel/Rerun/Sync) omits them too. A session transition to `blocked`/`completed` isn't visible in the side panel until the operator navigates away.
- **Fix sketch:** register `queryKeys.engineerSession(experimentId)` and add it to the invalidation set.

### P3 — Filter chip toggles race their own state via stale `filters` closure

- **Where:** [`web/src/routes/experiments/index.tsx:36-46`](../../web/src/routes/experiments/index.tsx) and [`web/src/routes/llm/index.tsx:79-88`](../../web/src/routes/llm/index.tsx). `setFilter` closes over `filters` (a fresh object literal per render) and merges `[key]: value` into it. Back-to-back toggles before a re-render both start from the same snapshot; the first toggle silently disappears from the URL.
- **Fix sketch:** derive the next-state from `navigate(({search}) => …)` (TanStack Router supports functional updates), or reduce over a ref-tracked filter object.

### P3 — Artifact-content preview bypasses `BASE_URL`

- **Where:** [`web/src/routes/artifacts/$artifactId.tsx:44-52`](../../web/src/routes/artifacts/$artifactId.tsx) uses raw `fetch()` on a relative URL. In any deployment where `VITE_API_URL` differs from the origin, the preview request hits the frontend origin instead of the API and returns the SPA index — every "Content Preview" panel says "Preview unavailable" while the metadata card above loads fine.
- **Fix sketch:** route through `api-client.ts`.

### P4 — `Rerun` uses substring matching to detect "no active run"

- **Where:** [`internal/engineer/service.go:502-506`](../../internal/engineer/service.go). Any refactor of `latestActiveRun`'s error text (localization, wrapping, sentinel) silently disables the guard. Not a live bug; a live trap for the next refactor.

### P4 — `ObserveTurn` is defined but unreferenced

- **Where:** [`internal/engineer2/session.go:634-642`](../../internal/engineer2/session.go). If a future refactor wires it up, `RefreshUsageState` at L697-707 unconditionally overwrites `state.TotalCostCents` / `state.TotalTurns` from the DB row on every `session.idle`, silently discarding any in-memory increments.

### P4 — Assistant messages for un-idled sessions leak in `Ingest.assistantMessages`

- **Where:** [`internal/opencode/ingest.go:106-149`](../../internal/opencode/ingest.go). Map is only pruned on matching `session.idle`. Sessions killed for any other reason leak a few KB each; bounded only by process restart.

### P4 — In-memory job manager grows `m.order` without eviction

- **Where:** [`internal/jobs/manager.go:104-107`](../../internal/jobs/manager.go). Only exercised when the job path uses the in-memory backend, but harmful in long-lived dev processes.

### P4 — Nav dropdown lacks `aria-expanded` / Escape-to-close

- **Where:** [`web/src/components/layout/nav-bar.tsx:100-135`](../../web/src/components/layout/nav-bar.tsx). Keyboard-only operators can open but not dismiss without click-outside; SR doesn't announce state.

### P4 — WebSocket origin allowlist is dev-only

- **Where:** [`internal/api/live.go:134-146`](../../internal/api/live.go). Only `localhost` / `127.0.0.1` / `::1`. Any non-dev deploy will 403 the WS handshake and sit in "Reconnecting" forever, with no user-visible signal beyond the badge tone. Not a bug against today's dev-only stance, but worth planning before any prod rollout.

## Documentation drift

| File | Issue | Fix |
|---|---|---|
| [`README.md:27`](../../README.md) | Claims admin routes fail closed when `OPERATOR_ADMIN_TOKEN` is unset. Code and both agent docs say the opposite. | Match `CLAUDE.md:79-80` / `AGENTS.md:85`, or (better) flip the code to actually fail closed. See P2 above. |
| [`CLAUDE.md:68`](../../CLAUDE.md) | "currently 000001–000029" — actual range is 000001–000038. `AGENTS.md:74` is correct. | Bump the count; extend the "Key tables" list to include `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`. |
| [`CLAUDE.md:59, 67, 117-127`](../../CLAUDE.md) | Omits `engineer2/`, `critic/`, `mcpserver/`, `opencode/`, `workspace/` from the domain-service layering and doesn't list any Engineer v2 env vars (`ENGINEER_SESSIONS_ENABLED`, `AUTOLAB_RESEARCH_ROOT`, `AUTOLAB_MCP_*`, `OPENCODE_*`, `CRITIC_PROVIDER/MODEL/REVISE_RATE_ALERT`). | Copy the v2 layering + env list from `AGENTS.md:62-73, 125-136`. |
| [`AGENTS.md:33`](../../AGENTS.md) vs [`CLAUDE.md:30`](../../CLAUDE.md) vs [`README.md:23`](../../README.md) | Three-way contradiction on `.Codex/launch.json` vs `.claude/launch.json` — neither directory exists in the tree. | Either ship a real config or delete the paragraphs. |
| [`README.md:83, 86, 89, 246`](../../README.md) | Hard-coded absolute macOS paths from the original author's laptop (`/Users/hrishihari/Projects/AutoLab/...`). Broken on GitHub and for any non-author reader. | Replace with repo-relative paths. |
| [`docs/archive/roadmap-tracker.md:59-69, 102-111, 217`](../archive/roadmap-tracker.md) | Snapshot pre-dates Engineer v2 / Critic and still lists shipped items as "Immediate Next Steps". Absolute macOS path at L217. Still linked from README:113. | Add an "archived / superseded" banner or de-link from README. |
| [`docs/operators/engineer-v2-runbook.md:92`](../operators/engineer-v2-runbook.md) | Notes the opaque bearer secret "is not persisted in the current implementation" without spelling out the threat model. See related P1 above. | Once the P1 is fixed, delete the line; while it stands, add a threat-model paragraph. |

## Recent-activity summary (Apr 17 – Jun 8, 2026 window)

- **Engineer v2 / Critic harness is the dominant workstream** — 10+ commits shipping the OpenCode-driven authoring loop in slices (foundation, scaffolder, critic 3, OpenCode substrate 4a, MCP read-only tools 4b, signal/lifecycle contracts 4c, session supervisor runtime, reviewed-workspace dispatch, default discovery dispatch).
- **Engineer v2 operator surface + telemetry** — sessions drilldown, experiment operator panel, failure diagnostics + critic-health metric, operator-readiness runbook; Chronicler rewired to report from reviewed engineer2 full runs.
- **Operator control-plane hardening rounds 2–5 (mid-April)** — audit fixes, envelope/cache/seed/token gate, per-operator admin tokens, `/api/v1/admin/metrics` snapshot, zod source-of-truth, `handlers.go` / `store.go` split, WebSocket live updates.
- **E2E / CI stabilization (early June)** — Playwright smoke, Chromium headless-shell, disabling engineer sessions in generic e2e, disabling e2e video for system Chrome.
- **Nothing recent in scout / discovery / taste / council / memory subsystems** — inertia risk if those areas drift from the shape the v2 pipeline now expects.
- Zero open PRs; the tree has been quiet for ~2 months of wall-clock time.

## Proposed major improvement — Mid-session operator feedback into Engineer sessions

The single biggest workflow friction visible from the code and the runbook is the absence of any way for a human to steer an Engineer v2 session mid-flight. `docs/operators/engineer-v2-runbook.md:132-137` explicitly documents the workaround as *"cancel → revise proposal → re-dispatch"*, which throws away the workspace, git history, and any partial progress every time an operator notices the Engineer heading down the wrong branch. Given that Engineer v2 is now the shipped default and OpenCode runs open-ended agentic loops for up to hours per experiment, that punt is expensive.

**Sketch:**
- Add a small `engineer_operator_notes` table: `id`, `engineer_session_id`, `iteration_id`, `body`, `author_operator_id`, `posted_at`, `consumed_at`.
- Expose `POST /api/v1/admin/engineer-sessions/{id}/notes` behind the existing admin-token middleware; every insert also lands as an `audit_events` row so the note is auditable.
- Teach the session supervisor to drain unconsumed notes between OpenCode turns and inject them as a system message on the next request (existing `RefreshUsageState` hook is the natural place). Mark them `consumed_at` in the same tx.
- Add a "Send note" textarea on `/engineer-sessions/<id>` with the same look as the existing side-panel forms; wire it through `useMutation` + `formatApiError`.
- Rate-limit at the schema layer (e.g., 5 notes/minute/session) to avoid queue-flooding an active loop.

**Effort:** ~M — one migration, one HTTP handler, one supervisor hook, one small UI panel, plus tests. Bulk of the risk is on the OpenCode-side injection semantics (making sure a mid-turn note doesn't blow away the model's chain of thought).

**Priority:** Medium-High. Every hour an operator spends babysitting an Engineer session because they can't type "stop optimizing GPU memory, focus on the eval scaffold" is an hour the pipeline isn't earning its keep. This is the highest-leverage product feature consistent with where the codebase is already headed.

*Alternative candidates considered but deferred:* (a) Prometheus/OTel export for the existing `/admin/metrics` snapshot (Ops leverage, M, add after the P1s are fixed); (b) Workspace archival + rehydration to object storage — the runbook explicitly punts this at line 143-146, becomes urgent the moment this runs on a hosted box (M, Medium); (c) fail-closed admin auth — captured as P2 above, do it inline with the doc fix rather than as a feature.

## Suggested triage order for the week

1. **P1: MCP bearer-token validation** — smallest patch, biggest security uplift. Persist opaque secret; constant-time compare in `session_helpers.go`. ~1 hour.
2. **P1: SignalBus close-race** — add a `releasedCh` sentinel or per-subscription mutex. ~1 hour. Land under `-race` regression test.
3. **P2: admin token fail-closed + README/CLAUDE/AGENTS reconciliation** — one middleware line + docs; unblocks any future non-dev deploy.
4. **P2: migration 000012 and 000026 down fixes** — one commit; unblocks recovery drills.
5. **P2: dispatcher `Stop` deadlock** — close the placeholder `done` on release, promote the goroutine's `cancel` out of the closure. Pairs with the supervisor goroutine-leak fix (P3).
6. **P2 frontend batch** — audit-page filter values, experiments status enum, admin-tokens Revoke error UI, prompt-versions JSON tags. Four small PRs.
7. **P3 sweep** — manifest race, LocalPython mutex, N+1 query, engineer-session invalidation, filter closure, artifact preview URL.

---

*End of daily audit — 2026-08-08.*
