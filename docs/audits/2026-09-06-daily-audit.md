# AutoLab Daily Audit — 2026-09-06

**Reviewer:** automated audit routine (5 parallel domain reviews)
**Head commit:** `a1afd1e` (Merge PR #14 — engineer-v2-slice4c-signal-lifecycle)
**Scope:** entire repository — Go backend (`internal/`, `cmd/`), operator UI (`web/`), migrations (`migrations/`), CI/testing, and security posture.
**Local gate status:** `make lint` ✅ · `go test ./... -short` ✅ (46 packages) · `npm run lint` ✅ (0 err, 22 warn) · `npx vitest run` ✅ (91/91) · `go mod tidy` clean · Playwright not run.

---

## 1. Executive summary

The repository is in a broadly healthy state — every automated gate passes locally, the schema evolves in tight, reversible migrations, and the operator UI is cohesive under TanStack Router with a shared error envelope and WebSocket-driven cache invalidation. The rough spots concentrate around the newer engineer-v2 / opencode / MCP surface (three real concurrency hazards) and around a set of security-adjacent seams that were built for the local single-operator case and haven't yet been hardened for shared deployment.

Three findings sit at the top of the list and are worth fixing this week:

1. **Send-on-closed-channel panic in `mcpserver.SignalBus.Publish`** ([`internal/mcpserver/signal_bus.go:100-112`](../../internal/mcpserver/signal_bus.go)). A race between `Release` (closes the channel) and `Publish` (sends into it) will panic the recovered HTTP handler and silently drop the signal.
2. **MCP session bearer token is never verified** ([`internal/mcpserver/session.go:44-47`](../../internal/mcpserver/session.go)). The `session:<id>:<opaque>` scheme uses only the UUID portion for lookup; the opaque suffix is discarded. Anyone with network reach + a live session UUID can invoke every MCP tool as that session.
3. **LLM-emitted `command []string` reaches `exec.CommandContext`** ([`internal/engineer/spec.go:82-85`](../../internal/engineer/spec.go) → [`internal/providers/local_python.go:117`](../../internal/providers/local_python.go)). Only a length check gates it — no binary allowlist. Human approval is the sole backstop; the approval UI does not surface the resolved argv today.

The rest of the report enumerates domain findings, with concrete file:line citations, severity, and a short failure scenario for each.

---

## 2. Backend (Go)

### Correctness & concurrency

| Sev | Finding | Location |
|----|--------|-----|
| HIGH | Send-on-closed-channel panic in `SignalBus.Publish` — `Release` can close the channel between the reader's RUnlock and the select send. Failure: operator kills a session at the moment opencode calls `autolab_declare_ready_for_review` → panic (recovered) + lost signal. | `internal/mcpserver/signal_bus.go:100-112` |
| HIGH | Data race on `localPythonRun` / `modalRun` state (`status`, `finishedAt`, `costCents`, `failureSummary`) — reads unlocked in `GetRun`, writes locked in `waitForCompletion`. Would trip `go test -race`; in practice can defer post-run critic hand-off by one poll interval. | `internal/providers/local_python.go:157-204`, `internal/providers/modal.go:317-352,458-485` |
| HIGH | `local_python.LaunchRun` timeout `cancel` only fires on error return — successful launches leak the timer + ctx node until the 45-min deadline. | `internal/providers/local_python.go:102-115` |
| MED | `ErrProviderRunNotFound` contract is only honored by `modal`; `local_python` returns a plain formatted error, so engineer sync's `provider_run_expired` recovery never fires for local runs. | `internal/providers/local_python.go:160` |
| MED | Dispatcher `Stop()` can block on placeholder session `done` channel if `prepareSession` errors between `reserveExperiment` and `runSupervisedSession`. Bounded by ctx, but slows shutdown. | `internal/engineer2/dispatcher.go:134-154,316,332` |
| MED | `SignalBus.Register` silently returns the existing channel on double-register; the dispatcher currently double-registers via `attachPostRunChannel` → confused logic even if effect is benign. | `internal/mcpserver/signal_bus.go:58-60`, `internal/engineer2/dispatcher.go:329`, `supervisor.go:110` |
| LOW | `excludeVenvFromGit` idempotency: `Contains("\n.venv/\n")` misses a `.venv/` line as first content of a file. Duplicates are harmless to git. | `internal/engineer2/dispatcher.go:531-548` |

**Cleanup contexts everywhere use naked `context.Background()`** for post-error store writes (e.g. `internal/engineer2/session.go:193-273,777-820`, `supervisor.go:326-337`) with no timeout — a slow DB can wedge the supervisor. Wrap in `context.WithTimeout` like `killSession` does.

**`sdkModalClient.syncOutputs` / `waitForCompletion`** call `context.Background()` for remote reads with no timeout (`internal/providers/modal.go:459,495`).

### Provider design

Six `AnalysisProvider` backends now satisfy the same 8-method surface; the interface is starting to feel wide but no consumer switches on type. `ComputeProvider.PauseRun` is on the interface even though every real backend returns `ErrPauseUnsupported` — the `ProviderCapabilities.SupportsPause` gate exists but callers must still know to check. Neither `local_python` nor `mock` has a table-of-providers test that asserts the `ErrProviderRunNotFound` sentinel is emitted.

### Complexity hotspots

Files >800 lines to consider splitting on the next touch:

- `internal/research/discovery_mesh.go` 2 105
- `internal/engineer/service.go` 1 672 (transitional — being subsumed by `engineer2`)
- `internal/strategic/service.go` 1 623
- `internal/research/manifest_context.go` 1 314
- `internal/app/app.go` 1 359
- `internal/providers/openai_analysis.go` 1 202
- `internal/providers/mock_analysis.go` 1 175 (mock size is out of proportion to real backends)
- `internal/engineer2/session.go` 1 063 (would split cleanly into `session.go` / `iteration.go` / `budget.go` / `terminate.go`)

Duplicated `defaultString`/`firstNonEmpty`/`deref`/`stringPtr` helpers across `engineer2/dispatcher.go`, `providers/modal.go`, `engineer2/session.go` — worth an internal `helpers` package.

### Build & dependency hygiene

`go.mod` is small (10 direct deps), Go 1.25.5, `go mod tidy` produces no diff. `ledongthuc/pdf` pinned to a Sept-2025 pseudo-version — annual review is enough.

**Recommendation:** add `make test-race: go test -race -count=1 ./...` to catch the two data races and any regressions.

---

## 3. Frontend (React / TanStack)

### Correctness

| Sev | Finding | Location |
|----|--------|-----|
| HIGH | Inverted ternary on Manifests hero — `manifest.summary ? stableHeadline : trimManifestSummary(manifest.summary)`. Rebuilt current-global manifests render the placeholder. | `web/src/routes/manifests/index.tsx:407` |
| HIGH | `experiments` schema uses `.record(z.string(), z.unknown()).optional()` for `metrics` / `provider_metadata` / `spec`; server emits `null` for empty `json.RawMessage`. Zod rejects `null`, so any run with no metrics blob renders the detail-page fallback ("Failed to load experiment"). Fix: `.nullish()`. | `web/src/lib/schemas/experiments.ts:29-30`; server: `internal/api/handlers_experiments.go:195-241` |
| HIGH | Raw `fetch('/api/v1/artifacts/…/content')` bypasses `fetchApiParsed` — loses shared envelope decoding, will 401 opaquely if the endpoint ever moves under the admin gate. | `web/src/routes/artifacts/$artifactId.tsx:46-49` |
| MED | Jobs summary walks up to 4 000 rows (20 × 200) on every live event because `useLiveSubscription` invalidates the `['jobs']` prefix. Belongs on `/control-plane/overview` or a `?count=true`. | `web/src/routes/jobs/index.tsx:103-184` |
| MED | `useLiveSubscription` in `lib/live-updates.tsx:221-298` reassigns `socketRef.current` before closing the previous socket — StrictMode double-mount can leak an instance in dev. Two lint warnings (lines 319, 433) point at the same pattern. | `web/src/lib/live-updates.tsx` |
| MED | `experiments/$experimentId.tsx:116` reads `exp!.proposal_id` inside a dependent queryFn — safe today, but a cache eviction between guard and call would crash. | `web/src/routes/experiments/$experimentId.tsx:116-125` |
| LOW | `LiveBadge` "Updated Xs ago" doesn't tick; only advances on unrelated re-renders. | `web/src/components/ui/live-badge.tsx:47` |
| LOW | Audit page shows loaded-row count as "events recorded", not total. | `web/src/routes/audit/index.tsx:75-78` |

### API-boundary discipline

Zod runs on ~10 detail endpoints. ~39 sites still use `fetchApi<X>()` as a type assertion — every dashboard/entities/council/taste/discovery list is one of them. `admin-tokens/index.tsx:21-27` does `postApi<unknown>` + manual `safeParse` — reasonable but inconsistent. There is no `postApiParsed` in `api-client.ts`; adding one would close the gap.

### Live updates

Broker plumbing is sound and covered by `lib/live-updates.test.tsx`. Two concerns:

- **Over-invalidation via prefix keys** — dashboard invalidates `['experiments']` on any experiment mutation, thrashing list/detail/entities. Same shape on proposals invalidating `['manifests']` and `['audit']`.
- **Under-invalidation on `admin-tokens`** — no `useLiveSubscription`; simultaneous issuance from two operators is invisible until manual refresh.

### Error handling & UX

`ErrorBoundary` sits at the outer `Outlet` with `key={pathname}`, so route changes reset it and `reportClientError` posts to `/client-errors`. But detail routes render bespoke coral-text error states with no retry (`experiments/$experimentId.tsx:131-138`, `threads/index.tsx:160-172`, `artifacts/$artifactId.tsx:63-72`, `manifests/$manifestId.tsx:218-229`, `jobs/$jobId.tsx:177-186`) — the boundary's retry affordance is unreachable from these pages because `useQuery` doesn't `throwOnError`.

Admin-token misconfiguration surfaces only as a dev-console warning + generic mutation error text. No dedicated banner.

### Component reuse & a11y

`SectionLabel` is redefined in 5 route files (`dashboard`, `discovery`, `taste`, `jobs/$jobId`, `council`). `FilterChip`/`InlinePillGroup` re-implemented across `jobs`, `research`, `artifacts`, `audit`, `discovery`, `llm`, `taste`, `memory`. The shared `components/ui/filter-bar.tsx` exists but is unused. 81 files use raw `bg-white/{2,3,4,5,6}` overriding the three `.glass-*` utilities.

Accessibility: nav dropdown (`components/layout/nav-bar.tsx:103-135`) has no `aria-expanded`/`aria-controls`/`aria-haspopup`, doesn't close on Escape, and `admin-tokens` is not listed in it at all (URL-only). Row-as-button in `experiments/index.tsx:134-140` is missing `role="button"` / `aria-label` (`jobs`, `dashboard`, `artifacts` get it right).

### Testing

91 vitest cases green. Coverage gaps:

- **`routes/admin-tokens/` has no test at all** — the mutation-heaviest recent surface and it exercises raw-token reveal.
- `routes/engineer-sessions/$sessionId.tsx` untested (list has coverage).
- `lib/api-client.ts` has no direct test; 401-warning branch is untested.
- `lib/telemetry.ts`, `lib/use-cursor-query.ts`, `components/error-boundary.tsx` untested.

22 `react-hooks/exhaustive-deps` warnings, most `const items = data?.items ?? []` (fresh identity each render) referenced in `useMemo` deps.

---

## 4. Database & migrations

### Hygiene

38 sequential migrations, matching up/down pairs, most guarded with `IF (NOT) EXISTS`. Slice-1 engineer migrations (000031–000038) all add columns with `NOT NULL DEFAULT '...'` or nullable — no table rewrite in PG11+.

- **Dangerous down migration:** `migrations/000038_git_artifact_kinds.down.sql:3-4` does unconditional `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')` before restoring the check. A downgrade drops user data with no warning.
- Migrations 000015 / 000019 / 000020 / 000028 / 000031 each `DROP CONSTRAINT` + `ADD CONSTRAINT` on `workflow_runs.workflow_kind` — every new pipeline stage forces this edit. Consider a `workflow_kinds` lookup table or a `citext` domain.
- **Missing hot-path index:** `llm_runs.workflow_run_id` (used in `internal/research/operator_control.go:807-811,882-886` and every workflow-run listing). Only `idx_llm_runs_created_at` exists. Add `CREATE INDEX idx_llm_runs_workflow_run_id ON llm_runs (workflow_run_id) WHERE workflow_run_id IS NOT NULL`.
- `applyMigrations` in `internal/testdb/testdb.go:251` runs only the ups; migrations 000002–000030 have no reversal test.

### Schema

- **Orphan risk in `discovery_entries`** (`migrations/000001_initial.up.sql:244-255`) — three nullable FKs with `ON DELETE SET NULL`, no CHECK requiring at least one populated.
- **Orphan risk in `manifests`** (`migrations/000001_initial.up.sql:272-283`) — thread-scope rows use `ON DELETE SET NULL`; deleting a thread produces a `scope='thread' AND thread_id IS NULL` row that violates the partial unique index.
- 103 JSONB columns, **zero CHECK constraints** on shape. Shape guarantees live only in Go structs + zod. Consider at least `jsonb_typeof(...) = 'object'` on load-bearing columns (`proposals.execution_plan`, `experiment_runs.config`, `workflow_runs.input_payload/output_payload`).

### Query patterns

- **The 30-subselect operator overview** lives at `internal/research/operator_control.go:915-943` — 27 correlated `SELECT COUNT(...)` subselects across 12 tables. Rewrite as ~8 aggregations with `FILTER`:
  ```sql
  SELECT
    COUNT(*) FILTER (WHERE status='under_review'),
    COUNT(*) FILTER (WHERE status='council_required')
  FROM proposals; -- one scan, two values
  ```
  Do the same for `experiment_runs` (5→1), `discovery_tasks` (3→1), `manifests` (3→1), `research_items` (2→1), `strategic_council_sessions` (2→1). Or materialize as `control_plane_overview_mv` refreshed by broker.
- **Real N+1** at `internal/research/thread_programs.go:246` — per-iteration `INSERT` inside a tx. Same shape at `internal/research/store_memory.go:118`. Both trivial `pgx.CopyFrom` wins.
- **Missing partial index** for `ListEngineerSyncCandidates` (`internal/research/store_experiments.go:467`): filters `provider_run_id IS NOT NULL AND <> ''` with no support.
- **Check-then-insert race** at `internal/research/store_proposals.go:129-249` — two concurrent `CreateProposal` calls can both miss the active row and both attempt INSERT; loser gets a generic PG error. Rewrite as `ON CONFLICT ON CONSTRAINT idx_proposals_active_source_unique DO NOTHING RETURNING …`.

### Overview cache

Broker-driven invalidation (`internal/api/handlers_admin.go:99-137`) covers 8 topics but **`TopicTaste` is not in the map** — the taste tiles on the overview stale for up to 15 s. Fix: add `"taste": {}`.

Convention "every mutation publishes on `TopicControlPlane`" is not enforced anywhere. `SetExperimentRunGitMetadata` (`internal/research/store_experiments.go:599`) mutates `experiment_runs` without publishing; harmless today but the pattern is fragile.

### pgvector

Single `ivfflat` index with no `lists=` tuning (defaults to 100). For 1 536-dim OpenAI embeddings, HNSW is a better long-term default:
```sql
CREATE INDEX CONCURRENTLY idx_memory_chunks_embedding_hnsw
  ON memory_chunks USING hnsw (embedding vector_cosine_ops)
  WITH (m=16, ef_construction=64);
```
`ListMemoryEmbedCandidates` only finds docs missing chunks — nothing re-embeds when `extracted_text` changes.

### Integration-test coverage

`internal/testdb` is a solid harness gated by `AUTOLAB_RUN_DB_INTEGRATION=1`, but the following store files have **zero** round-trip tests: `operator_control.go` (dashboard!), `strategic_council.go`, `discovery_mesh.go`, `store_proposals.go`, `store_experiments.go`, `store_scouts.go`, `store_research.go`, `store_manifests.go`, `store_memory.go`, `store_discovery.go`, `store_versions.go`, `workflow_runs.go`, `manifest_context.go`, `taste_build4.go`, `taste_calibration.go`, `thread_programs.go`, `council_escalations.go`, `council_votes.go`, `scout_candidates.go`.

---

## 5. Security

### Admin-token surface (mostly clean)

`internal/httpserver/router.go:194-231` gates every `/admin/*` write, `/experiments/{id}/{cancel,pause,rerun}`, and `/admin/tokens*`. DB token path uses sha256 + `subtle.ConstantTimeCompare` (`internal/research/operator_tokens.go:52-160`); env fallback also constant-time (`internal/api/auth_validator.go:36`). Issuance returns the raw token exactly once and logs only metadata (`internal/api/handlers_admin_tokens.go:62-65`).

**Soft-fail worth hardening for prod:** `router.go:195` only installs the middleware when `adminToken != ""`. A production deploy that forgets to set `OPERATOR_ADMIN_TOKEN` leaves admin routes wide open with no warning. Recommend refusing to boot admin routes ungated when `APP_ENV != "development"`.

**CORS bug:** `internal/httpserver/router.go:83-97` allows only `Content-Type` and `Authorization`. The frontend sends `X-Operator-Token` on every admin write — browser preflights strip it unless the Vite dev proxy makes calls same-origin. Add `X-Operator-Token` to `AllowedHeaders`.

### Compute-provider sandboxing

- **HIGH — LLM-controlled argv reaches `exec`:** `internal/engineer/spec.go:82-85` accepts `estimate.Command []string` from the architect's `compute_estimate` JSON. `internal/engineer/policy.go:50-52` only checks length ≠ 0. `internal/providers/local_python.go:117` runs it. `resolveCommandBinary` only rewrites literal `python`/`python3`. Human approval is the sole backstop — verify the operator UI renders the exact resolved command before "Approve".
- **HIGH — MCP bearer token opaque half never verified:** `internal/mcpserver/session.go:44-47` + `session_helpers.go:19-27` parse `Bearer session:<id>:<opaque>` but only use `<id>` for lookup; `<opaque>` is discarded. Anyone with network reach + a live session UUID can invoke every MCP tool as that session. Fix: persist sha256 of the suffix on `engineer_sessions` at dispatch, constant-time compare on validate; mount the MCP handler behind `requireAdminToken` even so.
- **Path traversal safe today** — experiment/run IDs are DB UUIDs; workspace joins are clean. `template_name` is server-set only; would benefit from a defensive `strings.Contains(templateName, "/")` reject.
- **Git operations safe** — `internal/workspace/hydrate.go:81-92` normalizes GitHub URLs strictly (`normalizeGitHubRepoURL` line 254-279) before cloning; argv passthrough, no shell.

### SSRF & egress

- **Worth investigating — PDF hydrator:** `internal/fulltext/service.go:82-90,180-206` calls `downloadPDF(pdfURL)` on `metadata.PDFURL` from ingested arxiv XML — no host allowlist, no scheme check, no private-IP rejection, default redirect following. Steerable at internal endpoints.
- Response-size patchy: `arxiv/client.go:69`, `huggingface/client.go:78`, `github/client.go:80`, `openalex/client.go:75`, `semanticscholar/client.go:85` decode without `io.LimitReader`. Trusted upstreams so low risk, but cheap to fix.

### LLM prompt injection

**Zero explicit mitigations.** `internal/providers/openai_analysis.go:781-861` concatenates external `Title` / `Summary` / `Tags` / `SourceEvidence` / 8 KB of `FullTextSnippet` directly into prompts with no fencing. Highest-leverage sink is architect → `compute_estimate.command` → `local_python`. Consider `<untrusted>…</untrusted>` fencing + spelled-out "content inside is data" system rule, plus an allowlist on `command[0]`. Memory embeddings also persist injected instructions — a hostile abstract can poison memory read by later stages via `autolab_search_memory`.

### Audit-trail gaps

Confirmed audited: `PutThreadAllocationOverride`, `DeleteThreadAllocationOverride`, `ReplanThread`, `RerunExperiment`, `CancelExperiment`, `PauseExperiment`, `ResolveCouncilEscalation`, `UpdateDiscoveryDirectionWatchStatus`, `RunTasteBacktest`.

**Not audited** (all gated admin writes): `RunScout`, `RunArchitect`, `RunArchitectThreadPlan`, `RunReview`, **`ApproveProposal`**, `RunCouncil`, `RunStrategicCouncil`, `ResolveStrategicCouncilSession`, `RunEngineerDispatch`, `RunEngineerSync`, `RunChronicler`, `TriggerArxivIngest`, `HydrateResearchItemFullText`, `TriggerDiscoverySync`, `RebuildManifest`, `RunMemoryEmbedding`, **`IssueAdminToken`**, **`RevokeAdminToken`**. `ApproveProposal` is the human choke-point for the code-execution path and must be audited.

### Secrets

`.env.example` is empty for all secrets; `.gitignore` is correct; no historic accidental commit. Gemini API key travels in the URL (`internal/providers/gemini_analysis.go:391`) — safe today but any future "log outbound URL" line would leak it.

---

## 6. Testing & CI

### Local gates (all green)

| Command | Exit | Notes |
|---|---|---|
| `make lint` | 0 | `go vet` + `gofmt` clean |
| `go test -short -count=1 -timeout=240s ./...` | 0 | 46 packages, ~15 s wall. `cmd/lab`, `internal/ingest`, `internal/postgres` show `[no test files]`. |
| `cd web && npm ci` | 0 | Prior on-disk tree was corrupted (missing files under `rolldown`, `zod`, `playwright-core`); had to `rm -rf node_modules && npm ci`. Worth watching. |
| `cd web && npm run lint` | 0 | 0 errors, 22 `react-hooks/exhaustive-deps` warnings |
| `cd web && npx vitest run` | 0 | 27 files / 91 tests / 13 s |
| Playwright, `smoke-live-planning`, `smoke-engineer2`, DB integration | not attempted (need live infra) | |

### Go coverage headlines

- **Zero tests:** `internal/ingest/service.go`, `internal/postgres/postgres.go` — both load-bearing.
- **Thin vs. scope:** `internal/scout/service_test.go` 72 lines / 1 079-line service; `internal/reviewer/` 119/623; `internal/chronicler/` 130/521; `internal/opencode/supervisor_test.go` 46/223; `internal/engineer2/dispatcher_test.go` 134/677 (highest-churn / lowest ratio); `internal/engineer2/post_run_test.go` 54/384.
- **Substantial:** `internal/research/` (11/28), `internal/workspace/` (8/9), `internal/providers/` (8/17 but the important ones), `internal/api/` (5 files including live + auth + redact), `internal/architect/`, `internal/council/`, `internal/taste/`, `internal/config/`.
- **Build-tagged e2e** (`internal/engineer2/e2e_test.go`) requires `opencode` + real OpenAI + `AUTOLAB_RUN_DB_INTEGRATION=1` — never runs in CI.

### Frontend coverage

91 vitest passes. Gaps: `routes/admin-tokens/` (0 tests, security-adjacent), `routes/engineer-sessions/$sessionId.tsx`, `lib/api-client.ts`, `lib/telemetry.ts`, `lib/use-cursor-query.ts`, `components/error-boundary.tsx`. Route tests use `vi.mock` factories via `test/mocks.ts` (`routerMock`, `liveUpdatesMock`, `apiClientMock`) — no MSW; clean for unit scope but the fetch/zod seam isn't verified.

### Playwright

`web/e2e/golden-path.spec.ts` — one file, 7 forgiving smoke assertions. Recent commits (2026-06-08) walked through five "ci: e2e" fixes to stabilize the runner: switched to system Chrome (`PLAYWRIGHT_USE_SYSTEM_CHROME=1`), disabled video capture, dropped `npx playwright install`, disabled engineer sessions in the generic run, `fullyParallel: false`, `workers: 1`, `retries: 2`. Durable enough now, but the flake was papered over by removing capture rather than diagnosed; traces still on first retry.

### CI pipeline

Two workflows: `.github/workflows/test.yml` (`backend` + frontend jobs, Go 1.25.5 / Node 24.x, pinned) and `e2e.yml` (full stack with `pgvector:pg17`, mock providers, `ENABLE_BACKGROUND_JOBS=false`, `ENGINEER_SESSIONS_ENABLED=false`, 35-min timeout).

**Gaps:**

- `make ci` runs `fmt + lint + test + web-lint + web-test`; CI additionally runs `go mod tidy` diff and `npx tsc -b`. Local `make ci` can pass and CI still fail — worth aligning.
- DB integration tests (`internal/integration/*_test.go`, gated by `AUTOLAB_RUN_DB_INTEGRATION`) never run in CI even though `e2e.yml` has Postgres up. Cheap win.
- `make smoke-live-planning` never runs in any workflow — same story.
- Engineer-v2 build-tagged e2e never runs anywhere in CI.

### Flake risk (concrete `time.Sleep`-based sync)

`internal/providers/openai_analysis_test.go:323` (40 ms), `internal/providers/local_python_test.go:77,106` (300/100 ms), `internal/cache/ttl_test.go:44,80`, `internal/research/store_reports_test.go:163,182`, `internal/research/engineer_mcp_test.go:297`, `internal/api/handlers_test.go:498,610`, `internal/api/live_test.go:56,95`, `internal/integration/build3_thread_program_test.go:408`, `internal/integration/build5_operator_control_plane_test.go:237,243`. Convert to polling / `Eventually` helpers before the next CI slowdown flakes them.

---

## 7. Priority follow-ups

Ranked by (severity × ease). None require design work; all can ship as small, standalone PRs.

1. **Fix the `SignalBus.Publish` panic race** — hold `mu.Lock()` in both `Publish` and `Release`; guarantees the close-then-send window can't open. (`internal/mcpserver/signal_bus.go`)
2. **Verify the MCP bearer opaque suffix** — persist sha256 on `engineer_sessions` at dispatch, constant-time compare in `currentEngineerSessionContext`, gate the MCP mount behind `requireAdminToken`. (`internal/mcpserver/session_helpers.go`)
3. **Audit `ApproveProposal`, `IssueAdminToken`, `RevokeAdminToken`** — thread `recordAuditEvent(..., operator_name, target_id)` through each. (`internal/api/handlers_proposals.go`, `handlers_admin_tokens.go`)
4. **Fix the two Manifests + Experiments frontend regressions** — inverted ternary on `manifests/index.tsx:407`; `.nullish()` on `metrics`/`provider_metadata`/`spec` in `lib/schemas/experiments.ts:29-30`.
5. **Add the missing `llm_runs.workflow_run_id` index** and rewrite the 27-subselect overview with `FILTER`. (`internal/research/operator_control.go:915-943`)
6. **Wrap the two provider races and the LaunchRun timer leak** — introduce `snapshot()` methods returning a value copy under `p.mu`; ensure `cancel` runs on the success path. (`internal/providers/local_python.go`, `modal.go`)
7. **Add `TopicTaste` to `overviewCacheInvalidateTopics`** (`internal/api/handlers_admin.go:99`).
8. **Add `X-Operator-Token` to CORS `AllowedHeaders`** and refuse to boot admin routes ungated when `APP_ENV != "development"`. (`internal/httpserver/router.go`)
9. **Guard the PDF hydrator with a scheme+host allowlist** and add `io.LimitReader` on the five decode sites in discovery clients. (`internal/fulltext/service.go`; `internal/ingest/arxiv`, `discoverysources/*`)
10. **Align `make ci` with CI** — add `go mod tidy` diff + `npx tsc -b` targets so a local pass matches CI. Add `make test-race`.
11. **Backfill high-value tests:** vitest for `routes/admin-tokens/`; integration test for `research.operator_control` on a seeded DB; concurrent `errgroup` test exercising the `CreateProposal` race.

---

## 8. Feature spotlight — "Approval Preview" for LLM-generated experiments

The audit surfaced a coherent gap that a single well-scoped feature would close: **the operator UI has no dedicated review surface between "proposal reviewed" and "run launched"** — and the same seam that would make review meaningful (a full render of resolved command, workspace tree, git diff, resource ceilings, and prior critic findings) is exactly what §5's `HIGH` findings depend on for their sole backstop.

### Motivation

- The `local_python` compute provider will execute any argv the architect emits (§5, HIGH). Human approval is the only barrier. Today `ApproveProposal` (`internal/api/handlers_proposals.go`) is a single-click POST; the operator sees the proposal narrative but never sees the exact `command []string`, the resolved binary, or the workspace filesystem the run will inherit.
- Approvals are not audited (§5), so we cannot after-the-fact reconstruct what a human agreed to run.
- Prompt-injection risk (§5) has no mitigations, so any single flowed-through hostile abstract can steer the architect. Requiring a human to look at the resolved artifact is the shortest path to a meaningful defense.
- The `critic` package already produces findings that pair naturally with an approval preview. Today they're rendered on their own page; folding them into the approval flow gives them a decision point.

### Proposed surface

Add `GET /api/v1/proposals/{id}/approval-preview` returning:

```json
{
  "resolved_command": ["python3", "experiments/run.py", "--seed", "42"],
  "resolved_binary_path": "/usr/local/bin/python3",
  "binary_allowlist_status": "on_allowlist",
  "workspace": {
    "template_name": "python_torch_slim",
    "hydration_repos": [{"url": "https://github.com/…", "sha": "…", "clean": true}],
    "materialized_tree": [{"path": "src/train.py", "size": 4123, "sha256": "…"}],
    "venv": {"present": true, "python": "3.12"}
  },
  "compute_estimate": {"cpu": 4, "memory_gb": 16, "gpu": "A100", "wall_minutes": 45, "cost_cents_max": 2400},
  "critic_findings": [{"level": "warn", "summary": "…"}],
  "prompt_provenance": [
    {"stage": "scout", "prompt_version": "v42", "source_urls": ["arxiv:2408.…"]},
    {"stage": "architect", "prompt_version": "v17"}
  ],
  "provenance_hash": "sha256:…"
}
```

New operator screen `/proposals/{id}/approve` renders:

1. **Command panel** — the resolved argv, verbatim, in monospace, with the binary path and allowlist status flagged red/green.
2. **Workspace diff** — file tree with per-file sha, expandable to show diff versus the template baseline. Anything the LLM authored is highlighted.
3. **Resource ceilings** — the exact `compute_estimate` in a table, cross-referenced against operator-set caps.
4. **Critic findings** — the same items the critic page shows, but inline; each finding can be resolved-with-note or must-block.
5. **Provenance trail** — which prompt versions ran, which external URLs seeded the scout, `llm_run` ids for one-click drill-down.
6. **Approve action** — two-step with a required free-text `approval_note`, capturing `operator_name`, `provenance_hash`, and the exact payload rendered.

Server-side, `ApproveProposal` starts recording `audit_events` with `event_type='proposal_approved'`, `payload={proposal_id, approval_note, provenance_hash, resolved_command}`. Add a config `EXPERIMENT_COMMAND_ALLOWLIST` (default `python`, `python3`, `pytest`) that the approval preview validates against; anything off-list requires a second operator confirmation. Adding a `require_dual_control` flag on proposals whose `provenance_hash` doesn't match a prior successful run of the same template would give us a cheap two-human check for high-risk experiments.

### Why now

- Fixes the top two `HIGH` security findings' *practical* impact — an LLM steering `command[0]` to `/bin/sh` will not slip past a screen that literally shows the argv.
- Fills the `ApproveProposal` audit gap in the same PR.
- Rides on infrastructure that already exists — `critic` findings, `llm_runs` provenance, `workspace/scaffolder` hydration output — so it's a UI + one endpoint, not a schema overhaul.
- Establishes a pattern (`GET /…/approval-preview` + explicit note-taking) reusable for the other high-risk admin actions surfaced in §5.

### Scope estimate

~1 backend endpoint (200 LOC), ~1 new route + 4 panels (~600 LOC React), ~2 store queries, one migration to add `approval_note`, `provenance_hash`, `resolved_command` columns to `proposals`. Two vitest specs, one Go integration test, one Playwright happy-path. Roughly a two-day PR for one engineer, and unblocks a genuine security posture improvement rather than adding surface area.

---

*Generated by the daily audit routine. All findings are ranked by concrete failure scenario and cited with `file:line` for one-click review.*
