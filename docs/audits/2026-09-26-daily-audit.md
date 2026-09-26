# Daily Repository Audit — 2026-09-26

Repo: `Hrishnugg/AutoLab`
Branch audited: `claude/happy-franklin-hy8i35` (HEAD `a1afd1e`)
Scope: full repo — Go backend (`internal/`, `cmd/`), React frontend (`web/`), migrations, docs, CI, security posture.
Method: four parallel subagents (backend Go, frontend, security/deps, docs/infra). Findings deduplicated and re-ranked here.

## Executive Summary

Overall health is **yellow**: the code compiles, tests exist, and the pipeline flow described in `CLAUDE.md` is largely present in the source. However, three severity-high issues warrant attention this week:

1. **Admin-token gate fails open on missing env var** — the middleware is only installed when `OPERATOR_ADMIN_TOKEN` is non-empty (`internal/httpserver/router.go:194-231`), and CLAUDE.md/AGENTS.md still document this as "legacy dev behavior" even though a production deploy that forgets the env var silently exposes `POST /admin/tokens` (which mints permanent operator tokens) to anonymous callers.
2. **MCP session bearer token has no server-side validation of the opaque half** (`internal/mcpserver/session.go:44-49`, `internal/mcpserver/session_helpers.go:19-33`) — any client with the session UUID can drive destructive MCP tools.
3. **Approve/Reject/Request-Revision buttons on the proposal-review page are dead** (`web/src/routes/proposals/index.tsx:366-374`) — no `onClick`, no mutation. Human reviewers believe they've approved a proposal when they have not.

Beyond those three, the audit surfaced a data race in the Modal SDK client, an unbounded leak in the Modal `runs` map, a dispatcher `Stop()` wedge condition, silent 202s on approve-of-nonexistent-proposal, WebSocket subscriptions with no auth, an authenticated SSRF surface via `hydrate-full-text`, and drift between `CLAUDE.md` and reality across three separately-verifiable claims. Full findings below.

---

## Severity Legend

- **P1** — critical: security, data loss, or operator-visible workflow blocker
- **P2** — meaningful defect (concurrency bug, silent failure, misleading UX)
- **P3** — reliability / robustness / documentation drift
- **P4** — quality / cleanup / test-gap

---

## P1 Findings

### P1-1 Dead Approve/Reject buttons on proposal review (frontend)
**File:** `web/src/routes/proposals/index.tsx:366-374`
The three buttons that gate the council workflow have no `onClick`, no form, and no mutation. Grep confirms zero `onClick` in the file.
**Impact:** A human reviewer clicks Approve, sees no error, and walks away thinking the proposal was approved. The backend never sees the call and the proposal stays `council_required` forever. This is the most direct operator-visible workflow blocker in the tree.
**Fix:** wire each button to `POST /api/v1/admin/proposals/{id}/{approve,reject,request-revision}` via a mutation and surface a toast on success/failure.

### P1-2 Admin routes fail open when `OPERATOR_ADMIN_TOKEN` is unset
**Files:** `internal/httpserver/router.go:194-231` (guard), `CLAUDE.md:91`, `AGENTS.md:85` (misdocumentation)
`r.Use(requireAdminToken(...))` is only installed when the env var is non-empty. When it's empty every `/api/v1/admin/*` write plus `POST /admin/tokens` (mints permanent operator tokens) becomes anonymously reachable. There is no `APP_ENV != "production"` fence.
**Impact:** a DB-only deployment that forgets the env var silently exposes the entire control plane and the token issuance endpoint. An attacker can mint themselves a DB-backed token that survives even after the env var is later set.
**Fix:** fail closed always; require an explicit `AUTOLAB_ALLOW_UNAUTHENTICATED_ADMIN=1` for tests. Update CLAUDE.md/AGENTS.md — they still describe the old fail-open behavior even though `router.go:38-43` was already tightened to `503 admin_token_not_configured` in one path (that path is not the one wired at line 195; the two are inconsistent, which is its own defect).

