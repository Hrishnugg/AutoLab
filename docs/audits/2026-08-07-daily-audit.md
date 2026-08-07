# AutoLab Daily Audit — 2026-08-07

- **Branch inspected**: `claude/happy-franklin-doyyst` (working tree clean, tip `a1afd1e`).
- **Method**: six parallel read-only subagent sweeps — backend architecture, frontend, security, tests/CI, engineer2/recent-work, and schema/migrations. Every citation below was verified by an agent against the actual source; nothing is inferred.
- **Scope**: `internal/` (245 Go files), `web/src/` (110 TS/TSX files), `migrations/` (38 up/down pairs), `.github/workflows/`, `scripts/`, `docker-compose.yml`, `docs/`.

## Verdict

The pipeline is coherent and the newer verticals (engineer2, providers, council/strategic) carry good test density. Three things need attention **this week**, in this order:

1. **Auth gate can silently fail open.** If `OPERATOR_ADMIN_TOKEN` is unset, the admin middleware isn't installed at all — every admin write, including token issuance, becomes unauthenticated. README/CLAUDE.md claim the opposite. Combined with `HTTP_ADDR=:8080` binding to all interfaces by default, one misconfigured deploy exposes the entire control plane.
2. **Operator UI has dead controls.** The proposal review page renders **Reject / Request Revision / Approve** buttons with no `onClick`; the admin-tokens page isn't linked from the nav; there's no in-UI cancel path for a running engineer session (the runbook tells operators to flip an env var or "cancel the experiment"). The pipeline is more automated than the UI advertises.
3. **CI runs ~65% of the Go tests it thinks it runs.** `.github/workflows/test.yml:48-51` invokes `go test ./...` with no env vars, so every test that calls `testdb.New(t)` skips silently — ~60 test functions across engineer2, workspace, critic, mcpserver, opencode, architect, api/handlers_engineer, and testdb/migrations. The `internal/integration/` suite (~1,850 LoC) also skips. Nothing is failing; nothing is running either.

---

## Severity Legend
- **P1 / Critical** — production risk, exploitable defect, or user-visible workflow blocker.
- **P2 / High** — meaningful correctness or maintainability issue that will bite soon.
- **P3 / Medium** — should fix; not urgent.
- **P4 / Low** — polish / stylistic.

---

## Findings — Prioritized

### P1 — Critical

