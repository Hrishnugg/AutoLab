# AutoLab Daily Audit — 2026-05-22

**Branch audited:** `claude/happy-franklin-Hdg5n` (HEAD `8f794e7` — engineer v2 slice 2 scaffolder)
**Auditor:** Claude Code (parallel multi-agent review)
**Scope:** Backend Go (`cmd/`, `internal/`, `workers/`), frontend (`web/`), tests, migrations, build health, security posture.

---

## Executive summary

- **Build is green for the core Go pipeline** (`fmt` / `vet` / `build` clean; 40/41 Go packages pass tests). The single failing package — `internal/workspace` — fails only because the sandbox forces commit signing and returns HTTP 400; not a code regression.
- **Frontend tooling is in a degraded local state** (ESLint can't resolve `@eslint/js`; Vitest not installed). Type check (`tsc --noEmit`) is clean. Likely a stale `web/node_modules` — `npm ci` in `web/` would unblock both.
- **One critical CORS bug** breaks admin auth from the browser (`X-Operator-Token` is the auth header but it isn't in the allowed-headers list).
- **One critical resource leak** in the local Python compute provider (timer goroutine never released on the success path).
- **The WebSocket `/api/v1/ws` endpoint is unauthenticated** — anyone with localhost access receives live updates. This is the largest security gap in the auth model and should be closed before any non-loopback deployment.
- **Schema-validation gap on the frontend:** ~10 API endpoints use the unvalidated `fetchApi<T>` path instead of `fetchApiParsed`. A shape change on the server is silently absorbed on the client until a property access fails.
- **Test coverage cliffs** in `internal/ingest`, `internal/postgres`, `internal/memory`, `internal/fulltext`, and ~70% of `internal/api` handlers.

Overall posture: **healthy mainline, but the engineer-v2 work and operator-token feature each introduced a small cluster of follow-ups that are worth burning down before the next slice lands.**

---

## 1. Build health

| Check | Status | Notes |
|---|---|---|
| `go fmt ./...` | ✅ clean | no files reformatted |
| `go vet ./...` | ✅ clean | zero warnings |
| `go build ./...` | ✅ clean | full module compiles |
| `go test ./...` | ⚠️ 40 PASS / 1 FAIL | `internal/workspace` fails on `TestMaterializeCreatesDirsAndGit` and `TestCommitAndTagCreatesTag` — environment-only, sandbox commit-signing returns HTTP 400; not a code regression |
| Web ESLint | ❌ tooling | `Cannot find package '@eslint/js'` — stale `node_modules` |
| Web `tsc --noEmit` | ✅ clean | no type errors |
| Web Vitest | ❌ tooling | vitest not installed locally; would not load `web/vitest.config.ts` |

**Packages with no `_test.go`:** `cmd/lab`, `internal/httpserver`, `internal/ingest`, `internal/postgres`.

---

## 2. Backend findings (Go)

### Critical
1. **`internal/providers/local_python.go:108-114`** — `context.WithTimeout` is constructed but `cancel` is only invoked on the error path; on success the timer goroutine leaks until the parent context dies. The trailing `_ = cancel` is a deliberate suppress, which is the smell. → `defer cancel()` unconditionally; inherit the parent ctx instead of `context.Background()`.

### High
2. **`internal/jobs/manager.go:383-388`** — `completionContext` logic is inverted: returns the bare ctx if not canceled, and a *fresh* `Background` ctx with timeout if it is. Backwards — handlers during shutdown receive an already-canceled ctx, then silently spawn new work. → Flip the condition so the timeout wraps the live ctx and the no-op cancel is the fallback.
3. **`internal/engineer/capability.go:66-67, 320-321`** — Two `context.WithTimeout(context.Background(), 2*time.Second)` calls inside init paths without `defer cancel()`. Lower blast radius than #1 but the same pattern.
4. **`internal/api/live.go:59-81`** — WebSocket read-loop goroutine only exits on `conn.ReadJSON` error. If the main select exits early (ctx cancel, readDone), the reader keeps running until the socket times out. → Add a done-channel check in the read goroutine.
5. **`internal/api/handlers.go:189-195`** — `writeJSON` writes the status header *before* attempting `json.Encoder.Encode`; on encode failure it then calls `http.Error`, which fails silently because the response is already half-written. → Encode to a `bytes.Buffer` first; write headers + body together.
6. **`internal/api/handlers.go:102-106`** — Type assertions for `tasteComparator` / `tasteOutcomeBackfiller` use blank identifiers, silently dropping the `ok`. If either backing runner stops satisfying the interface, you get nil panics at first call. → Check `ok`, return error from `NewHandler`.

### Medium
7. `internal/providers/local_python.go:108` — uses `context.Background()` instead of parent `ctx`, so run cancellation can't propagate to the subprocess.
8. `internal/workspace/hydrate.go:117-199` — inconsistent error wrapping; several early returns return bare errors so callers can't distinguish missing-reader from read-failed from write-failed.
9. `internal/workspace/scaffolder.go:63-67` vs `internal/workspace/agents.go:45-51` — `Materialize` does not validate that `ResearchRoot`/`WorkspaceRoot` are absolute and non-empty the way `GenerateAgentsFile` does. Easy to drift into malformed paths.
10. `internal/api/handlers_strategic.go:72-76` — `?round=abc` silently parses to 0 and queries the wrong round. → Validate or 400.
11. `internal/api/handlers_jobs.go` — job payloads decoded with no schema validation and no `DisallowUnknownFields`.
12. `internal/config/config.go` — 680+ line config struct loaded from env with no central `Validate()`; misconfiguration surfaces late at runtime.
13. `internal/research/workspace_seed.go:111-113` — `rows.Err()` is checked, but worth adding a lint or helper to enforce this everywhere consistently.

### Low
14. `internal/httpserver/router.go:58-66` — `writeRouterError` re-implements the error envelope instead of delegating to `api.writeError`; one envelope drift waiting to happen.
15. `internal/providers/local_python.go:250` — `if err == nil { return nil }` for venv detection silently reuses a corrupted venv.
16. `internal/workspace/{hydrate,scaffolder}.go` — error logs may contain `SuccessCriteriaJSON` / `SourceMetadataJSON`; apply the redaction pattern used in `handlers_admin.go:69-80`.
17. `internal/live/broker.go:150-156` — `SetDropHandler` silently no-ops on `nil`; `Subscribe` does not. Pick one nil-safety contract and document it.
18. `internal/engineer/capability.go:60-90` — init-level detection funcs are slightly unusual for one-shot work; not a bug.

---

## 3. Frontend findings (React / Vite)

### Critical
1. **Schema-validation gap.** `web/src/lib/api-client.ts:120` — `fetchApi<T>` returns `JSON.parse(text) as T` with no zod check. At least the following routes use it for production data:
   - `web/src/routes/taste/deep-dive.tsx:303-328` (ComparisonRun, OutcomeSignal, TasteThreadRollup, metrics)
   - `web/src/routes/discovery/index.tsx:140-168` (DirectionWatch, ScoutFinding, DiscoveryEntry)

   → Migrate every `fetchApi<T>` call to `fetchApiParsed` with a real zod schema; this is the single highest-leverage frontend cleanup.

### High
2. `web/src/routes/admin-tokens/index.tsx` — no test file for the new admin-tokens UI. The one-time-show pattern and the revoke flow need regression coverage.
3. `web/src/lib/live-updates.tsx:304-336` — `sendSubscribeMessage` is driven by `subscriptionVersion` from the same effect that bumps it; rapid subscription churn can interleave subscribe messages.
4. `web/src/routes/experiments/$experimentId.tsx:113-124` — nested proposal/thread queries have no `isError` branch; the page renders an incomplete header on failure.

### Medium
5. `web/src/routes/taste/deep-dive.tsx:54-75` — hand-rolled `asRecord`/`readString`/`readNumber` defensive parsers are doing the job of a zod schema. Replace.
6. `web/src/lib/api-client.ts:98-107` — error-code fallback chain (`code` → `error` → `http_{status}`) hides server misconfiguration. Log when the `http_` fallback fires.
7. `web/src/routes/discovery/index.tsx:140-168` — `useLiveSubscription({ queryKeys: [['discovery'], ['scout'], ['jobs']] })` only invalidates by prefix, but the actual queries use `['discovery','directions']`, `['discovery','stream']`, `['discovery','tasks']`, `['scout','findings']`. Verify TanStack's prefix-match semantics; if it's exact-key, none of these get invalidated.
8. `web/src/lib/live-updates.tsx:413-420` — empty-subscription warnings are DEV-only; ship telemetry so prod misconfiguration is visible.
9. `web/src/components/layout/nav-bar.tsx:84-91` — outside-click effect doesn't depend on `ref`; if the nav remounts the listener attaches to a stale DOM node.
10. `web/src/routes/jobs/$jobId.tsx` & `web/src/routes/taste/deep-dive.tsx:92-173` — interactive tables and buttons missing `aria-label`, `scope`, `<caption>`, `aria-sort`. Add Playwright a11y assertions.

### Low
11. `web/src/lib/api-client.ts:8` — `OPERATOR_TOKEN` is captured at module init; dev users must restart Vite to pick up `.env.local` changes. Document.
12. `web/src/lib/live-updates.tsx:221-298` — reconnect backoff caps at 30s but has no max-attempt ceiling.
13. `web/src/routes/admin-tokens/index.tsx:94-100` — revealed raw token renders directly into a `<code>` block; consider click-to-reveal or masked input to reduce shoulder-surfing / screenshot exposure.
14. `web/src/main.tsx:13-20` — no fallback if `QueryClient` instantiation throws.

---

## 4. Security findings

### Critical
1. **`internal/httpserver/router.go:91-95` — CORS `AllowedHeaders` is `["Content-Type", "Authorization"]` and does not include `X-Operator-Token`.** Every admin call from the browser will fail preflight. The frontend appears to work today only because requests originate same-origin (Vite dev proxy) and never trigger CORS preflight. Any deployment that splits the frontend host from the API host is immediately broken. → Add `"X-Operator-Token"` to AllowedHeaders.

### High
2. **`internal/api/live.go:15-30` — `/api/v1/ws` requires no operator token.** Origin-checking the WebSocket is necessary but not sufficient; a script on localhost (or any allowed origin) can subscribe to live updates without auth. The browser frontend uses the operator token on every other admin call but not on the WS upgrade. → Validate `X-Operator-Token` (or a short-lived query-string token) during upgrade and reuse `auth_validator`.
3. `internal/research/operator_tokens.go:160-161` — the `subtle.ConstantTimeCompare` after a `WHERE token_hash = $1` lookup is redundant (Postgres already matched exactly). Not exploitable; just dead code that suggests confusion about which step is the timing-sensitive one.
4. `internal/httpserver/router.go:81-95` — `AllowCredentials: true` combined with localhost-only origin is dev-safe, but the configuration pattern needs an explicit prod override gate.

### Medium
5. `internal/api/handlers_admin_tokens.go:28-66` — no rate limit on token issuance; one valid operator can mint unbounded tokens for any operator name and revoke prior ones.
6. `internal/api/live.go:59-81` — no rate limit on subscription update messages; a misbehaving client can flood the subscribe channel.
7. `internal/engineer/workspace.go:72-87` — workspace paths assemble `experiment.ID` / `run.ID` via `filepath.Join` without an explicit UUID-shape check. Safe today (IDs are UUIDs) but contract is implicit.
8. `internal/research/operator_tokens.go:164` — `last_used_at` update is fire-and-forget (`_, _ = s.db.Exec(...)`). Audit signal can degrade silently under DB load.
9. `docker-compose.yml` — postgres user/password baked in plaintext. Fine for `make db-up` but propagates anti-pattern.

### Low / Info
10. `internal/httpserver/router.go:76-224` — no `X-Content-Type-Options`, `X-Frame-Options`, or HSTS middleware.
11. `internal/api/handlers_jobs.go` — `cursor` query param is opaque and unvalidated; safe today, but logging it raw could be a vector for log injection.
12. `internal/api/auth_validator.go:36` — env-token path uses constant-time compare; DB path doesn't. Document or unify.

---

## 5. Test & migration findings

### Critical coverage gaps
| Package / surface | Why it matters | Priority |
|---|---|---|
| `internal/ingest` | No `_test.go`. `SyncArxiv`, `normalizeArxivEntry`, category mapping all run live every 30m. | Critical |
| `internal/postgres` | No `_test.go`. `Open`/`Ready` are the foundation of every persistence test. | Critical |
| `internal/api` (handlers) | ~101 handler funcs, ~30 tested. `ListScoutFindings`, `ListCouncilEscalations`, `PutThreadAllocationOverride` not covered. | High |
| `internal/memory` | Only 2 tests for an embedding-and-chunking service. | High |
| `internal/fulltext` | Single PDF-reconstruction test; multi-page / OCR / font-cluster paths untested. | High |
| `internal/chronicler` | One test; markdown shape and conclusion structure unchecked. | High |
| `internal/scout` | `RunScout`, `evaluateCandidate` not exercised end-to-end. | High |
| `web/src/routes/admin-tokens` | No test file. | High |

### Flakiness / smell
- `internal/cache/ttl_test.go:44,47` — racing sleeps against TTL boundary; use a manual clock.
- `internal/api/live_test.go:56,95` — `time.Sleep(25ms)` before publishing; switch to channel sync.
- `internal/api/handlers_test.go:25-31` — handler constructor called with 24 nil deps; tests prove status code but not behavior.
- `internal/integration/build3_thread_program_test.go:34-35`, `build5_operator_control_plane_test.go:61-62` — 2-minute blanket timeout hides per-step latency.
- `web/e2e/golden-path.spec.ts` — no `/healthz` probe in `beforeAll`; if the backend is down tests hang on the first `goto`.

### Migration safety
- All 36 up migrations have matching downs. Idempotency markers (`IF [NOT] EXISTS`) are present on the recent additions (000032–000036) but **not on the `ALTER TABLE ADD COLUMN` statements** in 000034 / 000035 — re-running mid-rollout will fail. Wrap in `DO $$ ... $$` or move to `ALTER TABLE IF NOT EXISTS … ADD COLUMN IF NOT EXISTS …`.
- `000035_experiment_runs_git_iteration.up.sql:5-7` — partial unique index `WHERE iteration IS NOT NULL` permits unlimited `iteration = NULL` rows; confirm that's intentional, otherwise add a `NOT NULL` once backfill is done.
- No integration test asserts that the `ON DELETE CASCADE` chain on `engineer_sessions → engineer_iterations → critic_reviews` actually wipes children. Worth one Postgres-backed test.

---

## 6. Punch list (recommended order)

1. **Add `X-Operator-Token` to CORS `AllowedHeaders`.** One-line fix; unblocks any non-same-origin deployment. *(security #1)*
2. **Authenticate the `/api/v1/ws` upgrade.** Reuse `auth_validator`; accept `X-Operator-Token` header or short-lived ticket. *(security #2)*
3. **Fix `local_python` context leak** — `defer cancel()` unconditionally and inherit parent ctx. *(backend #1)*
4. **Fix `completionContext` inversion in `jobs/manager.go`.** *(backend #2)*
5. **`writeJSON` must encode-then-write** to avoid the half-response failure mode. *(backend #5)*
6. **Stop nil-laundering in `NewHandler` taste assertions.** *(backend #6)*
7. **Replace every `fetchApi<T>` with `fetchApiParsed`** plus a zod schema. *(frontend #1)*
8. **Add idempotency markers to ALTER TABLE in 000034 / 000035.** *(migrations)*
9. **Write `_test.go` for `internal/ingest` and `internal/postgres`.** *(coverage)*
10. **Add a `/healthz` probe to the Playwright `beforeAll`.** *(e2e)*
11. **Add rate limiting to `POST /admin/tokens` and to the WS subscribe channel.** *(security #5–6)*
12. **Add a test for the admin-tokens UI** (issuance → reveal-once → revoke). *(frontend)*

---

## 7. Major feature proposal: **Operator Budget Guardrails**

### Why this, why now

AutoLab runs LLM analysis 24/7 from the discovery loop and dispatches GPU experiments to Modal. Cost telemetry already flows through `llm_runs` and `experiments.cost_cents`, and `/api/v1/admin/metrics` surfaces 1h/24h/7d token and cost rollups. **What's missing is enforcement.** A bad prompt template, a runaway proposal loop, or a council deciding to rerun the same expensive experiment can quietly burn through a month's budget overnight; the only signal today is a metrics dashboard nobody is watching at 3am.

A *Budget Guardrails* feature would convert the existing observability data into a control loop:

### Proposed scope (one slice, ~1–2 weeks)

1. **Budget model.** New table `budgets` (scope: `global | provider | workflow_kind`, window: `hour | day | month`, limit_cents, soft_threshold_pct, hard_threshold_pct, action: `warn | throttle | halt`).
2. **Enforcement hook.** A `costguard` package called from:
   - `internal/providers/analysis.go` before each LLM call (cheap pre-check against the running sum; admit/deny).
   - `internal/engineer/dispatch.go` before launching a compute run.
   - `internal/automation/` discovery loop (skip a tick if over hard limit).
3. **State.** Reuse the existing 15s control-plane cache pattern (`internal/cache.SingleValue`) so the per-call check is one cache hit, not a SQL query.
4. **Operator UI.** New `/admin/budgets` route with CRUD, current burn rate vs. limit, and a "what would have been blocked in the last 24h" preview.
5. **Live broker.** Publish on a new `budgets` topic so the dashboard shows the alert state without polling.
6. **Audit.** Every block / throttle decision lands in `audit_events` with the offending workflow + projected cost.

### What it leverages from what already exists

- `llm_runs` (token & cost tracking) — already populated.
- `ControlPlaneMetrics` in `internal/research/metrics.go` — already computes 1h/24h/7d rollups.
- `audit_events` — already records operator-attributed actions.
- `cache.SingleValue[T]` — already used for the 15s control-plane overview.
- `operator_tokens` context — the same `OperatorNameFromContext` plumbing attributes who set each budget.

### What's hard

- Race between "check budget" and "incur cost" — pre-check is best-effort; design has to assume one or two over-budget calls slip through and reconcile after the fact.
- Multi-provider attribution when a single workflow fans out across analysis and compute.

### Why it beats other candidates

- *Notifications/alerts* (Slack/PagerDuty) — useful but reactive; budget guardrails are pro-active and subsume the "we just burned $400 overnight" alert as a special case.
- *Reproducibility bundles* — high research value but doesn't address the night-and-weekend cost-blowup risk that's the more immediate operational concern.
- *Meta-analysis dashboard across experiments* — nice-to-have, but adds zero protection.

This is the highest-leverage feature given the current data the system already collects and the autonomous nature of the discovery loop.

---

*Generated 2026-05-22 from a 5-agent parallel audit (backend / frontend / tests+migrations / security / build health).*
