# AutoLab Daily Audit Report — 2026-08-11

**Auditor:** automated repo-wide review (Claude, scheduled routine)
**Scope:** Full repository — Go backend, React operator frontend, migrations, CI/tests, documentation, security surface, and architecture.
**Method:** Six parallel read-only audit subagents (backend correctness, frontend, security, database/migrations, tests+CI+docs, architecture) plus synthesis.
**Head commit:** `a1afd1e` (Merge #14 — engineer2 slice 4c signal lifecycle) on `main`.
**Working branch:** `claude/happy-franklin-qsl7e5`.

---

## Executive summary

The repo is in a solid working state — SQL is parameterised throughout, DB migrations are cleanly paired (38 up/down, one-to-one), pgx transaction patterns are consistent, chi routing is tidy, and the operator frontend has thoughtful zod-at-the-boundary + reconnecting WebSocket infrastructure. Engineer v2 slices 1–4 have landed and the automation loop is orchestrating end-to-end.

But five things showed up today that a reader should not miss:

1. **The MCP bearer token's "opaque" secret is never validated.** The engineer sandbox authenticates by session ID alone; the second half of `Bearer session:<id>:<opaque>` is currently decorative — both `internal/mcpserver/session_helpers.go:14-35` and the operator runbook (`docs/operators/engineer-v2-runbook.md:92`) acknowledge this. Anyone who can enumerate a session UUID (via the unauthenticated `GET /api/v1/engineer-sessions`) can forge signals against a live engineer session.
2. **The admin token gate silently opens when `OPERATOR_ADMIN_TOKEN` is unset.** `internal/httpserver/router.go:194-197` installs the middleware only when the env var is non-empty. A deployment that forgets, drops, or misroutes the secret exposes every `/api/v1/admin/*` write — including issuing new admin tokens.
3. **Frontend schema drift is systemic.** Multiple zod schemas declare `json.RawMessage`-backed fields as `.optional()` when the backend actually serialises them as literal `null`. In the wild this breaks experiment-detail, engineer-session, and manifest pages the moment a fresh row is loaded. Separately, `WorkflowKindSchema` is a closed enum missing `engineer_session` — a workflow kind the backend already produces today — so `/jobs/{id}` for an engineer2 run throws a `contract_violation`.
4. **The proposal-review approve/reject/revise buttons are inert.** `web/src/routes/proposals/index.tsx:365-374` renders three CTAs with no `onClick`. The council-approval workflow that CLAUDE.md advertises is unreachable from the UI.
5. **Documentation is one build behind reality.** CLAUDE.md still says "migrations currently 000001–000029" (actual: 000038), still describes the pre-engineer2 pipeline, and omits ~10 env vars the config layer actually reads. README's "Current API" list is missing ~40 real routes. Contributors reading these files today get an incorrect worldview.

None are release-blockers on their own, but items 1, 2, and 4 all fail *open* — misconfiguration or a stubbed helper leaves the wrong surface area exposed or dead. Fix those first.

The proposed flagship feature for this cycle (see [§ 7](#7-major-feature-proposal--pipeline-state-machine--replay-harness)) is an **executable pipeline state machine + replay harness**, which directly addresses the biggest architectural pain the audit surfaced (statuses scattered across 40+ mutation sites, no single description of the pipeline shape) and unlocks two other high-value candidates (portfolio memory, model-portfolio routing) that need replay to iterate safely.

---

## 1. Security posture

| Sev | Location | Issue |
|-----|----------|-------|
| **Critical** | `internal/mcpserver/session.go:44-48`, `session_helpers.go:14-35` | MCP session bearer opaque secret is parsed but never compared. `sessionFromRequest` uses only the session-ID part; anyone who learns a session UUID can call `autolab_declare_ready_for_review`, `autolab_declare_blocked`, `autolab_request_architect_revision`, or exfiltrate context via `autolab_fetch_prior_experiment` / `autolab_get_critic_feedback`. UUIDs are enumerable via the unauthenticated `GET /api/v1/engineer-sessions`. Both the backend correctness auditor and the security auditor independently identified this. |
| **High** | `internal/httpserver/router.go:194-197`, `internal/app/app.go:670-679`, `internal/config/config.go:559` | Admin middleware is only installed when `OPERATOR_ADMIN_TOKEN != ""`. Empty env var → every `POST /api/v1/admin/*` (dispatch, cancel/pause/rerun, allocations override, memory embed, token issue/revoke) is fully open. No warning logged. Comment calls it "backward compat for tests / dev-without-env." A production deploy that ships without the var — or where the var is stripped by a broken Kubernetes secret mount — exposes the whole control plane. |
| **High** | Every JSON handler in `internal/api/*` | No `http.MaxBytesReader` anywhere. `json.NewDecoder(r.Body).Decode(...)` reads unbounded bodies. Combined with an `http.Server` that only sets `ReadHeaderTimeout: 5s` (no `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, or `MaxHeaderBytes`), the unauthenticated `POST /api/v1/client-errors` endpoint is a straightforward memory-exhaustion + slowloris target. |
| **High** | Router-wide | No rate limiting on any route. `POST /api/v1/client-errors` (unauth), `POST /api/v1/admin/tokens` (admin), the MCP endpoint — all are unmetered. |
| **Medium** | `internal/fulltext/service.go:180-206, 233-252` | `downloadPDF` accepts `pdf_url` straight from `research_items.metadata_json`. No scheme allow-list, host allow-list, private-IP block, or redirect cap. Triggered by `POST /api/v1/admin/research-items/{id}/hydrate-full-text`. An ingested item with a poisoned `pdf_url` yields SSRF; if the admin gate is also open (see above), an unauthenticated attacker can chain to hit cloud metadata `169.254.169.254`. |
| **Medium** | `internal/httpserver/router.go:83-97` | CORS `AllowOriginFunc` trusts every localhost port with credentials. Any process bound to loopback on the operator workstation — dev servers, browser extensions, other local agents — can serve a page that fires authenticated cross-origin XHRs. No security headers (`X-Content-Type-Options`, `CSP`, `X-Frame-Options`, `Referrer-Policy`). |
| **Medium** | `internal/workspace/opencode.go:34-47`, `internal/engineer2/dispatcher.go:399-400` | Engineer sandbox permissions are `{"*": "allow", "bash": {"cd *": "deny", "*": "allow"}}`, `DenyNetworkTools: false`. Prompt injection landing in `AGENTS.md`, proposal summaries, ingested source markdown, or the cloned reference-repo README can drive the LLM to run arbitrary bash inside the workspace — and read the `opencode.json` the dispatcher wrote there, which contains its own MCP bearer in plaintext. Combined with the MCP session issue, injection at one session can grief others. |
| **Medium** | `internal/app/app.go:670-679` | Missing server-side timeouts — see the HTTP-body issue above. Called out separately because the fix is one line. |
| **Low** | `internal/api/auth_validator.go:36` | `subtle.ConstantTimeCompare` short-circuits on length mismatch, leaking the length of `OPERATOR_ADMIN_TOKEN` via timing. Not a practical break but worth normalizing. |
| **Low** | `internal/httpserver/router.go:100` | Chi's default `middleware.Recoverer` writes stack traces to logs without going through `redactSecrets`. If a panic occurs on a stack that holds a decoded body or admin token, the trace leaks unredacted. |

**Positive:** SQL is fully parameterised (no `Sprintf`-into-SQL anywhere); operator token hashing (`internal/research/operator_tokens.go:143-166`) is correct — full sha256, hex-encoded, `subtle.ConstantTimeCompare` on the hash; `ListAdminTokens` never leaks the raw secret; `internal/workspace/paths.go:66-84` rejects `..`/absolute/separator IDs; `internal/storage/local.go:68-110` resolves symlinks and rejects `Rel`-escaping paths; client-error telemetry scrubs bearer tokens, `api_key=`, `password=`; `fulltext` caps PDF size via `io.LimitReader`. `go.mod` is current (Go 1.25.5, chi 5.2.5, pgx 5.8.0, gorilla/websocket 1.5.3) — no obvious CVE surface.

---

## 2. Backend correctness

Fifteen findings, top items summarised:

| Sev | Location | Issue |
|-----|----------|-------|
| Critical | `internal/mcpserver/session_helpers.go:14-35` + `internal/engineer2/dispatcher.go:610-616` | (Same MCP session-hijack finding as § 1. Called out here because it fails not just as a security defect but as a correctness contract with the dispatcher.) |
| Critical | `internal/httpserver/router.go:194-231` | (Same admin-gate-open finding.) |
| Critical | `internal/providers/local_python.go:102-115` | `defer func() { if err != nil { cancel() } }()` closes over the outer `err` from line 87. Later `if err := cmd.Start(); err != nil {` shadows it, so the deferred check sees the outer (nil) `err` even on failure. `cancel` is never called; the timeout context and its timer leak. The `_ = cancel` on line 114 exists only to silence `vet`. |
| High | `internal/engineer2/dispatcher.go:326-343` | `runCtx, cancel := context.WithCancel(context.Background())` — the caller's `ctx` is dropped with `_ = ctx`. Per-request cancellation and chi's 15-min timeout never reach the supervisor. |
| High | `internal/jobs/manager.go:96-113, 468-479` | In-memory job path invokes `run(context.Background())`. Jobs submitted via the memory fallback (council, proposals, scout) can't be cancelled by shutdown and can outlive `App.Run`. No worker-pool bound — one goroutine per submission. |
| High | `internal/scout/service.go:180-205` | `evaluateCandidate` fan-out has no semaphore. A large `ListScoutCandidates` result launches N concurrent analysis-provider calls with no rate limiting or 429 back-pressure. Single Scout run can blow the LLM budget. |
| High | `internal/providers/openai_analysis.go:481-489, 528-542, 729-736` (mirrored in `anthropic_analysis.go`, `gemini_analysis.go`) | `isRetryable*TransportError` only retries on `net.Error.Timeout()` and a handful of substrings. `resp.StatusCode >= 300` (including 429 and 503) returns immediately with no backoff. Provider throttling cascades into pipeline-wide failure. |
| High | `internal/providers/local_python.go:266-290` | `pip install -r requirements.txt` inherits the request context but the timeout-derived `runCtx` isn't built yet. Slow/hanging PyPI mirror ties up the dispatch handler for the full chi timeout with no network-call budget. |
| Medium | `internal/live/broker.go:183-203` | `b.mu.Lock()` (write lock) held across all subscriber non-blocking sends. Subscribe/Unsubscribe serialise against publish. RWMutex is being used as a plain Mutex — `Stats()` is the only reader. |
| Medium | `internal/discoverymesh/service.go:385-400`, `internal/engineer2/session.go:193-224,777-820`, `internal/engineer2/supervisor.go:326-337`, `internal/engineer2/post_run_supervisor.go:57-75` | Deferred completion paths run against a fresh `context.Background()` with no timeout — a hung DB blocks shutdown forever. `jobs.Manager` does this correctly with a 5s `completionContext`; the engineer2 paths don't. |
| Medium | `internal/api/handlers_discovery.go:219-227` | `TriggerDiscoverySync` doesn't `defer r.Body.Close()`. Inconsistent with every other JSON handler. |
| Medium | `internal/api/handlers_admin.go:170-182` | `logCriticReviseRateAlert` alerts when the rate is *below* the threshold — the config name `CriticReviseRateAlert` reads to most operators as a maximum, but the code treats it as a minimum. Semantic footgun. |
| Medium | `internal/api/handlers_discovery.go:181-193` | `UpdateDiscoveryDirectionWatchStatus` sets `TargetKind` but not `TargetID` on the audit event. `ListAuditEvents?target_id=...` will never find these entries. Inconsistent with sibling handlers. |
| Medium | `internal/httpserver/router.go:180-181` | `/admin/live-stats` and `/admin/metrics` are mounted outside the admin group. Comment says "diagnostic," but they expose broker subscriber IDs/join-times, per-provider LLM latency percentiles, and cost windows — enough for an anonymous poller to reconstruct traffic patterns and cost trends. |
| Medium | `internal/discoverymesh/service.go:254-283` | `WaitBatch` polls `GetDiscoveryBatch` before checking `ctx.Done()`. On timeout, pays for one extra DB round-trip after cancellation. Fixed 250 ms poll with no backoff. |

**Positive:** `rows.Close()` / `rows.Err()` are consistent; transactions use `pgx.BeginFunc`; providers own their `*http.Client` with `newProviderHTTPClient` timeouts; error envelopes are uniform; DB layer reads cleanly.

---

## 3. Frontend audit (`web/`)

Fourteen findings, top items:

| Sev | Location | Issue |
|-----|----------|-------|
| High | `web/src/routes/manifests/index.tsx:405-408` | Inverted ternary: `return manifest.summary ? stableHeadline : trimManifestSummary(manifest.summary);` — when there IS a real summary, the placeholder wins; when there isn't, `trimManifestSummary("")` renders empty. Every `/manifests` visitor sees the generic "Portfolio memory for the whole lab…" boilerplate. |
| High | `web/src/routes/proposals/index.tsx:365-374` | Approve / Reject / Request Revision buttons render with no `onClick`, no handler, no `disabled`. The council-approval flow CLAUDE.md advertises is unreachable from the UI. Operators need shell/curl workarounds. |
| High | `web/src/lib/schemas/jobs.ts:7-24` | `WorkflowKindSchema` is a closed 23-value enum. The backend already emits `engineer_session` (see `internal/engineer2/session.go:169`). `/jobs/{id}` for any engineer2 run throws `contract_violation` through the ErrorBoundary. Should be `z.string()` with a "known" transformer or `z.string().catch("unknown")`. |
| High | `web/src/lib/schemas/experiments.ts:29-30`, `artifacts.ts:11`, `engineer.ts:17,63,90,109` | `json.RawMessage`-backed fields declared as `.optional()` (accepts `undefined` only) but backend serialises nil `RawMessage` as literal `null`. Any experiment with a `NULL metrics` column, any artifact with `NULL metadata`, any engineer session/iteration with no feedback → `contract_violation` and a "Failed to load" screen. Fix: `.nullable().optional()` or a `nullish()` shim. |
| Medium | `web/src/lib/schemas/threads.ts:32-46` | `ThreadDetailSchema.latest_experiment` defensively accepts both `id`/`ID`, `status`/`Status`, `cost_cents`/`CostCents`. This means at least one backend path is emitting Go PascalCase (missing JSON tags on an embedded `research.Experiment` struct). The zod schema hides the bug; frontend reads `id` = `""` and cost = `$0.00`. |
| Medium | `web/src/routes/jobs/index.tsx:77-123, 216-220` | `fetchJobSummary` paginates up to 20 × 200 = 4000 rows on every mount, just to compute 5 hero counters. Server-side `/admin/metrics` already aggregates queue depth. Constant scan chatter under a healthy backend. |
| Medium | `web/src/lib/use-cursor-query.ts:27` | `flatMap` result isn't memoised. Downstream `useMemo([items])` reruns every render, causing jank in LLM/Audit/Manifests search filters. |
| Medium | `web/src/components/layout/nav-bar.tsx:21-52` | No nav entry for `/admin/tokens`. Operators must type the URL manually. `ROUTE_CONTEXTS` also lacks an `/admin` prefix, so the active-crumb falls through to `/dashboard`. |
| Medium | `web/src/routes/jobs/index.tsx:66-75` | `LiveDuration` `setInterval(1s)` keeps firing for every running row when the tab is hidden. |
| Medium | `web/src/routes/manifests/index.tsx:63-80` | Manifest cursor queries use fixed `queryKey`s that don't embed the enabled state — stale rows from the prior scope flash momentarily when switching. |
| Low | `web/src/routes/jobs/$jobId.tsx:411-412` | `steps.map((step, i) => <div key={i}…>)` — array-index keys on a list that reorders between `succeeded`/`failed` branches. |
| Low | `web/src/routes/jobs/$jobId.tsx:288` | `experimentId: job.linked_experiment_ids[0] ?? ''` — routes to `/experiments/` (empty id) instead of hiding the link. |
| Low | Coverage gap | No test for the admin-token issue/revoke/copy flow; `live-updates.test.tsx` only covers one topic; no test asserting all 17 broker topics have a subscriber; no test for `runAction`'s invalidation cascade. |
| Low | `web/src/lib/schemas/engineer.ts:17,63,90,92` | Same RawMessage/`null` drift pattern as the experiments schema — flagged separately since it breaks a different set of routes. |

**Positive:** `passthrough()` zod at the fetch boundary is genuinely wired everywhere; `LiveUpdatesProvider` reconnect / throttle / hidden-tab buffering + `activeQueryKeys` invalidation on reconnect is thoughtful and unit-tested; ErrorBoundary + `/client-errors` telemetry with per-second rate limit is real; lint hygiene is clean (no `as any`, no `TODO`/`FIXME` leaks); all 17 broker topics have at least one subscriber somewhere across the routes.

---

## 4. Database & migrations

- Migration pair completeness: **38 up, 38 down, 0 orphans, up/down 000001–000038.** CLAUDE.md says "000001–000029" which is stale (see § 6).
- Down-migration reversal spot-check for 000015–000030: 16/16 correctly restore prior DDL, with two carrying data-loss disclaimers (`000018-down` drops proposal-scope manifests, `000038-down` `DELETE`s git artifacts) and one landmine below.

| Sev | Location | Issue |
|-----|----------|-------|
| High | `internal/research/operator_control.go:915-944` | The "30-subselect overview" cited in CLAUDE.md is actually 27, but all against 12 tables and none use `FILTER` aggregation — `experiment_runs` gets 6 independent seq-scans, `discovery_tasks` 3, `manifests` 3, `proposals` 2, `strategic_council_sessions` 2. Cold cache under a refresh storm hits every table 27 times. Collapsible to ~10 with `COUNT(*) FILTER (WHERE …)`. |
| High | `migrations/000026_architect_thread_programs.down.sql:1-2` | Down migration blindly runs `CREATE UNIQUE INDEX idx_experiments_proposal_unique ON experiments (proposal_id)`. But 000026-up *removed* that uniqueness specifically so ablations/reruns can share `proposal_id`. Any prod DB that has taken advantage (≥2 experiments per proposal) will fail rollback with a unique violation. The rollback is broken by construction once real data flows. |
| High | `migrations/000001_initial.up.sql:329-330` | `memory_chunks` uses `ivfflat` with default lists, trained on an empty table. pg17 pgvector supports `hnsw` which is generally the right choice for read-heavy semantic search (`SearchMemoryChunks` in `store_memory.go:156`). No `ANALYZE`/`REINDEX` scheduled. Recall degrades quietly as the corpus grows. |
| Medium | `internal/research/operator_control.go:928-929, 919` | Hot filters on `experiment_runs.status` + `updated_at >= NOW() - 24h`, `manifests.status`, and `workflow_runs.status='failed'` (without kind bound) have no matching indexes. `idx_experiment_runs_experiment_id (experiment_id, created_at DESC)` doesn't help. All produce seq scans that grow linearly. |
| Medium | `migrations/000030_operator_tokens.up.sql:12,25` | `token_hash TEXT NOT NULL UNIQUE` creates a full btree, then `CREATE INDEX operator_tokens_active ON operator_tokens (token_hash) WHERE revoked_at IS NULL` adds a partial. `ValidateOperatorToken` filters `WHERE token_hash=$1 AND revoked_at IS NULL` → picks the partial. The redundant unique index doubles write-amp and disk usage. Make the partial `UNIQUE`, drop the column-level `UNIQUE`. |
| Medium | `scripts/seed.sql:14-38` | Seed truncates 23 tables (README count is right; CLAUDE.md/AGENTS.md both say "13") but silently misses ≥15 operator-visible tables added post-000027: `council_escalations`, `council_votes`, `taste_comparison_runs`, `taste_comparison_examples`, `taste_outcome_signals`, `taste_thread_rollups`, `thread_program_plans`, `thread_backlog_items`, `discovery_direction_plans`, `discovery_direction_plan_candidates`, `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `scout_evidence`. `CASCADE` sweeps some via FK but the taste-eval and engineer2 tables stay stale across `make seed` runs. Result: fresh install shows empty `/critic`, `/engineer-sessions`, `/taste/comparison`, `/thread-programs`, `/backlog`. |
| Medium | `migrations/000003_source_document_identity.up.sql:3-8`, `migrations/000038_git_artifact_kinds.down.sql:3-4` | Silent `DELETE` backfills in migrations with no audit-log capture of what was removed and no dry-run guard. |
| Medium | `internal/testdb/testdb.go:251-268` | Migrations are re-parsed and executed from disk on **every** integration test — no template-database caching (`CREATE DATABASE … TEMPLATE …`). ~1s per test just for schema replay. |
| Low | Multiple recent migrations | Inconsistent `IF NOT EXISTS` — 000031–000037 use it, 000021/000023/000024/000026/000028 don't. Partial-application recovery mid-migration is unrecoverable for the older ones without a manual drop. |
| Low | `migrations/000021_strategic_council_allocator.up.sql:96-105` | `INSERT INTO portfolio_policies … ON CONFLICT DO NOTHING` with no conflict target. Only unique index is partial (`WHERE active`). Re-application after deleting/deactivating the default row silently inserts a duplicate, violating "single active policy". |
| Low | `scripts/seed.sql:256-260` | Numeric-literal underscores (`1_248_000`) require pg16+. Fine on pgvector:pg17 but breaks on any downgrade. |
| Low | `internal/research/store_memory.go:105-149` | `ReplaceMemoryChunks` inserts N rows one-by-one instead of `pgx.CopyFrom` or a multi-row insert. Concern once ingest volume grows. |

**Positive:** Column-vs-code drift is essentially zero for every table CLAUDE.md enumerates — every `research/*.go`-referenced column is backed by DDL, ON CONFLICT keys align with declared unique indexes. Integration tests actively exercise the reverse-then-reapply path (`internal/testdb/migrations_test.go`).

---

## 5. Tests & CI

**Backend test coverage per pipeline stage:**

| Package | Test files | # test funcs | Source LOC | Verdict |
|---------|------------|--------------|------------|---------|
| `scout` | 1 | 3 | 1,079 | **Undertested** — only `matchProfile` + 2 candidate cases; merge pipeline, hydrate/corroborate branching, provider fallback all uncovered |
| `architect` | 3 | 12 | 1,634 | OK for service; `gpu.go` (28 LoC) and `scheduler.go` (45 LoC) untested |
| `reviewer` | 1 | 4 | 623 | **Undertested** — no full-run loop, no store-failure paths |
| `council` | 3 | 18 | 1,494 | Best-covered pipeline stage |
| `engineer` (v1) | 3 | ~20 | 3,339 | OK |
| `engineer2` (v2) | 5 (+1 skipped) | ~20 | 3,023 | OK unit; the 812-line e2e is `t.Skip` unless two env vars set — never runs in CI |
| `chronicler` | 1 | 2 | 521 | **Undertested** — only `buildReportArtifacts` shapes |
| `automation` | 1 | 5 | 304 | Reasonable |
| `critic` | 1 | 2 | 193 | **Thin** for a new adversarial-review path |
| `strategic` | 1 | ? | 1,623 | 1.6k LoC of service on one test file — worth spot-checking |

**CI (`.github/workflows/`):**

- `test.yml` (push:main + PR) — backend (Go 1.25.5): `go mod tidy` diff, `go vet`, `gofmt -l`, `go build ./...`, `go test ./...`. Integration tests gated behind `AUTOLAB_RUN_DB_INTEGRATION=1` → always skipped. Frontend: `npm ci`, `npm run lint`, `npx tsc -b`, `npx vitest run`.
- `e2e.yml` (push:main + PR) — one job with pgvector:pg17, migrations + seed, backend :8080, `vite preview` :5173, then Playwright. But: `ENABLE_BACKGROUND_JOBS=false`, `ENGINEER_SESSIONS_ENABLED=false`, `DEFAULT_ANALYSIS_PROVIDER=mock`, `DEFAULT_COMPUTE_PROVIDER=mock`, `video: 'off'`. The system-under-test is stripped down; the automation loop the app is *built around* is disabled in CI.
- Playwright itself is 7 smoke tests in `web/e2e/golden-path.spec.ts` — page-load + headline assertion. **Missing:** proposal approve/reject, experiment cancel/pause/rerun, token issue/revoke (`/admin-tokens` never exercised), allocation override PUT/DELETE, any admin-token-gated write, WebSocket live updates, engineer session drilldown, error-boundary telemetry.
- `make ci` claims parity with the PR gate but skips `go mod tidy` diff, `go build ./...`, `npx tsc -b`. A green `make ci` locally does not guarantee green CI.

**Test smells:** No `t.Skip("TODO")` placeholders. No commented-out tests. Sleep-based timing exists in ~14 places (`cache/ttl_test.go`, `api/live_test.go`, `providers/local_python_test.go`, `engineer2/supervisor_test.go`, etc.), each 10–300ms — none egregious in isolation, but with no retry harness they're a flake surface as CI load grows.

---

## 6. Documentation drift

Twelve items — the highest-impact ones:

| File | Drift | Fix |
|------|-------|-----|
| `CLAUDE.md` | "migrations currently 000001–000029" | Actual range is 000001–000038. |
| `CLAUDE.md` / `AGENTS.md` | Both claim seed truncates "13 operator-visible tables" | Actual is 23 (README is right). |
| `CLAUDE.md` "Key Directories" | Missing `engineer2`, `critic`, `workspace`, `mcpserver`, `opencode`. Pipeline flow diagram omits engineer2/critic. Provider Pattern still describes v1 dispatch model. | Rebase CLAUDE.md onto AGENTS.md — AGENTS.md documents all correctly. |
| `CLAUDE.md` "Critical Environment Variables" | Omits `ENGINEER_SESSIONS_ENABLED`, `AUTOLAB_RESEARCH_ROOT`, `AUTOLAB_MCP_*`, `OPENCODE_*`, `ENGINEER_PLAN_*`, `ENGINEER_BUILD_*`, `CRITIC_*` | Mirror AGENTS.md's env-var list. |
| `README.md` "Current API" | ~15 routes present in `router.go` but absent from the list: `GET /threads/{id}`, `/threads/{id}/programs`, `/threads/{id}/backlog`, `/proposals/{id}`, `/taste/{comparisons,diagnostics,outcomes,threads,portfolio,comparisons/{id}}`, `/manifests` (list), `/admin/metrics`, `/admin/tokens{,POST,/{id}/revoke}`, `POST /admin/architect/threads/run`, `/admin/taste/compare`, `/admin/taste/outcomes/backfill` | Regenerate from `router.go`. |
| `README.md` / `CLAUDE.md` / `AGENTS.md` | All three say `DEFAULT_COMPUTE_PROVIDER=modal` is the default | The Go config default is `"mock"` (`internal/config/config.go:578`); only `.env.example` forces `modal`. Bare `go run ./cmd/lab` without `.env` gets mock. |
| `README.md` | Hard-coded absolute paths from a specific dev's machine — `/Users/hrishihari/Projects/AutoLab/workers/browser_use_scout/*` (4 links) and `/Users/hrishihari/Projects/AutoLab/scout-mesh-vision.md`. `scout-mesh-vision.md` moved to `docs/archive/` — those links 404. Same pattern in `docs/archive/phase2-workstreams.md`, `roadmap-tracker.md`, `operator-qa-report-2026-04-16.md`. | Convert to repo-relative. |
| `.env.example` | Missing 7 env vars that `internal/config/config.go` reads: `TASTE_OUTCOME_BACKFILL_INTERVAL`, `LOCAL_CAPABILITY_MAX_RUNTIME`, `LOCAL_CAPABILITY_MAX_BUDGET_CENTS`, `LOCAL_CAPABILITY_MAX_CPU`, `LOCAL_CAPABILITY_MAX_MEMORY_MIB`, `LOCAL_CAPABILITY_GPU_CLASSES`, `LOCAL_CAPABILITY_AUTO_DETECT` | Add commented examples. |
| `.env.example` | Lists `AUTOLAB_ADMIN_DATABASE_URL` but only `scripts/migrate.sh` reads it — not Go | Scope-comment or drop. |
| Root vs `docs/archive/` | `operator-qa-report-2026-04-17.md` is at repo root; sibling `2026-04-16` lives under `docs/archive/`. README explicitly says historical QA reports live under `docs/archive/`. | Move the 04-17 report. |
| Root design docs | `automated-research-lab-spec.md`, `-implementation-plan.md`, `-technical-design.md`, `engineer-critic-harness-plan.md`, `engineer-critic-harness-design.md` are all first-commit or slice-1-era artefacts sitting where new contributors read them as current. `engineer-critic-harness-plan.md` reads as a live 8,349-line checklist even though slices 1–4 have landed. | Archive or add `STATUS: implemented — see AGENTS.md` banners. |
| `docs/archive/*` | `roadmap-tracker.md`, `phase2-workstreams.md`, `spec-feature-parity-audit.md`, `final-vision-convergence-plan.md` all frozen at 2026-03-29 (before engineer2). No current replacement pointer. | Either delete or add "as of 2026-03-29" banners. |

**Verified accurate (not drift):** 17 broker topics; migration 000030 for `operator_tokens`; migration 000029 for structured failure diagnostics; README's "38 numbered SQL migrations" is correct.

The single fastest doc win: **rebase CLAUDE.md onto AGENTS.md.** AGENTS.md is being maintained; CLAUDE.md is not, and CLAUDE.md is what Claude Code reads.

---

## 7. Major feature proposal — Pipeline State Machine + Replay Harness

*(One flagship candidate + two runners-up. See § 8 for architecture rationale.)*

### Flagship — Executable Pipeline State Machine + Replay Harness  (effort: **L**)

**Pitch.** Promote the implicit `scout → architect → reviewer → council → engineer → chronicler` flow into a first-class state machine (proposal-, experiment-, and thread-scoped), with declared transitions, a shared runner, and a deterministic replay harness that can re-execute any past `workflow_run` from persisted `llm_runs` + inputs.

**Why now.**
- Proposal statuses (`draft` / `under_review` / `approved` / `rejected` / `revision_requested` / `human_gate_required`), experiment statuses, council-escalation statuses, strategic-session statuses, and engineer-session statuses are all string literals mutated by direct `UpdateXxxStatus(...)` calls at **40+ sites** with no central FSM, no transition validation, and no graph description. The pipeline "scout → architect → reviewer → council → engineer → chronicler" is implicit in `DiscoveryLoop.runCycle`'s call ordering, not declared anywhere.
- The sequential `runCycle` aborts on the first stage error, making partial-progress debugging archaeology.
- Two engineer packages (`engineer` v1 dispatch/launch and `engineer2` OpenCode authoring) coexist and cross-call — the version boundary is fuzzy.
- Replay unlocks LLM regression testing (crucial before the roadmap's Build 6 self-improvement work), reproducible bug reports, shadow-mode A/B for new providers, and safe prompt iteration.
- The audit above surfaced ordering hazards (mesh-plan-then-merge consuming prior-cycle results; engineer2 supervisors not orphan-cleaned on restart) that would be much more legible if state transitions were declared instead of buried in call ordering.

**Rough scope.**
- New `internal/pipeline/` package: `Stage` interface, `Transition` graph, `Machine` that owns per-entity FSM and emits a `state_changed` live topic with structured `from` / `to` / `by` / `reason`.
- Replace scattered `UpdateProposalStatus` / `UpdateCouncilEscalationStatus` / `ApplyExperimentRunSync` string calls with `machine.Advance(entity, transition)`. Keep store methods as the persistence layer; they stop being transition authors.
- Refactor `internal/automation/discovery.go` into a thin driver that schedules stage jobs onto the machine. Each stage becomes a job kind that reads eligible entities from the FSM.
- New `internal/replay/` package: given a `workflow_run_id`, rebuild inputs from `prompt_versions` + `llm_runs.request_payload_json`, dispatch through a `ReplayAnalysisProvider` that replays cached `response_payload_json`. Optional "shadow mode" (run a candidate provider alongside prod, diff outputs).
- Migrations: new `entity_state_transitions` audit table (`entity_kind`, `entity_id`, `from_status`, `to_status`, `transition`, `actor`, `workflow_run_id`, `evidence_json`). Retire or reshape `discovery_entries` writes that duplicate this.
- Frontend: new `/pipeline` route with per-entity state timeline (Gantt-ish), and a "Replay this run" action on `/jobs/{id}` and `/llm/{llmRunId}`.

**Risks / prereqs.**
- Requires strict discipline that all writers go through the machine — add a linter or store-side guard rejecting direct status writes from packages outside `internal/pipeline`.
- Replay depends on `llm_runs.request_payload_json` being *complete* — audit that first for the OpenAI Responses API case (structured-output tool calls) and Anthropic thinking-block case, which sometimes drop fields at write time.
- Backwards-compat with in-flight entities during rollout: need an "adopt existing state as start state" bootstrap. The hairy part.

**Why this over other candidates.** It is the *enabler* for both runners-up below — Portfolio Memory needs a way to measure lesson-injection ROI (replay), and Model-Portfolio Routing needs backtests against past workflow runs. Doing this first buys down the risk on both. It also directly addresses the top architectural pain the audit surfaced (statuses scattered across 40+ sites, no single description of the pipeline shape).

### Runner-up — Portfolio Memory: Cross-Experiment Learning fed back into Architect & Reviewer  (effort: **L**)

Structured mining of past experiment runs + reports into a `portfolio_lessons` table (winning configurations, failure signatures, criterion-vs-outcome deltas, per-domain baselines), embedded alongside paper chunks, injected into `providers.ProposalDraftRequest` / `ProposalReviewRequest`. Closes the meta-learning loop — currently the pipeline emits reports and taste-convergence metrics but treats each experiment as fresh. Natural sequencing: **replay first** (measure lesson-injection ROI against historical proposals), then this.

### Runner-up — Model-Portfolio Router with Cost/Quality Backtests  (effort: **M–L**)

Per-call router picks `(provider, model, effort)` from observed cost, latency, and outcome-derived quality using `llm_runs` + `taste_convergence` + council-agreement telemetry the system already collects. Six providers wired (mock/openai/anthropic/gemini/deepseek/kimi) but per-role assignment is static config today. New `model_pricing.yaml` (repo has no price table yet), cost-curve early termination for experiment runs. Naturally shares infra with the replay harness — another reason to sequence replay first.

---

## 8. Architecture health

Five concrete observations from the read of `cmd/lab/main.go`, `internal/app/app.go`, and the automation-loop wiring:

1. **`internal/app/app.go` is a 1,360-line god-constructor.** `App.New` hand-wires ~30 services with long `.WithX().WithY()` chains (e.g. `architectService.WithManifestRefresher(...).WithStrategicScheduler(...).WithScheduler(...).WithContextBuilder(...)`) and five separately built council-vs-strategic member arrays. There is no module/DI seam; every new service is sewn in here. Single biggest coupling hotspot.

2. **`internal/research/` is a god store package.** ~30 files, 37K+ LoC, owning research items, proposals, experiments, taste calibration (`taste_build4.go` alone is 1.2K LoC), strategic council aggregations, thread programs, engineer sessions/iterations/tool calls, manifests, memory, workflow runs, and operator tokens. Every domain service defines a private `researchStore interface` slicing this god-object — schema drift ripples through 19 files. Business aggregations (`operator_control.go`, `taste_calibration.go`) live next to raw SQL, so persistence and read models are muddled.

3. **Cross-service coupling is compile-time.** `engineer.Service` imports architect, strategic, taste, and manifests schedulers; `council` and `chronicler` do the same. What look like fire-and-forget side effects are structural dependencies — you cannot instantiate engineer without knowing about taste.

4. **Two engineer packages coexist with a fuzzy boundary.** `engineer2.dispatcher` produces `engineer.DispatchResult`; the supervisor's `launch_full` verdict calls back into `engineer.Service.LaunchReviewedWorkspace`. The automation loop picks whichever `Dispatch` interface is non-nil. Fine for a migration window; risky if it persists.

5. **Concurrency is layered but uncoordinated.** One sequential `DiscoveryLoop.runCycle` (aborts cycle on any stage error), one `jobs.Manager` with 3 workers polling `ClaimNextWorkflowRun`, 3+ standalone tickers (strategic, taste convergence, taste outcome backfill), and N per-experiment engineer2 supervisor goroutines. There's no global rate/cost budget across them. The mesh path has a subtle ordering property: `PlanBatch` fires source-scan workflow tasks that only run on later job ticks, so the sibling `RunMerge("arxiv")` in the same cycle actually consumes results from the *prior* cycle. Engineer2 supervisor goroutines have no crash-recovery analogue to `RequeueRunningWorkflowRuns` — a mid-session backend restart can orphan opencode sandboxes.

6. **`api.Handler` takes 24 positional deps; `NewDiscoveryLoop` takes 18** — both hallmarks of the wiring problem in #1.

7. **State transitions are stringly-typed and scattered** (see § 7 flagship rationale).

8. **Extensibility is uneven.** A new **compute provider** = two lines (implement `ComputeProvider`, register in `providers.NewRegistry`). A new **analysis provider** = manageable (10-method interface + 6 config knobs + hand-append in `app.New` + per-role wiring in council/strategic builders). A new **pipeline stage** requires touching `app.New` wiring, extending `DiscoveryLoop`, adding a jobs handler, migration, API handler, live topic, and frontend route — there is no `Stage` abstraction.

---

## 9. Recommended action queue (this week)

Ordered by ratio of impact to effort:

1. **Validate the MCP session opaque secret.** Persist a hashed `session_secret` at issuance in `engineer_sessions`, compare in `sessionFromRequest`. Fail closed. (S)
2. **Fail closed when `OPERATOR_ADMIN_TOKEN` is unset.** Require it (or a build-tag opt-out for tests). Log at startup which mode is active. (S)
3. **Fix the manifests inverted ternary and wire the proposal approve/reject buttons.** Both are one-file fixes on the frontend and both are user-visible today. (S)
4. **Fix the frontend zod-vs-`null` drift.** Change `.optional()` → `.nullish()` or a `nullable().optional()` shim on every `json.RawMessage`-backed field. Open `WorkflowKindSchema` up to `z.string()` with a fallback. Add a test that a null-`metadata`/null-`metrics` row round-trips. (S)
5. **Add `http.MaxBytesReader` on every JSON handler.** Set `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, `MaxHeaderBytes` on the `http.Server`. (S)
6. **Fix the `LocalPythonProvider` shadowed-err bug** (the `_ = cancel` sentinel is a smell that just materialised into a real leak). (S)
7. **Rebase CLAUDE.md onto AGENTS.md** — the doc Claude Code actually reads is now the most stale one. (S)
8. **Move `operator-qa-report-2026-04-17.md` to `docs/archive/`; add STATUS banners to root design docs.** (S)
9. **Add index for `experiment_runs (status, updated_at)` and `manifests (status)`; convert the 27-subselect overview to `FILTER` aggregates.** (M)
10. **Fix the `000026` down migration** — either guard the unique-index recreation on distinct proposal_id, or accept the rollback is one-shot and document it. (M)
11. **Add scout/reviewer/critic/chronicler test packages up to at least parity with council.** (M)
12. **Add rate limiting on `/api/v1/client-errors` and admin routes.** (M)
13. **Kick off the pipeline state machine + replay harness** (§ 7 flagship). (L)

---

## 10. Sign-off

Auditor ran on 2026-08-11 using six parallel read-only subagents across ~700K tokens. No code was modified; all findings are read-only observations. Two independent audits (backend correctness + security) converged on the MCP session and admin-gate holes — these are the highest-impact items in the report.

Next daily report expected: 2026-08-12.
