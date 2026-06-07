# AutoLab Daily Audit — 2026-06-07

**Branch reviewed:** `claude/happy-franklin-Omq6Z` (HEAD `8f794e7` — engineer v2 slice 2 scaffolder)
**Scope:** full repo — Go backend, React frontend, schema/migrations, test/CI, security.
**Method:** five parallel subagents, one per area; findings consolidated below.

---

## Executive summary

The codebase is in healthy shape overall: the operator-token model, broker-driven cache invalidation, and engineer v2 foundation are well-built and reflect deliberate engineering. The strongest concerns are concentrated in two seams:

1. **Operator identity & audit integrity.** Per-operator tokens exist and are stored correctly, but most admin write handlers still accept client-supplied actor names, the env fallback is non-attributive, the middleware is off by default, and the WebSocket has no auth. Audit trail trust is therefore softer than the model suggests.
2. **Concurrency hygiene in newer subsystems.** `internal/providers/local_python.go` has unguarded reads against locked writes, `internal/jobs/manager.go` ships in-memory jobs untracked at shutdown, `internal/cache/ttl.go` ties the loader to the first caller's context, and `internal/live/broker.go` fans out under a write lock. CI does not run `-race`, so these have not been caught.

Schema and frontend health are otherwise solid, with mostly small remediation items.

---

## Findings by area

### 1. Go backend (`internal/`, `cmd/lab`)

**Critical / high**

- **`internal/httpserver/router.go:43`** — `requireAdminToken` panics if `envToken` is set and `handler` is nil. Add a guard or fall through to env compare.
- **`internal/providers/local_python.go:157-204`** — `GetRun`/`CancelRun` read run state without holding `p.mu`; `waitForCompletion` writes them under the lock. Lock on read or atomicize status.
- **`internal/providers/local_python.go:106-115`** — `LaunchRun`'s `defer cancel` only fires on the synchronous error path; the run goroutine outlives the function and the timeout context's `cancel` is never bound to run lifetime.
- **`internal/jobs/manager.go:110,479`** — in-memory `Submit` goroutines run with `context.Background()` and are not tracked by `Manager.Run`'s waitgroup, so SIGTERM returns before they finish.
- **`internal/cache/ttl.go:33-69`** — loader uses the first caller's context; if that caller cancels, every waiter sees the error and the cache stays empty. Detach to a background context.

**Medium**

- **`internal/live/broker.go:188-203`** — `Publish` holds the write lock across the subscriber loop and calls `onDrop` inside the critical section.
- **`internal/research/operator_tokens.go:164`** — `last_used_at` bump uses the request context; client disconnect silently drops the touch.
- **`internal/engineer/service.go`** — 1500-line god service mixes dispatch, sync, control, persistence, and classification; fallback logic duplicates metadata-merge blobs across `launchRunWithFallbacks`, `fallbackModalLaunchFailure`, and `promoteLocalPreflightFailure`.
- **`internal/automation/discovery.go:144-258`** — `runCycle` is fail-fast across ten sequential stages; one transient error skips later stages until the next tick.
- **`internal/api/handlers.go:73-139` + `internal/app/app.go:566-568`** — `NewHandler` takes 25+ positional args with post-construct `any()` re-derivation of `Comparator`/`OutcomeBackfiller`. Replace with a `HandlerDeps` struct.
- **`internal/providers/compute.go:58-65`** — `PauseRun` bakes pause into the core interface despite `ErrPauseUnsupported` returns; split into an optional `Pausable` interface and `Capabilities()` advertisement.

**Done well**

- `providers.ErrProviderRunNotFound` sentinel is cleanly defined and consumed at the right boundary (`engineer/service.go:284`).
- Broker-driven cache invalidation in `handlers_admin.go:96-136` — TTL + event-driven, lifecycle bound to ctx.
- `jobs/manager.go:300-358` persistent-job completion path has panic recovery, shutdown-aware requeue, completion context with timeout, and structured `classifyWorkflowFailure`.

