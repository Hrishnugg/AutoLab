# AutoLab Daily Audit — 2026-12-11

**Branch:** `claude/happy-franklin-t1zejn` · **HEAD:** `a1afd1e` (`Merge pull request #14 from Hrishnugg/codex/engineer-v2-slice4c-signal-lifecycle`)
**Method:** Four parallel read-only subagents covering backend Go (`internal/`, `cmd/`), frontend React (`web/`), security posture, and architecture/product opportunities. No code changed.
**Prior references:** `docs/archive/operator-qa-report-2026-04-16.md`, `operator-qa-report-2026-04-17.md`, `docs/operators/engineer-v2-runbook.md`.

---

## 1. Executive Summary

| Area | Status | Headline |
|---|---|---|
| Backend build / vet / test | PASS | `go build`, `go vet`, `go test ./...` all green. |
| Backend `-race` | **FAIL** | Real data race in `LocalPythonProvider`, same pattern latent in `sdkModalClient`. |
| Frontend build / lint / test | PASS | 0 lint errors, 22 `exhaustive-deps` warnings, 91/91 vitest. One dead primary-action UI (Approve/Reject/Request-Revision buttons on `/proposals/{id}`). |
| Security | MEDIUM risk | Admin routes fail-open when `OPERATOR_ADMIN_TOKEN` unset; LLM-sourced `template_name` and `command[0]` reach fs/exec without allow-lists. |
| Architecture | Healthy conceptually, fraying in implementation | `research.Store` god object (220 methods); `api.Handler` 25-field struct and 25-arg constructor; Engineer v1/v2 coexist with cross-calls. |
| Operator UX | One compounded pain | Stuck Engineer v2 sessions have no non-destructive recovery, and `internal_error` strings offer no backend-log pivot — compounds the fix path. |

**Overall posture:** The platform is advancing steadily on Engineer v2 and failure-diagnostics plumbing. The stack is clearly built for a trusted localhost operator; no critical defects, but two deployment footguns and one confirmed data race want attention before any shared-host rollout.

---

## 2. Build & Test Health

### Backend
- `go build ./...` — PASS.
- `go vet ./...` — PASS (no warnings).
- `go test ./... -count=1` — PASS, ~12 s wall.
- `go test -race ./internal/providers/...` — **FAIL**, reproducing a real race in `TestLocalPythonProvider{Successful,Failed,Cancel}Run`. See finding B1.

### Frontend
- `npm run build` — PASS (bundle 661 kB — one `> 500 kB` warning, code-split candidate).
- `npm run lint` — PASS, 0 errors, 22 `react-hooks/exhaustive-deps` warnings clustered on `?? []` fallbacks in memo deps and ref reads inside cleanup functions.
- `npx vitest run` — PASS, 27 files / 91 tests / ~15 s.

---

## 3. Findings

Severity legend:
- **H**: High — real bug confirmed, or deployment-shape security footgun.
- **M**: Medium — meaningful defect, pre-existing bug, or latent-at-scale.
- **L**: Low / nit — fragile pattern, polish, or informational.

### 3.1 Backend (B1–B10)

#### B1 — **H** — Data race in `LocalPythonProvider` run state
`internal/providers/local_python.go:157-204` (`GetRun`) vs `:299-325` (`waitForCompletion`).
`GetRun` reads `run.status`, `run.failureSummary`, `run.finishedAt`, `run.waitErr`, `run.cancelRequested`, `run.costCents`, `run.startedAt` **outside** `p.mu` while `waitForCompletion` mutates each under `p.mu`. Race detector confirms on three existing tests.
*Failure scenario:* an operator polling status while the subprocess finishes sees torn fields (e.g. `finishedAt != nil` with `status=="running"`) and persists incoherent experiment-run rows via `ApplyExperimentRunSync`.
*Fix:* take `p.mu` across the whole snapshot or expose a locked `snapshot()`.

#### B2 — **H (latent)** — Identical race pattern in `sdkModalClient`
`internal/providers/modal.go:317-352`, `:458-485`. Same bug shape as B1; current Modal tests don't exercise concurrent `GetRun`/`waitForCompletion` overlap, so `-race` stays green. Will bite the moment a concurrent test is added.

