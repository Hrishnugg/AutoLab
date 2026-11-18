# Daily Code Review — 2026-11-18

**Scope:** full repo (`/home/user/AutoLab`), four parallel subagents covering backend Go, frontend React, security + database, and testing + operations.
**Branch audited:** `claude/happy-franklin-kbd9ao` (HEAD `a1afd1e`).
**Repo size:** 246 Go files (~78k lines) and 110 TS/TSX files.

---

## Executive summary

The repo is in reasonable shape but has drifted in a few important ways since the last archived audit (`docs/archive/operator-qa-report-2026-04-16.md`). The dominant themes today:

1. **Auth gates are inconsistent.** The admin-token middleware isn't even mounted when `OPERATOR_ADMIN_TOKEN` is empty (silent back-compat), the live WebSocket has no token gate, and two read routes (`/llm-runs/{id}`, `/artifacts/{id}/content`) leak sensitive data without any gate at all.
2. **Cost and concurrency are unbounded on hot paths.** Scout fans out one LLM call per candidate with no semaphore; the jobs manager's in-memory path spawns uncapped goroutines; the broker holds its write lock across `onDrop` callbacks.
3. **Contract boundary is porous.** CLAUDE.md declares zod-at-the-fetch-boundary, but ~20 route queryFns bypass `fetchApiParsed` and three schemas (council, overview envelope, metrics) are drifting or unused.
4. **CI misses -race and skips every testdb-backed suite.** `AUTOLAB_RUN_DB_INTEGRATION=1` is never set in `.github/workflows/test.yml`, so 17 integration test files silently skip on every PR.

Full severity list below. The report ends with a concrete major-improvement proposal: a **Cost & Concurrency Governance Service** that lands the scout fix, a budget guard, and gives the already-implemented `/admin/metrics` endpoint a real UI consumer.

---

## Backend audit

### Verified findings

- **[HIGH] `internal/scout/service.go:177-205`** — unbounded LLM fan-out. `s.Run` starts one goroutine per candidate with no semaphore; a `limit=100` admin call fires ~100 concurrent provider requests, risking rate-limit cliffs and runaway token spend.
- **[HIGH] `internal/live/broker.go:183-203`** — `Publish` holds the broker's write mutex while iterating subscribers and invoking `onDrop`. Any `onDrop` callback that touches the broker deadlocks; all publishes serialize behind slow drop-side work.
- **[HIGH / MED-today] `internal/api/live.go:134-146`** — `isAllowedLiveOrigin` hard-codes localhost; any non-localhost deployment is rejected with 403 before upgrade. Live updates silently die in prod.
- **[MED] `internal/jobs/manager.go:96-113, 468-500`** — in-memory `Submit` spawns raw goroutines with `context.Background()`; no worker-pool cap and no shutdown signal. A handler burst outlives the server.
- **[MED] `internal/engineer2/dispatcher.go:326-343`** — `runSupervisedSession` discards the caller's context and uses `context.Background()`; cancellation only lands via `Dispatcher.Stop`. A partial init path leaves supervised sessions outliving the process.
- **[MED] `internal/automation/discovery.go:107-125, 253-255`** — `manifestRebuild` is a required dep but never invoked; the "dispatcher not configured" branch at 253-255 is unreachable.
- **[LOW] `internal/api/handlers_proposals.go:37-41`** — correlated per-row subquery on list; replace with `LEFT JOIN … GROUP BY`.
- **[LOW] `internal/api/handlers_experiments.go:338-407`** — three handlers inline the same `DisallowUnknownFields` block instead of calling the existing `decodeJSONBody` helper.
- **[LOW] `internal/api/handlers_experiments.go:163-311` + `handlers_proposals.go:104-117`** — error codes like `missing_experiment_id`, `pause_unsupported`, `proposal_not_found` are string literals not in `errors.go` `Err*` catalog; frontend `formatApiError` drifts.
- **[LOW] `internal/engineer/service.go:502-506`** — "no active run found" detected via `strings.Contains(err.Error(), ...)` instead of a sentinel.
- **[LOW] `internal/providers/openai_analysis.go:69-90`** — `ResponseHeaderTimeout` / `IdleConnTimeout` / `ExpectContinueTimeout` left at defaults; a hung provider after ResponseHeader start keeps the full 15m `HTTP_REQUEST_TIMEOUT`.