### 2. Frontend (`web/`)

**High**

- **Most fetches bypass zod validation.** Routes for dashboard, experiments, council, entities, manifests, discovery, llm, memory, artifacts, jobs, research, taste, proposals, threads all use cast-only `fetchApi<T>()` despite matching schemas existing under `web/src/lib/schemas/`. Only ~6 sites use `fetchApiParsed`.
- **`web/src/lib/use-cursor-query.ts:18`** — has no zod parse path; every cursor list page trusts raw `CursorPage<T>` casts.

**Medium**

- `formatApiError` table (`web/src/lib/format.ts:62-72`) is sparse — auth, rate-limit, conflict, validation codes that the backend `writeError` envelope emits are unmapped.
- `formatApiError` ignores `ApiError.status` — 401s don't surface a "re-issue your operator token" CTA.
- Clickable table rows in entities/experiments/dashboard/jobs respond to Enter only, not Space; only `artifacts/index.tsx:167` is correct.
- Nav dropdown (`components/layout/nav-bar.tsx:99-133`) lacks `aria-expanded`/`aria-haspopup`, `role="menu"`, and Escape-to-close.
- Telemetry rate limit (`web/src/lib/telemetry.ts:14-23`) is global; one render loop blocks reporting on other routes.

**Low**

- Reconnect path (`live-updates.tsx:247-251`) only invalidates "active" keys; registrations whose `enabled` flipped to false during the outage stay stale.
- WebSocket URL hardcoded to same-origin; ignores `VITE_API_URL`.
- `routes/admin-tokens/index.tsx` has zero tests despite being a high-stakes flow.
- `FilterPill`/`EmptyState`/`CursorPagination` buttons omit `type="button"`.

**Done well**

- `api-client.ts:79-85` sends `X-Operator-Token` on every `/admin/*` request (GET + write) with dev-only mismatch warnings.
- `live-updates.tsx` batches invalidations with debounce, throttles per-registration, defers hidden-tab work, re-invalidates on reconnect, and cleans timers on unregister.
- Tight error contract: `ApiError` carries `status` + `code`; `fetchApiParsed` raises `contract_violation`; ErrorBoundary keyed by `pathname` resets per-route.
- 21 vitest files, strong route harness mock dispatcher.

### 3. Schema & migrations (`migrations/`, `scripts/seed.sql`)

**High**

- `memory_chunks` vector index is `ivfflat` without `lists` tuning (`000001:329`); on pg17 + pgvector `hnsw (m=16, ef_construction=64)` outperforms for the `<=>` ORDER BY pattern in `internal/research/store_memory.go:168`.
- `audit_events` missing `(target_kind, target_id, created_at DESC)` index — queried in `operator_control.go:305-325`.
- `artifacts` has no slim index for the hot `owner_kind='research_item'` filter path; the wide unique index is suboptimal.
- `workflow_runs.workflow_kind` CHECK constraint has been rewritten in 8 migrations; each drop/add takes an `ACCESS EXCLUSIVE` lock. Model as a reference table or PG enum.

**Medium**

- Missing FK-supporting indexes on `engineer_iterations.workflow_run_id`, `critic_reviews.{workflow_run_id, llm_run_id}` (000032/000033), and `experiment_runs.parent_run_id` (000012).
- JSONB filters on `signals->>'topic_shard'` / `signals->>'source'` (`store_scouts.go:424-428`, `taste_calibration.go:988`) lack expression or GIN indexes.
- Migration 000016 builds a unique index without `CONCURRENTLY`; future migrations should default to concurrent index builds.
- 000034's partial index on `experiments (id) WHERE workspace_path IS NOT NULL` is unused; 000036's `(id) WHERE success_criteria_json IS NOT NULL` is similarly redundant.

**Done well**

