# AutoLab Daily Audit — 2026-06-05

**Auditor:** Claude (automated daily review)
**Branch:** `claude/happy-franklin-tICqw`
**Scope:** Full repo (Go backend, React frontend, SQL schema, CI, docs, security)
**Method:** Five parallel read-only subagents covering backend, frontend, database, tests/CI/docs, and security; findings consolidated below.

---

## Executive Summary

**Overall health: MODERATE.** The architecture is clean and the major paths (provider interfaces, live broker, error envelope, route layout) are well-designed. The most pressing items are operational/security gaps that have built up since the last documented audit (`operator-qa-report-2026-04-17.md`):

- **One CRITICAL security gap** — admin routes fail OPEN when `OPERATOR_ADMIN_TOKEN` is unset (intentional dev fallback, but production-dangerous).
- **Two CRITICAL backend bugs** — context-cancellation leak and swallowed DB errors in the job manager.
- **One HIGH SSRF risk** — PDF fetcher does not validate URL scheme/host.
- **Documentation drift** — CLAUDE.md/README still claim 29 migrations; the tree has 36 (operator-tokens + later additions are undocumented).
- **Failure-classification columns (migration 000029) exist but are not being written** — the operator UX promised by the schema is dark.

The codebase is production-shaped but not yet production-hardened. Test discipline, type-safety, error envelopes, and live-broker design are all genuine strengths.

---

## Findings by Severity

### CRITICAL

| # | Area | File / Line | Issue | Fix |
|---|------|------------|-------|-----|
| C1 | Security | `internal/httpserver/router.go:182-185` | Admin gate is skipped entirely if `OPERATOR_ADMIN_TOKEN` env var is unset, exposing every `/admin/*` write to unauthenticated callers. | Fail closed in production; require either a non-empty env token OR at least one active DB-issued token, otherwise refuse to start. Gate the bypass on a separate `DEV_UNAUTHENTICATED_ADMIN=true` opt-in. |
| C2 | Backend | `internal/jobs/manager.go:383-387` | `completionContext()` constructs a fresh `context.Background()` when the parent context is cancelled, leaking the parent's deadline/tracing and producing an untraced `cancel` closure. | Either propagate via `context.WithCancel(ctx)` or build a `context.WithoutCancel(ctx)` wrapper that keeps the trace/values but drops cancellation — never drop straight to `Background()`. |
| C3 | Backend | `internal/jobs/manager.go:284`, `internal/taste/build4.go:180-189` | `_ = m.store.CompleteWorkflowRun(...)` swallows DB errors silently — completed work can vanish from the queue with no log. | Log at `slog.Error` and surface to the operator metrics/audit trail. |

### HIGH

| # | Area | File / Line | Issue | Fix |
|---|------|------------|-------|-----|
| H1 | Security | `internal/fulltext/service.go:180-206` | `downloadPDF()` does not validate scheme/host — a poisoned `pdf_url` could trigger `file://`, `gopher://`, or LAN SSRF. | Parse the URL first, require `http`/`https`, and refuse loopback/private IPs (`net.IP.IsPrivate()` + `IsLoopback()` + `IsLinkLocalUnicast()`). |
| H2 | Security | `internal/engineer/workspace.go:72` | Experiment/run IDs are joined into filesystem paths without validation. Any code path that lets a non-UUID ID through (e.g., a future bulk-import) could traverse out of `.data/workspaces/`. | Validate IDs as UUIDs before any `filepath.Join`; reject anything containing `/`, `..`, or null bytes. |
| H3 | DB / UX | `migrations/000029_*.up.sql:2,8`, `internal/research/operator_control.go:1032-1039` | `failure_class`, `failure_stage`, `retryable`, `recommended_operator_action` columns exist but no writer in Go populates them. The dashboard's "what failed and what to do" UX is dark. | Wire a `classifyWorkflowFailure` step into the engineer sync loop and job-manager failure path; backfill empty rows once writers are in. |
| H4 | DB | `migrations/000001_initial.up.sql:128-143` | `llm_runs.workflow_run_id` and `llm_runs.prompt_version_id` are joined in the control-plane overview but have no indexes. | New migration adding indexes (with `CONCURRENTLY` once supported in deploys). |
| H5 | Backend | `internal/council/service.go:884`, `internal/engineer/select.go:39` | `_ = json.Unmarshal(...)` silently drops parse failures on deliberation scores / cost estimates. | Check the error, log at `slog.Warn`, and use the zero-value fallback explicitly. |
| H6 | Backend | `cmd/lab/main.go:23-27` | If `app.New()` errors after `postgres.Open()` the pool is never `Close()`d, leaking PG connections on startup failure loops. | `defer pool.Close()` before the `app.New()` call (or move pool ownership into `app.New`). |
| H7 | Frontend | `web/src/routes/council/index.tsx:50-57 vs 139-144` | `useLiveSubscription` registers wildcard query keys (`['allocations']`) but actual `useQuery` calls use more specific keys (`['allocations', 'threads']`, `['allocations', 'policy']`), so live invalidations miss the specific cache entries. | Standardise: either invalidate via predicate or align the live-key shape with the query-key shape. |
| H8 | CI | `.github/workflows/*` | Smoke test `make smoke-live-planning` is never triggered in CI — it only exists as a Makefile target. | Add a job to `e2e.yml` that runs `scripts/live_planning_smoke.py` after backend is up. |