#### B3 — **M** — `engineer2.Dispatcher.Stop` can hang on a half-reserved placeholder
`internal/engineer2/dispatcher.go:194,310-318,326-343,134-154`. `reserveExperiment` installs a placeholder `{cancel: no-op, done: never-closed-chan}`. If `Stop(ctx)` runs during the window before `runSupervisedSession` overwrites the slot, Stop blocks on `<-item.done` until its own ctx expires.
*Fix:* close `done` in `releaseExperiment` on error paths, or discriminate on `session != nil`.

#### B4 — **M** — `Dispatcher.runSupervisedSession` discards caller context
`internal/engineer2/dispatcher.go:342` (`_ = ctx`). The supervised goroutine runs on a fresh context derived from `context.Background()`; HTTP cancel is ignored and there is no deadline ancestry for structured logging. Either take no ctx or chain Stop's base ctx.

#### B5 — **M** — Partial-failure cleanup gap in `engineer2.Session.Start`
`internal/engineer2/session.go:210-230`. If `SetEngineerSessionOpenCodeSessionID` fails, the DB row and workflow run exist, an OpenCode session is live, but nothing calls `Abort` / `TerminateEngineerSession`. Adjacent error paths already follow a deferred-cleanup pattern; add the same here.

#### B6 — **L** — `LocalPythonProvider.LaunchRun` leaks timeout context on happy path
`internal/providers/local_python.go:102-115`. `defer cancel()` is guarded on `err != nil`, but captured `err` is the stderr-open err, not `cmd.Start`'s shadowed `err`. Replace with unconditional `defer cancel()` (cheap and correct).

#### B7 — **L** — `DiscoveryLoop.runCycle` has no per-cycle timeout
`internal/automation/discovery.go:149-304`. Nine-stage sequential pipeline on the long-lived loop ctx. A hanging LLM stalls the ticker indefinitely. Wrap in `context.WithTimeout(ctx, d.interval)` or add per-stage deadlines.

#### B8 — **M (prod blocker, latent)** — WebSocket/CORS origin allowlists hard-coded to localhost
`internal/api/live.go:134-146`, `internal/httpserver/router.go:84-97`. Any deployment serving the operator UI from a non-localhost hostname will 403 on WS upgrades and fail CORS preflights. Make it env-driven (`ALLOWED_ORIGINS`), not buried in code.

#### B9 — **L** — In-memory jobs path uses `context.Background()`
`internal/jobs/manager.go:468-500`. `executeMemory` calls `run(context.Background())` — in-memory jobs can't be aborted on shutdown. Persisted path honors cancellation; behavior diverges silently per backing store.

#### B10 — **L (fragile)** — Error comparison via string substring
`internal/engineer/service.go:263,308,504` use `strings.Contains(err.Error(), "no active run found")`. Any copy-edit to the originating message at `:1551` silently changes HTTP status. Promote to a sentinel `ErrNoActiveRun` + `errors.Is`.

**Code-quality notes (backend):**
- `internal/api/live.go` emits two `http.Error(...)` plaintext bodies, bypassing the `{code,message,error,details?}` envelope CLAUDE.md mandates.
- `internal/live/broker.go:183-203` invokes `onDrop` while holding `b.mu` — deadlock risk if any drop handler touches broker state.
- Duplicated JSON-decode boilerplate in `handlers_experiments.go:339-398`, `handlers_memory.go`, etc.; `decodeJSONBody` helper (`handlers.go:172`) exists but is unused there.
- Engineer fallback classification driven by `strings.Contains` on provider error text (`service.go:1368-1399, 1624-1662`).

### 3.2 Frontend (F1–F10)

#### F1 — **H** — Approve / Reject / Request-Revision buttons are dead
`web/src/routes/proposals/index.tsx:365-374`. No `onClick`, no `type="button"`, no `disabled`. Clicking the primary action on the Proposal Review page does nothing — no network call, no toast.

