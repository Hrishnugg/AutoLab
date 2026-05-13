# AutoLab Daily Audit Report — 2026-05-13

**Branch audited:** `claude/happy-franklin-WIeAE` (tip `8f794e7 feat(workspace): add engineer v2 slice 2 scaffolder`)
**Scope:** full repo, read-only. Six parallel subagents covered (1) pipeline-stage services, (2) backend infrastructure & API, (3) data layer & migrations, (4) engineer & compute path, (5) operator frontend, (6) DevOps / CI / docs.

This is a code-and-docs audit, not a runtime QA. Every finding cites `file:line`. Severity is graded **P0** (active correctness/security bug or audit-trail violation), **P1** (latent bug, perf, or drift that will bite soon), **P2** (polish / consistency / docs).

---

## 1. Executive summary — top issues across all audits

| # | Theme | Severity | Where |
|---|-------|----------|-------|
| 1 | Failed LLM calls are never persisted to `llm_runs` — audit trail invariant violated | **P0** | `scout/service.go:419-425`, `architect/service.go:241`, `reviewer/service.go:251`, `council/service.go:360`, `strategic/service.go` (cf. `providers/trace_error.go:24-29`) |
| 2 | `local_python` and `modal` compute providers drop caller `context.Context` — long-running runs cannot be cancelled by shutdown or operator action | **P0** | `providers/local_python.go:102-115,157,206`, `providers/modal.go:317,459,487,495` |
| 3 | Admin-token issuance / revocation (`IssueAdminToken`, `RevokeAdminToken`) have **no audit-event row**, breaking real-human attribution | **P0** | `api/handlers_admin_tokens.go:32,70` |
| 4 | Confidence normalization is split-brain: scout & reviewer never call `confidence.Normalize`; strategic normalizes in-memory but persists raw values to DB | **P1** | `scout/service.go:519,628`, `reviewer/service.go:455-471`, `strategic/service.go:614,711,761` |
| 5 | `CLAUDE.md` is materially stale (migrations 29 vs actual 36; "admin routes stay open" claim contradicts fail-closed code; seed truncates 23 tables, not 13) | **P1** | `CLAUDE.md:68,70,79` vs `migrations/`, `httpserver/router.go:32-44`, `scripts/seed.sql:14-39` |
| 6 | Discovery source clients have **no 429/5xx handling and no rate limiter** — unauthenticated GitHub burst will trip its 60-req/hr cap | **P1** | `discoverysources/service.go:287-303`, `discoverysources/github/client.go:75-77`, `ingest/arxiv/client.go:64-65` |
| 7 | `make ci` ≠ GitHub Actions CI: the workflow adds `tsc -b`, `go build ./...`, and `go mod tidy` cleanliness checks that local `make ci` never runs | **P1** | `Makefile:29`, `.github/workflows/test.yml` |
| 8 | Engineer v2 scaffolder (`internal/workspace/`) is **dormant** — `engineer.createAndLaunchRun` still uses `engineer/workspace.go` (no ID validation, no git init) | **P1** | `engineer/service.go:857`, `workspace/scaffolder.go`, `workspace/paths.go:66` |
| 9 | `AdminMetrics` (`/api/v1/admin/metrics`) is not cached; runs `PERCENTILE_CONT` over `llm_runs` on every request | **P1** | `api/handlers_admin.go:155-165`, `research/metrics.go:37` |
| 10 | `strategic.Scheduler` and `taste.Scheduler` use non-unique `CreateWorkflowRun` — duplicate background ticker runs stack on the queue | **P1** | `strategic/scheduler.go:34`, `taste/scheduler.go:52-66` (cf. `architect/scheduler.go:38`) |

---

## 2. Pipeline-stage services (`internal/{scout,architect,reviewer,council,strategic,chronicler,automation,confidence,taste}`)

### Scout
- `service.go:177-204` — `Run()` fans out per-candidate goroutines without selecting on `ctx.Done()`; cancellation only travels through inner calls.
- `service.go:519,628` — emits `Confidence` on a 0..100 scale without calling `confidencepkg.Normalize`. Violates the CLAUDE.md normalization-at-emit rule.
- `service.go:754,757` — `decodeJSONMap` swallows unmarshal errors with no log line; same pattern leaks into reviewer.
- Coverage gap: `EvaluateCandidateEvidence` is exported but untested; the parallel scatter has no test.

