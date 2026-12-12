# AutoLab Daily Audit — 2026-12-12

Author: automated daily audit (Claude Opus 4.7)
Branch surveyed: `claude/happy-franklin-71t907` at `a1afd1e` (clean tree)
Method: four parallel read-only subagents covering the Go backend, the React frontend, infra/build/migrations/docs, and feature-opportunity scouting.

## TL;DR

Backend and frontend architecture are in good shape. The sharpest issues are integration-edge: the CORS allow-list drops the admin token header the UI sends, the admin-token middleware silently stays **open** when `OPERATOR_ADMIN_TOKEN` is unset (directly contradicting the README), and the "diagnostic" endpoints under `/admin/*` are unauthenticated by design. Secondary pains: a dropped index on `experiments.proposal_id` in migration 000026, 42 fetch call-sites bypassing the zod boundary, a 4 000-row refetch on every jobs live event, and visible doc drift in CLAUDE.md (migration count, seed-table count, missing packages). Suggested major feature for this cycle: a **Chronicler v2** that produces periodic research digests and per-thread summaries — explicitly called out in the spec and roadmap, with zero existing code; backup candidate is a **live cost-governance / kill-switch** service against the `budget_policies` schema that has sat dormant since migration 000001 and now matters because Engineer v2 defaults to Modal dispatch.

---

## 1. Scope and method

Four read-only subagents, in parallel:

| Stream | Coverage |
|---|---|
| Backend Go audit | `internal/`, `cmd/`, provider pattern, auth, broker, DB usage, test coverage |
| Frontend audit | `web/src/` routes, schemas, live updates, admin token handling, perf, a11y |
| Infra / build audit | `Makefile`, `.github/workflows/`, `migrations/`, `docker-compose.yml`, `.env.example`, scripts, docs drift, deps |
| Feature-opportunity scout | `CLAUDE.md`, `AGENTS.md`, spec, implementation plan, roadmap, recent commits, grep for TODO/FIXME/deferred |

Working reports live in the session scratchpad:
- `/tmp/claude-0/-home-user-AutoLab/c134cd21-390f-5f63-b570-14337c599a66/scratchpad/audit-backend.md`
- `/tmp/claude-0/-home-user-AutoLab/c134cd21-390f-5f63-b570-14337c599a66/scratchpad/audit-frontend.md`
- `/tmp/claude-0/-home-user-AutoLab/c134cd21-390f-5f63-b570-14337c599a66/scratchpad/audit-infra.md`
- `/tmp/claude-0/-home-user-AutoLab/c134cd21-390f-5f63-b570-14337c599a66/scratchpad/feature-proposals.md`

---

## 2. Overall health

- Architecture: provider interface pattern (`AnalysisProvider`, `ComputeProvider`) holds; broker-driven cache invalidation works; error envelope (`{code, message, error, details?}`) is consistent in `internal/api/errors.go`.
- Error handling: structured logging via `log/slog` is uniform; cleanup paths are the weak spot (see 3.A.iv).
- Observability: `/admin/live-stats`, `/admin/metrics`, broker drop counters, workflow queue depths are all exported — but gated inconsistently (see 3.A.ii).
- Tests: strong on pure functions (scoring, slug building, format helpers); thin on orchestration loops and provider error paths.
- Docs: AGENTS.md is in sync; CLAUDE.md has drifted; README has an outright incorrect statement about auth fail-closed behavior.

---

## 3. Findings

### 3.A. Critical