### Architectural observations

- **`engineer` vs `engineer2` duplication.** The legacy 1672-LOC `internal/engineer/service.go` still handles dispatch/sync/cancel/pause/rerun and workspace materialization while `internal/engineer2/` owns the newer opencode-session path. The automation loop picks via nil-check and `engineerRuntime` in `app.go` only knows about engineer2. Load-bearing but under-documented.
- **Provider abstraction leaks.** Call sites import provider-specific sentinels (`ErrProviderRunNotFound`, `ErrPauseUnsupported`); OpenAI-specific header parsing sits inside the provider.
- **`api.NewHandler` takes ~25 positional parameters.** A `HandlerDeps` struct would localize new-dependency churn.
- **Control-plane overview query** (`internal/research/operator_control.go:908-979`): 28 subselects in a single SELECT behind 15s TTL + event invalidation. Fine today, worth a rollup table once scheduler load hits it.
- **`handlers_taste.go` is 717 LOC** — the largest handler file; the service already exists in its own package.

### Quick wins

- Add `SCOUT_MAX_CONCURRENCY` semaphore to `internal/scout/service.go` (one-afternoon fix, bounds LLM burst cost).
- Add `LIVE_ALLOWED_ORIGINS` env var and consult it in `isAllowedLiveOrigin`; mirror the existing CORS allowlist pattern.
- Drop the unused `manifestRebuild` dep and the unreachable branch from `internal/automation/discovery.go`.
- Collapse the hand-rolled JSON decode in `handlers_experiments.go:338-407` into `decodeJSONBody`.

---

## Frontend audit

### Verified findings

- **[HIGH] `web/src/routes/dashboard/index.tsx:56`** — dashboard's four `useQuery` calls use raw `fetchApi<T>`; `ControlPlaneOverviewSchema` exists but is never invoked at runtime. Backend drift on the most-watched page surfaces only as blank render.
- **[HIGH] `web/src/routes/jobs/index.tsx:103`** — `fetchJobCatalog` paginates up to 4,000 workflow rows (`limit:200`, 20 iterations); the `['jobs','summary']` query is prefix-invalidated by the `['jobs']` live-sub key, so every `jobs`/`audit` event re-runs the 20-page sweep.
- **[HIGH] `web/src/routes/admin-tokens/index.tsx:206`** — `revokeMutation.mutate(token.id)` fires on a single click with no confirmation; no UI surface for `revokeMutation.isError`, so a failed revoke is silent while the token stays valid.
- **[MED] `web/src/lib/schemas/council.ts:52-65`** — schema drift. Backend emits `thread_status`, `rationale`, `decision_source_session_id`, `override_created_by`, `override_updated_by`, plus `reasoning`, `cross_axis_tensions`, `action_proposal` on `StrategicCouncilVote`; none of these are in the zod schema.
- **[MED] `web/src/lib/schemas/overview.ts:3`** — schema is for the inner object, but the endpoint wraps it as `{overview: ...}`; no envelope schema exists, so the schema is unusable with `fetchApiParsed` today.
- **[MED] `web/src/lib/schemas/metrics.ts`** — `ControlPlaneMetricsSchema` matches `/admin/metrics` exactly, but `grep` finds no route using the endpoint. Dead schema.
- **[MED] `web/src/components/ui/status-dot.tsx:3-9`** — color-only state indicator. `running`/`queued` are both amber (distinguished only by a CSS pulse); `failed`/`cancelled` differ only by color. Screen-reader users get `title` (not `aria-label`); `prefers-reduced-motion` users cannot distinguish running from queued.
- **[MED] 20+ route files** — `web/src/routes/experiments/index.tsx:56`, `discovery/index.tsx:140-167`, `entities/index.tsx:67-82`, `proposals/index.tsx:180-194`, etc. all use `fetchApi<T>` with hand-written TS types instead of `fetchApiParsed`. The CLAUDE.md zod rule isn't enforced anywhere outside a handful of detail pages.
- **[LOW] `web/src/components/ui/live-badge.tsx:4-8`** — non-compact badge computes `formatLastUpdate` from `Date.now()` at render with no interval; between events it keeps saying "just now" until the next invalidation.
- **[LOW] `web/src/lib/api-client.ts:20-37`** — `warnedMissingToken` / `warned401FromAdmin` flags latch globally per session, suppressing diagnostics after rotation.