### Architect
- `service.go:64-79` — `maxTitleLength` is configurable but the goal prefix is hardcoded; truncation path at `proposalTitle:481-487` has no test.
- `thread_program.go:148-152` — single transient provider failure aborts the entire thread plan (no per-step retry, unlike council).
- `runThreadPlanMode` is never unit-tested even though it is the more complex code path.

### Reviewer
- `service.go:120-198` — reviews three profiles **serially** for each candidate even though all three LLM calls are independent. Compare to scout/council, which fan out.
- `service.go:455-471` — never normalizes confidence before handing it to `LitePolicy.Evaluate`; a provider that returns 0..1 fractions is silently filtered out.
- `service.go:173-179` — `s.logger.Info(...)` with no nil guard; nothing in the constructor enforces non-nil logger.

### Council
- `service.go:387-394` — `collectVotes` returns a `councilRoundError` carrying partial successes (good pattern), but persisted votes from a failed round still commit — relies on `UpsertCouncilVote` being idempotent on `(escalation_id, round, role)`. Verify.
- `deliberation.go:182-207` — `ResolveAfterRoundTwo` thresholds are hardcoded `>=2`, implicitly assuming 3-seat councils; will silently misbehave with 2- or 4-seat configs.
- `service.go:524-548` — `mergeCouncilRetryEvidence` resets the merged map on unmarshal error with no log line.

### Strategic
- `service.go:711` — `reviewStrategicVote` stores raw `result.Confidence` in `memberVote.Confidence`; `UpsertStrategicCouncilVote` (line 614) persists that un-normalized value. `resolveDecision` (line 761) then normalizes again at aggregation — net result: DB holds mixed 0..1 / 0..100 values.
- `service.go:1495-1501` — `mustJSON` returns `{}` on marshal error silently.
- `scheduler.go:34-40` — uses non-unique `CreateWorkflowRun`; stack-up risk.

### Chronicler
- `service.go:75-175` — fully serial run; no `ctx.Done()` between iterations.
- `service.go:96-130` — if `saveArtifact("report.json")` fails after `report.md` was written, the markdown blob is orphaned (no cleanup).
- Only one test (`buildReportArtifacts`); end-to-end `Run` is untested.

### Automation
- `automation/discovery.go:246` — chronicler step reuses `engineerSyncLimit`. Almost certainly a copy-paste; no dedicated `chroniclerLimit`.
- Loop never invokes `strategic.Scheduler` or `taste.Scheduler`; those are kicked from `app.go:544-562`. Wiring is split between `app.go` and per-service hooks — worth a comment, functionally correct.

### Taste
- `service.go` and `build4.go` are 39 KB + 42 KB — package needs subpackaging for cognitive load.
- `scheduler.go:52-66` — non-unique `CreateWorkflowRun` (same gap as strategic).
- `direction.go:144-145` — naive pluralizer `TrimSuffix("s")` mangles "physics" → "physic".

---

## 3. Backend infrastructure & API (`internal/{api,httpserver,app,providers,cache,live,jobs,llmtrace,config}`)

### API & router
- Admin gate matches CLAUDE.md exactly (`httpserver/router.go:182-219`).
- Error envelope is honored almost everywhere. Two `http.Error` callers in `api/live.go:23,27` bypass `{code,message,error}` on WebSocket upgrade failure — minor diversion.
- `requireAdminToken` duplicates the error-response struct (`router.go:33-54`) to avoid the import cycle into `api/errors.go`. Acceptable but a future drift target.

### Providers
- Defaults align with `.env.example` (`gpt-5.4`, `claude-sonnet-4-5`, `gemini-2.5-pro`, `deepseek-reasoner`, `kimi-k2.5`).
- Only the OpenAI provider has retry/backoff (`openai_analysis.go:461,707-714`). Anthropic, Gemini, DeepSeek, Kimi have **no retry on transient 5xx / TLS handshake failure** — single-flight only.
- Anthropic/Gemini use a bare `http.Client{Timeout: timeout}`, not the tuned dialer (`newProviderHTTPClient`) used by OpenAI. Inconsistent.
- `ErrProviderRunNotFound` is defined (`providers/compute.go:17`) and returned by Modal (`modal.go:322`) — but **`local_python.go:160` and `mock.go` return plain `fmt.Errorf`**, so the engineer-sync recovery path (`failure_class="provider_run_expired"`) never triggers for local runs.
- Modal `NetworkPolicy` defaults open: `modal.go:259` only sets `BlockNetwork=true` if the exact literal `"restricted"` is provided. Empty string = unrestricted egress. Fail-open posture for sandbox isolation.

