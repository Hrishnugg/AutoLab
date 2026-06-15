# AutoLab Daily Audit — 2026-06-15

**Branch:** `claude/happy-franklin-kkaoag`
**Tip:** `a1afd1e` (Merge PR #14 — engineer-v2-slice4c-signal-lifecycle)
**Method:** Parallel subagent fan-out across backend Go, frontend React, security, database/migrations, and architecture.

## TL;DR

Codebase is in good shape overall: `go vet`, `gofmt`, and `go test` are green (only `internal/workspace` fails — environment-only, git signing 400). SQL injection audit clean. No committed secrets. But several real issues surfaced that are worth a near-term sweep:

- **CRITICAL SECURITY (known/documented)** — When `OPERATOR_ADMIN_TOKEN` is unset, `requireAdminToken` middleware isn't installed and *every* `/admin/*` write (incl. token issuance, manifest rebuild, allocation overrides) is reachable unauthenticated. CLAUDE.md documents this as legacy/test convenience, but it should fail closed under a "production" marker. (`internal/httpserver/router.go:194-197`)
- **MEDIUM SECURITY** — Gemini API key can leak into `llm_runs.error` rows when the upstream call errors (`*url.Error` includes the full query string).
- **MEDIUM SECURITY** — Operator-triggered full-text hydration fetches arbitrary URLs from `research_items.metadata_json` with no host/scheme allowlist (SSRF surface).
- **MEDIUM SECURITY** — No `http.MaxBytesReader` anywhere in `internal/api/`; unbounded JSON body decoding.
- **MEDIUM SECURITY** — Operator-token lookup swallows non-`ErrNoRows` DB errors and falls through to env-token compare; a token-store outage silently degrades auth without any alarm.
- **HIGH CORRECTNESS** — `engineer2/dispatcher.go:327` derives `runCtx` from `context.Background()` and discards caller `ctx` (`_ = ctx`); request cancellation cannot reach the supervisor.
- **HIGH FRONTEND** — `web` lint is broken (`@eslint/js` missing from `node_modules`); CI gate degraded on this checkout.
- **HIGH DB** — Three hot-path FK columns lack indexes: `proposals.source_research_item_id`, `discovery_entries.proposal_id`, `discovery_entries.experiment_run_id`.

A **feature opportunity** is captured at the bottom: per-stage workflow metrics + cross-stage trace IDs (see §6).

---

## 1. Backend Go (`internal/`, `cmd/`)

### Tooling
- `go vet ./...` — clean.
- `gofmt -l .` — clean.
- `go test ./...` — all pass except `internal/workspace` (signing key 400 from sandbox; not a code defect).

### High
- **`internal/engineer2/dispatcher.go:326-343`** — `runCtx, cancel := context.WithCancel(context.Background())` followed by `_ = ctx`. Caller cancellation cannot reach the supervisor. Derive from caller `ctx`.
- **`internal/engineer2/supervisor.go:326,337,456` + `session.go:193,199,215,221,273,777,818,820` + `post_run_supervisor.go:57,75`** — `context.Background()` used for store writes during error paths and results swallowed via `_ =`. If `CompleteWorkflowRun`/`TerminateEngineerSession` fails, the session is silently inconsistent. At minimum log the error.
- **`internal/engineer2/supervisor.go:129`** — Inner goroutine writes to `streamErrCh` (buffered 1) twice on certain paths (lines 136 + 140); second write can block on interleaving.

### Medium
- **`internal/providers/kimi_analysis.go` ≈ `deepseek_analysis.go`** — ~57 lines of near-verbatim duplication; only `baseURL`/`model` defaults differ. Refactor to `NewOpenAICompatProvider(name, baseURL, model, ...)`.
- **`internal/providers/*`** — No `var _ AnalysisProvider = (*X)(nil)` compile-time assertions anywhere. Missing methods surface only at call sites.
- **Swallowed `json.Unmarshal` errors** in `internal/research/taste_calibration.go:1024,1079`, `internal/taste/service.go:576`, `internal/taste/build4.go:985`, `internal/strategic/service.go:847`, `internal/engineer/service.go:1488`, `internal/engineer/select.go:39`, `internal/engineer2/dispatcher.go:623`, `internal/council/service.go:884`, `internal/council/deliberation.go:266`. When stored JSON is malformed, callers proceed with zero structs. Log with row id.
- **Files over CLAUDE.md's 1500 LOC threshold**:
  - `internal/research/discovery_mesh.go` — 2105
  - `internal/engineer/service.go` — 1672
  - `internal/strategic/service.go` — 1623
  - `internal/app/app.go` — 1359 (see §5)
  - `internal/research/manifest_context.go` — 1314
  - `internal/taste/service.go` — 1384

### Low
- **Test coverage gaps** — `internal/research` has 28 src files / 11 test files; `discovery_mesh.go` (2105), `manifest_context.go` (1314), `taste_build4.go` (1207) lack obvious counterparts.
- **Clean signals** — No `TODO`/`FIXME`/`HACK` comments in `internal/` or `cmd/`. No `panic()` outside `testdb` boot path.

---

## 2. Frontend (`web/src/`)

### Tooling
- **`npm run lint` BROKEN** — `@eslint/js` missing from `web/node_modules`; lint gate degraded on this checkout.
- `npx tsc --noEmit` — produced no output (treat as clean, but `typescript: ~6.0.2` in `package.json` is worth verifying.)

### High
- **`web/src/routes/engineer-sessions/index.tsx` + `$sessionId.tsx`** — no `useLiveSubscription`. Recent `feat(engineer2)` events on `engineer-sessions`/`experiments`/`iterations` topics don't refresh the UI; only `refetchInterval` polls. Add subscription with `refs: [{kind:'engineer-session', id: sessionId}]`.
- **`web/src/routes/admin-tokens/index.tsx`** — no subscription on `audit`/`tokens` topic; issuing or revoking tokens won't propagate cross-tab. `handleCopy` swallows error silently (lines 65–67). `issueToken` (line 24) throws generic `Error` instead of `ApiError`, so `formatApiError` shows raw zod text.
- **`web/src/components/ui/status-dot.tsx:11-18`** — color-only state with `title` only (not announced); add `role="img"` + `aria-label={status}`.

### Medium
- **Duplicated helpers** — `web/src/components/panels/engineer-session-panel.tsx:342-376` re-declares `readString`, `readStringArray`, `labelize`, `formatCents`, `formatInteger`, `formatBytes`, `truncateMiddle` already in `web/src/routes/engineer-sessions/utils.ts:1-88`.
- **Duplicated components** — `IterationTimeline`, `CriticIssues`, `StatusPill`, `VerdictPill`, `PanelTitle` exist in both `engineer-sessions/$sessionId.tsx` (421 LOC) and `engineer-session-panel.tsx` (376 LOC). Extract `web/src/components/engineer/`.
- **Oversized route files** — `council/index.tsx` (750), `taste/deep-dive.tsx` (592), `taste/index.tsx` (538), `jobs/$jobId.tsx` (495), `discovery/index.tsx` (494), `jobs/index.tsx` (493), `llm/index.tsx` (479), `dashboard/index.tsx` (471).
- **Unsafe casts** — `(experiment.status || 'queued') as JobStatus` in `dashboard/index.tsx:273`, `entities/index.tsx:357`, `experiments/index.tsx:144`, `llm/index.tsx:289`. Backend may emit unknown statuses. Add a `normalizeJobStatus()` helper.
- **`proposals/index.tsx:190`** — `data?.proposal as ProposalDetail`; should flow through `fetchApiParsed` + zod.

### Low
- **Stale Engineer panel** — `experiments/$experimentId.tsx:195` `runAction` doesn't invalidate `engineer-session` queryKey on rerun/cancel.
- **No test files** for `admin-tokens/index.tsx`, `engineer-sessions/$sessionId.tsx`, `router.tsx`, `nav-bar.tsx`, `status-dot.tsx`, `error-boundary.tsx`, `api-client.ts`.
- **Live updates** — `live-updates.tsx:263` JSON.parse failures are silent; add a telemetry counter so backend-malformed frames are visible.

---

## 3. Security

### MEDIUM
- **`internal/providers/gemini_analysis.go:391-404`** — API key embedded in URL query string (`?key=<apiKey>`). When `httpClient.Do` fails, Go returns `*url.Error` whose `.Error()` includes the full URL with the key. Wrapped via `fmt.Errorf("gemini request failed: %w", err)` and persisted to `llm_runs.error`. **Fix:** move the key to the `x-goog-api-key` header (Google supports it) or strip the URL query before wrapping.
- **`internal/fulltext/service.go:82-87, 180-206`** — `HydrateResearchItem` (admin-gated `POST /admin/research-items/{id}/hydrate-full-text`) reads `pdf_url` from `research_items.metadata_json` and fetches it with **no host allowlist, no scheme check, no private-IP block**. A poisoned arxiv/openalex record could redirect the server to `http://169.254.169.254/`, `http://localhost:8080/admin/...`, or `file://`. `http.Client` default follows redirects. **Fix:** enforce `https://`, allowlist known publishers, block RFC1918/link-local/loopback.
- **No `http.MaxBytesReader`** anywhere in `internal/api/`. `decodeJSONBody` (`handlers.go:172`) and all inline decoders are unbounded. DoS via large body trivial. **Fix:** wrap the body in the shared helper.
- **`handlers_taste.go:506 UpdateAllocationPolicy`** — `MoonshotTargetPct`/`CoreTargetPct`/`MicroTargetPct` accept any int (negative, >100, sum != 100). `TierDefaults` is unbounded `json.RawMessage` written straight to DB. `Rationale` unbounded.
- **`handlers_admin.go:33 RecordClientError`** — Unbounded payload (5 strings incl. `Stack`/`ComponentStack`) written to `slog.Error` — log-flooding DoS.
- **`handlers_admin_tokens.go:32 IssueAdminToken`** — `operator_name` only checked non-empty; no length cap, no character whitelist; stored verbatim and surfaced in UI.
- **`handlers_discovery.go:200 TriggerDiscoverySync`** — `Topics`, `Source`, `Query`, `MaxPages`, `MaxResults` all unbounded; no slice cap.
- **`handlers_taste.go:575,613 decodeTasteBacktest/Comparison`** — `TopicShards`, `SampleLimit` unbounded.
- **`handlers_research.go:159 TriggerArxivIngest`** — `Categories` no cap; `MaxResults` unbounded.
- **`Run*` handlers** (`scout/architect/reviewer/council/strategic`) — `Limit int` accepts negative/huge values; `ThreadID`/`SessionKind`/`TriggerKind` not enum-validated.
- **`handlers_experiments.go:332,358,384`, `handlers_manifests.go:111`, `handlers_memory.go:37`** — decode directly into external struct types with no handler-layer validation; rely entirely on downstream.

### Additional security findings
- **HIGH** — **LLM trace payloads persist unredacted.** `internal/llmtrace/trace.go:28-31` → `CreateLLMRun.RequestPayloadJSON` stores the full request payload. The frontend telemetry path has `redactSecrets` (`handlers_admin.go:70+`); the LLM trace path does not. If a prompt ever embeds a secret (env echo, accidental key in context), it lands in DB unredacted.
- **HIGH** — **WebSocket has no per-connection auth gate.** `internal/api/live.go` checks origin only; any browser at a permitted origin gets the full live event stream (queue, jobs, llm, audit) without `X-Operator-Token`. Origin allowlist is also hardcoded to loopback — production-deployment must edit code.
- **MEDIUM** — **No rate limit on LLM-triggering endpoints.** `RunScout`/`RunArchitect`/`RunReview`/`RunCouncil`/`RunChronicler`/`RunMemoryEmbedding` (`router.go:204-225`) have no per-token QPS or cost budget. A compromised token can burn provider budget.
- **MEDIUM** — `internal/api/operator_control.go:198-238 GetArtifactContent` couples to a fragile string-match (`strings.Contains(err.Error(), "escapes configured root")`) and symlink resolution under `.data/artifacts/` follows links — defensive concern only.
- **MEDIUM** — `migrations/000030_operator_tokens.up.sql` lacks `UNIQUE(operator_name) WHERE revoked_at IS NULL` — two active tokens can share an operator name.
- **LOW** — `internal/research/operator_tokens.go:143-166` — the `subtle.ConstantTimeCompare` on the already-fetched row hash is theater (the SQL `WHERE token_hash = $1` lookup already short-circuits). Not exploitable; just documentation overstates the protection.

### Clean
- **SQL injection — CLEAN.** Every `fmt.Sprintf` in SQL context uses `$N` placeholders. Cursor pagination helpers pass hardcoded column names. Vector literals flow through `$1`. Manifest scope branching is allowlist-gated.
- No hardcoded secrets. `.gitignore` complete. `redactSecrets` exists and is tested.
- Token middleware uses sha256 + constant-time compare; never logs the raw token.

---

## 4. Database & Migrations

### Migration coverage
- All 38 migrations (000001–000038) have paired `.up.sql` / `.down.sql`. Sampled downs (000029, 000030, 000033, 000035, 000037, 000038) cleanly reverse the ups.
- Seed script (`scripts/seed.sql`) is in sync with the schema; all TRUNCATE/INSERT targets exist.

### High — missing FK indexes on hot paths
- `migrations/000001_initial.up.sql:166` — `proposals.source_research_item_id` (FK to `research_items`) — no index.
- `migrations/000001_initial.up.sql:247,248` — `discovery_entries.proposal_id` and `discovery_entries.experiment_run_id` — no FK indexes (only `thread_id` indexed at line 347).

### Medium
- `migrations/000001_initial.up.sql:260,261` — `reports.proposal_id`, `reports.experiment_id` not indexed.
- `migrations/000001_initial.up.sql:130` — `llm_runs.workflow_run_id` not indexed (only `created_at` is).
- Inconsistent idempotency style: many older `.up.sql` use bare `CREATE TABLE`; newer ones (000031–000037) use `IF NOT EXISTS`. Not breaking under sequential apply, but a partial-failure re-apply will fail.

### Low
- `migrations/000019_taste_calibration.up.sql:86,87` — `taste_internal_consistency_events.proposal_id/experiment_id` not indexed.

### Additional findings (DB performance & operational)

**Critical (perf)**
- **`internal/research/operator_control.go:915-944` — `GetControlPlaneOverview` runs 27 sequential subselects** in one round-trip; most filter columns are unindexed (`proposals.status='council_required'`, `experiment_runs WHERE retryable=TRUE AND status IN ('failed','timed_out')`, `workflow_runs WHERE status='failed'`). 15s TTL cushions it, but cache is invalidated on most broker events.
- **`internal/cache/ttl.go:73-79` — `SingleValue` invalidate-then-repopulate race.** `Invalidate()` can fire *after* a loader has snapshotted state but before `mu.Lock`; loader writes stale value with fresh `fetched=time.Now()` and the bad value persists another 15s. Needs a generation counter checked post-load.
- **`internal/postgres/postgres.go:38-43`** — pgxpool: `MaxConnLifetime`/`MaxConnIdleTime`/`HealthCheckPeriod` all default. Long-lived prepared statements across PgBouncer or DB restarts can yield "prepared statement already exists" errors.

**High (perf)**
- **`migrations/000001_initial.up.sql:329-330` — pgvector ivfflat index lacks `lists` parameter** (defaults to 100, suitable for ~100k rows). Distance op `<=>` in `internal/research/store_memory.go:164,168` matches `vector_cosine_ops` correctly. Specify `lists` or move to HNSW.
- **`llm_runs.model_provider` no index** despite `internal/research/metrics.go:90-93` doing `WHERE created_at > NOW() - INTERVAL '24 hours' AND status='succeeded' GROUP BY model_provider` and `operator_control.go:451` filtering on it.
- **`llm_runs` JSONB columns unbounded** — `request_payload`, `response_payload`, `structured_output` have no size cap or pruning. Same risk on `experiment_runs.metrics`, `audit_events.payload`.
- **`proposal_reviews.llm_run_id` FK unindexed** (`migrations/000001_initial.up.sql:193`); `ON DELETE SET NULL` triggers a table scan on llm_runs deletion.
- **All `CREATE INDEX` migrations omit `CONCURRENTLY`**. On a populated production DB these take a full ACCESS EXCLUSIVE lock for the duration of the build.
- **`migrations/000029_operator_control_plane.up.sql:2-11`** — `ALTER TABLE ... ADD COLUMN NOT NULL` (4 cols × 2 tables) holds ACCESS EXCLUSIVE for the whole statement; OK on PG 11+ because of `DEFAULT` constants, but still serializes vs. readers.

**Medium**
- **`operator_tokens.ValidateOperatorToken` synchronous `last_used_at` UPDATE on every admin request** (`internal/research/operator_tokens.go:164`). Hot-path row lock; batch via channel + periodic flush.
- **`audit_events` lacks indexes on `target_kind, target_id` and `actor_kind`** despite `operator_control.go:301-307` filtering on them. Full scan as the log grows.
- **`experiment_runs` retryable filter (operator_control.go:930)** has no supporting index; the partial failure-class index at `migrations/000029:37-38` is `WHERE failure_class<>''` which doesn't cover it.
- **Ingest paths don't wrap multi-table inserts in a tx** — `store_research.go` writes `research_items` + `source_documents` without `BeginTx`; partial writes possible if the second insert fails.

---

## 5. Architecture

### Hot spots
- **`internal/app/app.go` god-object risk** — 1,359 lines; `New()` is ~570 lines of straight-line wiring (provider registration, six taste sub-interface assignments, ~14 `jobManager.Register` blocks, three background tickers, engineer runtime construction). Recommend extracting `wireProviders`, `registerJobs`, `wireBackgroundTickers`, `wireTasteService`.
- **`internal/automation/discovery.go:239-255`** — dual-engineer transition debt: both `engineerDispatch` (v1) and `engineer2Dispatch` (v2) injected; v2 path doesn't get a parallel sync — the v1 `engineer.Service` sync loop is still what catches `ErrProviderRunNotFound`. Plan v1 deletion once v2 owns sync end-to-end.
- **Mock providers always registered** — `providers.NewMockAnalysisProvider()`/`NewMockProvider()` unconditionally added in `app.go:179, 243`. If `DEFAULT_ANALYSIS_PROVIDER=mock` slips into a real deployment, nothing rejects it. Add a "prod-mode" startup guard.

### Observability gaps
`GET /api/v1/admin/metrics` covers queue depth, LLM tokens (1h/24h/7d), per-provider LLM latency p50/p95/p99, experiment cost (24h/7d), and critic revise-rate. **Missing:**
- Per-stage throughput / success-rate (scout triage / hour, architect proposal rate, reviewer pass-rate, chronicler publish rate).
- Ingest + manifest counters (logged in `automation/discovery.go:277` but not exposed).
- No request/cycle-id propagation across stages — a single scout finding → proposal → experiment thread cannot be grepped.

### Clean signals
- No circular imports — `research` is a leaf store, services depend on interfaces.
- Constructor injection (`NewService(logger, store, provider)`) followed throughout (the `_ = ctx` discard in engineer2 is the only documented violation).

---

## 6. Feature Opportunity: Per-stage Workflow Metrics + Cross-stage Trace IDs

**Why now.** Engineer v2 just landed and is on by default; operators have no aggregate view of v2 success-rate, mean iterations-to-ready, or critic-block-rate. The metrics surface (`ControlPlaneMetrics` in `internal/research/metrics.go`) already exists — extending it is mechanical. The Apr 17 operator QA report shows operators currently inspect each stage via per-route drilldowns; there is no single "is the pipeline healthy" view beyond queue depth. The discovery loop already logs the data we'd need to expose.

**Scope (~1 week).**
- `internal/research/metrics.go` — add `ScoutTriageRate24h`, `ArchitectProposalRate24h`, `ReviewerPassRate24h`, `ChroniclerPublishRate24h`, `MemoryEmbedLag`, `ManifestRebuildP95` fields, queried from existing tables.
- `internal/automation/discovery.go` — assign a `cycle_id uuid` per discovery cycle and inject via `context.WithValue` so every stage logs the same id (also fixes the trace gap).
- New migration adding nullable, indexed `cycle_id uuid` columns to `scout_findings`, `proposals`, `experiments`, `reports`.
- `web/src/lib/schemas/metrics.ts` — extend; add a new `/admin/diagnostics` route that pivots a recent-cycles table on `cycle_id`.

**What it enables.** Detect stage regressions ("architect proposal rate dropped 60% after model swap"). Feeds a future SLO surface. Makes the "discovery cycle complete" log line queryable. Pre-requisite for the engineer v1 deprecation work (§5) because you'll see regressions immediately.

**Second-priority alternative.** Engineer v1 deprecation (delete `internal/engineer/service.go` 1,672 LOC + dual-dispatch in `automation/discovery.go`). Higher leverage long-term but riskier without the observability work above shipped first.

---

## Recommended punch-list priority order

1. **Security:** strip Gemini API key from URL errors (`providers/gemini_analysis.go:391`).
2. **Security:** add SSRF guards to `fulltext.Service.HydrateResearchItem`.
3. **Security:** add `http.MaxBytesReader` in `decodeJSONBody`.
4. **Correctness:** thread caller `ctx` into `engineer2/dispatcher.go:326-343`; log swallowed store errors in `engineer2/{supervisor,session,post_run_supervisor}.go`.
5. **DX:** restore frontend lint (`@eslint/js` missing in `web/node_modules`).
6. **DB:** add indexes on `proposals.source_research_item_id`, `discovery_entries.proposal_id`, `discovery_entries.experiment_run_id`.
7. **Security:** validate `UpdateAllocationPolicy` percentages + cap `RecordClientError` payload + bound `Limit`/slice fields across `Run*` handlers.
8. **Live updates:** add `useLiveSubscription` to engineer-sessions routes + admin-tokens.
9. **Refactor:** dedupe `kimi_analysis.go` / `deepseek_analysis.go`; add `var _ AnalysisProvider = ...` assertions per provider; consolidate engineer-session helpers into `web/src/components/engineer/`.
10. **Feature:** scope §6 (per-stage metrics + cycle_id trace IDs).
