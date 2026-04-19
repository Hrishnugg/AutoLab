# AutoLab Daily Audit Report — 2026-04-19

**Branch:** `claude/happy-franklin-GEEm9`
**Head commit:** `9909881` (Merge branch 'main')
**Scope:** Full-repo audit across Go backend, React frontend, database layer, docs/CI/deps.
**Method:** Four parallel Explore subagents, one per domain, synthesized here.
**Prior baselines:** `operator-qa-report-2026-04-17.md`, `docs/archive/operator-qa-report-2026-04-16.md`.

## Executive Summary

Overall health is **good**. Round-5 polish has stabilized the control plane: admin tokens, metrics endpoint, schema-at-boundary, and route test expansion (19→77) have all landed cleanly. No architectural thrash in the last 14 days, no reverted commits, PR discipline strong.

The audit surfaces **3 P1 defects** concentrated in two areas:
- The job/engineer layer drops `context.Context` propagation in three places, masking cancellation.
- The frontend still has a handful of routes (discovery, artifacts detail, admin-tokens) that bypass `fetchApiParsed` — partial migration, not regression.
- Seed script omits the `operator_tokens` table introduced in migration 000030, breaking fresh dev logins.

**Severity legend:** P1 blocker · P2 meaningful defect · P3 minor / tech debt · P4 informational.

## P1 — Must Fix

| # | Area | File:line | Defect | Fix |
|---|------|-----------|--------|-----|
| 1 | Backend | `internal/jobs/manager.go:479` | Memory-only jobs run under `context.Background()`, losing caller cancellation | Pass `ctx` from the caller through `run(ctx)` |
| 2 | Backend | `internal/jobs/manager.go:162, 209` | `Get()` / `List()` discard `ctx` by calling `GetContext(context.Background(), ...)` | Accept `ctx` in signatures and thread through |
| 3 | Backend | `internal/engineer/service.go:275` | Sync loop aborts whole batch on a single provider lookup failure | Mark that run failed, continue processing remaining candidates |
| 4 | Frontend | `web/src/routes/artifacts/$artifactId.tsx:46` | Plain `fetch()` bypasses error envelope + token handling | Replace with `fetchApi()` / `fetchApiParsed` |
| 5 | Frontend | `web/src/routes/admin-tokens/index.tsx:21` | Manual schema parsing instead of `fetchApiParsed` | Use `fetchApiParsed` with `IssueOperatorTokenResponseSchema` |
| 6 | Frontend | `web/src/routes/discovery/index.tsx:142-159` | Hand-rolled `DiscoveryTaskResponse` / `ScoutFinding` interfaces; plain `fetchApi<>` call | Move interfaces to `lib/schemas/discovery.ts`, use `fetchApiParsed` |
| 7 | DB / Dev | `scripts/seed.sql` | `operator_tokens` (migration 000030) not TRUNCATE/seeded; fresh `make seed` bricks operator login | Add `operator_tokens` to the TRUNCATE list and a fixture row block |

## P2 — Meaningful Defects

### Backend
- `internal/engineer/service.go:341–343` — `persistRunOutputs()` failure mid-batch returns `SyncResult{}`, losing partial progress. Track + return what completed before the error.
- `internal/live/broker.go:192–201` — `Publish()` sends on subscriber channels while holding `mu.Lock`. A slow subscriber can stall all publishes. Move the send outside the lock or use a non-blocking select with explicit drop.
- `internal/httpserver/router.go:36–39` — Admin-token middleware returns a single 503 for both "env token missing" and "DB not configured" cases; log which branch triggered to aid operator troubleshooting.
- `internal/ingest/service.go` — No `*_test.go` file. Add smoke tests for `SyncArxiv()` around nil-client, nil-store, and malformed-response paths.
- `internal/httpserver/router.go` — No test coverage for `requireAdminToken`; add cases for DB-token path, env-fallback, and the no-config 503.

### Frontend
- `web/src/routes/dashboard/index.tsx` + `web/src/routes/council/index.tsx` — `ThreadBadgeResponse` interface duplicated verbatim. Extract to `lib/schemas/` and import.
- `web/src/routes/taste/index.tsx:14-36` — Defensive helpers (`asRecord`, `readNumber`, `readString`) indicate unvalidated responses; `BacktestRow` / `ConsistencyRow` are hand-rolled. Replace with zod schemas.
- `web/src/routes/admin-tokens/` — No test file despite being a critical-path feature (token issue + revoke). Add `admin-tokens.test.tsx`.
- `web/src/components/ui/page-header.tsx` — Unused component (zero imports). Delete or wire up.
- **Build env** — `npm run lint` and `npm run build` fail in a cold checkout (missing `@eslint/js`, missing type defs). `npm ci` is required. CI is fine; document this for local devs.

### Database
- `migrations/000012_engineer_workspaces_and_artifacts.up.sql:23` — `experiment_runs.parent_run_id UUID REFERENCES experiment_runs(id)` has no index; add `CREATE INDEX ... ON experiment_runs(parent_run_id) WHERE parent_run_id IS NOT NULL;` in a new migration.
- Same line — No explicit `ON DELETE` clause on the self-referential FK. Choose `RESTRICT` (preserves audit trail) or document the implicit behavior.
- Multiple CHECK-constraint drop/add cycles across `000013`, `000017`, `000026` on `proposals_status_check` are not fully idempotent under partial application. Future constraint migrations should either use PG17 `CREATE OR REPLACE CONSTRAINT` or add explicit guards.