### Contract drift / schema health

- Three endpoints spot-checked: overview (missing envelope), metrics (schema matches, no consumer), experiments (schema matches, used only for its inferred type).
- `web/src/lib/schemas/council.ts` is the worst drift surface — three structs each missing 1–5 backend fields.
- Many schemas use `.passthrough()`; council and overview don't, so flipping them to `fetchApiParsed` today requires either passthrough or adding the missing fields first.

### Quick wins

- Wrap `ControlPlaneOverviewSchema` in `z.object({ overview: … })` and migrate the four dashboard queries to `fetchApiParsed` (~30 min).
- Replace `fetchJobSummary`'s 20-page sweep with the queue-depth totals already available from `/admin/metrics` — removes thousands of needless rows per live event and gives the metrics schema a real consumer.
- Add a confirm step + `revokeMutation.isError` surface to admin-tokens (~45 min).
- Add `aria-label={status}` and a hollow/filled split for running vs queued on `status-dot.tsx`.

---

## Security & database audit

### Verified findings

- **[CRITICAL] `internal/httpserver/router.go:194-196`** — admin middleware is not installed when `OPERATOR_ADMIN_TOKEN` is empty. The `if adminToken != ""` guard leaves every `/admin/*` writer (`TriggerArxivIngest`, `ApproveProposal`, `IssueAdminToken`, `UpdateAllocationPolicy`, `CancelExperiment`, `RerunExperiment`) open. `README.md:27` claims "fail closed with 503 admin_token_not_configured" — code disagrees.
- **[HIGH] `internal/httpserver/router.go:114`** — WebSocket `/api/v1/ws` has no admin-token gate; only Origin filtering protects it. Any caller whose Origin parses to `localhost`/`127.0.0.1`/`::1` can subscribe to the 17-topic broker and receive every proposal/experiment/council/jobs event. Combined with `AllowCredentials: true` this is the broadest unauthed data channel on the server.
- **[HIGH] `internal/api/operator_control.go:61-84` + `internal/research/operator_control.go:566-568`** — `GET /api/v1/llm-runs/{id}` returns `request_payload`, `response_payload`, `structured_output` with no token gate. The list route is ungated too, so an attacker enumerates ids then reads full prompts/responses — including anything that leaked into prompts.
- **[HIGH] `internal/api/operator_control.go:198-239`** — `GET /api/v1/artifacts/{id}/content` serves raw bytes with no auth gate. Path-traversal is correctly blocked in `internal/storage/local.go:68-110`; the gap is authorization. Checkpoints, eval logs, chronicler reports, `report_json` blobs all readable.
- **[MED] `internal/api/handlers_admin.go:33-62` + `router.go:179`** — `/api/v1/client-errors` is ungated and has no body-size cap. No `http.MaxBytesReader` means arbitrarily-large stack strings per `slog.Error` line; cheap log-flood / disk-fill vector. Redaction regex at 70-82 also misses raw `sk-…` / `sk-proj-…` and quoted bearers.
- **[MED] `internal/httpserver/router.go:180-181`** — `/api/v1/admin/live-stats` and `/api/v1/admin/metrics` are deliberately outside the admin gate; leak queue depth, per-provider token/latency percentiles, experiment cost totals, broker subscriber counts to any origin-approved caller.
- **[MED] `docker-compose.yml:5-10`** — Postgres starts with `POSTGRES_USER/PASSWORD=lab/lab` and port 5432 bound on the host with no override hook; no warning banner if the file gets reused outside local dev.
- **[LOW] `internal/api/handlers_admin_tokens.go:32-66`** — `IssueAdminToken` has no rate limit and no check that the caller is a real operator vs the `"env"` bootstrap identity. Any env-fallback holder can mint unlimited `op_...` tokens.

### Hardening opportunities

