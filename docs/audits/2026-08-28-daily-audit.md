# AutoLab Daily Audit — 2026-08-28

- **Branch reviewed:** `claude/happy-franklin-fxb865` (parity with `main` at `a1afd1e`)
- **Scope:** full repository — Go backend (`internal/` 35 packages, 245 files), React frontend (`web/` 110 ts/tsx), CI/build/tests/docs, DB schema (38 migrations), HTTP + WS API surface
- **Method:** 4 parallel explore subagents (Go backend, React frontend, CI/build/docs, DB/API). Findings verified by file:line citation. No files were modified by the audit itself.

---

## Executive summary

The pipeline is largely healthy — engineer2 has landed, the operator screens are wired, live updates cover 17 topics — but this pass surfaced **two Critical security issues that can be exploited without an insider** and **a third Critical UX regression** that silently breaks the review workflow.

| # | Severity | Area | One-line |
|---|----------|------|----------|
| 1 | **Critical** | Backend / auth | `mcpserver.SignalBus.Publish` sends to a channel after releasing the read-lock — a concurrent `Release` closes it and panics the process (`internal/mcpserver/signal_bus.go:100-112`). |
| 2 | **Critical** | Backend / auth | MCP session bearer token's opaque suffix is never validated — knowing a session UUID is enough to call every engineer MCP tool as that session (`internal/mcpserver/session.go:38-48`, `internal/mcpserver/session_helpers.go:19-34`). |
| 3 | **Critical** | Backend / auth | Admin routes fail **open** when `OPERATOR_ADMIN_TOKEN` is unset — the DB-backed `operator_tokens` gate is only consulted from inside the middleware, so a forgotten env var exposes every admin write with no authentication (`internal/httpserver/router.go:194-197`, `internal/api/auth_validator.go`). CLAUDE.md and README both misdocument the behavior. |
| 4 | **Critical** | Frontend / UX | Proposal review action buttons render but have no `onClick` — reviewers cannot Approve, Reject, or Request Revision from the UI (`web/src/routes/proposals/index.tsx:365-375`). |
| 5 | **Critical** | Frontend / perf | `useLiveSubscription` memoization is defeated by fresh array literals in every caller; the WebSocket re-subscribes on every render across the app (`web/src/lib/live-updates.tsx:405-435`). |
| 6 | **Critical** | Frontend / perf | Jobs and Artifacts list pages fetch 4 000 / 2 000 records client-side on mount and on every live event (`web/src/routes/jobs/index.tsx:103-123`, `web/src/routes/artifacts/index.tsx:28-46`). |
| 7 | **Critical** | Backend / auth | Live WebSocket has **no** authentication (only Origin check). Any local process can stream operator audit and admin events (`internal/api/live.go:21-54`). |
| 8 | **Critical** | Tests | `make smoke-live-planning` is broken end-to-end: it never sends `X-Operator-Token` and every admin call 401s on step 1 (`scripts/live_planning_smoke.py:35-91`). |
| 9 | **Critical** | Docs | `CLAUDE.md` lists migration head as 000029 (actual: 000038), omits `engineer2/`, `critic/`, `mcpserver/`, `opencode/`, `workspace/` from Key Directories, and undercounts `.env` vars. Same file misdocuments admin-token fail-behavior. |
|10 | **Critical** | CI | No security scanning of any kind in CI — no `govulncheck`, `gosec`, `npm audit`, Dependabot, or CodeQL, even though the repo handles live tokens for OpenAI/Anthropic/Gemini/DeepSeek/Kimi/Modal/GitHub/HuggingFace and mints its own operator tokens. |

The rest of the report enumerates 60+ additional Major/Minor/Nit findings by area, then closes with a **prioritized action list** and a **feature proposal** for the operator to consider.

---

## 1. Go backend (`internal/`, `cmd/lab/`, `workers/`)