### Docs / CI / Deps
- `README.md:81–82, 231` — Absolute macOS paths (`/Users/hrishihari/Projects/AutoLab/...`) for `workers/browser_use_scout/worker.py` and a broken `/scout-mesh-vision.md` link. Replace with repo-relative paths; the scout-mesh doc lives at `docs/archive/scout-mesh-vision.md`.
- `.env.example:63–70` — `KIMI_*` vs. `MOONSHOT_*` dual-naming lacks a documented resolution order. Either document the precedence or add a config test asserting it.

## P3 — Minor / Tech Debt

### Backend
- `internal/jobs/manager.go:383–387` — `completionContext()` returns a noop `func(){}` on the healthy path; violates the defer-cancel idiom. Always return a real `CancelFunc`.
- `.env.example` vs. `internal/config/config.go` — `OPENAI_COUNCIL_PRIMARY_REASONING_EFFORT` and `OPENAI_COUNCIL_PRIMARY_MODEL` are read in `config.Load()` but not exposed on the `Config` struct. Add the fields or drop the env vars.
- `internal/automation/discovery.go:103` — Long nil-guard chain; extract a `configured()` helper for readability.
- `internal/research/store_*.go` — ~15K LOC spread across a few files; further domain-splits (experiments, proposals, threads) would improve navigability. Technical debt, not a defect.

### Frontend
- `web/src/routes/manifests/$manifestId.tsx:10-37` — Same defensive-helper pattern as `taste`. Consolidate or retire once schemas are in place.
- `web/src/routes/council/index.tsx:32-40` — `ThreadBadgeResponse` has a `thread.thread` nested shape that looks like an envelope-nesting bug (cf. the round-3 proposals fix). Verify against the backend response and add zod validation.
- Route test depth is uneven — 20 / 41 route modules have specs, most smoke-only. Add data-flow / mutation / live-subscription coverage on the high-traffic routes (dashboard, experiments, jobs).

### Database
- `migrations/000001_initial.up.sql:329–330` — `memory_chunks.embedding` uses `ivfflat`. At 1536-dim and >1M rows, `hnsw` provides better recall. Tune, don't rush; re-evaluate once memory grows.
- `migrations/000030_operator_tokens.up.sql:14` — `token_prefix` plaintext storage is a UX-only affordance; the backend auth_validator should document this and enforce rate-limiting on failed token validation to prevent enumeration.

### Docs / CI / Deps
- `engineer-critic-harness-design.md` (root) — v2 design proposal, not implemented yet; confusable with current architecture. Either prefix it with "v2 Proposal" or move to `docs/archive/`.
- `.github/workflows/e2e.yml` — Mixed action versions (`checkout@v5`, `setup-go@v6`, `setup-node@v5`). Harmless but drifted from `test.yml`. Consider aligning.
- `Makefile` vs. `CLAUDE.md` — Target list drift (CLAUDE.md mentions targets not in `.PHONY` and vice versa). Audit before next release.
- `go.mod` — `jackc/pgx/v5` recently bumped to v5.8.0. Run `AUTOLAB_RUN_DB_INTEGRATION=1 go test ./internal/integration -v` to confirm no query-shape regressions.

## Clean Bill Areas

- **SQL injection:** No raw-string concatenation found; all queries use `$N` placeholders.
- **Secrets in logs:** Client-error redaction is in place.
- **Schema/code alignment:** Migrations 000001–000030 complete, no gaps, all `.down.sql` present, `memory_chunks.embedding` dimension = 1536 as documented.
- **CI workflow:** `test.yml` has proper caching, gated integration tests, no deprecated actions.
- **Dependency health:** Go deps clean; web deps on current majors (React 19.2.4, TanStack Query 5.96, Zod 4.3.6, Vite 8, Tailwind 4.2).

## Major Feature / Improvement Candidate

**Cost-guardrail + pre-flight budget estimator.**

AutoLab already persists `cost_cents` on experiments and exposes cost windows in `/api/v1/admin/metrics`, but there is no enforcement layer between the reviewer's "approved" verdict and the engineer's Modal dispatch. Once `DEFAULT_COMPUTE_PROVIDER=modal` is switched on in a real environment, a loose or adversarial proposal spec can silently burn real money before any human sees it.

**Proposed scope (one cohesive feature, ~2–3 merges):**

1. **Pre-flight estimator.** Add a lightweight LLM call (cheapest tier) in the engineer dispatch path that reads the proposal spec + planned runtime and returns an expected token/GPU-minute cost. Store on `experiments.estimated_cost_cents`.
2. **Per-experiment + per-thread budget caps.** New columns on `experiments` and `research_threads` (`soft_budget_cents`, `hard_budget_cents`). Engineer refuses launch when projected cost > hard cap; raises a council escalation when > soft cap. Operators can override via a new `/api/v1/admin/experiments/{id}/budget-override` endpoint (audited like other admin writes).
3. **Operator dashboard surface.** A "Budget Watch" card on `/dashboard` showing the current 24h burn vs. monthly cap, a red-list of experiments approaching their hard cap, and a simple chart in `/experiments/$id` comparing `estimated` vs. `actual` so the estimator can be calibrated over time.

This lines up naturally with the observability work that just landed (metrics endpoint, cost_cents window rollups) and closes the biggest remaining gap before turning on real compute providers.

## Follow-ups Suggested for Next Audit

- Re-check the P1 frontend `fetchApiParsed` conversions to confirm the migration is fully closed.
- Rerun `npm audit` + `go list -m -u all` monthly for dependency drift.
- Confirm `operator_tokens` seed coverage and an `admin-tokens.test.tsx` exist.
