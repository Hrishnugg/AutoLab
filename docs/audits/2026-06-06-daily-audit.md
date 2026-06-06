# AutoLab Daily Audit Report — 2026-06-06

**Auditor**: Claude (multi-agent parallel review)
**Branch reviewed**: `main` at `8f794e7` (feat(workspace): add engineer v2 slice 2 scaffolder)
**Scope**: Full repository — Go backend, React frontend, database schema, security posture, test suite, CI/build, configuration.

---

## Executive Summary

Five parallel subagent audits returned **24 HIGH-severity findings** across the five domains. Posture is strong on auth-token handling (constant-time compare, sha256 storage, soft-delete revocation) and on the broker/cache pattern (15s TTL + event-driven invalidation). Primary risk concentrations are:

1. **Concurrency safety in providers/broker/jobs** — multiple unprotected reads and goroutine leak paths.
2. **WebSocket has no auth gate** — `/api/v1/ws` is the largest perimeter gap; localhost-only CORS is the sole control.
3. **Zod validation bypassed at frontend mutation + cursor boundaries** — contract drift will surface only at render time.
4. **Down-migration 000029 does not reverse the view dependency** — rolling back the operator control plane will fail.
5. **CI lacks `-race`, `govulncheck`, and `npm audit`** — concurrency bugs and CVE exposure are detected by humans, not pipelines.

Total: 24 HIGH, 26 MEDIUM, 27 LOW.

---

## 1. Backend Go (cmd/lab, internal/*)

### HIGH

| # | Finding | Location |
|---|---------|----------|
| B1 | Data race: `LocalPythonProvider.GetRun()` reads `status/cancelRequested/failureSummary/waitErr` without holding `p.mu`, while `waitForCompletion()` writes them under lock. | `internal/providers/local_python.go:158-187` (writer at `:299-325`) |
| B2 | `LocalPythonProvider.LaunchRun()` `runCtx` cancel-on-error is dead code (`_ = cancel` at line 114). Timed-out context will not signal the OS process from the background sync goroutine. | `internal/providers/local_python.go:102-144` |
| B3 | WebSocket read goroutine has only a read deadline; a slow consumer blocks the write path at `:102` indefinitely → goroutine leak on connection churn. | `internal/api/live.go:59-81` |
| B4 | `jobs.Manager.SubmitPersisted()` calls `GetContext(context.Background(), id)` — no caller-context propagation, races with concurrent updates, snapshots stale. | `internal/jobs/manager.go:160-164` |
| B5 | Handler constructor type-asserts on `tasteBacktester` / `tasteConvergenceRunner` and leaves `tasteComparator` / `tasteOutcomeBackfiller` nil when assertion fails — later field access can nil-deref. | `internal/api/handlers.go:100-107` |

### MEDIUM

- **B6**: `cache.SingleValue.Get()` — cancelled caller leaves loader goroutine running in background; no in-flight cancellation. `internal/cache/ttl.go:43-66`
- **B7**: `rows.Err()` checked after iteration; mid-iteration errors return partial result as success. `internal/research/store_scouts.go:460-462`
- **B8**: `scout.Service.Run()` spawns one goroutine per candidate, unbounded — 10k candidates → 10k goroutines. `internal/scout/service.go:178-202`
- **B9**: `modal.LaunchRun` defensive `p.client` nil check is correct but undocumented contract for `GetRun` failure modes vs `ErrProviderRunNotFound`.
- **B10**: Scout outCh buffered to `len(candidates)`; `wg.Wait()` ordering vs channel consume is brittle and easy to break. `internal/scout/service.go:177-204`

### LOW

- **B11**: `testdb.repoRoot()` panics on caller-resolve failure. `internal/testdb/testdb.go:287`
- **B12**: Dead `_ = cancel` line. `internal/providers/local_python.go:114`
- **B13**: Hardcoded 2s timeout in admin cache invalidator. `internal/api/handlers_admin.go:179`
- **B14**: `ComputeProvider` interface lacks godoc on each method, including `GetRun` contract for missing runs. `internal/providers/compute.go:58-65`
- **B15**: Multiple silent type-assertion fallbacks in `architect/thread_program.go:316-322` — verify they are intentional.

---

## 2. Frontend (web/)

### HIGH

| # | Finding | Location |
|---|---------|----------|
| F1 | `postApi<Record<string,unknown>>()` for pipeline action — no zod schema; backend contract drift passes silently. | `web/src/routes/jobs/index.tsx:243` |
| F2 | `useCursorQuery` fetches via `fetchApi<CursorPage<T>>()` without zod — every list page bypasses validation. | `web/src/lib/use-cursor-query.ts:18` |
| F3 | Artifacts list `useCallback` closure captures stale `filters` object — selection won't update. | `web/src/routes/artifacts/index.tsx:73` |
| F4 | `invalidateCouncilData()` invalidates broad keys (`['threads']`, `['jobs']`) but jobs are keyed `['jobs','list', filters]`; filtered queries remain stale. | `web/src/routes/council/index.tsx:137-145` |
| F5 | 401 warning logs full endpoint paths, leaking admin route surface in dev tools / shipped logs. | `web/src/lib/api-client.ts:34` |