### Critical
- **BE-C1. Race → panic on closed channel in SignalBus.** `internal/mcpserver/signal_bus.go:100-112`. `Publish` snapshots the channel under RLock and releases before sending. A concurrent `Release(sessionID)` closes the chan; the send panics. Fix: send inside the RLock, or gate on an atomic "closed" flag stored beside the channel.
- **BE-C2. MCP bearer suffix is not validated.** `internal/mcpserver/session.go:38-48`, `internal/engineer2/dispatcher.go:610-616`. Token format is `session:<uuid>:<hex>` but only the UUID is parsed and trusted. Persist a hash of the suffix at dispatch time and constant-time compare.

### Major
- **BE-M1. Context leak in `runSupervisedSession`.** `internal/engineer2/dispatcher.go:326-343`. `cancel` is stored but `releaseExperiment` only deletes the map entry; `_ = ctx` on line 342 discards the caller's context so shutdown does not propagate.
- **BE-M2. `opencode.ingest.handleSessionIdle` re-persists LLM runs on partial failure.** `internal/opencode/ingest.go:169-196`. Snapshots are deleted only after the whole batch succeeds, so any error mid-flush re-flushes already-persisted rows → duplicate `llm_runs` and doubled cost rollups.
- **BE-M3. `local_python.LaunchRun` stale-`err` deferred cancel + shadowed variables.** `internal/providers/local_python.go:102-115`. The deferred `if err != nil { cancel() }` closes over an `err` that is never re-assigned (subsequent `:=` shadow it). The WithTimeout ctx leaks on both success and failure.
- **BE-M4. HTTP server has almost no timeouts and no body-size limits.** `internal/app/app.go:670-679` sets only `ReadHeaderTimeout`. No `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, `MaxHeaderBytes`, and no `http.MaxBytesReader` wraps `r.Body` anywhere. Public `POST /api/v1/client-errors` is a trivial DoS surface.
- **BE-M5. `requireAdminToken` panics if handler is nil while envToken is set.** `internal/httpserver/router.go:35-56`. Guard only trips when both are missing.
- **BE-M6. CORS `AllowOriginFunc` ignores scheme.** `internal/httpserver/router.go:83-97`. Any scheme (e.g. `chrome-extension://`) on localhost passes.
- **BE-M7. `ValidateOperatorToken` swallows non-`ErrNoRows` DB errors.** `internal/research/operator_tokens.go:143-166`. A Postgres outage looks identical to "token not found" — no log, no metric. Also the `subtle.ConstantTimeCompare(hash,hash)` at line 160 is a no-op; the row was fetched by hash equality.

