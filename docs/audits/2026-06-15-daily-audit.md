# AutoLab Daily Audit — 2026-06-15

**Branch:** `claude/happy-franklin-kkaoag`
**Tip:** `a1afd1e` (Merge PR #14 — engineer-v2-slice4c-signal-lifecycle)
**Method:** Parallel subagent fan-out across backend Go, frontend React, security, database/migrations, and architecture.

## TL;DR

Codebase is in good shape overall: `go vet`, `gofmt`, and `go test` are green (only `internal/workspace` fails — environment-only, git signing 400). SQL injection audit clean. No committed secrets. But several real issues surfaced that are worth a near-term sweep:

- **MEDIUM SECURITY** — Gemini API key can leak into `llm_runs.error` rows when the upstream call errors (`*url.Error` includes the full query string).
- **MEDIUM SECURITY** — Operator-triggered full-text hydration fetches arbitrary URLs from `research_items.metadata_json` with no host/scheme allowlist (SSRF surface).
- **MEDIUM SECURITY** — No `http.MaxBytesReader` anywhere in `internal/api/`; unbounded JSON body decoding.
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