### Live broker
- 17 topics confirmed (`live/broker.go:43-61`) — matches CLAUDE.md.
- `Publish` takes `b.mu.Lock()` for the duration of fan-out; Subscribe/Unsubscribe serialize behind it. Low-priority concurrency limitation.
- Dashboard cache invalidator (`api/handlers_admin.go:98-135`) is itself a buffered subscriber. If a burst of >256 events overflows its channel, invalidations are silently dropped and the dashboard reverts to 15s TTL staleness. Instrument with `SetDropHandler`.

### Jobs & LLM trace
- `executePersisted` writes structured failure diagnostics (`manager.go:337,397-466`). Good.
- `executeMemory` (in-process, non-persisted) calls `run(context.Background())` (`manager.go:479`) — in-memory jobs cannot be cancelled by shutdown.
- `llmtrace.Persist` is only called on success branches across scout/architect/reviewer/council/strategic. The `AnalysisCallError` carries a populated `*AnalysisCall` (`providers/trace_error.go:24-29`) but only `taste/build4.go:450` uses `AnalysisCallFromError`. **Failed LLM calls are not in `llm_runs`** — the most consequential finding of this audit.

### Cache
- `SingleValue.Get` correctly coalesces concurrent loaders and respects caller context (`cache/ttl.go:33-70`). Good.

### Config
- Env vars read in code but **missing from `.env.example`**: `LOCAL_CAPABILITY_AUTO_DETECT`, `LOCAL_CAPABILITY_GPU_CLASSES`, `LOCAL_CAPABILITY_MAX_BUDGET_CENTS`, `LOCAL_CAPABILITY_MAX_CPU`, `LOCAL_CAPABILITY_MAX_MEMORY_MIB`, `LOCAL_CAPABILITY_MAX_RUNTIME`, `TASTE_OUTCOME_BACKFILL_INTERVAL` (`config/config.go:385,444-491,533`).

---

## 4. Data layer & migrations (`migrations/`, `internal/{research,postgres,memory,fulltext,storage}`)

### Schema vs. CLAUDE.md
- Repo has migrations **000001 through 000036**, not "000001–000029 plus 000030" as CLAUDE.md claims. New since the doc was last touched: 31 `engineer_sessions`, 32 `engineer_iterations`, 33 `critic_reviews`, 34 `experiments.workspace_path/workspace_git_root`, 35 `experiment_runs.git_sha/iteration`, 36 `proposals.success_criteria_json`. All have matching Go references in `research/store_experiments.go` and `research/store_proposals.go`. No orphan columns.
- m000030 (`operator_tokens`) matches CLAUDE.md exactly: `op_` + 24 hex, sha256 hash, `token_prefix` first 8 chars, partial index `operator_tokens_active`.

### Idempotence / replay risk
- Most `CREATE TABLE` / `CREATE INDEX` statements in migrations 1, 5, 13, 14, 16, 18, 20, 21, 23, 24, 26, 28 lack `IF NOT EXISTS`. A mid-file failure leaves an un-replayable state because `make migrate` doesn't wrap individual files in a transaction. Migrations 31–35 use `IF NOT EXISTS` consistently — the regression is in earlier files.
- m000003 (`source_documents_identity`) does a `DELETE FROM source_documents` to dedupe before tightening a unique index. **Destructive and not reversed by `.down.sql`.**