### MEDIUM

| # | Area | File / Line | Issue | Fix |
|---|------|------------|-------|-----|
| M1 | Backend | `internal/jobs/manager.go:479` | `executeMemory()` calls `run(context.Background())` — in-memory job handlers ignore cancellation. | Pass the job's context through. |
| M2 | Backend | `internal/live/broker.go:183-203` | No `recover()` around per-subscriber sends. A panic during subscriber close can take down the broker. | Defer-recover in the publish loop; mark the offending subscriber for unsubscribe. |
| M3 | DB | All `CREATE INDEX` statements (000001-000036) | None use `CONCURRENTLY` — every index creation locks the table. Tolerable today on small tables; will bite at production scale. | Use `CREATE INDEX CONCURRENTLY` in new migrations and document the upgrade path. |
| M4 | DB | `migrations/000030_operator_tokens.down.sql` | Down migration does not drop the `operator_tokens_active` partial index. | Add `DROP INDEX IF EXISTS operator_tokens_active;`. |
| M5 | Backend | Inconsistent `pgx.ErrNoRows` matching — `==` vs `errors.Is` across `internal/research/strategic_council.go` etc. | Standardise on `errors.Is(err, pgx.ErrNoRows)` everywhere. |
| M6 | Frontend | `web/src/components/error-boundary.tsx:57` | `onReset` invalidates **every** query in the cache on any error. | Accept a `queryKeyFilter` or scope to the failing route. |
| M7 | Frontend | `web/src/routes/*` | Only 1 `aria-*` attribute across the route tree; 32+ icon-only buttons lack labels. | Add `aria-label` to icon-only buttons; run an axe-core pass. |
| M8 | Backend | `internal/research/discovery_mesh.go` (2105 lines), `taste_calibration.go` (1162), `strategic_council.go` (1153) | Files have outgrown comfortable navigation. | Split into sub-files within the package (no breaking imports) — extract calibration phases, deliberation phases, mesh policy. |
| M9 | Tests | `internal/httpserver/`, `internal/postgres/`, `internal/ingest/`, `internal/automation/` | Zero test files in foundational packages. | Add at minimum: middleware unit tests for `requireAdminToken`, pool lifecycle test, ingest dedup test, automation-loop start/stop test. |
| M10 | Security | `internal/api/live.go:134-146` | WebSocket origin allowlist is hard-coded to `localhost`/`127.0.0.1`/`::1` — reverse-proxy deployments will fail open or fail closed inconsistently. | Make origins configurable via `LIVE_ALLOWED_ORIGINS` env var. |

### LOW

| # | Area | File / Line | Issue | Fix |
|---|------|------------|-------|-----|
| L1 | Backend | `internal/jobs/manager.go:406-434` | `classifyWorkflowFailure` matches `string.Contains` on error text. | Move to typed errors (`errors.Is(err, ErrProviderTimeout)` etc.). |
| L2 | Backend | `internal/jobs/manager.go:106` | `m.order` slice is unbounded for in-memory jobs. | Cap to a recent window (e.g. 1000) or evict on completion + age. |
| L3 | Frontend | `web/src/lib/live-updates.tsx:415,418` | Dev `console.warn` calls left in source. | Gate behind `import.meta.env.DEV`. |
| L4 | Frontend | `web/src/lib/api-client.ts` | `fetchApiParsed` exists but most routes still use unvalidated `fetchApi<T>`. | Migrate route-by-route to zod-validated reads. |
| L5 | DB | `migrations/000001_initial.up.sql:330` | `memory_chunks.embedding` uses ivfflat with default `lists`/`probes`. | Tune (or evaluate hnsw) once corpus size > 100k chunks. |
| L6 | Docs | `CLAUDE.md:68` says migrations are 000001-000029; tree has 000001-000036. README line 9 still says "29 numbered SQL migrations". | Update both to current count and note that migrations 000030-000036 introduced operator tokens + later schema. |
| L7 | Docs | `CLAUDE.md:70` claims `make seed` repopulates 13 operator-visible tables; not verified. | Verify against `scripts/seed.sql` and update. |
| L8 | Tests | `internal/integration/*` | Tests rely on `time.Sleep` polling. | Replace with channel-based event waits. |