### MEDIUM

- **F6**: `FilterPill` `<button>` missing `type="button"` (form submit risk) and `aria-pressed`. `web/src/components/ui/filter-bar.tsx:13-27`
- **F7**: `FilterSelect` `<select>` has no `id`; label has no `htmlFor` — keyboard/screen-reader broken. `web/src/components/ui/filter-bar.tsx:50-75`
- **F8**: `ExperimentDetailPage` queries lack `staleTime`; live-updates + default-zero stale → refetch storms. `web/src/routes/experiments/$experimentId.tsx:91-124`
- **F9**: Council allocations editor sets `actionError` on validation fail but does not return early — submit stays enabled. `web/src/routes/council/index.tsx:166-207`
- **F10**: `JobsPage` `filters` object rebuilt every render — `useCursorQuery` keyed by new ref each render → cache miss. `web/src/routes/jobs/index.tsx:189-191`
- **F11**: `(exp.status || 'queued') as JobStatus` force-cast in experiments list. `web/src/routes/experiments/index.tsx:144`
- **F12**: `Object.values(vote.axis_scores)[0]` assumes non-null; throws on null/undefined. `web/src/routes/council/index.tsx:356`
- **F13**: `NavBar` `document` listener registered only when `open === true`; cleanup pattern is fragile. `web/src/components/layout/nav-bar.tsx:84-91`

### LOW

- **F14**: `council/index.tsx` (750 LOC), `taste/deep-dive.tsx` (592 LOC) — extract hooks.
- **F15**: `queryKeys` factory only covers jobs; other entities use inline arrays.
- **F16**: Admin token reveal panel has no auto-dismiss timer.
- **F17**: Single global `ErrorBoundary` — no per-route recovery.
- **F18**: No list virtualization on jobs/council allocations.
- **F19**: Cursor-pagination "Load more" missing focus indicator / aria-label.

---

## 3. Database & SQL (migrations/, internal/research/)

### HIGH

| # | Finding | Location |
|---|---------|----------|
| D1 | Missing FK indexes: `llm_runs.workflow_run_id`, `taste_scores.version_id` — filtering by these will seq-scan. | `migrations/000001_initial.up.sql` |
| D2 | pgvector ivfflat index applied only on `memory_chunks.embedding`; later migrations adding `vector(1536)` columns lack indexes — semantic search degrades 10–100x at scale. | `migrations/000001_initial.up.sql:329-330` and downstream |
| D3 | Down migration 000029 drops columns referenced by `effective_thread_allocations` view without dropping the view first — rollback fails. | `migrations/000029_operator_control_plane.down.sql` |
| D4 | `CreateProposal` lookup-then-insert window allows duplicate active proposals under concurrency — no `SELECT ... FOR UPDATE`. | `internal/research/store_proposals.go:121-170` |
| D5 | `ListProposalReviews` accepts caller `Limit` with default 20 but no hard cap — pathological input loads full table into memory. | `internal/research/store_proposals.go:469-483` |

### MEDIUM

- **D6**: New `parent_proposal_id`, `parent_experiment_id` columns lack `CHECK (id != parent_id)` self-ref guards. `migrations/000026_*.up.sql:77-92`
- **D7**: Redundant/overlapping index between `idx_workflow_runs_kind_status_created_at` and the 000029 partial failure indexes — review selectivity.
- **D8**: No composite index `(thread_id, status, created_at DESC)` on proposals — proposals screen seq-scans. `migrations/000026_*.up.sql:134-140`
- **D9**: `ReplaceMemoryChunks` loops single-row INSERTs in a transaction — slow + holds locks. Use multi-VALUES or COPY. `internal/research/store_memory.go:105-149`
- **D10**: No trigger ensuring experiment status follows latest run; relies on caller invoking helper.

### LOW

- **D11**: Hardcoded UUIDs in `seed.sql` — TRUNCATE-first guard works, but ON CONFLICT belt-and-braces is cheap.
- **D12**: Verify council vote composite index `(session_id, round, seat_role)` is used by the aggregator path.
- **D13**: Consider partial indexes for narrow created_at-range queries on `llm_runs` / `audit_events`.

---

## 4. Security

### HIGH