#### F2 — **M** — `useLiveSubscription` re-registers every subscriber on every live event
`web/src/lib/live-updates.tsx:384-391, 422-435`. Context `value` memo depends on `lastUpdateAt` and `status`, so identity flips on every delivered update. `useLiveSubscription` lists `context` as an effect dep → every page unregisters/re-registers per event, bumps `subscriptionVersion`, re-sends the WS `subscribe` message, and resets the fallback-poll interval. Under bursty traffic the fallback poll can be starved.

#### F3 — **M** — Jobs "summary" refetches up to 4000 rows per live event
`web/src/routes/jobs/index.tsx:77-123, 184-188`. `fetchJobSummary` paginates up to 20 × 200 = 4000 workflow_runs to compute 4 counters, keyed `['jobs','summary']`. The live-subscription registers on prefix `['jobs']`; TanStack's prefix-match invalidation fires on every jobs/audit event → a full 20-page crawl per event. Thundering-herd risk during scout/engineer bursts.

#### F4 — **M** — Hero metric lies: shows "loaded so far", not total
- `web/src/routes/audit/index.tsx:76-78` — "{N} events recorded" reads a 25-per-page accumulator.
- `web/src/routes/experiments/index.tsx:85-88` — "{N} experiments tracked" reads a 50-per-page accumulator.
Operator reads either as cardinality; both jump as "Load more" is clicked.

#### F5 — **M** — Dashboard bypasses the validated-fetch contract
`web/src/routes/dashboard/index.tsx:54-67` uses raw `fetchApi<...>` for overview/experiments/reports despite the project invariant (commit `6aa4401`) and the existing `ControlPlaneOverviewSchema`. Server drift silently yields `undefined` and `NaN` instead of a `contract_violation` ApiError.

#### F6 — **L** — Experiments row: Enter-only keyboard, no role/aria
`web/src/routes/experiments/index.tsx:134-141`. `tabIndex={0}`, `onKeyDown` for `Enter` only (missing `Space`), no `role="button"`, no `aria-label`. Dashboard rows get all three — this is a regression from that pattern.

#### F7 — **L** — `as unknown` casts remain despite the explicit removal commit
`proposals/index.tsx:240`, `threads/index.tsx:186,190`, `manifests/$manifestId.tsx:61`. Either the underlying type is already `unknown` (making the cast misleading) or it's a deliberate escape hatch (a type-safety hole). Either way, worth tightening.

#### F8 — **L** — Artifact preview fetch skips `api-client`
`web/src/routes/artifacts/$artifactId.tsx:45-50` uses raw `fetch()`; no `X-Operator-Token`, no `ApiError`, no envelope parsing. 401/404/5xx all surface as "Failed to fetch artifact preview".

#### F9 — **L** — `latest_experiment` schema accepts both snake_case and PascalCase keys
`web/src/lib/schemas/threads.ts:32-46` dual-shape because the Go `Experiment` struct (`internal/research/store_experiments.go:16-31`) has **no JSON tags**, so default marshalling emits PascalCase and the snake_case branches at the top level are dead. `normalizeLatestExperiment` papers over it with `??` chains. Add JSON tags server-side (preferred) or drop the dead branches.

#### F10 — **L** — `EngineerSessionDetailPage` summary never polls
`web/src/routes/engineer-sessions/$sessionId.tsx:30-33` calls `useEngineerSessionDetail(sessionId)` without the `poll` arg. Iterations/reviews/tool-calls poll every 5 s while running; the summary row (cost, iteration count, status pill) only refreshes on cache invalidation and has no `useLiveSubscription`. Operator sees stale totals above moving drilldowns.

**Code-quality/UX notes (frontend):**
- Per-row `LiveDuration` spawns `setInterval(1000)` per running row (`jobs/index.tsx:66-75`) — one parent tick would suffice.
- Duplicated `asRecord`/`readString`/`readNumber` across 5+ routes — promote to `lib/`.
- Nav-bar a11y: no `aria-expanded`, label stuck on "Open navigation" when open, no Escape handler (`components/layout/nav-bar.tsx:103-109`).
- `useEngineerSessionsList` always polls at 5 s regardless of running sessions.