### INFO / Verified Safe

- SQL injection: parameterised queries via `pgx` throughout; no `fmt.Sprintf` SQL hotspots found.
- Secrets: no API keys committed; env loading trims and never logs values.
- Admin-token compare uses `subtle.ConstantTimeCompare`.
- `VITE_OPERATOR_TOKEN` exposure is correctly scoped to dev — code includes warnings, `.env.local` is git-ignored.
- Dependency versions on `go.mod` and `web/package.json` look current (pgx/v5, React 19, TanStack Query 5.96).

---

## Coverage Snapshot

| Layer | Tests present | Notable gaps |
|-------|---------------|--------------|
| Go `internal/` | 73 `*_test.go` files | `httpserver`, `ingest`, `postgres`, `automation`, `workspace`, `llmtrace`, most `discoverysources/*` |
| Web routes | 20 route tests for 20 routes | Detail pages for proposals/threads/memory/research/entities/discovery/llm/audit have no `$id` tests |
| Web components | 0 tests for 9 components | `error-boundary` is prod-critical — needs one |
| CI | unit + e2e + lint | No coverage gate; `make smoke-live-planning` never runs |

---

## Doc/Code Drift

1. `CLAUDE.md:68` and `README.md:9` claim 29 migrations — actual is 36.
2. `CLAUDE.md:70` "13 operator-visible tables" in seed — unverified vs `scripts/seed.sql`.
3. Operator-tokens table is described correctly in `CLAUDE.md` but absent from `README.md` quick-start.

---

## Suggested Major Feature for This Cycle

**Cost & Budget Guardrails with Operator Alerts.**

**Why now:**
- `internal/research/metrics.go` already exposes LLM token sums (1h/24h/7d) and experiment `cost_cents` (24h/7d) via `/api/v1/admin/metrics`. The data is there — it's just observational.
- The pipeline issues LLM calls (Scout/Architect/Reviewer/Council/Strategic) and Modal sandbox runs autonomously every `DISCOVERY_INTERVAL` (default 30m). A misconfigured prompt, a bad provider response, or a runaway compute loop currently has **no soft limit and no alert path** — only the operator noticing on the dashboard.
- The live broker (`internal/live/`) already publishes invalidations on `jobs`/`experiments`/`control-plane` — a natural channel for budget events.

**Scope (one focused increment, ~1 sprint):**

1. **Schema** — new `budgets` table (scope: global / workflow_kind / provider, window: hour / day / week, limit_cents, soft_warn_cents) and `budget_events` audit table.
2. **Enforcement points** — wrap LLM calls in `internal/providers/analysis*` and compute launches in `internal/engineer/` with a budget check. On breach: block new launches, mark queued workflow runs as `budget_blocked` (extend `failure_class`), and publish a `budget` topic event.
3. **API** — `GET/POST/PUT /api/v1/admin/budgets`, `GET /api/v1/admin/budget-status` (current spend vs limits with projections from the existing `ControlPlaneMetrics`).
4. **UI** — new `/budgets` route with a glass-panel allocation editor and a status banner in the global nav when a budget is in WARN/BREACH.
5. **Alerts** — pluggable notifier interface with a Slack-webhook implementation (env-gated, no-op default) plus a `budget_events` audit row for every transition.

**Why this beats the alternatives I considered:**
- *Replacing `VITE_OPERATOR_TOKEN` with OIDC/OAuth* is the next-highest-impact change, but it's a security refactor more than a "feature" — should be tracked separately as a security hardening initiative alongside C1.
- *Failure-classification rollout* (H3) is necessary but smaller — better treated as a follow-up bug-fix than as the headline feature.
- *Reproducibility snapshots* would be valuable but require multi-week design; budgets-with-alerts is shippable inside one sprint and pays for itself the first time it fires.

---

## Recommended Action Order

1. **Today**: Fix C1 (admin token fail-closed) and add a startup config validator that refuses to boot without explicit `DEV_UNAUTHENTICATED_ADMIN=true` when the token is empty.
2. **This week**: C2 + C3 (job manager context + swallowed errors), H1 (PDF SSRF guard), H6 (DB pool leak).
3. **Next week**: H2 (UUID validation), H3 (failure classification writers), H4 (`llm_runs` indexes), update CLAUDE.md/README for migration count drift.
4. **Sprint**: Land the Budget & Alerts feature described above.