### Minor
- **BE-N1. `Broker.Publish` serializes every subscriber under a write-lock.** `internal/live/broker.go:183-203`. Snapshot under RLock and fan out after release; use `atomic.AddUint64` for counters.
- **BE-N2. `jobs.executeMemory` uses fresh `context.Background`.** `internal/jobs/manager.go:479`. Fire-and-forget can outlive `Manager.Run` shutdown.
- **BE-N3. `classifyWorkflowFailure` substring-matches "cancelled".** `internal/jobs/manager.go:412-416`. Use `errors.Is(err, context.Canceled)` first.
- **BE-N4. `DiscoveryLoop.lastWebSync` is unsynchronized and cycle short-circuits.** `internal/automation/discovery.go:47,149-303`. Ticker + `RunCycle` race the field, and any early-stage error skips downstream stages.
- **BE-N5. Missing `recover()` around most goroutines.** Only `jobs.executePersisted` recovers. Panics in `engineer2/supervisor.go:129,144`, `dispatcher.go:335`, `scout/service.go:183`, `discoverysources/service.go:287`, `api/live.go:59`, `handlers_admin.go:118`, `app/app.go:1294,1300` crash the process.
- **BE-N6. `HydratingWorkspaceManager.excludeVenvFromGit` duplicates first-line write.** `internal/engineer2/dispatcher.go:531-548`. Idempotence check misses a `.venv/\n`-only file.
- **BE-N7. `writeJSON` may `WriteHeader` twice.** `internal/api/handlers.go:195-202`. Client receives a header for the intended status and log spam for the encode failure.
- **BE-N8. `DiscoveryLoop.RunCycle` returns/continues inconsistently by stage.** `automation/discovery.go`. Arxiv failure returns; sourceSyncer failure logs and continues — no principle in the split.
- **BE-N9. `Session.Kill` uses caller ctx for terminal DB writes.** `internal/engineer2/session.go:395-478`. If ctx is cancelled half the shutdown writes drop. Standardize on `context.WithTimeout(context.Background(),15s)` inside `Kill`.
- **BE-N10. Widespread `err == pgx.ErrNoRows`.** `internal/research/{strategic_council,workflow_runs,engineer_contracts,operator_control,discovery_mesh}.go` — 15+ sites. Also duplicated as `internal/api/errors.go` inconsistency (see API-M5).
- **BE-N11. `redactSecrets` regex set misses vendor token shapes.** `internal/api/handlers_admin.go:70-93`. No `sk-`, `sk-ant-`, `ghp_/gho_/ghs_/ghu_`, `AKIA…` patterns.
- **BE-N12. `overviewCache` invalidator has no health/metric.** `internal/api/handlers_admin.go:113-137`. A panic there silently freezes the cache indefinitely.

---

## 2. React frontend (`web/src/`)

### Critical
- **FE-C1. Proposal action buttons dead.** `web/src/routes/proposals/index.tsx:365-375`. Buttons have no `onClick` / `type="button"`.
- **FE-C2. Live-subscription re-registers every render.** `web/src/lib/live-updates.tsx:405-435`. Deps `[options.topics]`, `[options.refs]`, `[options.queryKeys]` see fresh array literals every render → WebSocket resubscribes every render.
- **FE-C3. Catalog pages fetch 4 000 / 2 000 records client-side.** `routes/jobs/index.tsx:103-123`, `routes/artifacts/index.tsx:28-46`. Backend aggregate needed.

### Major
- **FE-M1. `fetchApi<T>` bypasses zod at ~35 sites in 17 files.** Worst: `routes/council` (7), `routes/dashboard` (5), `routes/taste/deep-dive` (4), `routes/entities` (4). `useCursorQuery` also unvalidated (`web/src/lib/use-cursor-query.ts:17`).
- **FE-M2. `formatApiError` misses `missing_param`, `invalid_param`, `forbidden`, `conflict`.** `web/src/lib/format.ts:84-94` vs `internal/api/errors.go:11-22`. Some surfaces short-circuit entirely (`routes/memory/index.tsx:131-133`, `routes/artifacts/$artifactId.tsx:48`).
- **FE-M3. Live wiring quality.**
  - Dead subscription: dashboard subscribes to `jobs` but has no jobs query (`routes/dashboard/index.tsx:34-52`).
  - Missing subscription: engineer-session detail page has no live topic, only 5 s polling (`routes/engineer-sessions/$sessionId.tsx`, `use-engineer-session.ts:52`); no dedicated broker topic exists.
  - Over-invalidation: memory event refetches research + artifacts + manifests (`routes/memory/index.tsx:19-24`); experiment detail double-invalidates via action + broker echo (`routes/experiments/$experimentId.tsx:99-111`).