| # | Area | Finding | File:line |
|---|---|---|---|
| A.i | Backend / Auth | CORS `AllowedHeaders` omits `X-Operator-Token`. Every admin request from the UI attaches that header; cross-origin preflight will fail outside the Vite proxy (prod, non-proxied dev, cross-port). | `internal/httpserver/router.go:94` |
| A.ii | Backend / Auth | Admin-token middleware is installed **only** when `OPERATOR_ADMIN_TOKEN != ""`. With no token set, `/admin/*` writes are wide open. README.md:27 (and router comment) both state the server "fails closed with 503 admin_token_not_configured." That branch exists in `requireAdminToken` but is unreachable. | `internal/httpserver/router.go:194-197`; docs: `README.md:27` |
| A.iii | Backend / Auth | `/admin/live-stats` and `/admin/metrics` sit outside the admin-token group by design (comment in `handlers_admin.go:154-156`). They expose queue depths, LLM token sums, per-provider latency percentiles, experiment cost cents — operator-sensitive telemetry under an auth-implying prefix. | `internal/httpserver/router.go:180-181` |
| A.iv | Backend / Concurrency | `Broker.Publish` holds `b.mu.Lock()` across the fan-out loop and calls `b.onDrop(id, sub.dropped)` with the lock still held. Any future handler that touches the broker (`Stats()`, `Subscribe()`, another `Publish`) will deadlock. | `internal/live/broker.go:188-202` |
| A.v | Backend / Reliability | `ValidateOperatorToken` swallows non-`ErrNoRows` pgx errors — returns `("", false)`. When Postgres hiccups, every admin request looks like a 401 "invalid token" and nothing is logged server-side. | `internal/research/operator_tokens.go:157-159` |
| A.vi | Backend / Providers | `local_python.go` builds a timeout ctx with `context.WithTimeout(context.Background(), spec.Timeout)` but only `cancel()`s on the error-return path. On the happy path the timer is never released. | `internal/providers/local_python.go:102-115` |
| A.vii | Frontend / Contract | `/api/v1/prompt-versions` leaks Go PascalCase field names. `internal/research/store_versions.go:25` has no `json:` tags; the UI compensates with `normalizePromptVersion` at `web/src/routes/llm/index.tsx:330` reading either shape. | `internal/research/store_versions.go:25`; UI hack: `web/src/routes/llm/index.tsx:39-48,330` |
| A.viii | Frontend / Perf | `/jobs` summary refetches 1–20 pages × 200 rows = up to 4 000 workflow rows on every `jobs`-topic broker event. Live subscription prefix-matches `['jobs','summary']`; `staleTime: 60_000` only de-dupes within the stale window. | `web/src/routes/jobs/index.tsx:77,103-123` |
| A.ix | Frontend / Perf | Dashboard runs an N+1 `useQueries` per visible experiment (up to 5) and per report thread (up to 3), each invalidated by broad `['experiments']` / `['threads','detail']` live keys. | `web/src/routes/dashboard/index.tsx:74-88` |
| A.x | Infra / DB | Migration 000026 drops `idx_experiments_proposal_unique` and leaves `experiments.proposal_id` with **no index at all**. Every proposals→experiments join and `WHERE proposal_id = ?` filter now seq-scans. | `migrations/000026_architect_thread_programs.up.sql:149` |
| A.xi | Frontend / Schemas | `ControlPlaneOverviewSchema` (and `SearchResultSchema`, `TasteThreadRollupListSchema`, `TasteComparisonRunSchema`) are defined, exported, but **never invoked at the fetch boundary**. Three top-level pages (`dashboard`, `manifests`, `council`) call `fetchApi<T>` with a bare cast; backend drift reaches components silently. | `web/src/lib/schemas/overview.ts:3`; consumers: `web/src/routes/{dashboard,manifests,council}/index.tsx` |

### 3.B. High — architecture and correctness

- **Error classification via `strings.Contains(err.Error(), ...)`** — HTTP codes and failure-class taxonomies hinge on error-string substrings in `internal/api/operator_control.go:222-231` (`GetArtifactContent`) and `internal/jobs/manager.go:405-434` (`classifyWorkflowFailure`). Switch to sentinel errors + `errors.Is`.
- **engineer2 cleanup swallows ctx + error** — 10+ sites use `context.Background()` plus `_ =` for teardown (`internal/engineer2/session.go:193,199,215,221,273,777,818,820`; `supervisor.go:326,337`). Pattern from `internal/jobs/manager.go:383-388` (`completionContext`) is the right template.
- **Dispatcher reserve/release race** — `internal/engineer2/dispatcher.go:310-343` installs a placeholder `dispatchedSession{cancel: func(){}, done: make(chan struct{})}` that is never closed. If `Dispatcher.Stop` observes the map between `reserveExperiment` and the replacement in `runSupervisedSession`, it blocks on `<-item.done` until the caller's ctx expires.
- **Supervised session discards caller ctx by design** — `runCtx` built from `context.Background()`, caller ctx explicitly thrown away. Operators expect `POST /admin/engineer/dispatch` cancellation to propagate; document the contract.
- **Reserved operator name `"env"` collides with real names** — `internal/api/auth_validator.go:37` returns `"env"` as the operator name for the env-token fallback. Add a DB CHECK or reserve a prefix.