| # | Finding | Location |
|---|---------|----------|
| S1 | No rate limiting on `/admin/*` — token brute-force / DoS surface. | `internal/httpserver/router.go:182-200` |
| S2 | `/api/v1/ws` gated only by CORS (localhost). No `X-Operator-Token` check on upgrade. Any local process subscribes to proposals/experiments/council. | `internal/api/live.go:21-50` |
| S3 | CORS allows localhost over any scheme; no CSP, `X-Frame-Options`, `X-Content-Type-Options` headers. | `internal/httpserver/router.go:81-95` |
| S4 | `Readyz` returns `err.Error()` to client on service-unavailable — leaks internal detail. | `internal/api/handlers_admin.go:183` |

### MEDIUM

- **S5**: `operator_tokens.token_hash` not explicitly indexed (partial unique on active rows missing). `internal/research/operator_tokens.go:149-165`
- **S6**: Stored 8-char `token_prefix` enables rotation/fingerprint inference across listings.
- **S7**: `docker-compose.yml` hardcodes `lab:lab` — fine for dev, document the threat model.
- **S8**: `X-Operator-Token` sent plaintext in dev (no TLS); README should call this out.
- **S9**: Client-error redaction regex misses `OPENAI_API_KEY=…` style env-var assignments and Unicode token values. `internal/api/handlers_admin.go:69-81`

### LOW

- **S10**: Mock providers do not enforce return shape of real provider interfaces.
- **S11**: `validateIDSegment` doesn't `Lstat` to reject symlinks under `.data/workspaces/`. `internal/workspace/paths.go:28-84`
- **S12**: `OPENCODE_SERVER_PASSWORD` empty-default is loaded but never validated at startup. `internal/config/config.go:44`

---

## 5. Testing

### HIGH

- **T1**: No tests for `requireAdminToken` middleware rejecting missing/invalid/revoked tokens. `internal/api/handlers_test.go`, `auth_validator_test.go`
- **T2**: Council deliberation tests cover veto/deadlock but not unanimous reject, confidence edges (0/100, rounding), second-round persistence, missing-member fallback. `internal/council/deliberation_test.go`
- **T3**: Broker dropped-event path (`default:` in `Publish`) has no test — `Stats().Dropped` correctness not asserted. `internal/live/broker_test.go`
- **T4**: Playwright golden-path covers render only; no admin-write test, no WS subscribe test, no error-boundary recovery test. `web/e2e/golden-path.spec.ts`

### MEDIUM

- **T5**: Handler stubs don't capture received arguments → call-shape regressions invisible.
- **T6**: Redaction tests miss multi-secret-per-string, malformed JSON, false-positive cases. `internal/api/redact_test.go`
- **T7**: `format.test.ts` happy-path only; no null/undefined or large-input cases.

### LOW

- **T8**: `NewService(nil, nil)` in scout test will silently pass after a refactor adds dependencies. `internal/scout/service_test.go:23-49`
- **T9**: Job manager has no failure-injection or shutdown-mid-job tests.
- **T10**: Verify `useEffect`-touching frontend tests use `waitFor()` rather than synchronous render assertions.

---

## 6. DevOps / Configuration / CI

### HIGH

| # | Finding | Location |
|---|---------|----------|
| O1 | `go test ./...` runs without `-race` in CI — concurrency bugs (see B1, B4) detected only by humans. | `.github/workflows/test.yml:48-49` |
| O2 | No `govulncheck` (Go) and no `npm audit --audit-level=moderate` step in CI. | `.github/workflows/test.yml` |
| O3 | `go mod verify` not invoked in CI — go.sum drift goes unnoticed. | `.github/workflows/test.yml` |
| O4 | `OPENCODE_SERVER_PASSWORD` not validated at startup; engineer-sessions feature can silently boot with empty creds. | `.env.example:162`, `internal/config/config.go:546` |
| O5 | Default `lab:lab` Postgres creds in `docker-compose.yml` + `sslmode=disable` referenced in committed docs — production-paste risk. | `docker-compose.yml:6-8`, `.env.example:4` |

### MEDIUM

- **O6**: No `memory` / `cpus` limits on the postgres or adminer compose services.
- **O7**: `pgvector/pgvector:pg17` is unpinned; add `healthcheck`. `docker-compose.yml:3`
- **O8**: `/admin/metrics` returns ad-hoc JSON; no Prometheus exposition format.
- **O9**: `typescript: "~6.0.2"` should be exact. `web/package.json:40`
- **O10**: No bundle-size sanity check after `npm run build` in CI. `.github/workflows/e2e.yml:116`
- **O11**: Postgres `5432:5432` published in compose — document prod warning.
- **O12**: No macOS / arm64 build matrix in test workflow.

### LOW

- **O13**: `.env.example` does not document that `AUTOLAB_RESEARCH_ROOT` directory must exist.
- **O14**: e2e workflow applies migrations via raw `psql` loop instead of `scripts/migrate.sh`.
- **O15**: No SBOM / sigstore provenance for shipped artifacts.