- **FE-M4. Threads schema accepts both `snake_case` and `PascalCase`.** `web/src/lib/schemas/threads.ts:32-46`. Papers over unstable backend serialization.
- **FE-M5. Nav dropdown is not keyboard-accessible.** `components/layout/nav-bar.tsx:100-135`. No `aria-expanded/haspopup/controls`, no Escape close, no focus mgmt. `/admin/tokens` is not linked from nav — orphaned URL.
- **FE-M6. `StatusDot` is color-only.** `components/ui/status-dot.tsx:11-18`. `queued` and `running` both amber; no `aria-label`/`role`.
- **FE-M7. Clickable table rows handle Enter but not Space.** `routes/experiments/index.tsx:137`, `routes/entities/index.tsx:216,290,353`. Use pattern from `routes/jobs/index.tsx:342-355`.
- **FE-M8. `EngineerSessions` and detail skip `validateSearch`.** `web/src/router.tsx:109-119`. No route uses `parseParams` — malformed IDs reach backend unguarded.
- **FE-M9. `LiveBadge` "Updated Xs ago" never re-renders.** `components/ui/live-badge.tsx:33-49`. Needs a 1 s tick.

### Minor
- **FE-N1. Missing `type="button"` widespread.** `routes/{proposals,memory,entities,manifests}/index.tsx`, `components/ui/empty-state.tsx`, `cursor-pagination.tsx`, `nav-bar.tsx`.
- **FE-N2/N3. Live-updates `context` dep churn** compounds FE-C2 (`live-updates.tsx:435,449`). `connect` teardown/rebuild fragility via `sendSubscribeMessage` identity (`:298`).
- **FE-N4. Dashboard N+1 for latest run / thread badges.** `routes/dashboard/index.tsx:74-88`. Needs `?include=` or a dedicated aggregate.
- **FE-N5. Untyped `overview` casts** on dashboard, manifests, council (5 queries) — no zod schema at `lib/schemas/overview.ts`.
- **FE-N6. `filters` object identity churn** in experiments/audit/llm/research routes — harmless, avoidable.
- **FE-N7. Only route-level error boundary.** Query errors in a panel bring down the whole page.
- **FE-N8. Test coverage gaps.** No tests for `api-client.ts`, `use-cursor-query.ts`, `use-engineer-session.ts`, `telemetry.ts`, `router.tsx`, `routes/admin-tokens/`, or 15/17 schemas.
- **FE-N9. `main.tsx:22` unchecked non-null on root.** `router.tsx:150` `/manifest→/manifests` redirect leaves stale history. `format.ts:62-72` `formatFailureClass` hard-coded map. `discovery/index.tsx:386` literal `\n` in filter labels. Engineer schemas use `.passthrough()` defeating boundary value.

### Live-topic wiring
All 17 broker topics (`internal/live/broker.go:14-32`) have at least one frontend subscriber. Recommend adding `engineer-sessions` topic to close the polling gap in FE-M3.

---

## 3. Database schema and HTTP/WS API surface

### Critical
- **API-C1. Admin fail-open on missing env token.** `internal/httpserver/router.go:194-197`. See BE-C3 above.
- **API-C2. Live WebSocket lacks auth.** `internal/api/live.go:21-54`. Only Origin check; combined with permissive localhost CORS, any local process gets `audit`/`council`/`allocations` streams.
- **API-C3. Admin CORS omits `X-Operator-Token`.** `internal/httpserver/router.go:93-94`. Browser preflight will fail once the gate is enabled — evidence CORS was not tested with the gate on.