### 3.C. Medium — polish, perf, UX

- Admin-tokens page is not in the nav (orphan route at `web/src/router.tsx:226`; `NAV_GROUPS` at `web/src/components/layout/nav-bar.tsx:21-52` is missing it).
- Artifact preview uses raw `fetch` and ignores `VITE_API_URL` (`web/src/routes/artifacts/$artifactId.tsx:46`).
- Engineer sessions list polls every 5 s unconditionally — no `refetchIntervalInBackground: false` either (`web/src/lib/use-engineer-session.ts:36`).
- 42 `fetchApi<T>` call sites vs. 18 `fetchApiParsed`. A lint rule or CODEOWNERS note to block new unvalidated fetches would hold the line.
- `fetchApiParsed`'s `contract_violation` ApiError path has no test.
- `text-muted` / `text-subtle` / `text-faint` on sage body background score ~2.2:1 to ~3.0:1 — below WCAG AA for body text (`web/src/styles/globals.css:13-15`).
- Nav dropdown has no Escape dismissal, no `aria-expanded`, no focus trap (`web/src/components/layout/nav-bar.tsx:79-134`).
- `PageHeader` and `FilterSelect` are dead code; `FilterSelectPill` duplicated locally in `llm` and `audit` routes.
- `writeError` double-writes headers on JSON encode failure (`internal/api/errors.go:50-53`) — harmless, misleading.

### 3.D. Infra / CI / docs drift

- **CI does not invoke any `make` target.** Every step is duplicated inline in `.github/workflows/test.yml` and `.github/workflows/e2e.yml`. Drift-prone.
- **`make ci` omits the `tsc -b` type-check and `go mod tidy` cleanliness check that CI runs.** Local `make ci` can pass with a TS type error that CI catches.
- **CLAUDE.md migration count stale** — says "000001–000029"; reality is 000001–000038. AGENTS.md and README.md are correct.
- **CLAUDE.md seed-table count wrong** — says 13; `scripts/seed.sql` TRUNCATEs 23 tables.
- **CLAUDE.md missing internal packages** — doesn't mention `engineer2`, `critic`, `opencode`, `mcpserver`, `workspace`, `fulltext`, `discoverymesh`, `discoverysources`, `storage`, `taste`, `ingest`. AGENTS.md includes the engineer2/critic/opencode/mcpserver/workspace cluster.
- **README.md:27 incorrectly claims admin routes fail closed** when `OPERATOR_ADMIN_TOKEN` is unset. Code and other docs disagree.
- **`.env.example` missing**: `TASTE_OUTCOME_BACKFILL_INTERVAL` (`internal/config/config.go:385`) and six `LOCAL_CAPABILITY_*` vars (`internal/config/config.go:444-534`). Also no `VITE_API_URL` / `VITE_OPERATOR_TOKEN` block for frontend.
- **README has macOS absolute paths** (`/Users/hrishihari/Projects/AutoLab/...` at lines 83, 86, 89, 246) and a reference to `scout-mesh-vision.md` which is not at repo root.
- **`.claude/launch.json` is referenced by CLAUDE.md:28 and AGENTS.md:33 but is missing from the repo.**
- **`web/package.json` version pins look future-dated**: `typescript ~6.0.2`, `vite ^8.0.4`, `vitest ^4.1.4`. If this is a private channel, fine — otherwise `npm ci` can't resolve. CI runs `npm ci` so it's green today; worth confirming the resolver.
- **Workflow kind CHECK constraint is rewritten across nine migrations** (000015, 000016, 000018, 000019, 000020, 000021, 000026, 000028, 000031). Consider an enum type or a reference table.
- **`audit_events` indexed only on `(event_type, created_at)`** — operator UI filters by `target_kind` / `target_id` and seq-scans. Add `idx_audit_events_target (target_kind, target_id, created_at DESC)`.
- **`memory_chunks` ivfflat index** at default `lists=100` — fine today, slow past ~100k rows. Flag for growth.
- **`last_used_at` on tokens fires an UPDATE on every admin request** (`internal/research/operator_tokens.go:164`). Batch or sample.

