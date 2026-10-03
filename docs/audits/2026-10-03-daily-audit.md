# AutoLab Daily Audit — 2026-10-03

> Automated daily audit across backend, frontend, security, testing/CI, and strategic opportunities.
> Produced by five parallel review subagents against the repo at `main` + `claude/happy-franklin-yoacll`.
> Scope: `/home/user/AutoLab/internal/`, `/home/user/AutoLab/web/`, `/home/user/AutoLab/migrations/`, `/home/user/AutoLab/.github/workflows/`, `/home/user/AutoLab/scripts/`.

## Executive summary — top 10 findings across all dimensions

| # | Dimension | Severity | Finding | Location |
|--:|-----------|:--------:|---------|----------|
| 1 | Security | CRITICAL | Admin surface is fully open when `OPERATOR_ADMIN_TOKEN` is empty — including `POST /admin/tokens` for persistence | `internal/httpserver/router.go:194-231` |
| 2 | Security | HIGH | SSRF: `fulltext.downloadPDF` fetches attacker-controlled `pdf_url` from ingested feeds (arXiv/OpenAlex/HF) with no scheme/host/private-IP filter | `internal/fulltext/service.go:180-206` |
| 3 | Security | HIGH | Audit-log actor impersonation: admin handlers trust body-supplied `approved_by`/`resolved_by`/`updated_by`; operator identity resolved by middleware is ignored | `internal/api/handlers_proposals.go:287-325`, `handlers_council.go:158-170`, `operator_control.go:337-520`, `handlers_experiments.go:270-325` |
| 4 | Frontend | HIGH | `/proposals/$proposalId` Approve/Reject/Request Revision buttons have no `onClick` and default to `type="submit"` — core review UI is dead | `web/src/routes/proposals/index.tsx:366-374` |
| 5 | Frontend | HIGH | Inverted ternary in `buildGlobalHeadline` crashes the manifest hero card whenever `summary` is null | `web/src/routes/manifests/index.tsx:405-408` |
| 6 | Backend | HIGH | Data race on `localPythonRun` / `modalRun` fields between `GetRun`/`CancelRun` and `waitForCompletion` — mutex released before field reads | `internal/providers/local_python.go:157-203`, `internal/providers/modal.go:317-351` |
| 7 | Backend | HIGH | `jobs.Manager.executeMemory` runs with `context.Background()` and bare `go` — SIGTERM leaks running work; operator can't cancel | `internal/jobs/manager.go:110,479` |
| 8 | Backend | MEDIUM | `cache.SingleValue.Get` can permanently deadlock subsequent callers if the loader panics (cleanup is not deferred) | `internal/cache/ttl.go:52-67` |
| 9 | Backend | MEDIUM | Broker publish fan-out holds the write lock across every subscriber send + `onDrop` callback — reentrant `onDrop` → deadlock, publishes block `Subscribe`/`Stats` under load | `internal/live/broker.go:183-203` |
| 10 | Security | MEDIUM | `POST /api/v1/client-errors` is an unauthenticated log amplifier (no size cap, no rate limit, logs at `Error`, UA unredacted) | `internal/api/handlers_admin.go:33-63`, mounted at `router.go:179` |

## Overall posture

Repo health is good. The core architecture is well-separated (interface-injected providers, broker-driven invalidation on a 15s TTL overview cache, structured failure diagnostics in `workflow_runs`). Build 1 (Strategic Council + Resource Allocator) is landed; Build 2 (planner-driven Scout) is effectively landed; Engineer v2 + Critic slices (default-on per CLAUDE.md) are the current frontier. CI has had Playwright churn (`2622c0c`, `19dc469`, `4d7f69f`) but is stable now.

Highest-leverage work for today:

- **One critical security fix** (admin-middleware fail-closed) — one-line router change plus a loud boot warning. No reason to ship without it.
- **Two high-severity security hardenings** (`pdf_url` SSRF filter, audit `ActorRef` from context) — each ~1 day.
- **Two visible frontend bugs** (manifest hero crash, dead proposal actions) — same-day fixes that also unblock the top strategic recommendation below.
- **Backend concurrency fixes** (local_python/modal lock scope, broker lock scope, jobs manager context) — the first `-race` CI run after these lands will be dramatically cleaner.

## Dimension reports

Each dimension's full report is in `/tmp/claude-0/-home-user-AutoLab/b74b316b-461f-5ab0-aa47-6f9284696456/scratchpad/`:

- `backend-audit.md` — Go control plane under `internal/`.
- `frontend-audit.md` — React operator UI under `web/`.
- `security-audit.md` — AuthN/Z, SSRF/traversal, prompt injection, deps, CORS/WS, telemetry.
- `testing-audit.md` — coverage, flakiness, e2e stability, fixtures, mocks, CI config.
- `strategic-opportunities.md` — ranked major-feature candidates.

The sections below surface the Top-5 from each report, with the full lists preserved in the scratchpad files above.

### Backend (Go)

1. **Data race in `local_python` / `modal` providers** between `GetRun`/`CancelRun` and `waitForCompletion` — `internal/providers/local_python.go:157-203`, `internal/providers/modal.go:317-351`. Mutex is released before readers touch `run.status`, `run.failureSummary`, `run.finishedAt`, `run.costCents`. Fix: hold the mutex through the full read, or deep-copy under lock before return.
2. **`runCtx` cancel leak** in `LocalPythonProvider.LaunchRun` — `internal/providers/local_python.go:102-115`. `WithTimeout` cancel captured in a defer that fires only on error. Fix: own `cancel` on the `localPythonRun` and call from `waitForCompletion`.
3. **`jobs.Manager.executeMemory`** runs with `context.Background()` and bare `go` — `internal/jobs/manager.go:110,479`. Fix: thread a manager-scoped context + track goroutines in `sync.WaitGroup`.
4. **`engineer2.Dispatcher.runSupervisedSession` detaches from caller ctx** — `internal/engineer2/dispatcher.go:326-343`. Shutdown that races a new dispatch can orphan sessions. Fix: parent `runCtx` off a dispatcher-owned base context cancelled in `Stop`.
5. **Broker publish holds write lock across all subscriber sends + `onDrop`** — `internal/live/broker.go:183-203`. Reentrant `onDrop` deadlocks; publishes block `Subscribe`/`Stats`. Fix: snapshot subscribers under RLock, send/drop lock-free, defer `onDrop` to after unlock.

Also notable:
- `cache.SingleValue.Get` leaves `inflight` non-nil forever if loader panics — `internal/cache/ttl.go:52-67`. Fix: deferred cleanup with recover.
- `scout.Service.Run` fans out one goroutine per candidate with no semaphore — `internal/scout/service.go:177-205`. 50-item batches poison on rate limits. Fix: bounded worker pool + per-item error demotion.
- `automation/discovery.go:runCycle` short-circuits chronicler + memory on any upstream error — `internal/automation/discovery.go:149-275`. Fix: continue past non-fatal stages.
- `writeError` envelope has no `request_id` for debuggability — `internal/api/errors.go:27-32`.
- `anthropic_analysis.go:56-58` bypasses `newProviderHTTPClient` (missing TLS/dial timeouts).
- Workspace dirs never cleaned up on partial materialization failure — `internal/engineer/workspace.go:67-91`.

### Frontend (React/TS)