- Replace `if adminToken != "" { r.Use(...) }` in `router.go` with an unconditional `r.Use(requireAdminToken(...))`; let `ValidateOperatorToken` decide which path authorizes. The existing 503 branch already handles the "neither configured" case.
- Wrap every `json.NewDecoder(r.Body)` call site (`/client-errors`, `IssueAdminToken`, every `decodeJSONBody` caller) with `http.MaxBytesReader(w, r.Body, 64<<10)`.
- CORS allow-list at `router.go:84-97` combines `AllowCredentials: true` with a hostname-only localhost check — unsafe once the server is reachable on a non-loopback interface.
- `redactSecrets` should add raw-prefix patterns: `sk-[A-Za-z0-9\-_]{20,}`, `sk-ant-…`, `AIza…`, `op_[0-9a-f]{24}`.
- `ValidateOperatorToken` writes a hot `last_used_at` row per admin request with no batching; switch to async/debounced bumps.

### Schema / index notes

- `experiment_runs`: no index on `status` alone. Hot paths filter `WHERE status IN ('queued','starting','running')` and `WHERE retryable = TRUE AND status IN ('failed','timed_out')` (`operator_control.go:928-942`). Add a partial index on `status` (or `status, updated_at`).
- `audit_events`: only `(event_type, created_at)` indexed; `ListAuditEvents` filters on `actor_kind`, `target_kind`, `target_id`. Add `(target_kind, target_id, created_at DESC)` for proposal/experiment history lookups.
- `artifacts.owner_id` is a bare UUID with no FK and no `ON DELETE` behavior while `experiments → experiment_runs` is `CASCADE`. Deleting an experiment orphans its artifact rows.
- **Documentation lag:** `CLAUDE.md:97` says "currently 000001–000029" but migrations run through `000038`, hiding `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls` and workspace columns from anyone reading the docs.

---

## Testing & operations audit

### Coverage picture

- **Well-covered:** `internal/engineer/` (997 lines of tests over 1672 LOC), `internal/strategic/` (606/1623), `internal/council/` (690/1494), `internal/jobs/manager.go`, `internal/cache/ttl.go`, `internal/workspace/`, `internal/providers/openai_analysis.go`.
- **Thin but present:** `internal/scout/service.go` (1079 LOC, 3 cases, ~72 LOC of tests); `internal/reviewer/service.go` (623/119); `internal/chronicler/service.go` (521/130); `internal/manifests/service.go` (669/77); `internal/architect/thread_program.go` (807/83); `internal/memory/service.go` (235/20).
- **Near-zero or missing:** `internal/ingest/service.go` (186 LOC, no `_test.go`); `internal/postgres/postgres.go`; `internal/providers/deepseek_analysis.go`; `internal/providers/kimi_analysis.go`.
- **`internal/api/`** is 26 source files, 5 test files — handler tests cover ~9 of ~70 routes; nothing exercises `AdminMetrics`, `LiveStats`, the three operator-token handlers, or `GetControlPlaneOverview`.
- **`internal/research/`**: real behavior only validated via `internal/testdb`, which is gated on `AUTOLAB_RUN_DB_INTEGRATION=1`. `.github/workflows/test.yml` never sets it — 17 integration test files silently skip on every PR.
- **Web:** 27 vitest files; `admin-tokens/index.tsx` (222 LOC, security-critical reveal flow) has no test; many route tests assert only "does not crash" on 5xx paths.

### Verified findings