| # | Area | Location | Summary |
|---|---|---|---|
| 1 | Security | `internal/httpserver/router.go:194-231` | Admin middleware is registered **only if** `OPERATOR_ADMIN_TOKEN != ""`. When unset, all `/api/v1/admin/*` writes, `POST /experiments/{id}/{cancel,pause,rerun}`, and — critically — `POST /api/v1/admin/tokens` accept unauthenticated calls. An attacker can mint themselves a persistent `op_...` token that survives any later env fix. README.md:27 and CLAUDE.md:74 assert "fails closed with 503"; the 503 path in `requireAdminToken` (router.go:38-42) is unreachable because the middleware is never installed. Fix: always install the middleware; let its existing 503 handle the unconfigured case. |
| 2 | Security | `internal/mcpserver/session_helpers.go:20-34`; `internal/engineer2/dispatcher.go:610` | MCP bearer format is `session:<sessionID>:<opaque>`. Only the session UUID is validated; the opaque tail is never persisted or compared. Session IDs leak through unauthenticated read APIs. Anyone reaching the server can forge `autolab_declare_ready_for_review`, `autolab_declare_blocked`, or `autolab_request_architect_revision`, triggering critic runs and eventual `launch_full`. The runbook at `docs/operators/engineer-v2-runbook.md:92` already flags this as a known limitation — hardening is overdue. |
| 3 | Security | `web/src/lib/api-client.ts:8, 79-85` | `VITE_OPERATOR_TOKEN` is inlined into the built JS bundle at build time. Anyone who can load the frontend (staging, hosted demo, colleague's machine) can extract the raw admin token from the bundle and use it against the backend outside the browser (bypassing CORS). |
| 4 | Frontend | `web/src/routes/proposals/index.tsx:365-374` | Three prominent action buttons — **Reject**, **Request Revision**, **Approve** — render with zero `onClick` handlers on the primary human-in-the-loop screen. Operator clicks Approve and nothing happens. |
| 5 | Frontend | `web/src/routes/artifacts/$artifactId.tsx:46-51` | Direct `fetch(...)` bypasses `requestApi`, skipping admin-token attach, `ApiError` normalization, and the `BASE_URL` prefix. Works today only because the request happens to be same-origin and unauthenticated. |

### P2 — High

| # | Area | Location | Summary |
|---|---|---|---|
| 6 | Frontend | Every list route (dashboard, council, manifests, artifacts, entities, experiments/list, threads/list, discovery, taste, taste/deep-dive, research, memory, llm, and nested lookups in proposals/experiments detail) | `fetchApiParsed` is used only on detail pages and engineer-session hooks. Every list page still calls `fetchApi<T>()` — the `<T>` is a compile-time claim only, no zod validation happens. Schemas already exist for most of these; conversion is mechanical. |
| 7 | Security | `internal/api/operator_control.go:198-239` | `GET /api/v1/artifacts/{id}/content` echoes DB-controlled `Content-Type` with no `X-Content-Type-Options: nosniff` and no `Content-Disposition: attachment`. An artifact stored as `text/html` becomes stored-XSS the moment the operator opens it — same origin as the admin UI, can exfiltrate the bundle-embedded token. |
| 8 | Security | `internal/config/config.go:557`; `internal/app/app.go:670-679` | Default `HTTP_ADDR=":8080"` binds to 0.0.0.0. Combined with #1, a fresh misconfigured deploy exposes the whole control plane to the network. Recommend defaulting to `127.0.0.1:8080` and requiring explicit opt-in. |
| 9 | Security | `internal/api/handlers.go:172-187` and every inline `json.NewDecoder(r.Body).Decode` site | No `http.MaxBytesReader` anywhere. A single crafted request can allocate several hundred MB before decode fails. Cheap DoS. |
| 10 | Frontend | `web/src/routes/manifests/index.tsx:405-408` | `buildGlobalHeadline` branches are inverted — when `manifest.summary` is present it returns the placeholder; when empty it returns `trimManifestSummary('')`. Effectively always returns boilerplate or empty. |
| 11 | Backend arch | `internal/api/handlers.go:74-140` | `NewHandler` takes 25 positional arguments; tests call it with 25 `nil`s. Any reorder silently breaks tests. The `any(tasteBacktester).(taste.Comparator)` runtime cast at line 101-108 is a symptom of the same problem. Adopt a `HandlerDependencies` struct. |
| 12 | Backend arch | `internal/api/handlers_proposals.go:28-51`, `handlers_threads.go:79-108`, `handlers_experiments.go:20-53,129-155`, `handlers_research.go:93-157`, `handlers.go:247-277` | Raw SQL in HTTP handlers bypasses the `research.Store` abstraction — blocks unit testing, duplicates column knowledge. Every other endpoint routes through the store. |
| 13 | Backend arch | `internal/engineer/service.go:502-506` and `internal/api/handlers_experiments.go:263,308`, `operator_control.go:490` | Multiple call sites do `strings.Contains(err.Error(), "no active run found")` to route HTTP status codes. A refactor to that error message silently breaks the API. Define `engineer.ErrNoActiveRun` / `engineer.ErrActiveRunExists` sentinels. |
| 14 | Backend arch | `internal/providers/analysis.go:323-333` | `AnalysisProvider` is an 8-method fat interface. DeepSeek/Kimi stub `ReviewCritique` with "not yet implemented" — panic-in-waiting. Every test provider (see `internal/critic/service_test.go:14-52`) implements 8 no-op methods. Split into role interfaces (`ScoutAnalyzer`, `ProposalDrafter`, `ProposalReviewer`, …). |
| 15 | Tests / CI | `.github/workflows/test.yml:48-51` | `go test ./...` runs with no env vars. Every test that calls `testdb.New(t)` skips silently — 18 test files, ~60 test functions across `research/`, `api/handlers_engineer_test.go`, `workspace/`, `critic/`, `engineer2/{dispatcher,supervisor,session,e2e}`, `mcpserver/tools_{signals,readonly}`, `opencode/ingest`, `architect/success_criteria`, `testdb/migrations`. The `internal/integration/` suite (~1,850 LoC) also skips. Add a second CI job with a Postgres service (the e2e workflow already provisions one). |
| 16 | Schema / migrations | `migrations/000004`, `000012`, `000015`, `000017`, `000018`, `000025`, `000026`, `000028` down.sql | Multiple `down.sql` files narrow a CHECK-constraint enum without first deleting rows carrying the removed values. Any operator running `migrate down` on a populated database hits CHECK-violation failures. `000038.down.sql` shows the correct pattern (delete first, then narrow) — that pattern needs backporting. |
| 17 | Schema / migrations | `internal/research/operator_control.go:908-979` (control-plane overview) | Multiple hot subqueries have no covering index. Missing high-leverage indexes: `audit_events(created_at DESC)`, `council_escalations(status, updated_at DESC)`, `discovery_tasks(status, created_at DESC)`, `experiment_runs(status, updated_at DESC)` and a partial on `retryable=TRUE`, `manifests(status, scope)`, `workflow_runs(status, created_at DESC)`, `workflow_runs(target_kind, target_id, created_at DESC)`. |
| 18 | Schema / migrations | `migrations/000001:329` | pgvector index is created as `USING ivfflat (embedding vector_cosine_ops)` with default `lists=100` on a table that was empty at build time — centers are meaningless, recall will be poor. Migrate to HNSW (`USING hnsw (…) WITH (m=16, ef_construction=64)`) or set `lists = sqrt(row_count)` and `ANALYZE` after backfill. |
| 19 | Schema / FK | `experiments(proposal_id)` was dropped in 000026 with no replacement; `memory_chunks(source_document_id)`, `proposals(thread_id)`, `llm_runs(workflow_run_id)`, `llm_runs(prompt_version_id)`, and every taste-subsystem `version_id` FK is unindexed. Postgres does not auto-index FKs — joins seq-scan. |
| 20 | engineer2 | `internal/engineer2/session.go:634-642` | `ObserveTurn(tokensIn, tokensOut)` signature accepts token counts but the body only updates `TotalCostCents` and `TotalTurns`. `engineer_sessions.total_tokens_in/out` never advance. Session-level token budgeting from live opencode data cannot fire via this hook. |
| 21 | engineer2 | `internal/engineer2/dispatcher.go:326-343` | `runSupervisedSession` ends with `_ = ctx`, discarding the dispatch caller's context. Only `Dispatcher.Stop` will unblock a stuck session. If `Dispatch()` is ever called with a short-lived context, cancellation won't reach the goroutine. Make the discard explicit and documented, or wire a manager-scoped root context. |
| 22 | engineer2 | `internal/engineer2/supervisor.go:254-259` | Iteration budget check runs **only** on `session.idle` events. If OpenCode never emits idle (crash, streaming stall), the 15 s disk ticker is the only wall-clock/turns backstop. |
| 23 | engineer2 | `internal/app/app.go:777-779` vs `docs/operators/engineer-v2-runbook.md:72` | Production wires `EnsureVenv: false` but the runbook workspace layout still lists `.venv/`. Either flip the flag on or document that `.venv/` only appears if the engineer creates one. |
| 24 | Backend | `internal/app/app.go:1315,1330,1338` | `App.shutdown(context.Background())` runs unbounded. `Run` builds `shutdownCtx` with `cfg.ShutdownTimeout` but only uses it for `server.Shutdown`. A wedged `engineerRuntime.Stop` can hang shutdown indefinitely. |

### P3 — Medium

| # | Area | Location | Summary |
|---|---|---|---|
| 25 | Backend | 10 sites: `engineer/service.go:1665`, `taste/build4.go:1063`, `api/operator_control.go:557`, `strategic/service.go:1612`, `discoverymesh/service.go:1154`, five `discoverysources/**/client.go`, `engineer2/dispatcher.go:647` | `firstNonEmpty` is defined identically ten times. Plus `coalesceString` twice. Introduce `internal/strutil`. |
| 26 | Backend | ~10 sites across `api/handlers_*.go` | The `if async && h.jobs != nil { SubmitPersisted / fallback to Submit }` block is duplicated in council/scout/strategic/taste (×5)/proposals (×3)/discovery/operator_control. Factor `h.dispatchAsync(w, r, kind, payload, syncFn) bool`. |
| 27 | Backend | `internal/api/live.go:31-34` | WebSocket upgrade errors are silently dropped — no log, no metric. If Origin checks or headers regress you'd never know. |
| 28 | Frontend | `web/src/lib/query-keys.ts` | Only defines keys for jobs, engineer-sessions, critic-reviews, engineer-tool-calls. Every other query builds keys as literal arrays; council invalidates via string prefixes no other file uses. One typo silently breaks refresh. Expand to a factory per resource. |
| 29 | Frontend | Widespread | `type="button"` missing on many buttons (`empty-state.tsx:12`, `cursor-pagination.tsx:26`, `filter-bar.tsx:14`, `memory/index.tsx:72,143`, etc.). Add ESLint `react/button-has-type`. |
| 30 | Frontend | `entities/index.tsx:213-220,287-294,351-356`, `experiments/index.tsx:133-141` | `<tr onClick>` rows handle Enter only (some handle neither key + no `role="button"`). Consolidate on the correct pattern used in `jobs/index.tsx` and extract `<ClickableRow>`. |
| 31 | Frontend | `web/src/routes/admin-tokens/index.tsx` — `web/src/components/layout/nav-bar.tsx:21-52` | The `/admin/tokens` route is real but not linked. Operators must type the URL. |
| 32 | Frontend | `web/src/components/error-boundary.tsx:57` | `queryClient.invalidateQueries()` with no filter refetches every mounted query on any error-boundary reset. On a fifteen-query page this is a thundering herd. |
| 33 | Frontend | 6 files: `SectionLabel`, `MetaPair`, `StatusPill`, `MetricCard`, `FilterChip`, `InlinePillGroup` re-defined identically inline in most routes | `filter-bar.tsx` already exports helpers only two routes use. Extract to `components/ui/` and delete the inline copies. |
| 34 | Frontend | main.tsx:16 + no per-query `staleTime` on most queries | Global default is 30 s. Routes with heavy aggregates (council, manifests, taste) refetch on every window-focus + every 30 s + WebSocket-driven invalidation → tab switching triggers stampede. |
| 35 | Security | `internal/httpserver/router.go:83-97` | `AllowOriginFunc` accepts any port on localhost/127.0.0.1/::1. Any locally-served page that discovers the token can then ride `AllowCredentials: true`. Narrow to the actual frontend port. |
| 36 | Security | `internal/api/handlers_admin.go:157-181` | `GET /api/v1/admin/{live-stats,metrics}` are outside the admin group and unauthenticated. Queue depth, LLM cost windows, per-provider latency all leak. |
| 37 | Security | `internal/storage/local.go:20-44` | `LocalStore.Save` doesn't enforce root containment on `relativePath`. All present callers use server-generated paths, but the read side (`resolveURI`, lines 68-110) does check — the asymmetry is a landmine for a future contributor. |
| 38 | Security | `docker-compose.yml:6-12` | Postgres binds 0.0.0.0:5432 with `lab:lab`; Adminer sits on 8082. Fine for dev, dangerous if the file gets copied. |
| 39 | Backend | `internal/providers/local_python.go:102-115` | `runCtx, cancel = context.WithTimeout(context.Background(), spec.Timeout)`; the defer only calls `cancel()` on the error path, and an inert `_ = cancel` follows. The goroutine that owns the run never calls it either. |
| 40 | Backend | `internal/api/handlers.go:195-202`; `internal/api/errors.go:49-54` | `writeJSON`/`writeError` `WriteHeader` before encoding. If `json.Encode` fails mid-stream, `http.Error` can't set a new status; client sees original status with truncated body + "superfluous WriteHeader" log. Marshal to buffer first. |
| 41 | Backend | `internal/scout/service.go:180-202` and `internal/discoverysources/service.go:287-303` | Unbounded goroutines — one per candidate/task, no semaphore. Up to 100 concurrent LLM calls in practice. Bounded via `semaphore.Weighted` would keep rate-limits and DB pool predictable. |
| 42 | Backend | `internal/jobs/manager.go:479` | `executeMemory` uses `run(context.Background())`. In-memory job submissions don't observe app shutdown; goroutines leak past `Run`. |
| 43 | Schema | `taste_scores.*_score`, `scout_findings.*_score`, `taste_backtest_examples.outcome_score`, `taste_convergence_events.signal_strength` | All `NUMERIC(5,2)` or `NUMERIC(6,3)` with no CHECK bounds. Only `critic_reviews.confidence` is bounded. The schema mixes 0..1 and 0..100 scales without a written invariant. |
| 44 | Schema | `scripts/seed.sql` | `TRUNCATE … RESTART IDENTITY CASCADE` — `RESTART IDENTITY` is a no-op (all PKs are UUID); `CASCADE` silently wipes any future FK-in table. No prod guard. Truncate list omits ~20 tables (`taste_*`, `provider_configs`, `budget_policies`, `portfolio_policies`, `operator_tokens`, `memory_chunks`, `source_documents`, `thread_items`, engineer_sessions/iterations/tool_calls, `critic_reviews`). |
| 45 | Backend | `internal/app/app.go:60-69, 686-687` | `App.critic` and `App.engineerSignals` fields are dead — constructed, stored, never read. Remove. |

### P4 — Low / stylistic

- `firstNonEmpty` etc. as above — same class of finding.
- `strings.Title` (deprecated since Go 1.18) at 6 sites (`scout/service.go:941`, `manifests/service.go:358,400,521,524`, `discoverysources/releasefeeds/client.go:703`, `providers/mock_analysis.go:670`).
- 25-arg constructor + 3 chained `With*` builders in `handlers.go:143-155` — see #11.
- `internal/config/config.go` has a 170-field flat `Config` struct with a hand-rolled 540-line `Load()`. Sub-grouping (`Config.Providers.OpenAI`, …) would help.
- `internal/providers` is ~7,700 LOC in one package. Split per-provider into subpackages leaves a small root package holding just the interface + registry.

---

## Positive Controls (things done well)

Worth naming so we don't erode them:

- Token storage: sha256-hex only, 96-bit `crypto/rand` entropy, raw returned once at issuance and never logged; per-operator provenance threaded onto request context so audit rows attribute writes to a real human (`operator_tokens.go:41-65`).
- Constant-time compares at both auth paths (`auth_validator.go:36`, `operator_tokens.go:160`).
- Every raw `fmt.Sprintf` in a SQL builder composes `$N` placeholder indices, never string values — verified across `store_reports.go`, `store_discovery.go`, `manifest_context.go`, `operator_control.go`. `appendQueryFilter` (`handlers.go:237-245`) follows the same pattern.
- WebSocket handshake: origin-checked at both the Upgrader and pre-upgrade guard, 64 KB read cap, deadlines + heartbeat pings, subscribers with no explicit topic get nothing.
- `redactSecrets` (`handlers_admin.go:70-93`) strips `Authorization: Bearer`, `api_key=`, `password="..."`, and the dev-token prefix before logging client-error telemetry.
- 15 s TTL cache on the control-plane overview *plus* broker-driven invalidation — dashboard reflects transitions in seconds, not TTL expiry (`internal/cache/`, wired in `handlers_admin.go:113`).
- Live-updates provider: hidden-tab buffering + flush-on-visibility, ID-stable subscriptions via `useRef` initial, exponential backoff with jitter, polling fallback when socket status is not `live`, all timers cleaned on unmount (`web/src/lib/live-updates.tsx:285-449`).
- Route-level search-param zod validation drops unknown/empty values at the URL boundary (`web/src/lib/schemas/search.ts:79-120`).
- Grep across `internal/engineer2/`, `critic/`, `opencode/`, `mcpserver/`, `workspace/`, `discoverymesh/`, `discoverysources/` finds **zero** `TODO/FIXME/XXX/HACK` markers — the newer verticals are unusually clean.
- Migration 000038 shows the correct pattern for down-migration destructive cleanup (delete rows carrying to-be-removed enum values *before* narrowing the CHECK). Backport that pattern to #16.

---

## Recommended Actions (this week)

1. **Fix P1-#1 today.** Always install `requireAdminToken`; delete the `if adminToken != ""` guard. One-line change plus updating the existing test at `router_test.go:27-48`. This eliminates the "silent open" mode and makes the README/CLAUDE.md claim true.
2. **Fix P1-#4 today.** Wire the three proposal-review buttons to the existing admin endpoints, mirroring the `experiments/$experimentId.tsx:195-209` pattern.
3. **Add a DB-backed CI job.** Copy the Postgres service block from `.github/workflows/e2e.yml` into `test.yml`, `apply` migrations, run `AUTOLAB_RUN_DB_INTEGRATION=1 go test ./...`. Unlocks ~60 currently-skipped tests. Estimated ~15 minutes of workflow YAML.
4. **Persist and compare the MCP bearer opaque tail** (P1-#2). SHA256 into `engineer_sessions`, `subtle.ConstantTimeCompare` in `currentEngineerSessionContext`. Half a day.
5. **Backport the 000038 pattern to #16's eight offenders.** Down-migrations become safe on populated databases.

---

## Feature Proposal — Operator Steering & Human-in-the-Loop Session Control

Across today's findings, one theme kept surfacing under different disguises:

- Proposal actions **look** live but do nothing (#4).
- The engineer2 runbook openly says mid-session feedback injection is unsupported — `Session.Resume` only accepts programmatic critic feedback (`session.go:372-393`).
- There's no in-UI cancel path for a running engineer session — operators are instructed to flip `ENGINEER_SESSIONS_ENABLED=false` or "cancel the experiment" (`docs/operators/engineer-v2-runbook.md:121,133-137`), even though `Session.Kill` exists.
- The admin-tokens page isn't linked from the nav (#31).
- Post-run `launch_full` verdicts are silently normalized to `conclusive_post_run_launch_full`, with no operator affordance to see or override the normalization (`post_run_supervisor.go:194-201`).

Read together, the pipeline is significantly more automated than the operator UI advertises. The gap is not a shortage of backend capability — it's a shortage of write surfaces. **Operator Steering** would fill that gap end-to-end.

### Scope (v1)

1. **Operator control panel per running engineer session.** From `/engineer-sessions/$sessionId`, add:
   - **Inject feedback** — a text box that posts to a new `POST /api/v1/engineer-sessions/{id}/feedback` endpoint. Backend routes it into the session via a new `SignalBus` topic (`operator_feedback`) that the supervisor already knows how to multiplex.
   - **Pause / Resume** — surfaces the existing `Session.Kill` (rename to `Suspend` for graceful) and adds a `Session.Resume(operatorContext)` that flushes queued feedback.
   - **Force critic verdict** — three buttons (Approve to launch full, Request revision, Block) that write directly into `critic_reviews` with `source="operator_override"` and route through the same verdict switch at `supervisor.go:373`. This also gives operators a way to unwedge a critic that got stuck rubber-stamping (the `CRITIC_REVISE_RATE_ALERT` signal is measurement-only today).
2. **Approve / Reject / Request Revision** on the proposals page — wire the currently-dead buttons to the existing `POST /admin/proposals/{id}/{approve,reject,request-revision}` endpoints and refactor the pattern for reuse via a `<QueueActionRow>` component.
3. **Nav-level "Admin" group** — surface `/admin/tokens` and (new) `/admin/settings` (read-only view of the runtime env / config surface as JSON, matching the "operator can inspect provider knobs without shelling in" goal).
4. **Audit-first**: every operator action writes an `audit_events` row with `event_type="operator_steering.*"`, `actor=operator_name` (already threaded through `WithOperatorName`), and a JSON `context` field capturing the before/after snapshot. Reuses the existing audit stream — no new infra.

### Why this is worth doing now

- Multiple observed defects (dead buttons, missing cancel, undocumented normalization, misconfig-friendly auth) all point at the same missing muscle: the operator surface writes less than it reads.
- The backend is 90% there — `SignalBus`, `Session.Kill`, `critic_reviews`, `audit_events`, and per-operator token attribution already exist. This is mostly wiring, not new subsystems.
- It removes the "cancel by editing an env var" instruction from the runbook — that class of guidance is where confidence in the pipeline erodes.
- Combined with the auth-hardening fixes above, it moves the app from "operator dashboard" to "operator control plane" in a coherent way.

### Estimate

- Backend: ~3 person-days (new endpoint, SignalBus topic, verdict-override plumbing, audit rows).
- Frontend: ~2 person-days (three write surfaces + nav-group + zod schemas + mutation tests).
- Docs: ~0.5 day (update `engineer-v2-runbook.md`, add an operator-steering page).

### Alternative feature (rejected, but noted)

An "operator SSO / session-cookie auth" feature would resolve P1-#3 (token-in-bundle) elegantly and pair well with #1's fix. It's the right long-term direction, but it's a larger project and doesn't directly address the "app under-advertises what the pipeline can do" theme that this week's findings crystallized. Recommend queuing it after Operator Steering v1 lands.

---

## Appendix — Metrics

- Go source files: 245 under `internal/` (largest package: `internal/providers` ~7,700 LOC; largest single file: `internal/engineer/service.go` at 1,672 LOC; `internal/app/app.go` at 1,359 LOC).
- Frontend files: 110 TS/TSX under `web/src/`; 27 vitest files (~91 `it()`); 1 Playwright spec (7 tests).
- Migrations: 38 sequential (000001 → 000038).
- CI: 2 workflows (`test.yml`, `e2e.yml`), Playwright `retries: 2` in CI (suggests accepted flakiness — recent hardening churn on 2026-06-08).
- Zero deleted `*_test.go` files across the entire history (nothing suspicious removed).
- Zero `TODO/FIXME/XXX/HACK` markers in engineer2/critic/opencode/mcpserver/workspace/discoverymesh/discoverysources.

_Report generated by scheduled daily audit routine. Six parallel read-only subagents; every citation was verified against the actual source._