### 3.3 Security (S1–S11)

Executive risk: **MEDIUM**.

#### S1 — **HIGH** — Admin middleware silently disabled when `OPERATOR_ADMIN_TOKEN` empty
`internal/httpserver/router.go:194-197`. If the env var is unset, every `/admin/*` and `/experiments/{id}/{cancel,pause,rerun}` endpoint is fully unauthenticated — including `POST /admin/tokens`, which lets anyone mint a persistent per-operator token that survives the env var later being set. Fail-open is documented in a comment only; make it explicit (`AllowOpenAdminForTests bool`) and WARN-log the posture at startup.

#### S2 — **MEDIUM** — LLM-sourced `template_name` path-joined without allow-list
`internal/engineer/template.go:32`. `templateName` flows from Architect LLM output → proposal → `experiments.template_name` → `loadTemplateManifest`. A `..`-bearing name causes `materializeWorkspace` to load `manifest.json` from, and `copyDir` into, an arbitrary directory under the repo. Allow-list against `experiments/templates/` resolved once at startup.

#### S3 — **MEDIUM** — `local_python` provider runs arbitrary `command[0]`
`internal/providers/local_python.go:117`. argv-form so no *shell* injection, but any binary (including `/bin/sh`) is accepted. `resolveCommandBinary` only rewrites `python`/`python3`. Pair the allow-list for S2 with one for `command[0]`.

#### S4 — **MEDIUM** — No request-body size limits anywhere
No `MaxBytesReader` / `http.MaxBytes` across `internal/`. Combined with a 15-minute main handler timeout, trivial DoS — especially on S5.

#### S5 — **MEDIUM** — `POST /api/v1/client-errors` is unauthenticated and logs attacker-controlled text
`internal/api/handlers_admin.go:33-63`. `redactSecrets` is "deliberately broad, not exhaustive." Log flooding + log forging at zero cost. Either move the endpoint under `/admin/*` or enforce a modest rate limit.

#### S6 — **MEDIUM** — LLM prompt-injection surface is unhedged
`internal/scout/service.go:388-410` and peers across Architect, Reviewer, Council, Chronicler pass Title / Summary / FullTextSnippet / SourceEvidence / PDF content into prompts verbatim. No marker fences, no "treat as untrusted data" wrapper. Chains cleanly into S2 and S3 via adversarial `template_name` / `command` emission.

#### S7–S10 — **LOW** — Timing differences between DB-hit and env-only token lookups (`auth_validator.go:27-38`); WebSocket origin-gated but not token-gated (`live.go:21-45`); admin diagnostic endpoints deliberately unauthenticated (`/admin/live-stats`, `/admin/metrics`, `/client-errors`); `OPENCODE_SERVER_PASSWORD` has no default (`config.go:546`), sidecar accepts empty-password Basic if env unset.

#### S11 — **Informational** — Dependency hygiene
Go 1.25.5, chi v5.2.5, pgx v5.8.0, gorilla/websocket v1.5.3, x/net v0.39.0, grpc v1.72.0 — all current, no known-vulnerable pins. `golang.org/x/exp` is a July-2023 indirect snapshot — bump next `go mod tidy`. gorilla/websocket is in maintenance mode (upstream recommends `coder/websocket`) but 1.5.3 has no outstanding CVEs.

**Positive controls**: SHA-256 hash + `subtle.ConstantTimeCompare` on both token paths; parameterized SQL everywhere (`appendQueryFilter` interpolates only hardcoded column names); strict GitHub URL rebuilding before `git clone`; `filepath.EvalSymlinks`+`filepath.Rel` guards on local artifact reads; secret redaction before client-error logging; LLM `Authorization` headers set after request-payload capture; non-blocking broker publishes with per-subscriber drop counters; CORS `AllowOriginFunc` parses Origin and matches `Hostname()` (not substring).

### 3.4 Architecture & Tech Debt (A1–A5)