### 3.E. Test coverage gaps

- `internal/scout/service_test.go` covers only `matchProfile` + heuristic path. No coverage for the concurrent goroutine fan-out in `Run`, LLM-trace persistence failures, or manifest-refresh scheduling errors.
- `internal/reviewer/service_test.go` covers scoring/escalation but not the `Run` loop, provider error paths, or malformed-JSON fallback.
- `internal/architect/service_test.go` covers slug + proposal building but not `Dispatch`, scheduler integration, or GPU-class normalization.
- `internal/api/auth_validator_test.go` — no DB-error branch test (the exact path called out in 3.A.v).
- `internal/httpserver/router_test.go` — no end-to-end test of `requireAdminToken` with both DB-token and env-token paths active.
- `internal/live/broker_test.go` — no race test asserting `onDrop` isn't invoked under the broker mutex.
- `internal/engineer/service_test.go` is large but concentrated on the dispatch happy-path; `provider_run_expired` branch in `Sync` is untested.
- **Frontend**: `formatDuration`, `formatMs`, `formatRelativeTime`, `truncateId` have **no tests** despite being used from 14+ routes. Only `engineer.test.ts` and `metrics.test.ts` schemas are tested; `overview`, `operator-tokens`, `memory`, `research`, `taste`, `manifests`, `proposals`, `jobs`, `experiments`, `artifacts`, `audit`, `council`, `threads`, `entities`, `llm` are untested.
- **AdminTokensPage has no route test** — one-shot reveal UX and mutation flow warrant at least a happy-path + revoke-failure test.

---

## 4. Suggested direction (prioritized)

Quick wins (≤ 1 day):
1. Add `X-Operator-Token` to `AllowedHeaders`.
2. Add `json:"…"` tags to `PromptVersion`; delete `normalizePromptVersion`.
3. Add non-unique btree on `experiments(proposal_id)` via a new migration.
4. Fix README admin-token fail-closed claim, or implement real fail-closed with an opt-in dev override.
5. Update CLAUDE.md migration/seed/packages numbers and list.
6. Route `web/src/routes/admin-tokens` into `NAV_GROUPS`.

Short-term (≤ 1 week):
7. Switch `dashboard`, `manifests`, `council` to `fetchApiParsed` using the existing `ControlPlaneOverviewSchema`.
8. Backend aggregation endpoint for `/jobs/summary` so the client stops pulling 4 000 rows.
9. Replace `strings.Contains(err.Error(), ...)` classifiers with sentinel errors.
10. Fix the broker fan-out mutex (release before calling `onDrop`).
11. Fix the `local_python` timeout-ctx leak.
12. Log + 503 on DB-error branch of `ValidateOperatorToken`.
13. Refactor CI to call `make` targets; add `web-typecheck` and `go mod tidy` check into `make ci`.

Medium-term (this quarter):
14. Pick up the feature below.

---

## 5. Feature proposal: Chronicler v2 — periodic research digests and per-thread summaries

### Why now

The lab is autonomous enough to produce more scout findings, proposals, experiments, and reports than any operator can read as a stream. The operator UI lists everything but synthesizes nothing. The spec and the roadmap both call this out, and the code confirms it:

- `automated-research-lab-spec.md:505` lists "Research digests — periodic summaries of what the lab has been doing" as a required output.
- `docs/archive/roadmap-tracker.md` (Reporting) explicitly lists "weekly digests" and "thread summaries" under Remaining Work For V1.
- `docs/archive/spec-feature-parity-audit.md` Chronicler section: "Missing: per-thread summaries, weekly or periodic digests, council-deliberation summaries."
- `internal/chronicler/service.go` exposes only `ListChroniclerCandidates` + `buildReportArtifacts` for per-experiment reports. Zero grep hits for `digest`, `weekly`, or `thread_summary` anywhere in `internal/` or `web/src/`.
- Recent commits are dominated by Engineer v2 / Critic harness work (last ~25 commits). The next whole-system leverage is downstream of Engineer, in synthesis and operational safety.