### Query-perf
- `GetControlPlaneOverview` (`research/operator_control.go:915-943`) has **27 correlated subselects** in one round-trip, wrapped in 15s `SingleValue` cache with broker-driven invalidation on 8 topics. Working as intended.
- **`GetControlPlaneMetrics` (`research/metrics.go:37`) is uncached.** Four queries per call including `PERCENTILE_CONT` over `llm_runs` for the last 24h. Grows linearly with `llm_runs` cardinality. **Wrap in a `SingleValue` cache.**
- List queries at `operator_control.go:792-797,867-872` use per-row correlated subselects to look up target labels across `research_threads`, `proposals`, `experiments`, `discovery_tasks`. Bounded by limit (≤100) but a `LEFT JOIN` would be cheaper.

### Audit-trail gaps
- These admin-token-gated write endpoints **never write an `audit_events` row**: `TriggerArxivIngest`, `TriggerDiscoverySync`, `RunScout`, `RunArchitect`, `RunArchitectThreadPlan`, `RunReview`, `RunCouncil`, `RunStrategicCouncil`, `RunEngineerDispatch`, `RunEngineerSync`, `RunChronicler`, `RunTasteBacktest`, `RunTasteComparison`, `RunTasteConvergence`, `RunTasteOutcomeBackfill`, `RunTasteInternalConsistency`, `RebuildManifest`, `RunMemoryEmbedding`, `HydrateResearchItemFullText`, and most critically **`IssueAdminToken`** and **`RevokeAdminToken`** (`handlers_admin_tokens.go:32,70`).
- All audit calls are inside the success branch — failure attempts leave no trail.

### Other
- pgvector dimensionality is consistent (1536 in m000001, `memory/service.go:16`, embedText, encodeVectorLiteral).
- No SQL injection risk in scope; all user-data flows through `$N` positional parameters.

---

## 5. Engineer & compute path (`internal/{engineer,workspace,ingest,discoverymesh,discoverysources,manifests,providers/{modal,local_python,mock}}`)

### Run lifecycle (high severity)
- **Modal** (`providers/modal.go`):
  - `GetRun` takes `ctx` but the receiver uses `_ context.Context` — caller cancellation dropped (`:317`).
  - `waitForCompletion` calls `run.process.Wait(context.Background())` (`:459`).
  - `syncOutputs` reads remote files with `context.Background()` (`:487,495`).
  - `copyProcessStream` goroutines (`:298-299`) never read context — they block on `io.Copy` for the life of the process.
  - Early-return paths between `:253` and `:296` can orphan a sandbox if registration fails after `Sandboxes.Create`.
- **local_python** (`providers/local_python.go`):
  - `:102` discards caller ctx with `runCtx := context.Background()`; then creates a separate timeout ctx and stores `cancel` only on the error path (`:114` `_ = cancel`) — **timeout context leaks** until natural deadline on success.
  - `GetRun` (`:157`) and `CancelRun` (`:206`) ignore caller ctx via `_ context.Context`.
  - `CancelRun` sends SIGTERM only (`:219`) with no SIGKILL escalation; a process that ignores SIGTERM stays `"running"` forever.
  - `CancelRun` does not update `run.status` / `run.finishedAt`; relies on `waitForCompletion` (which may never wake).

### Workspace materialization
- `engineer/workspace.go:53-186` builds `.data/workspaces/{experiment.ID}/{run.ID}/` — matches the doc.
- **No ID validation** (no `..`, no path separators, no absolute paths). The v2 package (`workspace/paths.go:66 validateIDSegment`) has this, but v1 doesn't.
- **No cleanup** in `Cancel`, `recordRunFailure`, or fallback paths — disk leak.
- `copyDir` (`:268`) stacks `defer file.Close()` inside the WalkDir callback; for a large template, every fd stays open until the walk completes.

### Discovery sources
- `discoverysources/service.go:287-303` runs all sources in parallel goroutines **with no concurrency limit and no rate limiter**.
- Every source client treats non-200 as fatal: `github/client.go:75-77`, `openalex/client.go:70-71`, `huggingface/client.go:73-74`, `arxiv/client.go:64-65`. No Retry-After parsing, no exponential backoff. Unauthenticated GitHub access will trip its 60-req/hr cap immediately.

### Dormant code
- **`internal/workspace/` (engineer v2 scaffolder) is not wired into anything.** Only references are inside the package, `engineer-critic-harness-plan.md`, and its own tests. The legacy `internal/engineer/workspace.go` is still the production path (`engineer/service.go:857`). v2 has ID validation + git init + AGENTS.md generation; v1 has none. Plan a cutover before more v2 features land.