### P1-3 MCP bearer token's opaque half is not validated
**Files:** `internal/mcpserver/session.go:44-49`, `internal/mcpserver/session_helpers.go:19-33`, dispatcher token gen at `internal/engineer2/dispatcher.go:610`, mount at `internal/httpserver/router.go:109-111`
`sessionFromRequest` splits `Bearer session:<uuid>:<opaque>` on `:`, keeps `parts[1]` (the UUID), and never re-checks `parts[2]` against anything stored server-side. No `mcp_auth_token`/hash column exists on `engineer_sessions`. The MCP mount is not wrapped in `requireAdminToken`.
**Impact:** any client that reaches `/api/v1/mcp/engineer` and has the session UUID (leaked in logs, in `workspace_uri`, in stderr, in an audit event) can send `Authorization: Bearer session:<uuid>:anything` and drive `declare-ready-for-review`, `declare-blocked`, and `request-architect-revision`. The 288-bit opaque suffix looks like defense-in-depth but provides none.
**Fix:** persist `sha256(opaque)` on `engineer_sessions` at dispatch time and constant-time-compare in the validator.

---

## P2 Findings

### P2-1 Data race in Modal SDK client `GetRun`
**File:** `internal/providers/modal.go:317-352` (reader) vs. `internal/providers/modal.go:458` (writer)
`GetRun` releases `c.mu` after fetching the `*modalRun` pointer, then reads `run.status`, `run.finishedAt`, `run.failureSummary`, `run.costCents` unlocked. `waitForCompletion` writes those same fields under `c.mu.Lock()`.
**Impact:** torn reads under real load — a `GetRun` poll that overlaps process completion returns `status="failed"` with empty `failureSummary`, or `finishedAt=zero` after the writer stamped it. `go test -race` will fire.
**Fix:** hold `c.mu` while copying the four fields, or convert them to atomic loads.

### P2-2 Modal `runs` map leaks forever
**File:** `internal/providers/modal.go:192-193, 294-295`
Entries are inserted on `LaunchRun` and never removed — `waitForCompletion` only mutates the value and no `delete(c.runs, id)` exists anywhere.
**Impact:** every launched sandbox retains a `*modal.Sandbox` + `*ContainerProcess` reference for the process lifetime. Long-lived control plane accumulates one entry per experiment run indefinitely; steady memory growth and FD/goroutine pressure through the retained handles.
**Fix:** `delete(c.runs, id)` inside the terminal branch of `waitForCompletion`, guarded by `c.mu`.

### P2-3 Dispatcher `Stop()` can wedge on the reservation placeholder
**File:** `internal/engineer2/dispatcher.go:316, 332`, `Stop` at line 142-148
`reserveExperiment` inserts a placeholder `{cancel: func(){}, done: make(chan struct{})}` and only later (line 332) overwrites with the real cancel/done. If `Stop()` runs between the two writes, it calls the no-op cancel and blocks on the placeholder `done` — the real supervised goroutine writes to a different channel.
**Impact:** Stop hangs until its own ctx expires; the real supervised session keeps running unsupervised during that gap. Manifests as slow graceful shutdown and orphaned in-flight sessions.
**Fix:** reserve via a bare `map[string]struct{}`, install the full `dispatchedSession` only in `runSupervisedSession`.

### P2-4 `ApproveProposal` silently succeeds for non-existent proposals
**Files:** `internal/api/handlers_proposals.go:292`, `internal/research/store_proposals.go:438-459`
`UpdateProposalStatus` uses `db.Exec` and never checks `ct.RowsAffected()`. `POST /admin/proposals/{any-well-formed-uuid}/approve` returns 202, publishes a `proposal_status_changed` live event, and writes a `proposal.approved` audit row — for a proposal that never existed.
**Impact:** audit trail pollution and broken feedback loop for operators. The follow-up `lookupProposalThreadID` fails and is silently swallowed at line 297.
**Fix:** check `ct.RowsAffected() == 0` → return `pgx.ErrNoRows`; handler maps to 404.