### What it does

Two new first-class Chronicler artifact kinds:

1. **Thread summary** — per active research thread, a short narrative of what has shipped (reports, failed experiments, pivots, costs, next milestones), grounded in the thread's existing program plan, backlog, and run history. Triggered on report publication and nightly for active threads.
2. **Portfolio digest** — a weekly lab-wide narrative (default Monday 08:00 UTC) covering new directions scouted, proposals approved/rejected, experiments run and their verdicts, biggest cost burners, Council escalations, Critic revise rate, taste calibration deltas, and a "what the lab believes this week" summary. Surfaced as a dashboard "This week in the lab" card and a persistent markdown artifact.

Both outputs are structured JSON + markdown, so they render in the operator UI and are usable as RAG context for later Scout/Architect/Critic calls.

### Design sketch

- New service pair in `internal/chronicler/`: `thread_summary.go` and `portfolio_digest.go`. Each has `Service.Run(ctx, window)` backed by the existing `AnalysisProvider` + `llmtrace` pipeline (prompt versioning and cost tracking come free).
- New `digests` table: `(id, scope: thread|portfolio, scope_id nullable, window_start, window_end, markdown_uri, json_uri, llm_run_id, taste_snapshot_id, status)`. Reuse `artifacts` for blob storage, same pattern as `reports`.
- New `workflow_runs` kinds: `chronicler_thread_summary`, `chronicler_portfolio_digest`. Wired into `internal/automation/discovery.go` with `DIGEST_INTERVAL` (168h portfolio, 24h thread) plus `POST /api/v1/admin/chronicler/digest` for on-demand runs.
- New reads: `GET /api/v1/digests?scope=&limit=`, `GET /api/v1/digests/{id}`, `GET /api/v1/threads/{id}/summaries`. Schemas in `web/src/lib/schemas/digests.ts`. Live broker gets a new `digests` topic.
- UI: top-of-dashboard "This week in the lab" hero reads the latest portfolio digest; `web/src/routes/threads/$threadId.tsx` gets a "Summary" tab reading the latest thread summary.
- Manifest coupling: portfolio digest writes "recent learnings" and "discovery board highlights" into the global working-memory manifest; thread summary feeds the thread-scoped manifest. The manifest refresher already runs event-driven, so a digest publish becomes a manifest refresh trigger.

### Effort, risks, open questions

- **Effort**: M — ~1.5 to 2.5 dev weeks. One migration, two services patterned on the existing Chronicler, two admin triggers, three read endpoints, two front-end surfaces.
- **Prompt quality is load-bearing**: a bland digest is worse than nothing. Needs a targeted eval over a few seeded weeks' data before ship.
- **Window semantics**: "this week" vs. "since last digest" need to be explicit to keep output stable on a quiet week.
- **Cost**: nightly thread summaries across many threads can add meaningful LLM spend; needs a `DIGEST_MAX_THREADS` guardrail.
- **Open question**: should digest generation later join the self-improvement loop (A/B digest prompts, operator scoring)? Probably yes, but keep v1 simple.

### Backup candidate (not for this cycle, but close behind)

**Live cost governance + kill-switch.** `budget_policies.kill_switch_threshold` has existed in schema since migration 000001 with **zero** Go readers. `thread_allocations.target_budget_cents` is written by the strategic council but never consulted before launching a run. Engineer v2 now defaults to Modal dispatch (`a29e868`), so the lab can meaningfully burn money. Scope: per-thread + per-portfolio-tier preflight ceiling that returns a `budget_exceeded` `PreflightError`, a 60s watcher that pauses runs whose realized cost crosses `estimated_cost × K` or the thread's monthly budget and raises a `kill_switch_triggered` Council escalation, a `/budget` operator page, and an operator-token-gated override. Effort M (~2 to 3 dev weeks).

---

## 6. Appendix — artifact index

- Backend findings: see `scratchpad/audit-backend.md`
- Frontend findings: see `scratchpad/audit-frontend.md`
- Infra and docs drift findings: see `scratchpad/audit-infra.md`
- Feature proposals (full, including the backup candidate): see `scratchpad/feature-proposals.md`