### Secret hygiene
- No `OPENAI_API_KEY` / `ANTHROPIC_API_KEY` / `MODAL_TOKEN_SECRET` ever passed to `slog`/`fmt.Print`/`Errorf` under `providers/`, `engineer/`, or `llmtrace/`. Clean.
- `local_python.go:121-124` injects `spec.Environment` into `cmd.Env`; raw secret values placed there would leak into `/proc/<pid>/environ`. Contract concern (use `SecretRefs`), not a code bug.

---

## 6. Operator frontend (`web/`)

### Critical / correctness
- Single root `ErrorBoundary` (`components/layout/root-layout.tsx:14`); no per-section boundaries — a child crash in council or dashboard blanks the entire screen.
- Many error-load branches render raw English (`"Failed to load proposal"`) instead of using `formatApiError`: `routes/proposals/index.tsx:206`, `routes/experiments/$experimentId.tsx:133`, `routes/threads/index.tsx:160`, `routes/manifests/$manifestId.tsx:218`, `routes/memory/index.tsx:132`, `routes/artifacts/$artifactId.tsx:63`. Only `admin-tokens` uses `formatApiError`.
- `runAction(key, endpoint, ...)` in `experiments/$experimentId.tsx:200` relies on the api-client regex (`/cancel|pause|rerun`) to inject `X-Operator-Token`. A future caller passing a non-matching path silently skips auth. Fragile.
- Dashboard (`routes/dashboard/index.tsx:54-88`) fires 4 parallel queries + N per-row `useQueries`; per-row keys (`['experiments', 'detail', id, 'dashboard']`) don't share with experiment-detail page (`['experiments', 'detail', id]`), so navigation misses cache.
- `admin-tokens` route has **no live-subscription**; revocations from another operator only show after manual refresh, and the server doesn't publish an `operator_tokens` topic anyway.

### Schema drift
- `ProposalDetailSchema` (`lib/schemas/proposals.ts`) does not declare `backlog_item`, `parent`, `supersedes`, `child_revisions`, or the full `Experiment`/`Report` arrays that the backend returns in `research/thread_programs.go:135-144`. `.passthrough()` accepts them but the UI loses type safety.
- `ProposalRecordSchema` missing `parent_proposal_id`, `supersedes_proposal_id`, `backlog_item_id`, `success_criteria_json` from migrations 31–36.
- **`lib/schemas/metrics.ts` is never imported** — verified by grep. `/api/v1/admin/metrics` has no UI surface.

### Test coverage
- 23 test files / **77 tests** confirms CLAUDE.md's claim.
- No tests for `admin-tokens` (token issuance + revoke — security-critical), `api-client.ts` itself, `telemetry.ts` rate-limit window, or `router.tsx` route table.
- `error-boundary.tsx` has no test covering the `reportClientError` side effect.

### Polish
- Many routes still use raw `fetchApi` (dashboard, council, discovery, entities, experiments list, jobs list, llm, manifests list, memory, proposals siblings, research, taste list, artifacts list). Schemas already exist — migrating to `fetchApiParsed` would surface backend drift at the fetch boundary instead of at render time.
- `format.ts:62-72 API_ERROR_MESSAGES` is missing common codes: `unauthorized`, `forbidden`, `validation_error`, `provider_run_expired`, `conflict`. Users see raw codes.
- A11y: unlabeled inputs/selects at `routes/memory/index.tsx:63`, `components/ui/filter-bar.tsx:61`, `routes/audit/index.tsx:239`, `routes/llm/index.tsx:431`.
- Clickable rows at `routes/experiments/index.tsx:134-141` only handle Enter, no Space and no `role="button"`. Compare to dashboard rows which are correct.

---

## 7. DevOps, CI, docs

### Doc-vs-code drift (in `CLAUDE.md`)
- **L68**: "migrations 000001–000029" + the m000030 sidebar → reality is **000001 through 000036**. README.md:9 is also stale.
- **L79**: "If `OPERATOR_ADMIN_TOKEN` is unset entirely, admin routes stay open for backward compat" → **wrong**. `httpserver/router.go:32-44` fails closed with `503 admin_token_not_configured`.
- **L70**: seed truncates "13 operator-visible tables" → reality is **23** (`scripts/seed.sql:14-39`). README.md:10 is correct.
- **L8-25 Makefile section** omits three real targets: `migrate-audit`, `test-db-integration`, `web-install`.