- Down migrations exist for every up migration (36/36).
- Cascade semantics deliberate: cascades through `research_items → source_documents → memory_chunks`, `RESTRICT` on `experiments.proposal_id`.
- Partial unique indexes used precisely for conditional invariants (`idx_proposals_active_source_unique`, `idx_portfolio_policies_single_active`).
- `operator_tokens` schema is clean: sha256-only at rest, partial index on `WHERE revoked_at IS NULL`, prefix for UX.

### 4. Tests & CI

**High**

- CI runs `go test ./...` without `-race` (`.github/workflows/test.yml:49`, `Makefile:27`). Critical given concurrency bugs surfaced above.
- No coverage measurement (`-coverprofile`, vitest coverage, no Codecov upload).
- `internal/httpserver/router.go` has zero tests — the `requireAdminToken` middleware that gates every admin write is uncovered.
- `internal/providers/deepseek_analysis.go` and `kimi_analysis.go` have no tests.
- Handler coverage thin: ~22 tests vs ~85 exported handler funcs; `handlers_proposals.go`, `handlers_taste.go`, `handlers_experiments.go` have no colocated tests.

**Medium**

- `internal/engineer/policy.go`, `select.go`, `spec.go`, `template.go` untested.
- No `golangci-lint` config; only `go vet` + `gofmt -l`. Missing `errcheck`, `staticcheck`, `gosec`, `revive`.
- ESLint config is minimal — extend to `tseslint.configs.strictTypeChecked` + `@tanstack/eslint-plugin-query` + `jsx-a11y`.
- Python smoke test (`make smoke-live-planning`) is not CI-wired.
- Playwright e2e is 7 read-only assertions; no write-path coverage (proposal approve/reject, experiment cancel/pause/rerun, token issue/revoke).

**Done well**

- Discovery-source packages broadly tested.
- `e2e.yml` brings up real Postgres+pgvector, applies migrations, seeds fixtures, gates on health checks, uploads artifacts on failure — solid scaffolding.
- Zero TODO/FIXME/XXX/HACK markers across `internal/` and `web/src/` — unusually clean.

### 5. Security

**High**

- **Audit-trail spoofing.** `internal/api/operator_control.go:339`, `handlers_council.go:160`, `handlers_proposals.go:319` populate `ActorRef` from request body fields (`UpdatedBy`, `ResolvedBy`, `approvedBy`) instead of the middleware-validated `OperatorNameFromContext(ctx)`. Any valid-token holder can attribute actions to any name.
- **`requireAdminToken` off by default.** `router.go:183` only installs the middleware when `OPERATOR_ADMIN_TOKEN != ""`. The "legacy compat" path leaves all admin writes unauthenticated. Make this fail-closed with an explicit opt-out env.
- **`/api/v1/llm-runs/{id}` is unauthenticated** and returns full request/response payloads and prompt text — gate behind `requireAdminToken` alongside `/audit-events` and `/prompt-versions`.

**Medium**

- WebSocket `/api/v1/ws` (`internal/api/live.go:21-34`) is origin-gated only — no token check. Any process on the operator host can subscribe to all 17 topics including `council`, `proposals`, `experiments`, `audit`.
- `RecordClientError` (`handlers_admin.go:32`) decodes the body with no `http.MaxBytesReader` and no server-side rate limit — log-flood DoS.
- Env-fallback token resolves to actor `"env"` (`auth_validator.go:37`); combined with the spoofing finding above, break-glass actions are indistinguishable across operators.

**Low**

- No `expires_at` on `operator_tokens` — tokens live forever unless revoked.
- CORS hard-coded to localhost (`router.go:81-95`); not insecure, but will silently break non-localhost deployments and tempts over-relaxation.
- `internal/engineer/workspace.go:72` joins raw IDs without defensive segment validation; currently safe but one regression away.

**Done well**