#### A1 — Status/kind check-constraint churn signals an unsettled schema
24 migrations touch `*_status_check` / `workflow_kind_check`. Hotspots: `workflow_runs.workflow_kind_check` rebuilt 4× (000015/000020/000022/000031), `proposals.status_check` rebuilt in 000017 with dependent indexes rebuilt 3×, `council_escalations` in 000013/000014/000017, `prompt_versions.role_check` in 000022/000031. Each rebuild locks the table. At production data scale this is outage-class. Migrate to lookup tables or `pg_enum` with online `ALTER TYPE ADD VALUE`.

#### A2 — `research.Store` is a god object (220 methods, 28 files, ~18.5k LOC)
Largest sub-files: `discovery_mesh.go` (2,105), `manifest_context.go` (1,314), `taste_build4.go` (1,207), `taste_calibration.go` (1,162), `strategic_council.go` (1,153), `thread_programs.go` (1,142), `operator_control.go` (1,144). Only `council`, `strategic`, `engineer` take narrow interface shims; `scout`, `architect`, `chronicler`, `critic`, `jobs.Manager`, `fulltext`, `api.Handler` depend on `*research.Store` directly. Handler tests inject `&research.Store{}` (`handlers_test.go:633`) which silently sidesteps real DB paths.

Natural cut lines already segregated as files: `DiscoveryStore`, `TasteStore`, `ManifestStore`, `EngineerStore`, `OperatorStore`. Low-risk first step: narrow per-service interfaces beside each consumer.

#### A3 — Engineer v1 / v2 coexist with cross-calls
`internal/engineer/service.go` (1,672 LOC, v1) and `internal/engineer2/*` (~2.3k LOC, v2) both active; v2 default-on but still calls v1's `LaunchReviewedWorkspace` via `engineerLaunchFullHandler` (`internal/app/app.go:827-854`). Workspace layouts differ (`.data/workspaces/<experiment-id>/<run-id>/` vs `$AUTOLAB_RESEARCH_ROOT/<thread_id>/<experiment_id>/`). Long-running coexistence is itself debt; at minimum, hoist shared bookkeeping (`ApplyExperimentRunSync`, `UpsertArtifact`, experiment-run lifecycle) into a `runbookkeeping` helper.

#### A4 — `api.Handler` 25-field struct + 25-arg constructor
`internal/api/handlers.go:40-99`. Adds friction to every feature; tests build `&research.Store{}` stubs for 20+ interfaces. Cheap mitigation: pass a `Dependencies` struct by pointer.

#### A5 — `internal/app/app.go` is 1,359 LOC of linear wiring
Option-chain builders across eight services for the same manifest refresher + context builder constitute an unnamed bespoke DI container. A single `Shared` struct passed to constructors would remove most of the method-chaining.

### 3.5 Observability & Scalability

1. **HIGH** — No correlation ID threaded through logs/DB/broker. `chi.middleware.RequestID` is installed but zero services call `slog.With("request_id", ...)` (one `slog.With` in the entire codebase, at `engineer2/session.go`). The `/jobs` Sync `internal_error` from the April 16 QA was caused by `modal sandbox "" not found` in the backend log — operators had no pivot to find it.
2. **MED-HIGH** — Control-plane overview is 27 `COUNT(*)` subselects in one QueryRow (`internal/research/operator_control.go:908-979`). 15 s TTL + broker-driven invalidation saves dev; under event storms the cache is effectively defeated.
3. **MED** — `/admin/metrics` window queries in `internal/research/metrics.go` lack composite indexes on `experiment_runs(created_at)` and `llm_runs(model_provider, created_at, status)`; this endpoint is called from the dashboard uncached.
4. **MED** — Runbook coverage is Engineer v2 only. No runbook for `blocked_configuration`, `provider_run_expired`, strategic `human_gate_required`, discovery-mesh stuck tasks, manifest-refresh failures — though `recommended_operator_action` is populated per row.
5. **LOW** — Live broker is in-process only; blocks horizontal backend scale-out.

### 3.6 Operator UX Top Friction