### P2-5 WebSocket `/api/v1/ws` has no auth, only a spoofable origin check
**File:** `internal/api/live.go:15-19, 26-29, 134-146`
`isAllowedLiveOrigin` requires Origin to be non-empty and one of `localhost | 127.0.0.1 | ::1`. Any non-browser client (curl, python, another service) can send `Origin: http://localhost` and subscribe. No operator token check on the socket.
**Impact:** if the API port is ever bound beyond loopback (reverse proxy, docker port map to 0.0.0.0, shared host), any reachable client can subscribe to all 17 broker topics and read titles, summaries, error diagnostics, and prompts as they stream.
**Fix:** require `X-Operator-Token` (via query param, since browsers cannot set headers on the WebSocket upgrade), or reuse `requireAdminToken`.

### P2-6 Authenticated SSRF via `POST /admin/research-items/{id}/hydrate-full-text`
**Files:** `internal/fulltext/service.go:180-206, 233`
`downloadPDF` takes a URL straight from `research_items.metadata.pdf_url`, passes to `httpClient.Do` with no scheme allowlist, no private-IP block, no redirect cap. `pdf_url` originates in ingestion feeds (arXiv/OpenAlex/GitHub/HuggingFace/social).
**Impact:** admin token + one poisoned feed entry → cloud metadata theft or internal service enumeration. Response bytes are persisted as an artifact.
**Fix:** allowlist http(s), resolve host and refuse RFC1918/link-local/loopback, cap redirects, or route through an egress proxy.

### P2-7 Every live update re-registers every subscribed component
**File:** `web/src/lib/live-updates.tsx:384-391, 114, 435`
`useMemo` bundles mutable state (`status`, `lastUpdateAt`, `isVisible`) with the stable `register`/`unregister` handles. `useLiveSubscription`'s effect depends on the whole `context`. `flushQueuedInvalidations` calls `setLastUpdateAt(Date.now())` on every ~500 ms burst, firing `unregister → register` on every mounted subscription and re-sending a WebSocket subscribe.
**Impact:** every route with live subs churns effects under bursty pipeline traffic; broker sees redundant subscribe traffic; measurable perf hit and log noise.
**Fix:** split the context into a stable object (register/unregister/ws) and a status object; put only the stable half in `useLiveSubscription`'s deps.

### P2-8 Job summary refetches up to 4000 rows on every live event
**File:** `web/src/routes/jobs/index.tsx:77-123, 184-188`
`fetchJobSummary` pages `fetchApi('/api/v1/jobs', { limit: 200 })` up to 20 times purely to count status buckets. `useLiveSubscription` invalidates `['jobs']`, matching both summary and queue. Backend already returns `queue_depth_by_workflow_kind` on `GET /api/v1/admin/metrics`.
**Impact:** a modest burst (5 jobs/sec) re-pages the full catalog on every debounced flush.
**Fix:** drive the summary from `/admin/metrics` instead of iterating `/api/v1/jobs`.

### P2-9 `VITE_OPERATOR_TOKEN` is baked into the built JS bundle
**File:** `web/src/lib/api-client.ts:8, 79-81`
Vite inlines `import.meta.env.VITE_OPERATOR_TOKEN` at build time; every `/admin/*` request sends `X-Operator-Token: <build-time-secret>`.
**Impact:** any deployment where the bundle is reachable beyond intended operators (misconfigured origin, preview URL, mirrored CDN) leaks a live operator token that anyone can lift from `assets/*.js`. This defeats the audit intent of migration 000030.
**Fix:** move admin auth to a same-origin session cookie or a short-lived session-exchange endpoint; log 401s in production, not just dev.

---

## P3 Findings

### P3-1 Supervisor stream-reader goroutine leaks under load
**File:** `internal/engineer2/supervisor.go:127-141`
Terminal exit paths (terminal signals, budget breaches, prompt errors) return without cancelling ctx. If `eventCh` (cap 256) is full at exit, the reader parks on the send forever. Under bursty opencode traffic this leaks one goroutine + one `EventStream` per finished session.
**Fix:** cancel `runCtx` in every terminal branch, or use a `context.WithCancel` guarded by `defer cancel()` at the top of Run.