- Constant-time comparisons used correctly (`subtle.ConstantTimeCompare` in `auth_validator.go:36` and `operator_tokens.go:160`).
- Strong token entropy (`op_` + 24 hex = 96 bits), sha256-at-rest, raw returned exactly once.
- Server-side `redactSecrets` in `handlers_admin.go:69` strips Bearer/Authorization/api_key from client telemetry; frontend never sends `VITE_OPERATOR_TOKEN` to it.
- All `internal/research/*.go` queries use pgx `$N` parameter binding — no string concatenation.

---

## Recommended next actions (ranked)

1. **Fix the actor-spoofing seam.** Across all admin write handlers, overwrite `ActorRef` with `OperatorNameFromContext(ctx)` whenever present. Smallest diff, biggest integrity win.
2. **Make `requireAdminToken` fail-closed.** Require `AUTOLAB_INSECURE_ADMIN=1` to keep the open-by-default behavior; default deploys must set `OPERATOR_ADMIN_TOKEN`.
3. **Add `-race` to CI** and wire `go test -race -timeout=10m ./...` into `make test`. This will likely surface the `local_python.go` race immediately.
4. **Gate `/llm-runs`, `/audit-events`, `/prompt-versions` behind admin middleware.**
5. **Migrate read-path fetches to `fetchApiParsed`** (or add a `schema` param to `useCursorQuery`). Most schemas already exist; this is mechanical.
6. **WebSocket auth** — require `X-Operator-Token` (or `?token=` query) before `Upgrade`.
7. **Schema indexes** — add the missing FK and JSONB-key indexes; consider HNSW for `memory_chunks.embedding`.

---

## Proposed major improvement

### Operator Identity & RBAC v2

The single biggest theme across today's findings is that the operator-token model is well-built at the storage layer but unevenly enforced and audited above it. A coherent vertical slice ties these threads together:

**Goals**

- **Scopes on tokens.** Add `scopes TEXT[]` to `operator_tokens` (e.g. `read`, `write`, `experiments:write`, `proposals:write`, `tokens:admin`). Middleware enforces a per-route scope set; current behavior maps to `write`.
- **Expiry & rotation.** Add `expires_at` with a sane default (90d), surfaced in `/admin/tokens` UI and warned about in the operator nav bar T-7d.
- **Server-authoritative actor attribution.** Strip `*_by` fields from request payloads (or ignore them); `ActorRef` is always `OperatorNameFromContext(ctx)`. Env fallback must accompany `X-Operator-Name`.
- **WebSocket auth.** Require token (header or query) before `Upgrade`; subscriber gets its scope set and the broker filters topics it isn't entitled to. Lays the groundwork for read-only observer accounts.
- **Operator activity surface.** New `/admin/operators` route showing tokens, last-used, recent actions (sourced from `audit_events`), and per-operator rate-limit counters. Operators can audit themselves.
- **Fail-closed admin gate.** Drop the "missing env = open" path; CI/dev seeds a known token instead.

**Why now**

- It's a clean superset of the existing token model — only two new columns and a new audit-events index (which the schema audit already wanted).
- Closes three HIGH security findings (audit spoofing, fail-open admin, unauthenticated LLM payloads) and one MEDIUM (WS auth) as side effects.
- Unlocks future features that would otherwise be unsafe: external read-only dashboards, automation-account tokens for the engineer v2 dispatcher to call back into the API, and customer-facing demo access without giving up the dispatcher.
- Frontend changes are localized — `admin-tokens` page extension plus a new `operators` route and a `useOperator()` hook over `/me` (today operator identity is implicit).

**Rough sizing**

- 1 migration (scopes, expires_at, plus the audit index).
- ~150 LoC backend (middleware scope check, handler ActorRef overrides, WS upgrade gate, `/api/v1/me`).
- ~250 LoC frontend (operators route, token-issue dialog scope picker, expiry warning banner).
- Tests for middleware scope enforcement, WS auth, and a Playwright e2e for the token issue/scope/revoke flow.

If sized down for a first slice: scopes can be deferred and only attribution + expiry + WS auth + fail-closed shipped — already a meaningful security upgrade with maybe 60% of the diff.

---

*Generated by an automated daily audit run.*