### Major
- **DB-M1. Missing FK indexes with real hot paths.** `memory_chunks.source_document_id` (ON DELETE CASCADE), `llm_runs.workflow_run_id` (LATERAL join per row on `/jobs`), `llm_runs.prompt_version_id`, `proposals.thread_id`, `experiments.thread_id`, `audit_events.target_id`, plus 20+ more FKs across `discovery_tasks`, `scout_evidence`, `taste_*`, `critic_reviews`, `engineer_iterations`, `thread_backlog_items`, `research_threads.current_manifest_id`, `strategic_council_votes.llm_run_id`, `council_votes.llm_run_id`, `reports.{proposal_id,experiment_id}`, etc.
- **API-M2. No rate limiting anywhere.** `router.go:83-231`. Public `POST /api/v1/client-errors` and `GET /api/v1/memory/search` are trivial cost/log-inflation targets.
- **API-M3. Unbounded JSON body decoding on every POST.** Compounds API-M2 and BE-M4.
- **API-M4. `POST /admin/tokens` accepts unknown fields and unbounded bodies.** `internal/api/handlers_admin_tokens.go:36-49`. The endpoint that mints credentials is the most permissive on input.
- **API-M5. `RecordClientError` logs redacted-but-unbounded input with no auth.** `internal/api/handlers_admin.go:33-63`. Public log-injection pipeline.
- **DB-M6. Destructive down-migrations without safeguards.** `000012` drops `experiment_runs.workspace_uri`, `parent_run_id`, `failure_summary`, `provider_metadata`. `000018` drops `proposals.current_manifest_id` and `manifests.proposal_id/payload`. `000038` silently `DELETE`s git-artifact rows. `000003_source_document_identity.up.sql:3-7` unqualified DELETE at forward-migration time.
- **DB-M7. `experiments.status` CHECK omits `starting`** even though `translateExperimentStatus` returns it.
- **DB-M8. Polymorphic `artifacts (owner_kind, owner_id)` / `audit_events (target_kind, target_id)` have no FK and no owner-cleanup.** Deleting a thread leaves dangling rows forever; no CHECK to validate `owner_kind` names.
- **API-M9. `mergeIntField(0, current, fallback)` treats 0 as "unset".** `internal/api/operator_control.go:537-555`. Operator setting `QueuePriority: 0` or `TargetBudgetCents: 0` is silently rewritten to 50 / 1200.

### Minor
- **DB-m1. Unbounded `experiment_runs` scan in `GetExperimentDetail`.** `store_experiments.go:676-704` — no LIMIT.
- **DB-m2. Unbounded `ListLatestScoutEvidenceForResearchItem`.** `discovery_mesh.go:1407-1443`.
- **DB-m3. Unbounded `loadObservationsByResearchItem`.** `store_research.go:197-228`.
- **DB-m4. `CreateThreadProgramPlan` N-query transaction holds locks.** `thread_programs.go:246-330`.
- **API-m5. Only 2 of 98 `writeError` sites use `Err*` constants.** `internal/api/errors.go` is effectively unused; frontend `formatApiError` gets a moving target.
- **DB-m6. `GetControlPlaneOverview` runs 27 sub-selects in one round-trip.** `operator_control.go:915-944`.
- **DB-m7. `syncExperimentStatusToLatestRun` inside every run-update txn.**
- **API-m8. `/admin/live-stats` and `/admin/metrics` are outside the token gate** but under the `/admin/` path.
- **DB-m9. `000027` re-drops an index that `000018` already dropped.** Mistimed rollback leaves overlapping partial unique indexes.

### 17 live topics — publisher/subscriber survey
All topics have publisher(s) and the WS subscriber. `TopicReports` has no direct publisher inside `store_reports.go` — it only fires via the workflow topic mapper. `TopicPromptVersion` only publishes on `SetActivePromptVersion`, not on `SavePromptVersion`.

### Route inventory
72 routes catalogued across `/api/v1/*` public reads (55), public writes (1), admin diagnostics (2), and admin gated writes (30). Full listing in agent transcript.

---

## 4. CI, build, tests, docs

### Critical
- **CI-C1. `make smoke-live-planning` broken end-to-end.** `scripts/live_planning_smoke.py:35-91` never sends `X-Operator-Token`; every admin call 401s. Documented in three places as the end-to-end test.
- **DOC-C2. `CLAUDE.md` migration count says 000029, actual 000038.** Also omits engineer2/critic/mcpserver/opencode/workspace directories and 6+ env vars. Misdocuments admin-token fail-behavior (as does README, differently).
- **CI-C3. Zero security scanning in CI.** No `govulncheck`, `gosec`, `npm audit`, Dependabot, or CodeQL. Repo mints operator tokens and holds vendor keys.