- **[HIGH] `internal/api/handlers_admin_tokens.go:32`** — token issuance/list/revoke have zero handler-level tests. The "raw token returned exactly once", soft-delete idempotency, and 404-on-missing branches are all unverified.
- **[HIGH] `internal/httpserver/router_test.go:11`** — `requireAdminToken` has no coverage. One router test asserts 503 for a nil DB; no case presents a valid/invalid `X-Operator-Token`.
- **[HIGH] `internal/api/handlers_admin.go:157`** — `AdminMetrics` and `LiveStats` endpoints have no handler tests.
- **[HIGH] `internal/ingest/service.go:37`** — arxiv sync `Service` (sole ingest orchestrator) has no `*_test.go`; dedup, persistence, `Failed`/`Errors` accounting all untested.
- **[HIGH] `internal/research/metrics_integration_test.go:14`** — `TestGetCriticReviseRate` and 16 other DB-backed test files skip because `AUTOLAB_RUN_DB_INTEGRATION=1` is never set in PR CI.
- **[MED] `internal/research/operator_control_scout_test.go:9`** — `TestScoutOverviewShape` is tautological: it assigns Go field values and reads them back. No `json.Marshal` runs — a tag rename would not fail it.
- **[MED] `internal/api/live_test.go:56,95`** — live-WebSocket tests `time.Sleep(25ms)` to let the broker see a subscription; broker already exposes `Stats()` for proper polling.
- **[MED] `internal/scout/service_test.go`** — 3 tests for a 1079-LOC service covering only happy-path `matchProfile` + `evaluateCandidate`.
- **[LOW] `.github/workflows/test.yml:49`** — `go test ./...` runs without `-race`. Live broker, jobs manager, cache (TTL + single-flight), automation discovery loop are all heavily concurrent.
- **[LOW] `Makefile:29`** — `make ci` runs `fmt lint test web-lint web-test` but omits TypeScript build. CI gates it separately (`npx tsc -b`), so local `make ci` passes while a TS regression still fails PR CI.

### CI / tooling observations

- Go CI lacks `-race` and any coverage floor. Only `go vet`, `gofmt -l`, `go build`, and `go test ./...` run. No `staticcheck`, no `golangci-lint`.
- `make web-e2e` is deliberately excluded from `make ci`. The `golden-path.spec.ts` smoke hits 7 pages with case-insensitive partial text; `/admin-tokens`, `/engineer-sessions`, `/experiments/{id}`, `/llm`, `/memory`, `/taste` have no e2e gate.
- Frontend `eslint.config.js` is minimal (`js.configs.recommended` + `typescript-eslint.recommended` + react-hooks/react-refresh). No `no-floating-promises`.
- `docs/operators/engineer-v2-runbook.md` is current — env vars still match code.

### Quick wins

- Add `-race` to `.github/workflows/test.yml:49`.
- Write the four missing handler tests: `AdminMetrics`, `ListAdminTokens`, `IssueAdminToken` (raw-returned-once + empty-operator-name check), `RevokeAdminToken` (404-on-missing).
- Fold `cd web && npx tsc -b` into `make ci`.
- Rewrite `TestScoutOverviewShape` as a `json.Marshal` round-trip asserting actual tag strings (mirror `TestControlPlaneMetricsShape`).

---

## Cross-cutting themes

1. **Auth is the dominant risk.** CRITICAL (middleware not installed) + two HIGH data-leak routes + HIGH unauthed WebSocket — the whole admin-gate story needs one coherent fix rather than the current layer-by-layer accretion.
2. **Scout and the in-memory jobs path are the cost/concurrency hotspots.** Both can burn provider budget or leak goroutines on a single burst.
3. **Schemas exist but aren't enforced.** CLAUDE.md promises zod-at-the-boundary; dashboard, jobs, experiments, discovery, entities, proposals all route around it. The `/admin/metrics` schema has no consumer at all.
4. **CI is paper-thin for a repo this size.** No -race, no coverage floor, no integration pathway in PR CI, no `staticcheck` or `golangci-lint`.
5. **Docs lag.** CLAUDE.md migration count, no record of engineer2 as the forward path, no mention of the auth back-compat behavior that produced the CRITICAL above.

---

## Proposed major improvement: **Cost & Concurrency Governance Service**

### Why

Three findings converge on the same gap:

- `internal/scout/service.go:177-205` — unbounded LLM fan-out.
- `internal/jobs/manager.go:96-113` — uncapped in-memory goroutines.
- `/admin/metrics` already emits token sums, per-provider latency percentiles, and `experiment.cost_cents` rollups — but the dashboard has no consumer, and nothing acts on the data.

AutoLab's core risk, as a system that happily spawns Modal sandboxes and multi-provider LLM calls under operator approval, is a single misconfigured workflow draining the LLM budget or GPU hours. The infrastructure to measure this already exists; what's missing is a service that *enforces* and *surfaces* it.

### What it looks like