1. **Inverted ternary in `buildGlobalHeadline`** — `web/src/routes/manifests/index.tsx:405-408`. When `summary` is truthy the hard-coded placeholder is returned; when null `.split()` throws. Crashes the global manifest hero card. Fix: swap branches.
2. **Dead operator actions** on `/proposals/$proposalId` — `web/src/routes/proposals/index.tsx:366-374`. Reject / Request Revision / Approve have no `onClick`, `type` defaults to `submit`. Fix: wire mutations against the proposals endpoints (noting Reject + Request Revision don't yet exist server-side — see Strategic #1).
3. **Hot-path over-fetching** of jobs summary and artifacts catalog — `web/src/routes/jobs/index.tsx:77-123`, `routes/artifacts/index.tsx:28-46`. Walks up to 4,000 workflow runs and 2,000 artifacts just to count statuses. `audit/index.tsx:76` uses `items.length.toLocaleString()` as the hero — misleading. Fix: `/api/v1/jobs/summary` and `/api/v1/artifacts/summary` aggregates.
4. **Stale-dependency churn** on `setFilter` across six routes (experiments, audit, llm, jobs, research, artifacts). Callbacks depend on a new `filters` object every render — defeats memoization and query-key stability.
5. **Zod coverage gap at fetch boundary** — ~20 endpoints bypass `fetchApiParsed`, including `/api/v1/control-plane/overview` (used on dashboard, council, manifests), list endpoints for experiments, reports, research-items, proposals, threads, and the `/api/v1/manifests/current` endpoint whose `payload` is `unknown`. Several routes deep-dereference server JSON that will undetectably break on handler drift (`experiments/$experimentId.tsx:116`, `council/index.tsx:108`). Fix: schemas under `web/src/lib/schemas/` + migrate to `fetchApiParsed`.

Also notable: nav bar re-renders on all router state (`nav-bar.tsx:82`); unconditional 5s poll in `useEngineerSessionsList` (`lib/use-engineer-session.ts:36-37`); single global `ErrorBoundary` tears down the whole screen on any detail-panel error (`root-layout.tsx:14`); accessibility holes on nav/aria-expanded, memory search, manifest "tabs"; `web/src/routes/dashboard/index.tsx:74-88` N+1 `useQueries` for each experiment + report thread.

Verified **pass**: admin token is sent only on admin-prefixed URLs; telemetry payload shape excludes the token and both error paths; no `console.log` leaks the raw header.

### Security

1. **Admin surface fully open with empty `OPERATOR_ADMIN_TOKEN`** (CRITICAL). The documented "legacy dev behavior" leaves `POST /admin/tokens` open — an operator can mint themselves a persistent `op_` token. Fix: install `requireAdminToken` unconditionally; gate the no-auth path behind `AUTOLAB_INSECURE_NO_AUTH=1` with a loud boot warning.
2. **SSRF via `pdf_url`** from ingested feeds (HIGH). An attacker controlling an OpenAlex/HF record can point `pdf_url` at `http://169.254.169.254/latest/meta-data/`, `http://localhost:8080/api/v1/admin/overview`, or private-range IPs. Fix: scheme allowlist (https only), host resolution + reject private/loopback/link-local/metadata ranges before dial.
3. **Audit-log actor impersonation** (HIGH). Admin handlers write body-supplied actor fields as `ActorRef`; forensics loses who actually moved. Fix: in `recordAuditEvent` overwrite `ActorRef` with `OperatorNameFromContext(ctx)` when non-empty; keep the body annotation in `PayloadJSON`.
4. **Prompt injection surfaces** (MEDIUM). `buildScoutInput` / `buildArchitectInput` / `buildReviewerInput` / `buildStrategicCouncilInput` splat `Title`, `Summary`, `CanonicalURL`, `Tags`, `FullTextSnippet`, `SourceEvidence` into user prompts via `fmt.Sprintf` with no boundaries. Fix: wrap each untrusted field in XML-style delimiters and add a system-prompt clause explicitly treating `<paper_*>` content as untrusted data.
5. **`/api/v1/client-errors` is an unauth log amplifier** (MEDIUM). No size cap, no rate limit, logs at `Error`, UA unredacted. Fix: `http.MaxBytesReader(16KB)`, `httprate` per-IP token bucket, drop to `slog.Warn`, run UA through `redactSecrets`.

Also notable: SQL injection — no vectors found; CORS/WS origin allowlist is clean for dev but should be config-driven before any prod widening; `redactSecrets` regex is greedy and can mangle `token=` path segments; dependency pins have no clear CVE hits; git arg smuggling is possible if `readySHA` ever starts with `-` (currently from `git rev-parse HEAD` — safe, but prepend `--` for cheap hardening).

### Testing / CI

1. **Handler-level test gap in `internal/api/`** — 13 handler files untested, including the mutation surface for proposals, experiments, taste, operator_control, jobs, strategic, council, manifests, threads, research, admin. Add table-driven tests with an in-memory `research.Store` fake + `httptest`.
2. **Scout service undertested** — `internal/scout/service.go` is 1,079 LOC with 3 tests. Triage math + confidence normalization sits on the pipeline's critical path.
3. **`time.Sleep` in sync-sensitive tests** — the first candidates to flake on noisy CI. Highest offenders: `internal/api/live_test.go:56,:95`, `internal/providers/local_python_test.go:77,:106`, `internal/engineer2/supervisor_test.go:940`. Replace with explicit sync.
4. **`scripts/seed.sql` fixture gap** — Engineer v2, Critic, Thread Programs, Direction Plans, Taste Calibration, and Memory tables are all empty on a fresh clone, so a contributor can't visually test the exact surfaces that are the current frontier of development.
5. **E2E stability** — `retries: 2` with lax selectors hides flakes; system Chrome version isn't pinned; video is off so there is no post-mortem for intermittent failures; Engineer v2 is excluded via `ENGINEER_SESSIONS_ENABLED=false`. Add a `workflow_dispatch` job that uses Playwright-managed Chromium with video enabled.

Also notable: no `timeout-minutes` on `test.yml` jobs; version drift across workflows (`checkout` v4 vs v5, `setup-go` v5 vs v6, `setup-node` v4 vs v5); `make ci` and CI's actual steps have drifted — CI additionally runs `tsc -b` and `go mod tidy` checks; no CodeQL / govulncheck; `make smoke-live-planning` and `make test-db-integration` aren't wired into CI. The `mock` compute provider has no `"failed"` path and no `ErrProviderRunNotFound` support — the engineer sync `provider_run_expired` branch can't be exercised in integration tests.

## Strategic opportunity

Full ranked candidates in `/tmp/claude-0/-home-user-AutoLab/b74b316b-461f-5ab0-aa47-6f9284696456/scratchpad/strategic-opportunities.md`.

### Top recommendation — Complete the Proposal Lifecycle (Reject + Request Revision + bulk approvals)

**Gap.** `/proposals/$proposalId` renders three literal placeholder buttons (`web/src/routes/proposals/index.tsx:366-374`) — only Approve has a server endpoint (`POST /api/v1/admin/proposals/{id}/approve`). The proposal status enum already supports `rejected` (migration 000017), and the roadmap's next pillar (Build 3 — Architect research-program ownership) needs a durable "revise" signal to consume. Today, the only live operator decision is approve; reject is impossible from the UI, and revision is impossible end-to-end.

**Implementation path**
- `UpdateProposalStatus(..., "rejected", operatorName, reason)` + `RejectProposal` / `RequestProposalRevision` handlers in `internal/api/handlers_proposals.go`, mirroring the audit-event + broker shape of `ApproveProposal`.
- For revision, call `architect.RunProposalRevision` (thin wrapper on existing architect service) which drafts a new proposal version linked by `parent_proposal_id`; store operator rationale on audit event + a `proposal_revisions` row (or JSONB on existing proposal).
- Wire the three buttons in `web/src/routes/proposals/index.tsx` using existing `fetchApi` + `useMutation` + `formatApiError` idioms (follow admin-tokens page revoke mutation).
- Add `POST /api/v1/admin/proposals/bulk/approve|reject` + a "Governance Queue" screen listing `under_review` + `council_required` with checkbox bulk action.
- Emit `proposals` + `control-plane` broker events so dashboard counters refresh in <1 s.
- Add route-level contract tests + Playwright coverage mirroring the admin-tokens flow.

**Effort.** S — ≈ 1 engineer-week.

**Why now.** Build 1 landed, Engineer v2 just gained operator surfaces, and Build 3 (Architect research-program ownership) is the next pillar in the convergence plan — reject + revision are the smallest useful preconditions. It also removes a visibly broken operator surface (the dead buttons), and item #2 (DLQ replay) and item #3 (prompt A/B harness) are the natural follow-ups once operators can actually drive the pipeline from the UI.

**Runner-up candidates (short list):**
- **Dead-letter / failed-workflow replay console** — migration 000029 added `failure_class`/`failure_stage`/`retryable`/`recommended_operator_action` but there's no requeue endpoint or UI (S-M, ≈ 1.5 weeks).
- **Prompt-version activation + A/B rollout harness** — llmtrace already stamps `prompt_version_id` on every row, but no `/prompt-versions/{id}/activate` endpoint exists; operator-gated A/B is the lowest-risk way to accumulate evidence before autonomous self-improvement (M, ≈ 2-3 weeks).
- **Budget-policy enforcement + cost dashboard** — `budget_policies` has existed since migration 000001 with zero live references; Engineer v2's unbounded iteration cycles are the regime where this hurts (M, ≈ 2 weeks).
- **Experiment lineage / fork-from-successful-run** — add `parent_experiment_id` + `relationship_kind`; needed for Chronicler to tell a program story (M, ≈ 2 weeks).

## Suggested next moves (today)

1. Open PRs for the critical/high security fixes individually — admin fail-closed, SSRF filter, audit `ActorRef`. Each is small, each is independently reviewable.
2. Pair the frontend `buildGlobalHeadline` fix with the dead-button fix as a single "proposal lifecycle v0" branch — unblocks the top strategic recommendation.
3. Schedule the backend concurrency work (local_python/modal lock scope, broker fan-out, cache panic recovery, jobs manager context) as a `-race`-clean sprint; land them behind the next CI run with `-race` enabled.
4. Add `timeout-minutes` to `test.yml` and seed engineer_sessions / engineer_iterations / critic_reviews in `scripts/seed.sql` — both are 15-minute cleanups.
5. Open a tracking issue for the strategic top-recommendation ("Proposal lifecycle v1") with the five sub-tasks above as the acceptance criteria.