### P3-2 Discovery loop aborts entire cycle on any single-stage error
**File:** `internal/automation/discovery.go:156-275`
Each stage is `if err != nil { return fmt.Errorf(...) }`. A flaky arXiv fetch suppresses architect/reviewer/council/engineer/chronicler/memory for that tick.
**Fix:** per-stage error isolation with the cycle returning nil if any recoverable stage failed; log the individual failure.

### P3-3 Broker `onDrop` invoked under the write lock
**File:** `internal/live/broker.go:188-202`
Any drop handler that reads back into the broker (`Stats`, `Subscribe`, `SetDropHandler`) deadlocks.
**Fix:** collect drop events under the lock; fire callbacks after releasing.

### P3-4 Modal `waitForCompletion` ignores server shutdown
**File:** `internal/providers/modal.go:459`
`run.process.Wait(context.Background())` — during graceful shutdown this goroutine plus its two stdout/stderr copies hangs until the sandbox naturally times out (default 45 min). Server never fully drains.
**Fix:** thread a shutdown ctx (or the client's `context.Context`) into Wait.

### P3-5 `shouldAbortOpenCodeSession` leaves OpenCode running on `completed:*` reasons
**File:** `internal/engineer2/session.go:611-614`
Reasons like `completed:conclusive_post_run_launch_full` skip the abort. If the underlying session was mid-turn when the supervisor decided to kill, the LLM keeps running (billable).
**Fix:** always abort unless we know the session already halted.

### P3-6 Root `ErrorBoundary` reset nukes the entire query cache
**File:** `web/src/components/error-boundary.tsx:57`
`onReset={() => queryClient.invalidateQueries()}` with no key.
**Fix:** scope the reset to the boundary's route.

### P3-7 `useEngineerSessionsList` polls every 5s unconditionally
**File:** `web/src/lib/use-engineer-session.ts:36`
No `enabled` guard; polls even when every session is terminal.
**Fix:** guard on `data?.some(s => s.status === 'running')`.

### P3-8 `LiveBadge compact` hides disconnects on most routes
**Files:** `web/src/routes/audit/index.tsx:79`, `experiments/index.tsx:89`, `manifests/index.tsx:110`, `proposals/index.tsx`, `experiments/$experimentId.tsx:219`
Compact badge does not flip on offline/reconnecting.
**Fix:** either drop the `compact` prop, or teach the compact variant to show a dot when `!isLive`.

### P3-9 MCP mount escapes timeout + CORS group
**File:** `internal/httpserver/router.go:109-111`
`router.Mount(...)` happens before `router.Route("/api/v1", ...)` and outside the timeout group. Combined with P1-3, a slow-loris on `/api/v1/mcp/engineer` sits open indefinitely.
**Fix:** move the mount inside `router.Route("/api/v1", ...)` under the timeout middleware.

### P3-10 CLAUDE.md drift — three separately-verifiable claims wrong
**Files:** `CLAUDE.md:78`, `CLAUDE.md:51`, `AGENTS.md:76`, `AGENTS.md:33`, `AGENTS.md:85`
- Claims migrations run 000001–000029; actual is 000001–000038 (`migrations/`).
- Claims `make seed` truncates 13 tables; actual is 23 (`scripts/seed.sql:14-37`; README.md:10 has this right).
- Claims admin routes stay open when `OPERATOR_ADMIN_TOKEN` unset — see P1-2 for the contradiction inside the same repo.
- `AGENTS.md:33` points to `.Codex/launch.json` which does not exist (real file is `.claude/launch.json`).
**Fix:** update three lines. Add a `make check-docs` target that greps CLAUDE.md for `000029`/`13 operator-visible` and errors.

### P3-11 README `Current API` section incomplete
**File:** `README.md:123-186`
Omits `GET /api/v1/admin/metrics`, `GET/POST /api/v1/admin/tokens`, `POST /api/v1/admin/tokens/{id}/revoke` (wired in `internal/httpserver/router.go:167-230`).
**Fix:** add three lines.

### P3-12 Committed absolute filesystem links in README
**File:** `README.md:83, 86, 89, 246`
Links like `/Users/hrishihari/Projects/AutoLab/workers/browser_use_scout/worker.py` resolve to a nonexistent path for every non-original-author reader.
**Fix:** make them repo-relative.

---

## P4 Findings (cleanups & test gaps)

### P4-1 Orphan migrations `provider_configs`, `budget_policies`
**File:** `migrations/000001_initial.up.sql:289, 299`
Tables created, indexed, and given `updated_at` triggers, but never queried in `internal/`. Delete or wire up.

### P4-2 Missing composite indexes on `audit_events` and `workflow_runs`
**Files:** `migrations/000001_initial.up.sql:312-321, 103-126` (creation); `internal/research/operator_control.go:303-307, 757-761` (usage)
Filters on `(target_kind, target_id)` do sequential scans as tables grow. Add composite indexes.

### P4-3 `make ci` misses `tsc -b`
**File:** `Makefile:29` vs `.github/workflows/test.yml:68`
`make ci` = `fmt lint test web-lint web-test`, but CI also runs `npx tsc -b` before vitest. Local `make ci` green ≠ CI green.
**Fix:** add `web-typecheck: cd web && npx tsc -b` and include in `make ci`.

### P4-4 QA-report placement inconsistency
`operator-qa-report-2026-04-17.md` at repo root, but the round-2 baseline it links (`operator-qa-report-2026-04-16.md`) is under `docs/archive/`. Broken internal link. Move round-3 to `docs/archive/`.

### P4-5 `err != pgx.ErrNoRows` direct compare
**File:** `internal/research/engineer_tool_calls.go:143`
Should be `errors.Is(err, pgx.ErrNoRows)`. If pgx wraps the sentinel in future, `terminalTransition` misclassifies.

### P4-6 `Session.ObserveTurn` accepts tokens but drops them
**File:** `internal/engineer2/session.go:634-642`
`tokensIn`/`tokensOut` parameters are ignored. Either wire them into `s.state` and `engineer_iterations` or drop the parameters — currently only exercised by tests.

### P4-7 `ProposalDetailSchema` drops half the server payload
**File:** `web/src/lib/schemas/proposals.ts:33-38` vs `internal/research/thread_programs.go:135-144`
Missing `backlog_item`, `parent`, `supersedes`, `child_revisions`. `passthrough()` hides the mismatch, so the proposal review page cannot surface revision lineage.

### P4-8 Dashboard bypasses its own schemas
**File:** `web/src/routes/dashboard/index.tsx:56, 61, 66` (raw `fetchApi`); schemas exist at `web/src/lib/schemas/overview.ts`.
Silent field-drop when server changes shape.

### P4-9 Log redaction doesn't cover URL query strings
**File:** `internal/api/handlers_admin.go:70-82`
Handles headers but not `?access_token=…` / `?X-Amz-Signature=…` embedded in URLs from stack traces.

### P4-10 CORS `AllowCredentials: true` + wildcard localhost
**File:** `internal/httpserver/router.go:83-97`
Any localhost port passes. Pin to the specific Vite dev origin.

### P4-11 Top test gaps
- `/proposals/$proposalId` — where the dead Approve buttons live (P1-1)
- `/experiments/$experimentId` pause/cancel/rerun — the only non-admin routes going through `X-Operator-Token`
- `/admin/tokens` issue+revoke — no unit or e2e coverage
- WebSocket reconnect / offline path — no e2e drives it
- No race-detector concurrent test for `sdkModalClient` — surfaces P2-1
- No supervisor test for terminal-exit + buffered-event goroutine leak — surfaces P3-1

---

## Areas Verified Clean

- **SQL injection**: every `fmt.Sprintf(...)` around SQL interpolates only column names / `$N` placeholders. `appendQueryFilter` at `internal/api/handlers.go:237-244` parameterises user values.
- **Path traversal in workspace materialization**: `internal/engineer/workspace.go:72` uses UUIDs (Postgres-generated, cast via `id::text`); no untrusted string enters the path.
- **LLM API key handling**: keys env-only; `AnalysisCall.RequestPayload` in `llmtrace/trace.go:28` is the body, not headers.
- **Constant-time compares**: env-token at `internal/api/auth_validator.go:36`; DB-token at `internal/research/operator_tokens.go:143-166`.
- **Secrets in tree / recent history**: `.env*` gitignored; 30-commit history has no real API keys (`sk-proj-0ab3f9cc` is a fixture in `redact_test.go`).
- **Dependencies**: `go.mod` pins current-ish (chi v5.2.5, pgx v5.8.0, gorilla/websocket v1.5.3, mcp-go v0.48.0). `web/package.json` on React 19, Vite 8, Vitest 4, TS 6. No known CVEs surfaced by read-only inspection; `govulncheck`/`npm audit` not run.
- **`docs/operators/engineer-v2-runbook.md`** matches current code — routes at `router.go:166-171`, MCP mount default at `config/config.go:541`, `CriticReviseRate24h` at `research/metrics.go:31-33` all line up.
- **Recent migrations 000034-000038** structurally clean; down files reverse cleanly.

---

## Improvement Candidate — LLM Operations Screen

**Recommendation:** Ship a dedicated `/llm-ops` route that turns the already-persisted `llm_runs` + `prompt_versions` tables into a first-class observability surface.

**Why this over alternatives:** The raw data is already captured on every Scout/Architect/Reviewer/Council/Critic call — token counts, latency, `cost_cents`, provider, `prompt_version_id`. The `/api/v1/llm-runs` and `/api/v1/prompt-versions` read APIs are wired but only rendered as flat scrollable lists. Aggregating this into per-stage cost + p95 latency, prompt-version A/B comparisons (revise rate, refusal rate, cost delta), provider-failure taxonomy over time, and threshold alerts (extending the Critic revise-rate warning pattern already in `internal/research/metrics.go`) requires **zero new persistence** and composes cleanly with the existing 15s control-plane cache + live-invalidation pattern (`internal/cache/`, `internal/live/`).

**What it unlocks:**
- Directly answers "which prompt-version × provider is worth its cost" — currently a manual DB query.
- Gives operators a place to see the Critic revise-rate metric alongside Scout / Architect / Reviewer / Council parallels, closing a symmetry gap in the current dashboard.
- Provides a landing screen for cost budget guardrails once they exist.
- Sets the stage for the runner-up recommendation (a **cross-pipeline Failures screen** grouped by `failure_class` with bulk-rerun for `retryable=true` rows, replacing today's per-view triage across `/jobs`, `/experiments`, `/discovery`).

**Estimated shape:**
- New backend rollup endpoints: `GET /api/v1/admin/llm-ops/summary` (per-stage aggregates), `GET /api/v1/admin/llm-ops/prompt-versions/{id}/compare?vs={id}` (A/B).
- New frontend route `web/src/routes/llm-ops/index.tsx` with four sections: cost + latency per stage, prompt-version comparison table, provider health, active alerts.
- New live topic: `llm-ops` (invalidates on `llm_runs` insert).
- Migration required: none (data already persisted; add an index on `llm_runs(prompt_version_id, created_at DESC)` if not present).

**Alternative if scoped smaller:** just the cross-pipeline Failures screen — collapses today's daily triage across three views into one, with bulk-rerun for `retryable=true` rows, and links from the dashboard's failed-runs metric that today go nowhere.

---

## Suggested Follow-up Ordering (first-week fixes)

1. P1-1 wire the Approve/Reject buttons (frontend, small).
2. P1-2 close the admin fail-open (backend, config change + one middleware line).
3. P1-3 add `mcp_auth_token_hash` to `engineer_sessions`, validate it (backend + migration).
4. P2-1, P2-2 modal race + leak (isolated fix in `providers/modal.go`).
5. P2-4 rows-affected check on `UpdateProposalStatus`.
6. P3-10 CLAUDE.md drift — one commit, three lines.

Everything else is defensible to schedule; nothing else is a same-week must-fix.