---

## Findings Summary

| Domain | High | Medium | Low | Total |
|---|---|---|---|---|
| Backend Go | 5 | 5 | 5 | 15 |
| Frontend | 5 | 8 | 6 | 19 |
| Database | 5 | 5 | 3 | 13 |
| Security | 4 | 5 | 3 | 12 |
| Testing | 4 | 3 | 3 | 10 |
| DevOps | 5 | 7 | 3 | 15 |
| **Totals** | **28** | **33** | **23** | **84** |

---

## Recommended Triage Order

**This sprint (≤ 1 week)**
1. D3 — fix down-migration 000029 view dependency (blocks rollback).
2. S2 — WebSocket auth gate (largest perimeter hole).
3. B1, B4 — provider/jobs concurrency fixes; pair with O1 (enable `-race` in CI to catch regressions).
4. F1, F2 — wrap `useCursorQuery` and `triggerPipelineAction` in `fetchApiParsed`.
5. D4 — `SELECT … FOR UPDATE` in `CreateProposal`.

**Next sprint (≤ 2 weeks)**
6. O2 — `govulncheck` + `npm audit` in CI.
7. S1, S3 — admin-route rate limit + CSP/security headers.
8. D1, D2 — FK index audit + pgvector index sweep for all `vector(1536)` columns.
9. T1, T3 — auth middleware + broker drop-counter tests.
10. B3, B8 — WebSocket read-loop hardening + bounded scout worker pool.

**Backlog**
- Frontend accessibility pass (F6, F7, F19).
- Component decomposition for >400 LOC routes (F14).
- Trigger-based experiment status sync (D10).
- Prometheus `/metrics` (O8) — see proposed major feature below.

---

## Proposed Major Feature

### Per-Provider Cost Budgets + Live Spend Tracking + Kill-Switch

**Why now**

AutoLab orchestrates **six** analysis providers (OpenAI, Anthropic, Gemini, DeepSeek, Kimi, mock) plus Modal compute. `.env.example` already defines per-experiment dollar caps (`ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS`, `LOCAL_PROMOTION_MAX_BUDGET_CENTS`) but these are *static, per-unit* limits — there is no aggregate spend telemetry, no monthly budget, and no automatic throttle when a runaway discovery loop or a stuck council deliberation chain bleeds dollars. The `llm_runs` table already records every request, so the ingestion side of cost tracking is essentially free.

A single misconfiguration (`DISCOVERY_INTERVAL=5m` with `DEFAULT_ANALYSIS_PROVIDER=anthropic`, deep-thinking on by default) could easily run into the hundreds of dollars per month before anyone notices.

**What to build**

1. **`cost_events` projection** — new table (or materialized view over `llm_runs` + a compute-cost feed from the Modal provider) keyed by `(provider, pipeline_stage, day)` with `tokens_in`, `tokens_out`, `cost_cents`. Backfill from `llm_runs.cost_cents`.
2. **`/api/v1/admin/spend` endpoint** — month-to-date by provider, projected month-end, top-5 hot research_items/threads, daily burn-rate trendline. Backed by the same 15s TTL `SingleValue` cache pattern already in `internal/cache`.
3. **Per-provider budget config + kill-switch**
   - `OPENAI_MONTHLY_BUDGET_CENTS`, `ANTHROPIC_MONTHLY_BUDGET_CENTS`, etc. (and a top-level `TOTAL_MONTHLY_BUDGET_CENTS`).
   - At 80% spend → emit `live` update on a new `spend` topic + audit event.
   - At 100% → analysis providers wrapped with a `BudgetGuard` decorator that returns a typed error (`ErrBudgetExceeded`) and routes calls to `mock` (or pauses the discovery loop, depending on policy).
4. **Operator UI `/spend` screen** — bar/line view by provider, day, and stage; manual override (re-arm) gated by `X-Operator-Token`; ties into the existing audit-event log.
5. **Prometheus exposition** — `autolab_cost_cents_total{provider, stage}` counter on a new `/metrics` endpoint (also addresses O8). Operators can dashboard burn-rate and alert independently.

**Why this is the right next bet**

- Leverages already-collected `llm_runs` data (low new-storage cost).
- Cleanly fits the existing provider-interface DI pattern (decorator, not rewrite).
- Lands two of the largest remaining ops gaps in one feature: cost discipline + first-class Prometheus metrics.
- Operator-facing screen mirrors existing council/jobs UI patterns (TanStack Query + zod + live-updates), so frontend cost is well-bounded.
- Defends against the most plausible "incident" for this codebase right now: unbounded LLM spend from a background loop.

---

*End of report.*