### CI risks
- `make ci` runs `fmt lint test web-lint web-test` — but `.github/workflows/test.yml` re-implements the steps inline and adds `tsc -b`, `go build ./...`, and a `go mod tidy` cleanliness check. **Local `make ci` will pass while remote fails.** Either teach `make ci` to call the same steps or have CI call `make ci`.
- `make fmt` mutates files; running it as part of `make ci` (Makefile:29) silently fixes drift locally instead of failing — CI catches gofmt diff, local doesn't.
- `e2e.yml` applies migrations by globbing `migrations/*.up.sql` directly (`:86-89`) rather than `make migrate` / `./scripts/migrate.sh`, so it bypasses the audit path.
- Workflow action versions are inconsistent: `test.yml` pins `actions/checkout@v4` + `setup-go@v5`, `e2e.yml` pins `@v5` + `@v6`.

### Repo hygiene
- Three large pre-build planning docs at repo root (`automated-research-lab-spec.md`, `automated-research-lab-implementation-plan.md`, `automated-research-lab-technical-design.md`) are still linked from `README.md:107-109` as authoritative. Sibling docs already live in `docs/archive/`. **Move to `docs/archive/`** — the source of truth is the running code + `CLAUDE.md`.
- `operator-qa-report-2026-04-17.md` should join its 04-16 predecessor in `docs/archive/`.
- `README.md:81,84,87,231` contain absolute paths from a developer's laptop (`/Users/hrishihari/Projects/AutoLab/...`) for the Browser Use worker, allowlists, requirements, and a `scout-mesh-vision` link. Fix to repo-relative. The `scout-mesh-vision` link itself is broken (the file lives at `docs/archive/`).
- `README.md:107` links `automated-research-lab-spec.md` etc. as "Docs" while the same section header (line 105) says "Pinned design docs under `docs/archive/`". Internally inconsistent.
- No committed secrets; `.gitignore` excludes `.env` and `web/.env.local`.

---

## 8. Top 10 recommended fixes, ranked

1. **Persist failed LLM runs.** Use `providers.AnalysisCallFromError` on every error branch in scout/architect/reviewer/council/strategic and call `llmtrace.Persist` with `status="failed"` plus the captured `AnalysisCall`. Reference: existing usage in `taste/build4.go:450`.
2. **Fix context propagation in `local_python` and `modal`.** Replace `_ context.Context` with the named ctx parameter; use the caller ctx for `Wait`, `readRemoteFile`, and `process.Wait`. In local_python, escalate to SIGKILL after a configurable grace period.
3. **Write `audit_events` rows from `IssueAdminToken` / `RevokeAdminToken`** (and on every admin-write failure path). Use `OperatorNameFromContext(ctx)` so attribution survives.
4. **Normalize confidence at every emit boundary.** Apply `confidencepkg.Normalize` in `strategic/service.go:711` before `UpsertStrategicCouncilVote`, in `reviewer/service.go:455-471` before `LitePolicy.Evaluate`, and in `scout/service.go:519,628` before persisting.
5. **Cache `GetControlPlaneMetrics`** with the same `SingleValue` pattern as `GetControlPlaneOverview`. 30s TTL is fine — the dashboard already polls.
6. **De-dup scheduler workflow runs.** Switch `strategic/scheduler.go:34` and `taste/scheduler.go:52-66` to `CreateUniqueWorkflowRun` (architect already does this).
7. **Update `CLAUDE.md`** for migration count (29 → 36), the admin-route fail-closed behavior (L79), and the seed table count (L70). Move the three root planning docs to `docs/archive/`.
8. **Make `make ci` match GitHub Actions:** add `tsc -b`, `go build ./...`, and `git diff --exit-code` after `go mod tidy`. Or have CI call `make ci`.
9. **Add rate limiting + 429/5xx retry to discovery sources.** Token bucket per host; respect `Retry-After`.
10. **Return `ErrProviderRunNotFound` from `local_python` and `mock`** for the "not found" path so the engineer-sync recovery (`failure_class="provider_run_expired"`) works uniformly.