**Stuck Engineer v2 sessions have no non-destructive recovery path.** From `docs/operators/engineer-v2-runbook.md`: a `running` session with no new tool calls for 30 min triages into "cancel the experiment or disable v2 with `ENGINEER_SESSIONS_ENABLED=false`". A `blocked` Critic-review state only resolves by "revise or regenerate the proposal, re-dispatch into a fresh Engineer session" — discarding iteration, Critic feedback, and tool-call history every time. Compounded by the opaque `internal_error` surface noted above: operators cannot tell whether the session is wedged on a Critic block, a Modal GC, or an OpenCode hang without SSHing.

### 3.7 Test Coverage Gaps

- `internal/postgres` — **zero tests**.
- `internal/scout` — 1,079 LoC source / 72 LoC test (two unit tests).
- `internal/memory` — 235 / 20.
- `internal/chronicler` — 521 / 130.
- `internal/providers/modal.go` — no concurrent-access coverage (why `-race` catches `local_python` but not Modal — same bug shape).
- `internal/engineer2/dispatcher.go` — 677 / 134; `Stop()` lifecycle and in-flight placeholder uncovered (see B3).
- `internal/automation/discovery.go` — 305 / narrow slice; full-cycle error-propagation untested.

### 3.8 Positives

- **Failure-classification plumbing is consistent.** `engineer.classifyExperimentFailure`, `engineer2.engineerSessionFailureMetadata`, and `jobs.classifyWorkflowFailure` all emit the same `failure_class / failure_stage / retryable / recommended_operator_action` quad consumed uniformly by `/admin/metrics` and the operator UI. Row-level triage is tractable from the dashboard.
- **Error envelope + broker observability** without heavyweight telemetry infra: `{code,message,error,details?}` is honored by almost every handler; per-subscriber drop counters plus the overview-cache invalidator wire operator diagnostics cheaply. The 15-s TTL cache invalidating on specific topics is a nice touch.
- **Admin-token discipline:** SHA-256 hashing, raw secret returned exactly once, `subtle.ConstantTimeCompare` on both paths, partial index on active tokens, audit attribution threaded via request context.
- **Frontend validated-fetch boundary:** `fetchApiParsed` + zod on detail pages and engineer/critic/tool-call fetches; `LiveUpdatesProvider` handles destroy, handler nulling, jittered backoff, hidden-tab queue replay, and reconnect-time re-invalidation thoughtfully.

---

## 4. Feature Proposal — Correlation IDs + "Thread of Causation" Trace View

### Rationale

The single most-mentioned operator pain across the QA reports, the Engineer v2 runbook, and this audit is the absence of a cross-stage correlation ID. One operator HTTP mutation fans out into N workflow runs, which fan out into LLM calls, discovery tasks, engineer sessions, Critic reviews, tool calls, audit events, and experiment runs. Today, stitching these together means grepping slog JSON by timestamp. The scaffolding is almost there — chi's `RequestID`, `jobs.Manager`'s internal `workflowRunIDKey`, `llm_runs.workflow_run_id`, and `audit_events.target_id` — but nothing threads a single id end-to-end, and no API exposes the inverse index.

This is high-leverage because it targets the root cause rather than the symptoms: "clicking Sync surfaced `internal_error`" becomes "click Sync, click the trace chip, see: engineer_sync workflow (failed, `provider_run_expired`) + underlying compute-provider call + originating experiment + audit event noting who clicked what." It also unlocks a credible, no-commitment first step toward OpenTelemetry later.

### Design sketch

- **Migration:** add `correlation_id TEXT NULL` + `idx_*_correlation_id` to `workflow_runs`, `llm_runs`, `audit_events`, `experiment_runs`, `engineer_sessions`. All nullable; no backfill — forward-looking.
- **Context plumbing:** new `internal/correlation/` package with `WithID(ctx, id)`, `IDFromContext(ctx) string`, `SlogAttr(ctx) slog.Attr`. `internal/httpserver/router.go` reads `middleware.GetReqID(r.Context())` and seeds it; `jobs.Manager.executePersisted` pulls the id out of the workflow row and re-seeds the context before dispatching to the handler.
- **Store writes:** `CreateWorkflowRun`, LLM trace writes in `internal/providers/{openai,anthropic,gemini,deepseek,kimi}_analysis.go`, `CreateAuditEvent`, `CreateEngineerSession`, `CreateExperimentRun` all read correlation id from context and persist it. One-line change per site.
- **Slog:** an HTTP middleware wraps the per-request logger with `slog.With(correlation.SlogAttr(ctx))` so every log line below the boundary inherits `correlation_id=...`.
- **API:** `GET /api/v1/admin/trace/{correlation_id}` returns `{workflow_runs, llm_runs, audit_events, experiment_runs, engineer_sessions}` — five indexed queries, no joins, admin-token gated.
- **UI:** monospace correlation-id chip on `/jobs/{id}`, `/experiments/{id}`, `/llm`, `/audit`, `/engineer-sessions/{id}`; new `/trace/{id}` route lists all five entity types in one timeline sorted by `created_at`. Rows link to their existing detail pages.