**1. `internal/budget/` package** — one in-process ledger with:

- Rolling hourly/daily counters per `provider`, per `workflow_kind`, per `experiment_id`.
- Config-driven caps (`BUDGET_LLM_HOURLY_USD`, `BUDGET_MODAL_DAILY_USD`, `BUDGET_SCOUT_MAX_CONCURRENCY`, `BUDGET_PER_EXPERIMENT_USD`).
- A `Reserve(ctx, cost) → Reservation` API that blocks or rejects based on policy; `Commit`/`Release` on completion.
- Persistence snapshot on the existing `llm_runs` + `experiment_runs` data (no new tables for v1 — the data is there).

**2. Wire it into the four hot paths:**

- Scout: replace the raw fan-out with a semaphore sized by `BUDGET_SCOUT_MAX_CONCURRENCY` and a per-call `Reserve`.
- Analysis providers: a middleware wrapper (`providers.AnalysisProvider` composed with `budget.Governor`) that rejects calls when the hourly cap is hit, with clean error → `errors.ErrBudgetExceeded` → 429 at the HTTP layer.
- Engineer2 dispatcher: cost check against `BUDGET_PER_EXPERIMENT_USD` before `LaunchRun`.
- Jobs manager in-memory path: a worker pool with configurable size, replacing raw `go executeMemory(...)`.

**3. Expose it in the UI.**

- `/admin/metrics` already returns everything needed; give it a consumer. A new `/admin/overview` dashboard tile showing: hourly LLM $ vs cap, per-provider token p95, in-flight experiment count vs cap, queue depth.
- Reuse the existing zod schema at `web/src/lib/schemas/metrics.ts` (which currently has no reader) via `fetchApiParsed`.
- Alert banner when any cap is >80% consumed.

**4. Operator overrides.**

- `POST /api/v1/admin/budget/override` — raise a specific cap for a window with reason + audit trail.
- All budget events become `audit_events` rows with `event_type='budget.exceeded'` / `'budget.override'`.

### Why this is the right shape

- **Addresses the HIGH scout and MED jobs findings** with a shared primitive, not a one-off semaphore.
- **Gives the metrics schema a real consumer**, which closes the drift finding in the frontend audit.
- **Fits the existing abstractions**: Governor is just another layer behind `AnalysisProvider` and `ComputeProvider`.
- **No schema changes required for v1** — leverages `llm_runs.total_tokens` and `experiment_runs.cost_cents`.
- **Observable by default** — every budget decision becomes an `audit_events` row and surfaces in the new tile.

### Rough shape of the work

- Week 1: `internal/budget/` with in-memory ledger + Scout semaphore + unit tests.
- Week 2: wire into analysis-provider middleware and engineer2 dispatcher; audit-event emission.
- Week 3: dashboard tile + override route + alert banner; migrate `fetchJobSummary` to the metrics endpoint as a side fix.
- Week 4: Go `-race` CI gate added as the stability check since the budget code adds goroutine coordination; backfill the four missing handler tests.

### Deferred (not in scope for this feature)

- DB-backed budget persistence across restarts (counters reset on boot v1).
- Multi-tenant / per-operator budgets (single-operator deployment today).
- Predictive pre-reservation (e.g. token-count estimation before the call lands).

---

## Follow-up priority list (ranked)

1. **Fix the admin middleware gate** (`router.go:194`) — CRITICAL.
2. **Add admin-token gate to `/llm-runs/*` and `/artifacts/*/content`** — HIGH data leak.
3. **Scout concurrency cap** — HIGH cost risk.
4. **Dashboard wrap in `fetchApiParsed`** — HIGH silent-drift risk.
5. **Jobs confirm step + error surface** (`admin-tokens/index.tsx:206`) — HIGH footgun.
6. **Enable `-race` in CI; enable testdb suite in CI.**
7. **Fold `tsc -b` into `make ci`.**
8. **Write the four missing admin-handler tests.**
9. **Council schema reconciliation** — MED silent drift.
10. **CLAUDE.md migration-count update + engineer/engineer2 doc note.**

---

*Generated by the Daily Code Review + Potentiation routine, 2026-11-18 14:05 UTC.*