---

## 9. Major feature proposal — Operator Action Center

### Problem
AutoLab is now generating structured failure diagnostics for every workflow run (migration 000029 added `failure_class`, `failure_stage`, `retryable`, `recommended_operator_action`) and per-operator attribution (migration 000030 added `operator_tokens`). Neither surface is meaningfully exposed in the operator UI today:
- The dashboard shows aggregate queue depth but doesn't bucket failures by `failure_class`.
- The Audit page (`web/src/routes/audit/index.tsx`) lists events but doesn't group by operator or by remediation action.
- `recommended_operator_action` is captured by code but is never displayed in the experiment-detail or workflow-run views.
- Re-running a failed experiment goes through the API but the UI has no "triage queue" — operators have to know which IDs to look up.
- `IssueAdminToken`/`RevokeAdminToken` have no audit trail (today's P0 finding), so even the security story is incomplete.

The audit findings make it clear that the **observability of operator-relevant state is the limiting factor on AutoLab's reliability** — not pipeline correctness per se. The infrastructure is there; the surface area to act on it isn't.

### Proposal
Build an **Operator Action Center** route at `/operations` that becomes the single entry point for an on-call operator:

1. **Triage queue panel** — A live-updating list (driven by the `experiments` / `jobs` / `council` topics) of every run currently in a `failed` / `paused` / `awaiting_council` state, **bucketed by `failure_class`** (`provider_run_expired`, `template_error`, `analysis_timeout`, `budget_exceeded`, …). Each row shows: target name, `failure_stage`, `recommended_operator_action`, time-since, last operator to touch it, and one-click buttons for the recommendations (`rerun`, `pause`, `escalate to council`, `mark as won't-fix`).
2. **Recommendation engine** — A small Go service (`internal/operations/`) that joins `experiment_runs`, `workflow_runs`, `council_escalations`, and `audit_events` to produce a per-row "next best action" with a confidence. For most cases this is just surfacing `recommended_operator_action` from migration 000029; for chained failures it can suggest "third consecutive `provider_run_expired` — rotate Modal token" instead of another rerun.
3. **Operator activity timeline** — Per-row collapse showing the audit trail (when the audit-trail gaps from §4 are fixed). Operators can see exactly who paused something, why, and what happened next.
4. **Cost / SLA timers** — Every triage row carries a budget tag (from `experiment_run.cost_cents`) and a wall-clock SLA (configurable). Rows flip from yellow → red as they age past SLA. This pulls double duty for FinOps.
5. **Bulk operations** — Select 10 stuck runs with the same `failure_class` and one-click rerun them all. Operator attribution is automatic via `OperatorNameFromContext`.

### Why now
- The data model is ready — migrations 29 and 30 have been live for several weeks but are essentially invisible to operators.
- It directly addresses two of today's P0 findings (audit events on token endpoints, audit events on failure paths) by giving them a place to be displayed.
- It is the natural foundation for an autonomous-remediation phase later (e.g. auto-rerun on `provider_run_expired` if `retryable=true` and `attempts < 3`).
- It maps cleanly onto the existing UI patterns: TanStack Query + `useLiveSubscription`, `fetchApiParsed`, glass-UI cards. No new tech.

### Rough scope (1–2 sprints)
- Backend: a single new endpoint `GET /api/v1/operations/triage` returning the triage queue (paginated, filterable). Reuses `research/operator_control.go` patterns. New `internal/operations/` package with the recommendation engine. New migration for any "won't-fix"/"acknowledged" status. Cached via `SingleValue` like the dashboard.
- Frontend: one new route `/operations` with three sub-tabs (Active, Acknowledged, History). Live-subscribed. Bulk-select pattern.
- Plumbing: fix the audit-event gaps from §4 (they pay for themselves the moment this view ships).
- Tests: triage-queue handler test, recommendation-engine unit tests, route smoke test.

### Out of scope for v1
- Auto-remediation (no policy executor yet — operators still click).
- Custom rules editor.
- Slack/PagerDuty alerts (can be added once the triage feed exists).

---

*Generated by daily audit on 2026-05-13. Branch: `claude/happy-franklin-WIeAE`.*