### Major
- **CI-M1. Playwright E2E depends on system Chrome with no install fallback.** `.github/workflows/e2e.yml:49`. Five recent stabilization commits document the flakiness.
- **CI-M2. E2E disables Engineer v2** (`ENGINEER_SESSIONS_ENABLED=false`, `e2e.yml:48`). The whole engineer2 surface (5 migrations, 8 recent commits) is uncovered.
- **CI-M3. Golden-path E2E is 45 lines of substring-matching.** `web/e2e/golden-path.spec.ts`. Fires against nearly any non-empty page.
- **CI-M4. Video/trace off for CI E2E.** `web/playwright.config.ts:28`. `retries: 2` + no video = silent flake masking.
- **CI-M5. `internal/integration/` tests silently skipped by CI** (no Postgres provisioned, `AUTOLAB_RUN_DB_INTEGRATION=1` gate). Real DB integration coverage in CI is zero.
- **CI-M6. No Chrome install cache; migrations re-applied every PR.** ~1-2 min tax per PR.
- **DOC-M7. `CLAUDE.md` Key Directories** does not mention engineer2/critic/mcpserver/opencode/workspace. Env vars section omits `ENGINEER_SESSIONS_ENABLED`, `AUTOLAB_RESEARCH_ROOT`, `OPENCODE_*`, `CRITIC_*`, `ENGINEER_PLAN_*`, `ENGINEER_BUILD_*`.
- **DOC-M8. README route list omits ~15 real endpoints** (admin/tokens, admin/metrics, taste family, control-plane/overview, audit-events, artifacts, llm-runs, prompt-versions, discovery/directions, etc.).
- **CFG-M9. Env-var drift.** `config.go` reads `TASTE_OUTCOME_BACKFILL_INTERVAL` and 6 `LOCAL_CAPABILITY_*` vars not in `.env.example`. `AUTOLAB_RESEARCH_ROOT=$HOME/...` in `.env.example` is not shell-expanded by `scripts/dev-backend.sh`.
- **DOC-M10. Absolute macOS paths in README.md** (`/Users/hrishihari/...` at lines 83, 86, 89, 246) and in three archived docs.
- **DEP-M11. `web/package.json` pins non-existent versions** (`typescript ~6.0.2`, `vite ^8.0.4`, `vitest ^4.1.4`, `eslint ^9.39.4`). Only surviving because `package-lock.json` was generated against them.

### Minor
- **CI-N1. `docker-compose.yml` has no postgres healthcheck.** `db-up && migrate` in a fresh shell races.
- **CI-N2. Inconsistent action versions across workflows** (`v4/v5/v4` vs `v5/v6/v5`).
- **T-N3. Backend coverage gaps.** `internal/ingest/` (only arxiv/), `internal/postgres/` (none), `internal/critic/` (2 tests / 3 files), `internal/mcpserver/` (3 tests / 9 files; `session.go`, `session_helpers.go`, `signal_bus.go`, `server.go` untested — where BE-C1/C2 live).
- **T-N4. Frontend coverage gaps.** `admin-tokens/`, `api-client.ts`, `query-keys.ts`, `telemetry.ts`, `use-cursor-query.ts`, `use-engineer-session.ts`, and 15/17 schema files untested.
- **REPO-N5. Root file bloat.** `engineer-critic-harness-plan.md` (268 KB / 8 349 lines, zero references from any source). `operator-qa-report-2026-04-17.md` at root with broken internal link, while `-04-16` is in `docs/archive/`. Three `automated-research-lab-*.md` (81 KB combined) could move under `docs/`.
- **REPO-N6. `.gitignore` misses `research/`, `.data/workspaces/*`, `web/test-results/`.** Recent commit added only `/tmp/`.
- **DB-N7. `000003_source_document_identity.up.sql` bare DELETE with no BEGIN/COMMIT.** `e2e.yml:76` uses `psql -f`, which bypasses `scripts/migrate.sh`'s per-file wrapper txn.
- **DOC-N8. `scripts/seed.sql` TRUNCATE count drift.** CLAUDE.md/AGENTS.md say 13 tables; actual 23. README already updated.
- **REPO-N9. No `make migrate-down` despite every migration shipping a `.down.sql`.** Rollback path undocumented and unautomated.