### Risks & unknowns

- Pre-existing rows get NULL correlation ids. Acceptable — the value is forward-looking; historical debugging keeps using timestamp scans.
- Background jobs (discovery loop, strategic scheduler, taste schedulers) generate their own ids. UI must surface "trace started from background scheduler at HH:MM UTC" rather than a human actor.
- Chi's request id is request-scoped; async workflows re-seed the context from the persisted row. This is correlation, not distributed tracing — explicitly resist adding spans or sampling.
- Slog attribute name: pick `correlation_id` (not `trace_id`) to avoid collision if OTEL lands later.

### Rough effort

- Migration + context package + slog wiring: **1 day**.
- Store writes + provider trace writes: **1–2 days**.
- Admin endpoint + handler + query helpers: **1 day**.
- Frontend `/trace/{id}` route + chip/pill on 5 pages: **2–3 days**.
- Tests (middleware, 2–3 stores, integration against workflow runner): **2 days**.

**7–9 working days for one engineer.** Comfortably inside a 1–2 week sprint. No new infra, no external deps, no breaking changes to existing APIs.

---

## 5. Recommended Immediate Actions (Not a Commitment — Operator Decides)

High-value fixes that are narrow in scope:

1. **B1/B2 race** — lock the `GetRun` snapshot in `local_python` and `modal` providers. Low risk, high correctness value; passes `-race` for free.
2. **S1 fail-closed admin** — refuse to install `/admin/*` route group when no auth path is configured, or require an explicit `AllowOpenAdminForTests` option. One middleware edit; eliminates the deployment footgun.
3. **S2+S3 allow-lists** — resolve `template_name` against `experiments/templates/` at startup; allow-list `command[0]`. Closes the two LLM-driven exec/fs vectors together.
4. **F1 — wire up the Approve/Reject/Request-Revision buttons.** A primary action silently does nothing today.
5. **F3 — stop paging 4000 rows for 4 counters.** Add `/api/v1/jobs/summary` server-side, or scope live-subscription prefix match so `['jobs','summary']` is not invalidated on every job event.
6. **S4+S5** — `http.MaxBytesReader` wrapper + move `/api/v1/client-errors` under `/admin/*` (or add a modest rate limit).

---

## 6. Appendix — Key File References

Backend:
- `internal/providers/local_python.go`, `internal/providers/modal.go`
- `internal/engineer2/{dispatcher,session,supervisor}.go`, `internal/engineer/service.go`
- `internal/automation/discovery.go`
- `internal/api/{live.go,errors.go,handlers.go,handlers_admin.go,handlers_admin_tokens.go,auth_validator.go}`
- `internal/httpserver/router.go`, `internal/live/broker.go`, `internal/jobs/manager.go`
- `internal/research/{operator_control.go,metrics.go,operator_tokens.go}`
- `internal/engineer/template.go`, `internal/engineer/workspace.go`, `internal/workspace/hydrate.go`
- `migrations/000030_operator_tokens.up.sql`, `internal/config/config.go`, `go.mod`

Frontend:
- `web/src/routes/{proposals,jobs,audit,experiments,dashboard,artifacts,threads,manifests,engineer-sessions}/*`
- `web/src/lib/{live-updates.tsx,api-client.ts,format.ts}`
- `web/src/lib/schemas/{threads.ts,overview.ts}`
