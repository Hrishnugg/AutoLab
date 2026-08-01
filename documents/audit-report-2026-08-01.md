# AutoLab Daily Audit — 2026-08-01

**Branch reviewed:** `claude/happy-franklin-2c5v0d` (HEAD `a1afd1e`, merged through PR #14 — engineer v2 slice 4c signal lifecycle)
**Scope:** full repository, split across five parallel subsystem audits (API/auth, pipeline services, providers/compute, data/live/migrations, frontend/tests/CI)
**Scale:** 245 Go files (~74k LOC), 110 web TypeScript/TSX files, 38 SQL migrations

---

## 1. Executive Summary

The system is coherent and well-architected: single error envelope, single admin-token middleware, well-abstracted provider interfaces, disciplined WebSocket broker, symmetric migration set, consistent parameterized SQL, and a React frontend with a centralized fetch layer and route-scoped error boundary.

Two systemic risks stand out and warrant near-term attention:

1. **Shared operator-token model** — the admin token is baked into the frontend bundle via `VITE_OPERATOR_TOKEN`, so any user of the SPA has full admin-write authority. Combined with the fail-open behavior when `OPERATOR_ADMIN_TOKEN` is unset on the backend, this is the single biggest production risk in the repo today.
2. **Confidence-scale drift** — `internal/confidence.Normalize` is applied at council/strategic/critic emit boundaries but **not** in the reviewer→council-lite path. Any LLM emitting confidence on the documented 0..1 scale forces spurious escalations or spurious `high_risk` flags.

Neither is a fresh regression from PR #14; both predate the current sprint. There is no active incident, but each is one config change or one prompt tweak away from operator-visible failure.

Beyond those, the audit surfaced ~30 correctness / robustness / hygiene findings and one class of scaling cliffs (pgvector/FTS indexes) that will bite as corpora grow.

---

## 2. Findings by Severity

### 2.1 High

| # | Area | File:line | Finding |
|---|------|-----------|---------|
| H1 | Frontend auth | `web/src/lib/api-client.ts:8` | `VITE_OPERATOR_TOKEN` is inlined into the production bundle at build time and sent as `X-Operator-Token` on every request. Any SPA user can view-source the JS and extract the admin token. There is no per-user login. |
| H2 | Frontend contract | 20 route/component files (dashboard, council, discovery, llm, memory, artifacts, proposals sub-queries) | Use unvalidated `fetchApi<T>()` casts instead of `fetchApiParsed`. Server drift is not caught at the boundary; UI crashes deep in render instead of routing through `ErrorBoundary`. |
| H3 | Reviewer confidence | `internal/reviewer/service.go:548-556` | `extractConfidence` returns raw LLM confidence with no `confidencepkg.Normalize` call, then feeds `LitePolicy.Evaluate`, which treats it on the 0..100 scale. LLM emissions on 0..1 fail the `MinConfidenceBeforeEscalate=60` threshold → **every** reviewed proposal escalates with `low_confidence`. |
| H4 | Reviewer risk score | `internal/reviewer/service.go:511-518` | `estimateRiskScore = 100 - confidence` treats confidence as a percentage; with 0..1 input, risk becomes `99.15` and forces `high_risk` for benign proposals. |
| H5 | Council policy | `internal/council/policy.go:107` | Policy filter accepts `Confidence >= 0 && Confidence <= 100`; the threshold arithmetic assumes 0..100. Undocumented scale → same escalation bug as H3/H4 through a different path. |
| H6 | Provider secret leak | `internal/providers/gemini_analysis.go:391,403,411,419` | Gemini endpoint embeds the API key in the query string. Any `*url.Error` (dial, TLS, timeout) surfaces the full URL — including the raw key — into `call.Error`, `llm_runs`, and any onward telemetry. |
| H7 | Provider race | `internal/providers/modal.go:317-352`, `local_python.go:157-203` | `GetRun` reads `status/failureSummary/finishedAt/costCents` after dropping the mutex; the wait goroutine writes them under the lock. Straightforward data race; `-race` will fire. |
| H8 | Provider ctx | `internal/providers/modal.go:459,495` | `waitForCompletion` and `syncOutputs` are rooted at `context.Background()`. Graceful shutdown never cancels them; the log-stream goroutines also never terminate. |

### 2.2 Medium

| # | Area | File:line | Finding |
|---|------|-----------|---------|
| M1 | Backend auth fail-open | `internal/httpserver/router.go:194-197,228-230` | When `OPERATOR_ADMIN_TOKEN` env is empty, the entire admin route group is mounted **without** the middleware. Prod deploys that forget the env var expose every admin write. |
| M2 | Error control-flow | `internal/api/handlers_experiments.go:263,308`, `operator_control.go:159,222-228,490` | Six sites use `strings.Contains(err.Error(), "...")` to pick 4xx vs 500. Rewordings in the storage/provider layer silently turn 409/400/404 into 500. |
| M3 | Cache invalidation race | `internal/cache/ttl.go:57-79` | Broker-triggered `Invalidate()` fires while a loader is in flight → loader stamps `fetched=now`, serving the pre-invalidation snapshot for the full 15s. Undermines the whole point of the broker-driven invalidator. |
| M4 | HA double-execution | `internal/jobs/manager.go:225` / `internal/research/workflow_runs.go:561` | `RequeueRunningWorkflowRuns` unconditionally resets all `running` rows to `queued` on startup. Overlapping rolling deploys → double execution. |
| M5 | Broker deadlock hazard | `internal/live/broker.go:192-201` | `Publish` invokes `onDrop` while holding the write lock; any callback that re-enters the broker deadlocks. No current caller re-enters, but the type signature invites it. |
| M6 | Strategic confidence persisted un-normalized | `internal/strategic/service.go:711,614` | Only the in-memory average is normalized (line 761). Persisted `strategic_council_votes.confidence` values leak raw scales to downstream consumers and cross-round comparisons. |
| M7 | Engineer2 dispatcher ctx drop | `internal/engineer2/dispatcher.go:326-343` | `runSupervisedSession` discards parent ctx (`_ = ctx`) and re-roots on `context.Background()`, silently overwriting the `inFlight` entry. Dispatcher.Stop is the only cancel path. |
| M8 | Post-run race | `internal/engineer2/post_run.go:55-61` | Callback delivered in the reservation-vs-installation window returns `ErrSessionNotSupervised`. Fast providers can silently drop the post-run critic call. |
| M9 | Discovery cycle short-circuit | `internal/automation/discovery.go:220-274` | Every downstream stage aborts the whole cycle on error while upstream stages fail-open. A transient LLM 429 in Architect stops council/engineer/chronicler for the rest of the cycle. |
| M10 | Compute cost accounting is fake | `internal/providers/modal.go:609-618`, `local_python.go:361-370` | Cost is `budget/2` (modal) or `budget/5` (local) at launch, never updated. `/admin/metrics.experiment_cost_cents` reflects budget allocation, not real spend. |
| M11 | Retry has no backoff or ctx | `internal/providers/openai_analysis.go:481-489` | Transport-error retry is synchronous with no sleep and no `ctx.Done()` check. Doubles rate-limit pressure during an outage. |
| M12 | Anthropic/Gemini skip hardened HTTP client | `anthropic_analysis.go:56-58`, `gemini_analysis.go:56-58` | No `DialContext` timeout, no `TLSHandshakeTimeout`. Slow-loris peer stalls until the whole-request timeout (default 15 min). |
| M13 | Local-python cancel has no SIGKILL escalation | `internal/providers/local_python.go:219-222` | Only sends SIGTERM; contrast `opencode/supervisor.go:139-148` which does 5s → SIGKILL. Ignored SIGTERM → run keeps burning CPU until timeout. |
| M14 | LiveWebSocket bypasses error envelope | `internal/api/live.go:23,27` | 503 and 403 paths use `http.Error(...)`; frontend `formatApiError` can't decode them. Operator sees raw text. |
| M15 | Admin middleware has no wiring test | `internal/httpserver/router_test.go` | 57 lines total; none exercise `requireAdminToken`. A refactor could re-introduce the fail-open path with no failing test. |
| M16 | `make ci` skips `tsc -b` and `vite build` | `Makefile` | CI (`.github/workflows/test.yml:68`) runs `tsc -b`; local `make ci` doesn't. Type errors slip past the local gate. |

### 2.3 Low / Nit

- **L1** `internal/api/errors.go:53` / `handlers.go:200` — `writeError`/`writeJSON` fall back to `http.Error(...)` after already calling `WriteHeader`; produces "superfluous WriteHeader" and a garbled body on encode failure.
- **L2** `internal/httpserver/router.go:45` — Nil-deref risk in `requireAdminToken` when `handler==nil && envToken!=""` (guard on line 38 only covers the empty-envToken case).
- **L3** `internal/api/operator_control.go:292` — `PutThreadAllocationOverride` ignores the `ok` flag from `GetThreadAllocation`; explicit `queue_priority: 0` sent later silently promotes to default 50.
- **L4** `internal/httpserver/router.go:94` — CORS `AllowedHeaders` omits `X-Operator-Token`; cross-origin admin preflights will fail in staging/prod (dev works only because Vite proxies same-origin).
- **L5** `internal/httpserver/router.go:180-181` — `/admin/live-stats` and `/admin/metrics` are documented unauthenticated but expose queue depth, per-provider cost/latency, and subscriber buffer state.
- **L6** `internal/api/operator_control.go:235-238` — `GetArtifactContent` sets `Content-Type` from DB with no allowlist and no `X-Content-Type-Options: nosniff`.
- **L7** Provider `io.ReadAll` calls have no `io.LimitReader` — OpenAI/Anthropic/Gemini/Modal. Trusted APIs, but Kimi/DeepSeek/local proxies are less so.
- **L8** `internal/providers/gemini_analysis.go:245`, `kimi_analysis.go:56`, `deepseek_analysis.go:56` — `ReviewCritique` returns `"not yet implemented"`. Three of five non-mock analysis providers can't participate in the critic loop.
- **L9** `internal/providers/openai_analysis.go:1197` — `looseObjectSchema` defined but never referenced.
- **L10** `internal/providers/openai_analysis.go:465-468` (and Anthropic/Gemini equivalents) — Base64-encoded PDF attachments duplicated into `llm_runs.request_payload`; bloats DB.
- **L11** `internal/engineer/service.go:641-651` — `retryPendingLaunch` silently no-ops when a queued run has a `provider_run_id` or non-queued status; stuck-running rows never surface.
- **L12** `internal/reviewer/service.go:174-179` — Escalation-write path has no `logger != nil` guard; other services do.
- **L13** `internal/architect/service.go:198-212` — `runSeedMode` aborts the whole batch on the first side-effect error; no partial-progress accounting.
- **L14** `internal/council/policy.go:271-287` — `hasCriticalRiskFlag` uses `strings.Contains`; "safety net" matches "safety".
- **L15** `internal/research/store_memory.go:200-234` — `SearchReports` uses a per-row `to_tsvector(regexp_replace(lower(...)))` expression; no matching GIN index. O(n) per query.
- **L16** `migrations/000001_initial.up.sql:329-330` + `store_memory.go:156-170` — pgvector IVFFLAT with default 100 lists, no `ivfflat.probes` at query time, no `research_item_id` scoping. Recall degrades as `memory_chunks` grows.
- **L17** `internal/research/operator_control.go:807-811,882-886` — `LEFT JOIN LATERAL (SELECT jsonb_agg(...) FROM llm_runs)` per outer row; no `workflow_run_id` index on `llm_runs`. Bounded by 100 rows but seq-scans per row.
- **L18** `internal/research/store_memory.go:118-140` — `ReplaceMemoryChunks` inserts chunks per row; `pgx CopyFrom` or multi-row `INSERT` would be a clean win on the memory hot path.
- **L19** `internal/research/workflow_runs.go:475-559` — Three state-change methods each do `UPDATE ... WHERE id=$1` followed by a separate `GetWorkflowRun` to build live-event refs. Should use `RETURNING`.
- **L20** `internal/jobs/manager.go:479` — `executeMemory` runs handlers with `context.Background()`; in-memory jobs ignore shutdown.
- **L21** Test infra — 18 `time.Sleep` calls in production tests; `TestSingleValueRefreshesAfterTTL` uses 30ms sleep on 20ms TTL (narrow margin, flake risk on loaded CI).
- **L22** Frontend — `AdminTokensPage` and `ErrorBoundary` have zero vitest coverage.
- **L23** Frontend — 7 detail routes lack `validateSearch`; unknown query params flow untyped.
- **L24** Test mocks — `web/src/test/mocks.ts:59` short-circuits `fetchApiParsed` zod validation, so server-shape drift silently passes CI.
- **L25** `internal/cache/ttl.go` — no lint rule against `console.log` in the web tree; enforcement would be one ESLint rule.

### 2.4 Positive Findings

- No SQL injection vectors — every dynamic filter uses `$N` placeholders.
- Migration set is symmetric (38 up + 38 down, no gaps).
- `dropped_events` accounting per-subscriber and total matches the CLAUDE.md 17-topic contract.
- Workflow-run claim uses `FOR UPDATE SKIP LOCKED` correctly.
- No prompt-injection surface where LLM output is executed; all outputs pass through typed schemas.
- No TODO/FIXME markers across research / postgres / live / cache / memory / jobs / llmtrace.
- Provider `ErrProviderRunNotFound` is correctly handled at `engineer/service.go:317` per spec (though only Modal actually returns the sentinel — see L11 gap for local_python).

---

## 3. Cross-Cutting Themes

1. **Confidence scale is documented as 0..1 but arithmetic is on 0..100 in the reviewer/council-lite path.** Three findings (H3, H4, H5) trace to the same root cause. Fix belongs at `extractConfidence` (call `Normalize`), `estimateRiskScore` (multiply normalized value by 100 once, explicitly), and `LitePolicy.Evaluate` (assert a single scale). Add a test that pins the scale.
2. **Auth model has two layered fail-open surfaces.** The frontend bakes `VITE_OPERATOR_TOKEN` into the bundle, and the backend disables the middleware entirely when `OPERATOR_ADMIN_TOKEN` is empty. Either alone is recoverable; combined, a misconfigured prod deploy silently exposes everything.
3. **Error control-flow via `strings.Contains(err.Error(), …)`** recurs 6+ times in the API layer and always in the "map storage error to HTTP status" seam. Typed sentinel errors (like the existing `providers.ErrProviderRunNotFound`) would eliminate the drift risk.
4. **`context.Background()` used to escape parent cancellation** appears in three places (modal wait, engineer2 dispatcher, in-memory job path). Each has a rationale, but two of the three surface as real robustness bugs.
5. **Vector/FTS indexes are default-configured** and will hit a wall as `memory_chunks`, `reports`, and `llm_runs` grow. Not urgent today; a scheduled tuning sweep before the next large ingest campaign is warranted.

---

## 4. Recommended Priorities (next sprint)

Ranked by risk × ease:

1. **H6** — Move Gemini API key from URL query to `x-goog-api-key` header (30-line change, kills a live secret-leak vector).
2. **H3/H4/H5/M6** — Land the confidence-scale normalization sweep with a fixture-based test. One PR, one afternoon.
3. **H7/H8** — Add a `snapshot()` under-lock helper to Modal/local run state and thread the parent ctx into `waitForCompletion` (respect ctx.Done in the poll loop).
4. **M1 + M15** — Refuse to boot when `OPERATOR_ADMIN_TOKEN` is empty and `ENV != dev`, add a middleware wiring test that asserts 401 for missing/invalid token on a representative admin write.
5. **H1** — Kick off the per-user session-auth work (see §5).
6. **H2 + L24** — Sweep the remaining 20 routes onto `fetchApiParsed`, wire real zod validation into the vitest mock.
7. **M3** — Add a generation counter to `SingleValue` so mid-flight loaders can't overwrite an invalidation.

---

## 5. Proposed Major Improvement — Operator Session Auth

**Motivation.** The single highest-severity issue in this audit (H1) is that the frontend has no login: `VITE_OPERATOR_TOKEN` is baked into the bundle at build time, exposing an all-powerful admin token to anyone who can view the SPA. Combined with M1 (backend fail-open when the env token is unset), a misconfigured production deploy can silently expose every admin write. The infrastructure to fix this properly already exists — migration 000030 added the `operator_tokens` table, and there is a working `/admin/tokens` issuance/revocation UI — but the frontend still uses a single shared build-time token.

**Proposal.** Introduce a real operator session on the frontend, backed by the existing per-operator token infrastructure. No new backend concepts, no user database, no OAuth — just wire the existing token store to a login screen.

**Shape of the work.**

1. **Frontend login screen.** New `/login` route (no auth required). Operator enters their `op_…` token; on submit, the SPA calls a new lightweight endpoint `GET /api/v1/admin/tokens/whoami` (returns `{operator_name}` on match, 401 otherwise). On 200, the raw token is stored in `sessionStorage` under a stable key; on 401 the input clears with an error message.
2. **Session-scoped fetch client.** `web/src/lib/api-client.ts` reads the token from `sessionStorage` instead of `import.meta.env.VITE_OPERATOR_TOKEN`. Existing `X-Operator-Token` header wiring is unchanged; only the token *source* moves. `VITE_OPERATOR_TOKEN` becomes a dev-only convenience for CI/e2e and stops being a security seam.
3. **Route-level guard.** A tiny wrapper around the TanStack Router `beforeLoad` hooks redirects to `/login` if the session token is absent or if any admin call returns 401. Optional: on 401, invalidate the session token and redirect back.
4. **Backend `whoami` endpoint.** New `GET /api/v1/admin/tokens/whoami` behind the existing admin middleware, returns `{operator_name}` from `api.OperatorNameFromContext`. No new middleware, no new schema.
5. **Fail-safe boot.** `internal/httpserver/router.go` refuses to construct the admin group without a middleware when `env != dev` and `OPERATOR_ADMIN_TOKEN` is empty. This closes M1 as a happy side-effect.
6. **UX niceties.** "Sign out" button clears `sessionStorage`. The operator name displayed in the top nav sources from `whoami` rather than the frontend build config.

**What it costs.** Roughly one migration-free backend endpoint (≤ 30 LOC), one new frontend route (≤ 200 LOC), one wrapper on `api-client.ts` (≤ 30 LOC), one refactor of the router boot to refuse fail-open, and a vitest for the guard. A weekend of work.

**What it earns.** (a) The single largest security seam in the repo closes: no admin token in the bundle. (b) Audit-event attribution is finally real per-user, not the current 90%-`env` bootstrap-mode reality. (c) Token rotation stops requiring a redeploy — an operator can revoke and reissue in the existing UI and the change is picked up on next login. (d) Sets the foundation for RBAC / scoped operator tokens later without another migration.

**Why now.** The `operator_tokens` table, hashing, `token_prefix` UX, and per-operator context-threading are already implemented (see CLAUDE.md and migration 000030). The only piece not built is the seam that lets an operator use a personal token instead of a shared build-time secret. It is the smallest step from the current architecture to a production-grade auth story.

---

## 6. Metrics of This Audit

- Subsystems audited in parallel: 5 (API/auth, pipeline services, providers/compute, data/live/migrations, frontend/tests/CI)
- Total findings recorded: 8 high, 16 medium, 25 low/nit, plus 7 explicit positives
- Files touched by subagents (read-only): ~180
- Duration: ~5 minutes wall-clock (subagents ran in parallel)

_Next audit: 2026-08-02._
