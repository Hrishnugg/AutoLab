# AutoLab Daily Audit — 2026-08-14

_Automated repo-wide audit, produced by the daily coder-review routine. Read-only sweep; no files were modified during the audit._

**Repo state audited:** commit `a1afd1e` on `main`, working from branch `claude/happy-franklin-udmong`. 38 migrations, 37 `internal/` packages, ~4900 LoC in `internal/api`, ~18k LoC in `internal/research`, 17 web routes.

**Method:** six specialist subagents fanned out in parallel — security & auth, backend Go, frontend React/TypeScript, tests & CI, database & migrations, and a targeted deep-dive on the newly-landed engineer2/critic/chronicler surfaces. Findings that appear in two or more independent audits are marked **[N-agent convergence]** as a confidence signal.

---

## Executive Summary

The repository is in solid overall shape: the domain-model layering (providers behind interfaces, per-stage services, admin-token gate, cache invalidation via broker events, structured failure diagnostics in migration 000029) is cohesive, most Go packages carry real tests, and the engineer2/critic/chronicler slice reads as a considered redesign rather than a bolt-on. But three classes of problem show up consistently across the audits and deserve immediate attention:

1. **A spoofable authentication surface on the MCP server, and an admin gate that fails open when misconfigured.** Both are shipping today, both have documentation that contradicts the code, and one (MCP) is unauthenticated on a network-reachable port.
2. **A handful of user-visible frontend regressions** — three glass pills labelled "Approve / Reject / Request Revision" that have no `onClick`, an inverted-logic headline that always shows the placeholder even when a summary exists, memory tabs that never actually switch — that will look like the product is broken to an operator using it today.
3. **Silent state-integrity risk in engineer2 lifecycle transitions.** Session `Kill`, `SnapshotReady`, and dispatch reservation all issue multiple sequential DB writes without a wrapping transaction; a crash mid-sequence leaves half-terminated rows, orphan runs stuck in `running`, or git tags with no DB pointer. There is no reconciler.

Beyond those, the audits surface a well-defined queue of engineering hygiene work: unindexed foreign keys on tables that will grow unbounded (`llm_runs.workflow_run_id`, `experiments.proposal_id`, `experiments.thread_id`), an admin-writes handler god-object with 26 positional dependencies, a seed script that has drifted meaningfully from schema, a `critic_health` metric computed on the server but not surfaced anywhere in the UI, and a Playwright + integration test story that leaves the entire engineer2 stack untested in CI.

A **proposed major feature — an "Operator Health Console"** — is described at the end of this report. It leverages diagnostic data the backend already produces (critic revise rate, failure_class distributions, budget breach trends, provider fallback rates) but has no operator-facing home today.

---

## Table of Contents