---

## Prioritized action list (Top 15)

Order by expected damage × exploitability, then by remediation cost.

1. **Fix admin fail-open** (`internal/httpserver/router.go:194-197`, BE-C3/API-C1). Boot must refuse to start unless either `OPERATOR_ADMIN_TOKEN` is set OR the DB has at least one active operator token; middleware must always be installed.
2. **Validate MCP bearer suffix** (`internal/mcpserver/session.go:38-48`, BE-C2). Persist `sha256(suffix)` at dispatch, constant-time compare in `sessionFromRequest`.
3. **Fix SignalBus panic** (`internal/mcpserver/signal_bus.go:100-112`, BE-C1). Send inside RLock or gate on a closed-flag.
4. **Wire proposal action buttons** (`web/src/routes/proposals/index.tsx:365-375`, FE-C1). Regression review needed — how did this ship?
5. **Add auth to live WebSocket** (`internal/api/live.go`, API-C2). Accept operator token as `Sec-WebSocket-Protocol` sub-protocol or `?token=` query; downgrade authenticated topics to anon-safe list without a token.
6. **Fix `useLiveSubscription` deps** (`web/src/lib/live-updates.tsx:405-435`, FE-C2). Pull memoization off caller-provided array identity; hash contents into a stable string key.
7. **Move Jobs / Artifacts summaries to backend aggregates** (FE-C3). New `GET /api/v1/jobs/summary`, `GET /api/v1/artifacts/summary`.
8. **Fix `make smoke-live-planning`** (`scripts/live_planning_smoke.py`, CI-C1). Read `OPERATOR_ADMIN_TOKEN` from `.env`, send as `X-Operator-Token`.
9. **Add CI security scanning** (CI-C3). `govulncheck ./...`, `gosec`, `npm audit --production`, Dependabot config, minimal CodeQL workflow.
10. **Set HTTP server timeouts + `MaxBytesReader`** (`internal/app/app.go:670-679`, BE-M4). Global 10 MB body cap; `ReadTimeout: 30s`, `IdleTimeout: 90s`, `MaxHeaderBytes: 64 KB`.
11. **Fix `mergeIntField` zero-is-unset bug** (`internal/api/operator_control.go:537-555`, API-M9). Use pointer semantics only — never treat 0 as "not set".
12. **Update `CLAUDE.md`** — migration head, Key Directories, env vars, admin-token fail-behavior. Update `AGENTS.md` seed-table count.
13. **Add missing FK indexes** (DB-M1) — start with the 6 that touch hot list endpoints; measure before/after `pg_stat_statements`.
14. **Add `type="button"` and Space-key handling** across the frontend (FE-M1/M7).
15. **Add basic rate limiting** at the edge (API-M2) — `httprate` per-IP on `/api/v1/client-errors`, `/api/v1/memory/search`, `/api/v1/admin/tokens`.

---

## Proposed major feature — Cost & Budget Guardrails

### Rationale
This is a Go control plane that autonomously drives paid providers (OpenAI, Anthropic, Gemini, DeepSeek, Kimi, Modal). Cost telemetry already exists — `llm_runs.token_usage`/`cost_cents`, `experiment_runs.cost_cents`, `ControlPlaneMetrics.LLMCost` — and the operator dashboard renders 24 h/7 d rollups. **What is missing is the enforcement half**: nothing stops a runaway thread, a misbehaving critic loop, or a pathological retry from spending arbitrarily. `mergeIntField(0, current, 1200)` (API-M9 above) is a symptom of this — the code has a `TargetBudgetCents` field but silently rewrites zero to a hard-coded default because budget is treated as advisory.

For an "automated research lab" the value proposition and the risk both scale with autonomy. A single per-thread budget cap is the smallest change that removes the entire class of runaway-cost incidents and unblocks operators from raising `DISCOVERY_INTERVAL` frequency, enabling more parallel threads, and running longer engineer2 sessions.

### Scope (minimal viable)
1. **`spend_budgets` table** — `(scope_kind, scope_id, window ∈ {daily, weekly, all-time}, limit_cents, hard boolean, created_by_operator, notes)`. `scope_kind` ∈ `{global, provider, thread, proposal, experiment}`. Composable — thread cap AND provider cap AND global cap all apply, tightest wins.
2. **`spend_ledger` materialized view** — 15 s TTL, computed from `llm_runs` + `experiment_runs.cost_cents`, sliced by every budget's `(scope_kind, scope_id, window)`. Piggybacks on existing overview cache.
3. **Preflight hook in the AnalysisProvider and ComputeProvider wrappers** — `providers.Guard.Check(ctx, scope, estimatedCents) error`. Returns `ErrBudgetExceeded` with a structured `blocked_by`. Every `NewAnalysisProvider(...)` / `NewComputeProvider(...)` wraps its result.
4. **Soft vs. hard.** Soft cap emits `TopicAllocations` event and an `audit_event` (`spend.budget.soft_exceeded`); the workflow continues. Hard cap short-circuits the call with `failure_class="budget_exceeded"` / `retryable=false` — reuses the existing failure-class taxonomy (`internal/engineer/workspace.go`, migration 000029).
5. **Operator UI** — new `/admin/budgets` screen: list, create, edit, delete budgets; live gauge per budget from `TopicAllocations` events; audit log of triggered budgets. Six routes, all under the admin-token gate.
6. **Alerting** — when a hard budget triggers or a soft budget crosses 80 %, an `audit_event` fires and the control-plane overview surface adds a red banner (already has the invalidator infrastructure).

### Estimated size
- 1 migration (`000039_spend_budgets`), ~150 lines of SQL
- 1 Go package `internal/budgets/` — store + guard + evaluator (~600 LOC + tests)
- Wrapper diffs in 6 provider constructors (~60 LOC)
- 6 admin API routes, all thin CRUD (~250 LOC)
- 1 React route + 3 components (~500 LOC)
- End-to-end test: dispatch an experiment against a $0.01 budget, assert `failure_class="budget_exceeded"`.

### Why now
- Every prerequisite already exists in the schema (cost columns), the router (admin gate), the frontend (`useLiveSubscription`, `formatApiError`), and the operator model (`operator_tokens` for attribution). No new provider integration is needed.
- The audit surfaced two production risks (BE-M4 no request size cap; API-M2 no rate limit) that fall in the same "operator has no upper-bound levers" family — landing budgets alongside those fixes gives a coherent "hardening pass" story.
- The `mergeIntField` bug (API-M9) is on the critical path — fixing it correctly means treating budget as pointer-optional, which is the right shape for this feature anyway.

### Non-goals for the first cut
Provider-side rate limits (leave to the provider SDKs), per-user quotas (single-operator model), cost forecasting/prediction, currency conversion (cents-only, USD-only), budget recovery/rollover, per-model pricing tables (use `cost_cents` as reported).

---

## Report metadata

- **Agents used:** 4 (Go backend, React frontend, CI/build/docs, DB/API), all `Explore` subagents.
- **Subagent token spend:** ~890 K total (~226 K + 133 K + 285 K + 246 K).
- **Wall time:** ~12 minutes end-to-end.
- **Files inspected:** ~180 Go files, ~50 tsx files, all 38 migrations, both CI workflows, Makefile, docker-compose.yml, all root-level docs, `docs/operators/`.
- **No files were modified by this audit** other than the creation of this report.