1. [Critical Findings](#critical-findings)
2. [High-Severity Findings](#high-severity-findings)
3. [Medium-Severity Findings](#medium-severity-findings)
4. [Low-Severity / Cleanup](#low-severity--cleanup)
5. [Notable Strengths](#notable-strengths)
6. [Test & CI Health](#test--ci-health)
7. [Database Health](#database-health)
8. [Cross-cutting Recommendations](#cross-cutting-recommendations)
9. [Proposed Feature: Operator Health Console](#proposed-feature-operator-health-console)
10. [Appendix — Coverage Matrix](#appendix--coverage-matrix)

---

## Critical Findings

### C1. MCP session bearer token opaque secret is never verified **[3-agent convergence]**

**Where:** `internal/mcpserver/session.go:29-49` + `internal/mcpserver/session_helpers.go:14-35`.

The dispatcher issues bearer tokens shaped `session:<engineer_session_id>:<24-random-bytes>` (`internal/engineer2/dispatcher.go:610-616`), but `sessionFromRequest` only parses `<session_id>` — the random opaque suffix is checked only to be non-empty. Anyone who can reach the MCP handler and knows or guesses a session UUID can:

- Call read-only tools (`autolab_fetch_proposal_context`, `autolab_get_critic_feedback`, `autolab_get_prior_experiments`, `autolab_fetch_prior_experiment`).
- Call `autolab_search_memory`, which has zero session-scoping regardless (`internal/mcpserver/tools_readonly.go:91-115`) — the whole memory index is readable to any authenticated session.
- Emit signals: `autolab_declare_ready_for_review`, `autolab_declare_blocked`, `autolab_request_architect_revision` (`internal/mcpserver/tools_signals.go:41-63`) — each of which triggers real work (Critic reviews, LLM spend) or terminates the session.

The MCP handler mounts at `/api/v1/mcp/engineer` on the same public `HTTP_ADDR` (`internal/httpserver/router.go:109-111`) with no admin-token gate. Default `HTTP_ADDR: ":8080"` binds all interfaces. The runbook (`docs/operators/engineer-v2-runbook.md:92`) acknowledges "the opaque secret is not persisted in the current implementation" — so this is a known gap, but it is currently shipping.

**Fix:** persist a hash of the opaque suffix at session-issuance time; compare with `crypto/subtle.ConstantTimeCompare` in `sessionFromRequest`. Add a session-scoping check to `autolab_search_memory` (either scope memory to the thread, or gate the tool behind an explicit capability flag).

### C2. Admin gate fails **open** when `OPERATOR_ADMIN_TOKEN` is unset — contradicts README **[2-agent convergence]**

**Where:** `internal/httpserver/router.go:194-197` and `.env.example:20` (ships `OPERATOR_ADMIN_TOKEN=`).

```go
r.Group(func(r chi.Router) {
    if adminToken != "" {
        r.Use(requireAdminToken(handler, adminToken))
    }
    // admin write routes …
})
```

When the env var is empty (the shipped default) the middleware is not installed at all. Every `/api/v1/admin/*` route, plus `/experiments/{id}/{cancel,pause,rerun}`, becomes reachable without any credential. `README.md:27` explicitly claims the opposite ("If the backend starts without a token set, admin routes fail closed with `503 admin_token_not_configured`") — that 503 branch in `requireAdminToken` (`router.go:38-42`) is dead code because the middleware is skipped entirely. `CLAUDE.md:79` and `AGENTS.md:85` document the fail-open behavior correctly, so there is doc drift between them and the README.

**Fix:** make the code match the README (fail closed with `admin_token_not_configured`) and either delete the legacy "no-token dev mode" carve-out or move it behind an explicit env-flag (`AUTOLAB_DEV_UNAUTHENTICATED_ADMIN=1`) that logs a loud warning at startup.

### C3. Approve / Reject / Request Revision buttons on the Proposal Review page are dead

**Where:** `web/src/routes/proposals/index.tsx:365-374`.

Three glass pills render at the bottom of every proposal detail page with no `onClick`, no mutation, no `aria-disabled`, and no visible affordance that they are non-functional. The page's own title is "Proposal Review". Operators clicking these buttons see nothing happen. Given the backend endpoints exist and audit-emit correctly, this is a straight functional regression in the operator surface.

**Fix:** wire the three buttons to `POST /api/v1/proposals/{id}/{approve,reject,request-revision}` mutations, mirror the mutation-in-flight state used elsewhere (see `admin-tokens/index.tsx` for a good template), and reset the query on success. A test would have caught this — `proposals.test.tsx` currently asserts only three shallow states.

### C4. Inverted-logic in global manifest headline (always shows placeholder)

**Where:** `web/src/routes/manifests/index.tsx:407`.

```ts
return manifest.summary ? stableHeadline : trimManifestSummary(manifest.summary);
```

When `manifest.summary` is truthy the code returns the placeholder; when falsy it calls `trimManifestSummary('')`. The result is the current-manifest headline card always renders the stable placeholder even when a real summary exists.

**Fix:** swap the ternary — `manifest.summary ? trimManifestSummary(manifest.summary) : stableHeadline`. Add a unit test to `manifests.test.tsx`.

### C5. Engineer2 session `Kill` and `SnapshotReady` issue multiple DB writes with no wrapping transaction **[2-agent convergence]**

**Where:**
- `Kill` — `internal/engineer2/session.go:395-479`: four+ sequential writes (`TerminateEngineerIteration`, `CompleteWorkflowRun` for iteration, `CompleteWorkflowRun` for session, `TerminateEngineerSession`, `ApplyExperimentRunSync`).
- `SnapshotReady` — `internal/engineer2/session.go:295-370`: git commit → `MarkEngineerIterationReady` → `SetExperimentRunGitMetadata` → `CompleteWorkflowRun`.
- `Dispatcher.dispatchCandidate` — `internal/engineer2/dispatcher.go:222-244`: `CreateExperimentRun` runs before `Start`; a crash between them leaves the run stuck in `running` with no supervisor.

A crash between any two of these leaves an inconsistent tuple: iteration `terminal` but session `running`, session `killed` but experiment_run still `running`, git tag with no DB pointer, or orphan run rows with no engineer_session ever attached. There is no reconciler on startup that repairs any of this.

**Fix:** wrap each of the three sequences in `pgx.BeginFunc` where feasible; where a step is inherently outside the DB (git commit, filesystem work), split into "prepare → transactional commit" phases so the DB update is atomic. In addition, add a startup reconciler that (a) fails any authoring `experiment_runs` with `provider_name='engineer2'` in `running` state older than N minutes with no matching `engineer_sessions` row, and (b) surfaces any half-terminated sessions to the operator.

### C6. Broken down-migrations that will fail on rollback (000018 and 000012)

**Where:**
- `migrations/000018_working_memory_manifests.down.sql:29-40` rebuilds `workflow_runs_workflow_kind_check` with an allowlist that drops `manifest_rebuild` and `taste_backtest` — both pre-existed 000018. The header comment asserts these were "added here", which is factually wrong. Any `workflow_runs` row with one of those kinds (very likely in a real DB) will block the constraint re-add and abort the rollback.
- `migrations/000012_engineer_workspaces_and_artifacts.down.sql:20-27` restores `artifacts_artifact_kind_check` to a pre-000004 allowlist that omits `source_pdf` (added in 000004). Any artifact row with `artifact_kind='source_pdf'` blocks the rollback.

**Fix:** either match the correct prior-state allowlist, or precede the CHECK rebuild with a `DELETE`/`UPDATE` step that cleans data first (migration 000038 does this well and is a good template). Bonus: enforce a CI up→down→up round-trip test — see [Test & CI Health](#test--ci-health) below; today only migrations 000031–000038 are exercised by `internal/testdb/migrations_test.go`.

---

## High-Severity Findings

### H1. `experiments.proposal_id` and `experiments.thread_id` are unindexed

`migrations/000026_architect_thread_programs.up.sql:149` drops `idx_experiments_proposal_unique` (needed once multi-experiment-per-proposal was allowed) but adds no replacement non-unique btree. `experiments.thread_id` was never indexed. Both are hot join keys:
- `EnsureExperiment` — `WHERE proposal_id = $1::uuid` (`internal/research/store_experiments.go:192`).
- `getLatestExperimentForProposal` and `...Thread` (`internal/research/manifest_context.go:1131,1153`).
- `ListEngineerDispatchCandidates` — `JOIN experiments e ON e.thread_id = p.thread_id` (`internal/research/store_proposals.go:550`).

**Fix:** `CREATE INDEX idx_experiments_proposal_id ON experiments (proposal_id, updated_at DESC)` and equivalent for `thread_id`.

### H2. `llm_runs.workflow_run_id` FK has no supporting index

`llm_runs` is one of the two tables that will grow unbounded. `ListWorkflowRunOperatorRecords` (`internal/research/operator_control.go:807-811`) does a LATERAL `jsonb_agg` from `llm_runs WHERE workflow_run_id = wr.id` per operator page row — O(N × M) sequential scan of `llm_runs` per operator list view.

**Fix:** `CREATE INDEX idx_llm_runs_workflow_run_id ON llm_runs (workflow_run_id) WHERE workflow_run_id IS NOT NULL;`

### H3. `audit_events` unbounded growth with only one narrow index

`audit_events` is written on every workflow/human action but has only `(event_type, created_at DESC)`. `ListAuditEvents` filters on `actor_kind`, `target_kind`, `target_id` and orders by `created_at DESC, id DESC` — none supported. `GetControlPlaneOverview` calls `SELECT MAX(created_at) FROM audit_events` on every dashboard hit and does a heap scan.

**Fix:** add `(target_kind, target_id, created_at DESC)` and `(created_at DESC, id DESC)`. Consider `BRIN` on `created_at` for storage efficiency, and put a retention/partitioning policy on the roadmap.

### H4. Unbounded goroutine fan-out in `scout.Service.Run` and `discoverysources.Service.syncByMode`

- `internal/scout/service.go:177-205` — one goroutine per candidate, each making an LLM call plus DB writes. `ScoutRunLimit` defaults 25 but is operator-configurable. No semaphore, no rate-limiter, no way to fail fast when the analyzer starts throttling.
- `internal/discoverysources/service.go:278-303` — spawns `len(sourceNames) × len(topicShards)` goroutines with no cap.

**Fix:** bound with `golang.org/x/sync/semaphore` or `errgroup` limits derived from provider rate-limit config.

### H5. `local_python.LaunchRun` leaks its context timer; Modal `waitForCompletion` uses `context.Background()`

- `internal/providers/local_python.go:102-115` — `cancel` is only invoked when `err != nil` on return. Successful launches never call `cancel` and the timer holds until the full timeout (default 45 min).
- `internal/providers/modal.go:459,495` — `waitForCompletion` and `syncOutputs` use `context.Background()`. If the SDK's `process.Wait` hangs, the goroutine leaks with no timeout.

**Fix:** always `defer cancel()`; propagate the request context (with an override deadline for long tails) instead of Background.

### H6. Missing panic recovery in most long-running goroutines

Outside of `internal/jobs/manager.go:301` and chi's `middleware.Recoverer`, none of the persistent goroutines wraps `recover()`. A single panic in any of these tears down the server:
`scout/service.go:183`, `discoverysources/service.go:287`, `engineer2/supervisor.go:129,144`, `engineer2/dispatcher.go:335`, `opencode/supervisor.go:113-115`, `providers/modal.go:298-300`, `providers/local_python.go:144`, `api/live.go:59`, `api/handlers_admin.go:118`, `council/service.go:635`, `strategic/service.go:651`.

**Fix:** wrap each spawn site with `defer recover()` + structured slog + optional signal to the parent to restart or fail loudly.

### H7. `Broker.Publish` holds the write lock across the drop callback

`internal/live/broker.go:188-202` — `b.mu.Lock()` is held across the subscriber loop, and `b.onDrop(id, sub.dropped)` runs inside the critical section. Today's app wires a trivial `logger.Debug`, but any future callback (metrics counter, backpressure notifier) that acquires locks will deadlock the broker. Publish also serializes with `Subscribe`/`Stats`/`SetDropHandler`.

**Fix:** collect drop notifications into a slice while holding the lock, then invoke `b.onDrop` after `mu.Unlock()`.

### H8. Frontend list filters are applied client-side, defeating pagination

- `web/src/routes/jobs/index.tsx:222-234` — `useCursorQuery` forwards only `{ limit: 50 }`, then `.filter()`s. Choosing a filter can reduce a 50-row page to 2 rows while hundreds match server-side.
- `web/src/routes/artifacts/index.tsx:80-92` — walks up to 10 pages × 200 items = 2000 records on every visit.
- `web/src/routes/jobs/index.tsx:77-101` — walks up to 20 pages × 200 = 4000 rows to compute five counters.

**Fix:** push filters into the query string; wire the backend list handlers to accept them. Compute counters server-side (dedicated aggregation endpoint) or via the existing cache layer.

### H9. Search-param enum out of sync with UI filter options (silently drops selections)

`web/src/routes/experiments/experiments-constants.ts:1-9` exposes `pending`, `paused` as pill filters; `web/src/lib/schemas/search.ts:100-102` restricts `ExperimentsSearchSchema.status` to `JobStatusValues` = `['queued','running','succeeded','failed','cancelled']`. Selecting **Pending** or **Paused** drops from the URL on validation and the pill deselects.

**Fix:** align both to a single source of truth; consider generating status enums from the Go source.

### H10. `Handler` constructor takes 26 positional dependencies

`internal/api/handlers.go:74-141` — every test file passes long `nil, nil, nil, …` runs. Any argument swap or missing dep is silent. This is likely a root cause of the low handler-test coverage: setup friction alone discourages new tests.

**Fix:** either an options struct (`NewHandler(opts HandlerOptions)`) or wire-generated container. This is a mechanical refactor that unlocks broader test coverage.

### H11. Engineer sessions detail page never refetches while the session is running

`web/src/routes/engineer-sessions/$sessionId.tsx:30-32` calls `useEngineerSessionDetail(sessionId)` with default `poll=false`. Iteration/critic-review/tool-call queries poll every 5s when `session.status === 'running'`, but the session envelope (status, disk peak, total cost, terminal reason, iteration count) never updates. The list page polls every 5s; the detail page does not. Users see a session frozen at the moment they opened the page.

**Fix:** pass `poll={session?.status === 'running'}` as the second arg (the hook already supports it), and add a `useLiveSubscription` on `engineer` so mutation events also invalidate.

### H12. Zod validation is applied only on detail endpoints; every list endpoint is untyped

`ControlPlaneOverviewSchema`, `AuditEventSchema`, `ResearchItemSchema`, `ArtifactRecordSchema` for list, `ManifestListItemSchema`, all `entities` list schemas, `proposals.ProposalReviewSchema`, `proposals.CouncilEscalationSchema`, and the taste list schemas exist in `web/src/lib/schemas/*` but are never called at runtime. Dashboard, Discovery, Audit, Jobs, LLM, Memory, Research, and Entities all use hand-written interfaces on `fetchApi<T>`. Backend contract drift is currently papered over with PascalCase fallbacks in `web/src/lib/schemas/threads.ts:32-46`, `web/src/routes/llm/index.tsx:39-48,330-353`, and `web/src/routes/threads/index.tsx:106-115` — any of which can silently produce empty strings or wrong costs when the backend flips serialization.

**Fix:** route every fetch through `fetchApiParsed`; delete the fallbacks. Longer-term see the proposed feature at the end of this report.

### H13. String-matching on error messages for control flow

`internal/engineer/service.go:504`, `internal/api/handlers_experiments.go:263,308`, `internal/api/operator_control.go:159,223-227,490` — callers do `strings.Contains(err.Error(), "no active run found")`. Any error-message tweak in `latestActiveRun` (`internal/engineer/service.go:1551`) breaks the API's 409 semantics.

**Fix:** export sentinel errors (`var ErrNoActiveRun = errors.New("no active run found")`) and switch to `errors.Is`. Also see `isModalFallbackEligibleError` (`internal/engineer/service.go:1368-1399`), which matches loose substrings on lowercased error text (e.g., "auth" matches "author").

### H14. Audit-attribution context is wired but essentially unused

`internal/api/auth_context.go` provides `OperatorNameFromContext`, but only two call sites use it (`internal/api/handlers_admin_tokens.go:55,89`). Every other admin handler that emits an audit event hardcodes `ActorRef: "human"` or trusts a client-supplied `resolved_by`/`approved_by`/`created_by` body field. The audit trail cannot answer "which operator did this?" for anything other than token issuance. Token-holding operators can also spoof another operator's name in the audit trail by sending it in the body.

**Fix:** in every admin handler, replace body-derived attribution with `api.OperatorNameFromContext(r.Context())`; treat body attribution fields as UI hints only. Zero code change for the middleware — the value is already threaded through.

### H15. CI has no engineer2 coverage at all **[2-agent convergence]**

`.github/workflows/e2e.yml:48` sets `ENGINEER_SESSIONS_ENABLED: "false"` because `buildEngineerRuntime` (`internal/app/app.go:755-765`) refuses to start without the `opencode` binary, which the runner does not install. The Playwright suite (`web/e2e/golden-path.spec.ts`) has zero references to "engineer". `make smoke-engineer2` (`scripts/smoke-engineer2.sh`) requires OpenAI credentials + real opencode + integration DB — not wired into any workflow. `internal/integration/` (1,600 LoC of real cross-service tests) skips whenever `AUTOLAB_RUN_DB_INTEGRATION` is unset, which it always is in CI.

**Fix:** either add a mock-opencode transport that lets `ENGINEER_SESSIONS_ENABLED=true` work in CI, or add a dedicated integration job that installs opencode + runs `make smoke-engineer2`. As a floor: wire the existing `internal/integration/*` tests into `e2e.yml` so at least the DB-driven ones execute against the postgres service the workflow already stands up.

---

## Medium-Severity Findings

_Full list of ~30 findings — grouped by domain. Cite `file_path:line_number` for direct navigation._

### Security / auth

- **M-sec-1.** Frontend `VITE_OPERATOR_TOKEN` is baked into the built JS bundle (`web/src/lib/api-client.ts:8,79-84`). Vite `VITE_*` vars are public — anyone with access to the served bundle can extract and replay. Contained by CORS today; risky the moment the app is hosted anywhere non-localhost.
- **M-sec-2.** Raw prompt concatenation of paper-controlled text into scout/architect/reviewer inputs (`internal/providers/openai_analysis.go:781-828`). Fields like `Title`, `Summary`, `FullTextSnippet`, `Tags` come from arXiv/OpenAlex/PDF text with no delimiters, no XML envelope, no explicit "the following is untrusted data" marker. Prompt-injection risk that flows all the way to autonomous engineer dispatch.
- **M-sec-3.** WebSocket `/api/v1/ws` (`internal/httpserver/router.go:114`) is registered outside the admin-token group. Only an origin check (localhost) — no operator token, no per-session identity. Any localhost process can subscribe to `audit`, `llm`, `experiments`, `proposals` topics. Impact contained by current event-body shape (IDs + status strings), but any future audit body change leaks to the whole loopback.
- **M-sec-4.** `/api/v1/admin/live-stats` and `/api/v1/admin/metrics` sit **outside** the admin-token group (`internal/httpserver/router.go:180-181`). Comment says "diagnostic surface", but these leak per-subscriber stats and control-plane metrics anonymously.

### Backend Go

- **M-be-1.** `Config` is a God-struct (988 lines, one flat type with 200+ fields). Group into sub-structs.
- **M-be-2.** `reviewer.Service` dereferences `s.logger` without nil-check (`internal/reviewer/service.go:173`) — every peer service guards. `NewService` (`reviewer/service.go:72`) never assigns `slog.Default()`.
- **M-be-3.** App shutdown of engineer runtime uses `context.Background()` (`internal/app/app.go:1338,1315,1330`). `Dispatcher.Stop` iterates in-flight sessions with `select { case <-item.done: case <-ctx.Done(): }` — a hung session blocks shutdown indefinitely.
- **M-be-4.** `jobs.Manager.Submit` memory-mode (fallback when store is nil) receives `context.Background()` at line 479 and cannot be cancelled; `m.order` is prepended O(N) per Submit and neither map is pruned — unbounded state.
- **M-be-5.** `Dispatcher.reserveExperiment` placeholder (`internal/engineer2/dispatcher.go:310-318`) — if `Stop()` runs between reserve and `runSupervisedSession` (line 332), it snapshots the placeholder, calls the noop cancel, and blocks forever on `<-item.done`.
- **M-be-6.** `opencode.Supervisor.Start` uses `exec.Command`, not `exec.CommandContext` (`internal/opencode/supervisor.go:87`) — ctx cancellation cannot kill the child.
- **M-be-7.** `opencode.Supervisor.pickPort` race (`internal/opencode/supervisor.go:216-223`) — bind :0, close, exec. Another process can grab the port in between.
- **M-be-8.** `memory.Service` "embedding" is FNV hashing, not a real embedding (`internal/memory/service.go:190-227`). The public interface and DB schema pretend this is real. Fine as a stub, but the file needs a prominent "PLACEHOLDER" comment — right now nothing warns operators that memory search is not semantic.
- **M-be-9.** `decodeJSONBody` returns true when body is nil (`internal/api/handlers.go:172-187`). Write handlers accept empty body as `{}`. Combined with `RunEngineerDispatch`/`RunEngineerSync` which happily launch with empty request structs, an admin who forgets to send a body still triggers work.
- **M-be-10.** No panic recovery in supervisor / dispatcher / scout / discoverysources / opencode / modal / local_python goroutines — see [H6](#h6-missing-panic-recovery-in-most-long-running-goroutines).

### Engineer2 / MCP / Critic / Chronicler

- **M-e2-1.** `SetExperimentWorkspace` failure is downgraded to a warning (`internal/engineer2/session.go:206-208`), but the entire downstream stack (`FetchPriorExperiment` workspace snapshot, chronicler markdown, post-run critic workspace root) relies on the column being set. If it fails silently, later flows only work off the in-memory `session.Workspace.Layout.Root`.
- **M-e2-2.** Dead status `resumed` (migration 000032 line 7) — allowed in schema, never set by code (`Resume()` creates a new iteration instead).
- **M-e2-3.** `shouldAbortOpenCodeSession` uses substring `completed:` prefix (`internal/engineer2/session.go:611-614`). Adding a new terminal reason that starts with `completed:` accidentally suppresses abort.
- **M-e2-4.** Critic service is not transactional across `llmtrace.Persist` → `CreateCriticReview` → `SetEngineerIterationCriticVerdict` (`internal/critic/service.go:129-146`). Crashes between steps leave: paid-for LLM runs with no verdict, or review rows with no iteration verdict.
- **M-e2-5.** No idempotency on Critic retry — no uniqueness on `(iteration_id, reviewed_git_sha, review_stage)` in migration 000033 → double-inserts on retry.
- **M-e2-6.** Chronicler `Service.Run` is not transactional per candidate (`internal/chronicler/service.go:75-175`) — artifacts saved on disk, then report row, then discovery entry. Failure mid-sequence leaves dangling artifacts or dangling report rows.
- **M-e2-7.** No process-group isolation for opencode (`internal/opencode/supervisor.go:87`) — `Kill()` only targets the direct child; grandchildren orphaned.
- **M-e2-8.** No CPU/memory limits on opencode. Only disk is bounded (via `sampleDiskAndCheckBudget`).
- **M-e2-9.** `OPENCODE_SERVER_PASSWORD` not enforced — `internal/config/config.go:546` reads via `os.Getenv` but never rejects empty. Runbook says it "must be set". Fix: refuse to start if empty, or synthesize a random per-run secret.

### Frontend

- **M-fe-1.** Both memory-search tabs always render as "active" (`web/src/routes/memory/index.tsx:92-93`) — `active` is hardcoded on Chunks. The pill visual is meaningless.
- **M-fe-2.** Cache-key collisions with slightly different meanings — three separate keys for `/api/v1/experiments?limit=…`: `['experiments','list',{limit:5}]` (dashboard), `['experiments','list',filters]` (list page), `['experiments','list',{}]` (entities). Same shape for reports. Prefix-based live invalidation happens to still cover them, but the dashboard "detail" queries won't be refreshed by `experiments/$experimentId.tsx:188`.
- **M-fe-3.** Artifact preview bypasses `BASE_URL` (`web/src/routes/artifacts/$artifactId.tsx:46`) — hardcoded `fetch('/api/v1/artifacts/…')` rather than `fetchApi`. Breaks in any deploy where the API is on a different origin.
- **M-fe-4.** `useEngineerSessionsList` polls unconditionally, even when tab is hidden (`web/src/lib/use-engineer-session.ts:20-38`). `refetchInterval` set with no visibility check.
- **M-fe-5.** Errors bypass `formatApiError` on 8 detail pages (`web/src/routes/artifacts/$artifactId.tsx:66`, `proposals/index.tsx:209`, `threads/index.tsx:163`, `experiments/$experimentId.tsx:134`, `manifests/$manifestId.tsx:221`, `jobs/$jobId.tsx:180`, `memory/index.tsx:132`, `engineer-sessions/$sessionId.tsx:56`). Users cannot distinguish `not_found` from `provider_unavailable` from `contract_violation`.
- **M-fe-6.** Discovery + Research pages have no error state (`discovery/index.tsx`, `research/index.tsx`). A 5xx shows "No X" empty state, misleading operators into thinking the pipeline is idle rather than broken.
- **M-fe-7.** Accessibility gaps: `filter-bar.tsx` FilterSelect (`web/src/components/ui/filter-bar.tsx:61-74`) has no `aria-label`, no `<label htmlFor>`. Only 5 files in `src/` use `aria-*` at all. Focus rings vary per page and are invisible on glass tint.
- **M-fe-8.** Critic health metric (`critic_revise_rate_24h`, `critic_review_count_24h`) is defined in `web/src/lib/schemas/metrics.ts:23-24` but no route or component consumes it. Server-side it only triggers `logger.Warn`. The "critic health metric" is a log-only feature — see [Proposed Feature](#proposed-feature-operator-health-console).
- **M-fe-9.** Experiment detail runs render `failure_summary` only (`web/src/routes/experiments/$experimentId.tsx:69-83`). Migration 000029 fields `failure_class`, `failure_stage`, `retryable`, `recommended_operator_action` are in the schema but only the jobs detail page uses them.
- **M-fe-10.** Jobs page filter chips omit `engineer_session`, `engineer_iteration`, `critic_review`, `chronicler` (`web/src/routes/jobs/index.tsx:31-39`). Backend accepts them as filter values; operators can't slice.
- **M-fe-11.** `Session.terminal_reason` in `EngineerSessionPanel` (`web/src/components/panels/engineer-session-panel.tsx:134-139`) is dumped raw. Reasons like `budget_iteration_cap`, `blocked:critic_block`, `killed:supervisor_error` should be humanized using the backend's `engineerSessionFailureMetadata`.
- **M-fe-12.** Duplicate `readString`/`readNumber`/`asRecord` helpers across 7+ files; duplicate `formatBytes`/`formatCents` in `engineer-sessions/utils.ts` and `engineer-session-panel.tsx`.

### DB / migrations

- **M-db-1.** `workflow_runs_workflow_kind_check` has been rebuilt **9 times** (000015 → 000031). Each `DROP CONSTRAINT ... ADD CONSTRAINT` takes AccessExclusive and revalidates the whole table. No `NOT VALID` + `VALIDATE CONSTRAINT` two-phase pattern anywhere. Same for `proposals_status_check` (3×) and `artifacts_artifact_kind_check` (3×). Move to enums or lookup tables.
- **M-db-2.** No `CONCURRENTLY` on any index; no `NOT VALID` on any constraint (`grep -c CONCURRENTLY migrations/*.sql = 0`). Every `CREATE INDEX` and every `ADD COLUMN NOT NULL DEFAULT NOW()` takes a full table lock.
- **M-db-3.** `ListScoutFindings` filters on `signals->>'source'` and `signals->>'topic_shard'` (`internal/research/store_scouts.go:407-432`) with no GIN or expression index. Full scan every filtered query.
- **M-db-4.** `scout.Service.Run` and `ReplaceMemoryChunks` are per-row round-trippers. `pgx.CopyFrom` is unused anywhere in the repo.
- **M-db-5.** `GetControlPlaneOverview` runs 26 scalar subqueries per hit; most are unindexed (`experiment_runs` by status, `discovery_tasks` by status, `research_items` count, `manifests` filter). Cached for 15s, but every miss costs 26 heap scans.
- **M-db-6.** Seed script has drifted from schema. `scripts/seed.sql` covers 13 tables; the schema now has 40+. Missing: `research_item_observations`, `memory_chunks`, `discovery_entries`, `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `operator_tokens`, and ~15 others. Scout candidate query filters via `research_item_observations` — with none seeded, every candidate returns regardless of filters. Engineer2/critic screens will be empty after `make seed`.
- **M-db-7.** 11 up migrations lack `IF NOT EXISTS`/`IF EXISTS` guards (000002, 000005, 000006, 000007, 000008, 000009, 000010, 000011, 000023, 000024, 000030) — hand-run scripts on partial state will fail.
- **M-db-8.** `ListEngineerSyncCandidates` scans experiment_runs by status (`internal/research/store_experiments.go:467-489`). Once finished rows outnumber active, the sync-loop query (every few seconds) becomes a full scan. Fix with `WHERE status IN (...)` partial index.
- **M-db-9.** `memory_chunks` IVFFlat index (`migrations/000001_initial.up.sql:329-330`) has default 100 lists, no `probes` tuning, no HNSW alternative. Silent degradation past ~500k vectors.

### Tests / CI

- **M-ci-1.** `requireAdminToken` middleware has zero tests. The 503 branch and 401 path for DB+env-fallback rejection are only unit-covered at `ValidateOperatorToken`, not through the middleware wrapper. A regression that returns 200 instead of 401 ships silently.
- **M-ci-2.** Admin-token endpoint handlers (`IssueAdminToken`, `ListAdminTokens`, `RevokeAdminToken`) have zero handler tests. Only the low-level `research.generateOperatorToken`/`hashOperatorToken` are covered.
- **M-ci-3.** Control-plane cache invalidator (`internal/api/handlers_admin.go:113-137 StartOverviewCacheInvalidator`) has no test. The mechanism that makes the dashboard "reflect pipeline transitions in seconds rather than TTL expiry" is not verified.
- **M-ci-4.** Every route test file follows the "empty payload / 5xx / one happy path" template. `experiment-detail.test.tsx:31-38` literally comments the happy-path assertion as brittle-and-skipped. `admin-tokens/index.tsx` (222 LoC) has **zero** tests.
- **M-ci-5.** `web/src/lib/api-client.ts` (163 LoC) has zero tests. Admin-token header regex regression would silently strip auth from mutation calls.
- **M-ci-6.** Full-migration up→down→up round-trip is not tested. Only migrations 000031–000038 are exercised by `internal/testdb/migrations_test.go`. Migrations 000001–000030 could ship a broken `.down.sql` and CI would pass (this is exactly how [C6](#c6-broken-down-migrations-that-will-fail-on-rollback-000018-and-000012) went unnoticed).
- **M-ci-7.** `internal/integration/*` (1,600 LoC, 4 files) is entirely dead in CI. `e2e.yml` stands up postgres and applies migrations, then never runs `go test` against that DB. Options: add an integration job that runs `AUTOLAB_RUN_DB_INTEGRATION=1 go test ./internal/integration ./internal/research ./internal/critic ./internal/workspace ./internal/engineer2 ./internal/mcpserver ./internal/api`.
- **M-ci-8.** Playwright `retries: 2` combined with `trace: 'on-first-retry'` and `video: 'off'` for system chrome means a flake that passes on retry #1 or #2 produces no diagnostic artifacts.

---

## Low-Severity / Cleanup

_High-level list — full detail in the per-domain agent findings._

- Admin-gate documentation drift between README (`fail closed`) and code + CLAUDE.md + AGENTS.md (`fail open`).
- `LocalStore.Save` accepts caller-supplied `relativePath` without traversal validation (`internal/storage/local.go:20-44`). No exploit path today; every call site uses internal IDs — but the same validation `ReadURI` (line 68) does should live on `Save` too.
- SSRF-shaped surface in PDF full-text hydration (`internal/fulltext/service.go:180-206`) — GETs whatever URL upstream feeds, no scheme allowlist, no private-IP block. Admin-gated so blast radius small.
- `/api/v1/client-errors` is unauthenticated with no size or rate limit (`internal/api/handlers_admin.go:33-52`). Log-spam vector.
- `httpserver.NewRouter` (test-only constructor, `router.go:72-74`) permanently disables the admin gate. Any test that accidentally uses it runs without the gate.
- `LiveBadge` "Updated Xs ago" text stales between re-renders (`web/src/components/ui/live-badge.tsx:3-8`) — no timer forces re-render, badge can read "just now" for minutes.
- `error-boundary.tsx` reset invalidates every query in the cache on reset (`web/src/components/error-boundary.tsx:57`) — reset triggers a re-fetch storm.
- Ten+ dashboard `SectionLabel`/`InlinePillGroup` re-implementations across routes; ripe for consolidation into `web/src/components/ui/`.
- `chi.URLParam` trimming is inconsistent — some sites `strings.TrimSpace`, others do not. Not exploitable, just inconsistent.
- `reviewer.Service.Run` returns on first candidate error (`internal/reviewer/service.go:127-129`) — a single upsert failure aborts the whole batch. Other services log and continue.
- `Session.recordAudit` swallows `CreateAuditEvent` errors (`internal/engineer2/session.go:860-872`) — audit trail silently degrades under DB pressure.
- Pool config missing `HealthCheckPeriod`, `MaxConnIdleTime`, `MaxConnLifetime`; no `AfterConnect` for `search_path`, `statement_timeout`, `ivfflat.probes`. All left at pgxpool defaults.
- Partial unique index `idx_proposals_active_source_unique` excludes `revision_requested` — either intentional or a bug (multiple revision-requested proposals per source allowed today).
- `nav-bar.tsx:71` — Thread pages highlight the "Entities Hub" tab; version tag hardcoded (`nav-bar.tsx:138-142`).

---

## Notable Strengths

- **`LiveUpdatesProvider`** (`web/src/lib/live-updates.tsx`) is the strongest single piece of the codebase: hidden-tab buffering, throttle+delay per registration, backoff+jitter, connection-lost polling fallback, visibility invalidation on return, and a dev-only guard for empty topic sets. Tests cover the four hot paths.
- **`internal/cache`** (TTL cache + single-flight `SingleValue[T]`) — clean, well-tested (216 test LoC on 245 source LoC), and correctly wired into the broker for cache-busting.
- **`internal/confidence.Normalize`** — 26 LoC of source, 29 LoC of tests covering NaN, Inf, 0..1, 0..100, negative, and >100 clamp. This is the shape every small utility should take.
- **Provider interface pattern** (`internal/providers/*`, ~5,900 LoC) is idiomatic and swappable. Mock provider is a first-class citizen. `openai`, `anthropic`, `gemini`, `deepseek`, `kimi`, and `mock` all satisfy `AnalysisProvider`; `modal`, `local_python`, and `mock` all satisfy compute.
- **Migration 000038** cleans up the `artifact_kind` CHECK expansion by deleting affected rows before reverting the constraint on the down migration. That pattern should be the model for backfilling 000012 and 000018.
- **Engineer2 failure metadata** is consistently threaded from Go structs → DB → Zod schema — `engineerSessionFailureMetadata` (`internal/engineer2/session.go:519-544`) maps every terminal reason to the four migration-000029 fields and is table-test-covered.
- **`jobs.Manager`** persistent-mode worker pool with panic-recovery and requeue-on-shutdown is a genuine highlight in an otherwise thin recovery story.
- **`admin-tokens` route** is the cleanest complete example in the frontend: zod on both fetch and mutation response, `formatApiError`, `aria-label` on the input, reveal-once flow with `disabled` states.
- **CORS origin function** (`internal/httpserver/router.go:83-97`) strictly matches localhost variants and pairs `AllowCredentials: true` with a strict allowlist — no wildcard footgun.
- **No hardcoded API keys / tokens / private keys** anywhere in the tree. `.env.example` ships only placeholder=empty values.

---

## Test & CI Health

**Backend Go coverage** — thoroughly tested: `internal/cache`, `internal/confidence`, `internal/mcpserver` (unit), `internal/live`, `internal/providers/*`, `internal/engineer`, `internal/engineer2` (unit), `internal/council`, `internal/critic`, `internal/chronicler`, `internal/reviewer`, `internal/discoverymesh` (partial), `internal/discoverysources` (per-client), `internal/workspace`, `internal/opencode`.

**Untested / thin:** `internal/postgres`, `internal/ingest/service.go`, `internal/architect/scheduler.go`, `internal/manifests/refresher.go`, `internal/taste/scheduler.go`, `internal/strategic/scheduler.go`, `internal/api/handlers_admin_tokens.go`, `internal/httpserver/router.go` middleware. Only ~22 of 112 `Handler` methods have direct tests.

**Frontend coverage** — 16 of 17 routes have a `.test.tsx`; `admin-tokens/index.tsx` is the only one entirely untested. Every existing route test is 3 shallow it-blocks (empty / 5xx / one heading substring). `web/src/lib/api-client.ts` (163 LoC), `use-cursor-query.ts`, `use-engineer-session.ts`, `telemetry.ts`, `query-keys.ts`, `nav-bar.tsx`, `root-layout.tsx`, `error-boundary.tsx`, and all seven `components/ui/*` primitives are untested.

**CI configuration** — two workflows:
- `test.yml`: `go mod tidy` diff, `go vet`, `gofmt -l` diff, `go build ./...`, `go test ./...` (skips every test that calls `testdb.New(t)` because `AUTOLAB_RUN_DB_INTEGRATION` is unset — this is most of `internal/research` and all of `internal/integration`); frontend `npm run lint` + `tsc -b` + `vitest run`.
- `e2e.yml`: spins pgvector, applies migrations by shell loop over `*.up.sql`, seeds fixtures, boots backend+frontend, runs Playwright — but with `ENGINEER_SESSIONS_ENABLED=false` (see [H15](#h15-ci-has-no-engineer2-coverage-at-all)) and only 7 Playwright tests, each asserting a single heading substring.

**Never wired to CI:** `make smoke-live-planning`, `make smoke-engineer2`, `make test-db-integration`, the entire `internal/integration` package.

**Top 10 highest-impact test gaps:**

1. `requireAdminToken` middleware — no tests for either error path.
2. Admin-token endpoint handlers — no tests at all.
3. Control-plane cache invalidator — no test that publishing on a topic invalidates the cache.
4. Full-migration up→down→up round-trip — only 000031–000038 exercised.
5. Every operator-mutation handler (Approve/Cancel/Rerun/Replan/allocation-override/etc.) — no direct tests, only via the never-run `internal/integration` suite.
6. Enable integration suite in CI at all.
7. `web/src/routes/admin-tokens/index.tsx` — 222 LoC untested; also unexercised by Playwright.
8. `web/src/lib/api-client.ts` — 163 LoC untested; admin-token header regex regression would silently strip auth.
9. Frontend route happy-paths beyond one substring — every route test intentionally under-tests.
10. `live.Broker` back-pressure / dropped-event accounting — no test that a slow subscriber increments the drop counter.

---

## Database Health

**38 migrations**, 40+ tables, 96 indexes, ~18k lines of Postgres access code. Schema evolution has stayed roughly coherent across the engineer2/critic/chronicler landing (000031-000038: additive, well-guarded, proper cascade choices), but a few older habits are now costing us.

**Top-6 priority fixes** (repeated from the DB agent's synthesis for convenience):

1. Add btree indexes on `experiments.proposal_id` and `experiments.thread_id`.
2. Add `llm_runs.workflow_run_id` index (biggest ROI for operator page latency).
3. Fix 000018 and 000012 down migrations to reflect the real pre-state, or `DELETE` affected rows before reverting.
4. Add supporting indexes for operator/dashboard hot paths: `audit_events (target_kind, target_id, created_at DESC)`, `llm_runs (model_provider, created_at DESC)`, `experiment_runs (status, updated_at DESC)`, `discovery_tasks (status, scheduled_for)`.
5. Convert `workflow_kind` (and probably `proposal.status` / `artifact_kind`) to a PG enum or lookup table to stop the 9-times-and-counting DROP/ADD CONSTRAINT treadmill.
6. Extend `scripts/seed.sql` — at minimum add `research_item_observations` and engineer2/critic seed rows so the operator UI has real fixture coverage after `make seed`.

---

## Cross-cutting Recommendations

_A short list, sorted roughly by ROI._

1. **Ship a "fail-closed by default" admin gate + a documented "unauthenticated dev mode" env flag.** Aligns code, README, CLAUDE.md, AGENTS.md; closes the [C2](#c2-admin-gate-fails-open-when-operator_admin_token-is-unset--contradicts-readme-2-agent-convergence) fail-open gap.
2. **Persist and verify the MCP opaque secret.** Small change; closes [C1](#c1-mcp-session-bearer-token-opaque-secret-is-never-verified-3-agent-convergence). Add a `session_id` scope check to `autolab_search_memory` at the same time.
3. **Wrap engineer2 lifecycle sequences in transactions + write a startup reconciler.** Closes [C5](#c5-engineer2-session-kill-and-snapshotready-issue-multiple-db-writes-with-no-wrapping-transaction-2-agent-convergence). Would take 200–400 LoC in `internal/engineer2/session.go` + `dispatcher.go` + `app.go`.
4. **Refactor `NewHandler` (26 positional args) to an options struct.** Unlocks broader handler-test coverage; low-risk mechanical change.
5. **Push list filters into query strings across the frontend.** Fixes [H8](#h8-frontend-list-filters-are-applied-client-side-defeating-pagination) and reduces backend load.
6. **Wire `AUTOLAB_RUN_DB_INTEGRATION=1 go test ./internal/integration ./internal/api …` into `e2e.yml`.** The postgres service is already running there — the missing piece is one `go test` call. Would activate 1,600 lines of already-written coverage and catch the missing-index and missing-handler-test regressions.
7. **Migration index-add wave** — items 1, 2, and 4 in the DB top-6 above. Six lines of SQL each, unlocks meaningful operator-page latency wins.
8. **Route every frontend fetch through `fetchApiParsed` + delete the PascalCase fallbacks.** Removes an entire class of silent-drift bugs.
9. **Standardize sentinel errors** (`ErrNoActiveRun`, `ErrProviderRunNotFound`, etc.) and swap `strings.Contains(err.Error(), …)` for `errors.Is` at all call sites. Closes [H13](#h13-string-matching-on-error-messages-for-control-flow).
10. **Wrap every long-running goroutine spawn in a `recover()` + structured slog.** One-line helper (`goSafe(func(){})`) plus 11 call-site changes. Closes [H6](#h6-missing-panic-recovery-in-most-long-running-goroutines).

---

## Proposed Feature: Operator Health Console

_Following the daily audit's mandate to identify a potentially major, useful feature at this moment in the project's life._

### The gap this closes

Three converging audit findings point to the same missing surface:

- **The `critic_health` metric (revise rate + review count over 24h) is computed on the server but has no operator-facing home** (`web/src/lib/schemas/metrics.ts:23-24` defines the schema; no route consumes it; the backend only triggers `logger.Warn` when the rate crosses a threshold — see `internal/api/handlers_admin.go:170-182`).
- **Migration 000029 shipped structured failure diagnostics** — `failure_class`, `failure_stage`, `retryable`, `recommended_operator_action` — plumbed through Go types and Zod schemas, but the fields are only surfaced on the Jobs detail page. The Experiment detail page just renders `failure_summary`. There is no aggregated view.
- **`GetControlPlaneOverview` runs 26 subqueries per hit** and the diagnostic data it produces (queue depths by workflow_kind, per-provider p50/p95/p99 latencies, LLM token sums, experiment cost trends) all sit in `/admin/metrics` — a raw JSON endpoint no route consumes at all.

The lab is producing high-quality diagnostic signal but there is no operator-facing place to *interpret* it. Operators today look at the Jobs page, the Dashboard summary strip, and individual detail drilldowns; nowhere does the UI answer "is the lab healthy right now, and if not, why?"

### What it is

A new top-nav section — **Health** — with a single dashboard route (`/health`) that renders four cards:

1. **Critic Health** — 24h revise rate as a percentage gauge, 24h review count sparkline, click-through to the list of `critic_reviews` with `verdict='revise'` sorted by recency. Alert badge when revise rate > threshold.
2. **Failure Distribution** — stacked bar of `experiment_runs` failure counts over the last 24h/7d, colored by `failure_class` (`provider_run_expired`, `budget_iteration_cap`, `blocked:critic_block`, `killed:supervisor_error`, `provider_error`, etc.). Each segment click-throughs to the filtered runs list. Surfaces the sentinel `provider_run_expired` retryable-run counter that the docs already advertise.
3. **Provider Latency & Cost** — per-provider p50/p95/p99 latencies over the last 24h (from `/admin/metrics`) plus cost cents over 24h/7d windows, with a small trend arrow vs. yesterday. Highlights which provider is dragging p95.
4. **Queue & Backpressure** — queue depth by `workflow_kind` bar chart, plus WebSocket broker dropped-event counter from `/admin/live-stats` with per-subscriber buffer usage. Answers "is the pipeline moving?"

Below the four cards, a **Recent Anomalies** feed listing the last N events where the server-side `logger.Warn` conditions fired (critic health, provider fallback rate, budget breach) — turning today's log-only signals into an operator-visible timeline.

### Why this specifically, and why now

- **All backend data already exists.** `/api/v1/admin/metrics` returns the latency + queue + cost snapshot today. `critic_reviews` + `engineer_iterations` have the critic verdict fields. `experiment_runs.failure_class` + `failure_stage` + `retryable` are populated per run since migration 000029. Broker stats are already exposed via `/admin/live-stats`. **No new backend schema is required for v1.** A few new aggregation endpoints would be added over time, but the MVP is entirely a frontend build against endpoints that already exist.
- **The autonomy story is maturing.** Engineer2 + Critic + Chronicler close the loop from proposal to reviewed report with substantial autonomy. As autonomy grows, so does the need for operators to *supervise* the loop rather than *drive* it. A health console is the natural next step — it shifts the operator's mental model from "click Approve/Cancel per proposal" to "watch the process and intervene on anomalies."
- **It closes a real regression risk.** Today, the `critic_health` metric warning fires into `slog.Warn` and disappears into logs. If the critic starts systematically demanding revisions (e.g., prompt drift, upstream provider regression), no operator will notice until reports stop appearing. A visible gauge with an alert threshold catches this class of issue before it becomes a support ticket.
- **It's a natural home for future signals.** Once the shell exists, everything the audits identified as under-surfaced — budget breach rates, provider fallback rates, workspace disk consumption trends, orphan-run counts from the reconciler [C5](#c5-engineer2-session-kill-and-snapshotready-issue-multiple-db-writes-with-no-wrapping-transaction-2-agent-convergence) fix — has an obvious place to land without another top-level nav item.

### Scope estimate

- **Week 1 — MVP.** Route + four cards, wired to `/api/v1/admin/metrics`, `/api/v1/admin/live-stats`, and one new aggregation endpoint (`/api/v1/admin/health/critic` — computes 24h revise rate + review count from `critic_reviews` where it isn't already, plus a small time series). Full zod validation via `fetchApiParsed`. Route test with mocked payloads and one Playwright test that visits `/health` and asserts the four card headings. Adds ~600 LoC frontend + ~150 LoC backend.
- **Week 2 — Anomalies feed.** Persist the events that today only trigger `logger.Warn` into a small `operator_anomalies` table (or reuse `audit_events` with a new `actor_kind='system'` + `event_type='health_warning'`); render the feed. Adds ~250 LoC.
- **Week 3 — Alerting.** Optional webhook / Slack sink for anomalies above a configurable severity. Adds ~200 LoC + config knobs.

### Success criteria

- 100% of the metrics currently emitted only to `slog.Warn` are viewable from the console.
- The revise-rate gauge visibly changes within 5 minutes of a critic-verdict-triggered event (verified by a Playwright test that seeds fixture reviews and reloads).
- An operator can, without leaving the console, identify which subsystem is causing the current queue depth (Critic? Chronicler? Engineer2? Provider fallback?) and click through to the underlying rows.

### Explicit non-goals

- Not a metrics store replacement — this is an operator surface, not a Prometheus/Grafana successor.
- Not a real-time streaming dashboard with sub-second updates — the existing `LiveUpdatesProvider` invalidation cadence (bounded by `live.Broker` throttle) is sufficient.
- Not a mobile/embed target — desktop operator use only, matches the rest of the surface.

---

## Appendix — Coverage Matrix

| Domain | Overall verdict | Critical / High / Medium / Low counts |
|---|---|---|
| Security & auth | Sharp edges shipping today (MCP + admin gate) | 0 / 1 / 4 / 5 |
| Backend Go | Solid, with hotspot risks | 0 / 7 / 10 / — |
| Frontend | 3 real regressions + wide zod coverage gaps | 4 / 5 / 12 / 5 |
| Tests & CI | Backend good; frontend shallow; integration dead in CI | — / 1 / 8 / — |
| DB & migrations | Growth risk in unindexed hot paths + broken down migrations | 4 / 6 / 9 / — |
| Engineer2 / Critic / Chronicler | Cohesive design; lifecycle atomicity issues | — / 2 / 9 / 4 |

**Convergences (findings surfaced by ≥2 independent agents), listed once above and flagged with a badge:**
- MCP session token spoofable (security + backend + engineer2) — **C1**
- Admin gate fail-open (security + backend) — **C2**
- Engineer2 lifecycle non-atomic (backend + engineer2) — **C5**
- CI has no engineer2 coverage (tests + engineer2) — **H15**
- Critic health metric surfaced nowhere (frontend + engineer2) — **M-fe-8** / proposed feature.

_End of report._
