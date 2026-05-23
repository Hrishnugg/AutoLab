# AutoLab Daily Audit — 2026-05-23

Branch: `claude/happy-franklin-yUwtV` · HEAD: `8f794e7` (feat(workspace): add engineer v2 slice 2 scaffolder)

Audit performed across five parallel sweeps: backend Go correctness, frontend React quality, infra/DB/CI, security, and test coverage. Findings are deduplicated and re-ranked across sweeps; severity reflects deployment risk, not lines-of-code.

## Severity summary

| Severity   | Count |
|------------|-------|
| CRITICAL   | 1     |
| HIGH       | 9     |
| MEDIUM     | 13    |
| LOW        | 7     |

---

## CRITICAL

### C1 — Admin token gate becomes a no-op when `OPERATOR_ADMIN_TOKEN` is unset
- File: [internal/httpserver/router.go:177-185](../../internal/httpserver/router.go)
- The middleware is only installed when `adminToken != ""`. With no env token, every `/admin/*` mutating route (token CRUD, allocation overrides, cancel/pause/rerun, council/architect/engineer kickoffs) becomes unauthenticated. CLAUDE.md documents this as "backward compat with tests and dev-without-env setups," but the blast radius is the entire control plane.
- **Fix**: Fail closed. If neither `OPERATOR_ADMIN_TOKEN` nor per-operator DB tokens exist, refuse to start the HTTP listener (or return `503 unconfigured` from `/admin/*`). Keep the legacy bypass behind an explicit `ALLOW_OPEN_ADMIN=true` flag for test runs only. The `make setup-dev` script already generates a token, so dev ergonomics aren't impacted.

---

## HIGH

### H1 — CORS `AllowCredentials: true` + hostname-string match
- File: [internal/httpserver/router.go:81-95](../../internal/httpserver/router.go)
- `localhost`/`127.0.0.1`/`::1` are matched by substring/host parse on the Origin header alongside `AllowCredentials: true`. Hostnames like `arbitrary.localhost` or DNS-poisoned local resolution can satisfy the check. Combined with C1, an attacker on the same machine could mount cross-origin admin requests.
- **Fix**: Match only the IP literals plus an explicit `ALLOWED_ORIGINS` env list. Document the policy in `.env.example`.

### H2 — WebSocket subscription update race
- File: [internal/api/live.go:71-79](../../internal/api/live.go)
- Non-blocking select with double-drain can drop subscription updates under contention; downstream effect is silently stale live topics for an operator session.
- **Fix**: Serialize subscription mutations via a single goroutine owning the subscription state, or use an atomic pointer swap.

### H3 — `CommitAndTag` in scaffolder skips context cancellation between git ops
- File: [internal/workspace/scaffolder.go:115-118](../../internal/workspace/scaffolder.go)
- After `gitInit`, the function runs `git add`, `git commit`, `git tag` without checking `ctx.Err()`. A cancelled context proceeds through the entire sequence, leaving an unintended commit/tag on disk that the engineer v2 outer loop may then read as authoritative.
- **Fix**: `if err := ctx.Err(); err != nil { return err }` between commands; or use `exec.CommandContext` with explicit cancel propagation already wired.

### H4 — `VITE_API_URL` consumed by web client but undocumented
- File: [web/src/lib/api-client.ts:3](../../web/src/lib/api-client.ts); not in `.env.example`, README, or CLAUDE.md
- Anyone running the web app against a non-localhost backend (CI, dogfood deploys) hits unsigned-relative URLs and 404s. Silent because dev defaults to relative paths via the Vite proxy.
- **Fix**: Add `VITE_API_URL` to `web/.env.example` and the README's "Frontend env" section. Have `make setup-dev` write a sensible default.

### H5 — Test suite does not actually run `make ci`
- File: [.github/workflows/test.yml](../../.github/workflows/test.yml)
- The workflow re-implements `fmt`/`lint`/`test`/`web-lint`/`web-test` inline. The Makefile's `make ci` target — which is the documented PR gate — is never invoked, so any future addition to `ci` (e.g., `migrate-audit`) won't be enforced.
- **Fix**: Replace inline steps with a single `make ci` call; document any CI-only env injection in a `ci-extra` target.

### H6 — `internal/httpserver`, `internal/postgres`, `internal/ingest` have zero tests
- Files: `internal/httpserver/router.go`, `internal/postgres/postgres.go`, `internal/ingest/service.go`
- Router wiring (50+ routes, admin middleware), pool init/`Ready`, and arXiv normalization land untested. Breaking changes to auth coverage or to ingest field mapping ship silently.
- **Fix**: Add a `router_test.go` that asserts every admin-prefixed route requires the token; add a black-box test for `normalizeArxivEntry` against a captured arXiv fixture.

### H7 — `web/src/lib/api-client.ts` has zero unit tests
- The API boundary — error envelope mapping, `X-Operator-Token` header injection, `ApiError` shape, 401/403 propagation — has no vitest coverage. `formatApiError` is tested but only against synthetic inputs.
- **Fix**: Mock `fetch` and add a small contract test suite covering 200/4xx/5xx and a token-header presence assertion.

### H8 — `useLiveSubscription` re-registers stale subscription when `throttleMs` changes
- File: [web/src/lib/live-updates.tsx:422-435](../../web/src/lib/live-updates.tsx)
- `options.throttleMs` is in the effect's dep array, but the unregister path runs in the cleanup of the previous render — under React 19 strict effects + suspended renders, the prior throttle binding can outlive its replacement.
- **Fix**: Stash the latest throttle in a ref; do not reuse it as a dep that destroys/recreates the subscription.

### H9 — Memory route uses array index in React keys for paginated lists
- File: [web/src/routes/memory/index.tsx:101,117](../../web/src/routes/memory/index.tsx)
- Filtering/reordering breaks reconciliation, causing card content to bleed across rows on infinite-scroll re-renders.
- **Fix**: Use `chunk.research_item_id`/`report.report_id` directly as `key`; drop the `${i}` suffix.

---

## MEDIUM

### M1 — Template name path traversal not explicitly blocked
- File: [internal/engineer/template.go:32](../../internal/engineer/template.go)
- `filepath.Clean(filepath.Join(base, templateName))` accepts arbitrary `templateName` from `validation.Resolved.TemplateName`. The base anchors most attempts, but `../../..` could still escape if the input survives validation upstream.
- **Fix**: Explicit allowlist (read `experiments/templates/` once at boot) and reject any name containing `/`, `\\`, `..`, or starting with `.`.

### M2 — No size cap on WebSocket `subscribe` topic/ref count
- File: [internal/api/live.go:38](../../internal/api/live.go)
- 64 KB frame limit applies, but a single 64 KB payload can encode thousands of topics, triggering large per-broker subscription bookkeeping.
- **Fix**: Reject `len(Topics)+len(Refs) > 100`.

### M3 — Token prefix logged in audit events
- File: [internal/api/handlers_admin_tokens.go:60](../../internal/api/handlers_admin_tokens.go)
- The first 8 chars of the raw token are stored in the audit event payload. Not catastrophic (96-bit remaining entropy) but unnecessary; the row already has `token_id` (UUID).
- **Fix**: Log `token_id` only.

### M4 — `syncExperimentStatusToLatestRun` falls back to "queued" on unknown statuses
- File: [internal/research/store_experiments.go:445](../../internal/research/store_experiments.go)
- Masks state-machine bugs; an unexpected run status becomes silently re-queued.
- **Fix**: Log a `slog.Error` and surface the unknown value; do not silently downgrade.

### M5 — Reference repo clone failure swallowed by `hydrate`
- File: [internal/workspace/hydrate.go:177-190](../../internal/workspace/hydrate.go)
- Manifest is returned with status "failed" but no error propagated. Caller treats hydration as success.
- **Fix**: Return a sentinel error (`ErrHydrationPartial`) and let the engineer outer loop decide whether to abort the iteration.

### M6 — Down migrations are 1-line stubs
- Files: `migrations/*.down.sql` (many)
- They drop tables/indexes but contain no data-restoration commentary. Even if rollback is rare, the contract that "every up has a meaningful down" is broken.
- **Fix**: Either accept this convention and document it in README, or fill in real reversals for tables created on hot paths.

### M7 — E2E workflow applies migrations via shell loop, bypassing `scripts/migrate.sh`
- File: [.github/workflows/e2e.yml](../../.github/workflows/e2e.yml)
- Misses the checksum + audit logic the dev path uses. If `scripts/migrate.sh` changes (e.g., to enforce ordering), CI silently diverges.
- **Fix**: Call `make migrate` (after `make db-up`) like the local dev path.

### M8 — README is stale: claims 29 migrations
- File: [README.md:9](../../README.md); actual count is 36
- Minor, but the README is the new-contributor entry point.
- **Fix**: Generate or maintain the count programmatically (e.g., `$(ls migrations/*.up.sql | wc -l)` in a script) or rephrase to "sequential numbered SQL migrations under `migrations/`".

### M9 — Web build never runs in CI
- File: [.github/workflows/test.yml](../../.github/workflows/test.yml)
- `web-lint` + `vitest` run; `npm run build` does not. A TS-only build break (e.g., unused imports under stricter tsconfig) ships green.
- **Fix**: Add `make web-build` as a final CI step or inside `make ci`.

### M10 — Docker Compose Postgres exposes 0.0.0.0:5432 and has no healthcheck
- File: [docker-compose.yml](../../docker-compose.yml)
- Locally fine, but on shared dev VMs leaks the port. Lack of healthcheck means `make migrate` immediately after `make db-up` can race.
- **Fix**: Bind `127.0.0.1:5432:5432` and add `healthcheck: pg_isready` with depends_on conditions for any add-on services.

### M11 — Handler test constructor needs 24+ nil arguments
- File: [internal/api/handlers_test.go](../../internal/api/handlers_test.go)
- Adding a new dependency to `Handler` is a chore touching every test. Encourages skipping tests for new routes.
- **Fix**: Introduce a `HandlerOpts` builder (functional options or struct literal with defaults).

### M12 — Three test files rely on hardcoded `time.Sleep` for sequencing
- Files: `internal/api/live_test.go`, `internal/cache/ttl_test.go`, `internal/providers/local_python_test.go`
- Flake risk under loaded CI.
- **Fix**: Inject a `clock` abstraction (e.g., `clockwork`) or use channel-based readiness signals.

### M13 — `JSON.parse(text) as T` cast in `fetchApi`
- File: [web/src/lib/api-client.ts:120](../../web/src/lib/api-client.ts)
- Type assertion bypasses Zod for every route that hasn't moved to `fetchApiParsed`. New endpoints can ship with mismatched shapes and consumer crashes appear at render time.
- **Fix**: Make Zod parsing the default; require an explicit `unsafeNoSchema: true` opt-out for the few legacy endpoints, and TODO-track each one.

---

## LOW

- **L1** — No `http.MaxBytesReader` middleware on `/api/v1/*` (large body DoS theoretical only).
- **L2** — `VITE_OPERATOR_TOKEN` is embedded in the client bundle by design; document the threat model explicitly in `README.md` ("the operator UI is a privileged client; do not deploy without front-door auth").
- **L3** — `formatCriterion` in `internal/workspace/agents.go:164-178` uses `any` + dynamic format; malformed criterion JSON could panic during AGENTS.md materialization.
- **L4** — `internal/testdb/testdb.go:287` panics on path resolution failure; should `t.Skip`/return error.
- **L5** — `LiveDuration` in `web/src/routes/jobs/index.tsx:70` creates a `setInterval` with `[]` deps; safe today but accumulates if any future code remounts mid-tick.
- **L6** — `web/src/routes/admin-tokens/index.tsx:64` `setTimeout` clearing copy feedback has no unmount cleanup — minor warn-on-unmount, not a real leak.
- **L7** — `.claude/launch.json` referenced in CLAUDE.md/README but file does not exist; either commit it or remove the doc references.

---

## Cross-cutting themes

1. **Auth gate posture is "open by default"**. C1 plus M11 (token bypass for tests via nil construction) means safety relies on every operator remembering to set an env var. Inverting the default — fail closed, opt-in to open — is the highest-leverage one-line fix in the repo.
2. **Engineer v2 inherits gaps**. The new slices (workspace scaffolder, session contracts) are well-tested at the unit level, but they sit on top of untested `httpserver` routing and an unenforced cost story. As Phase 3 (engineer harness) lands, multi-turn LLM calls will multiply per-experiment spend 10–100×; there is no per-experiment cost ceiling today (see feature proposal below).
3. **Zod is half-adopted**. The 4ee1046 commit message says "Zod schemas become source of truth", but `fetchApi` still allows untyped escape hatches. Finishing the migration is straightforward and removes a whole class of front-end runtime mismatches.
4. **CI doesn't run `make ci`**. The PR gate documentation diverges from what's actually enforced. Easy to fix and prevents drift.

---

## Proposed major feature — Pipeline Cost & Concurrency Guardrails

**Why now.** Engineer v2 (in flight, slices 1–2 landed; slices 3–6 ahead) replaces the single-shot dispatcher with multi-turn OpenCode sessions plus a Go Critic, plus Modal launches. Realistic per-experiment LLM spend goes from "one Architect + one Reviewer call" to "potentially dozens of Engineer turns + several Critic reviews + retries." The existing `/admin/metrics` endpoint *reports* spend (LLM tokens over 1h/24h/7d, experiment cost_cents) but nothing in the control plane will *stop* a runaway loop. The Modal docs and the design doc both flag this risk; today's defenses are pre-flight approval gates and human-in-the-loop intervention, which scale poorly to operator wakefulness.

**What to build.**

1. **Budget primitives.**
   - New table `cost_budgets`: `(scope, scope_id, period, soft_cents, hard_cents, action)`. Scope is one of `global`, `provider`, `thread`, `experiment`, `proposal`. Action ∈ `warn | pause | block`.
   - Background reconciler (in `internal/automation/`) recomputes `(scope, period) → spent_cents` every minute from `llm_runs` and `experiment_runs.cost_cents`, and writes to a `cost_budget_state` table the broker can read.

2. **Enforcement points.**
   - `internal/providers/analysis.go`: `LaunchLLM` consults `cost_budget_state` for the active scope; on `block`, returns `ErrBudgetExceeded` (a new sentinel). Engineer/architect/scout services map this to a workflow-run failure with `failure_class="budget_exceeded"`, `retryable=false`, surfaced in the existing failure-diagnostic columns added in migration 000029.
   - `internal/providers/compute.go`: `LaunchRun` does the same for compute spend.
   - `internal/jobs/manager.go`: pause new dispatches when the global budget is in `pause` state.

3. **Operator surfaces.**
   - `/admin/budgets` (`GET` list, `POST` upsert, `POST /:id/disable`) gated by the existing admin-token middleware.
   - A `BudgetsCard` on the dashboard (`web/src/routes/index.tsx`) showing spend-of-budget bars per scope, color-coded against soft/hard thresholds, with a "pause pipeline" big red button (already authenticated via `VITE_OPERATOR_TOKEN`).
   - Live updates over the existing broker (`control-plane` topic invalidation already exists; add a `budgets` topic).

4. **Failure semantics.**
   - When a budget triggers `pause`, in-flight experiments finish; new dispatches halt. Existing `paused` status on runs (the engineer service already supports `PauseRun`) is the wire format.
   - When a budget triggers `block`, the job manager refuses to dispatch and the audit log records the deferral. Operators see "blocked by budget" in the experiment detail view.

5. **Backwards compat.**
   - No budget = no enforcement (preserves current behavior). Seed `make seed` with a permissive default global budget so operators see the UI populated and learn the controls without surprise pauses.

**Why this is high-leverage.**
- It addresses a *quantifiable* operator pain (runaway spend on engineer v2) that the design doc itself flags as a v1 risk.
- It reuses existing primitives — `audit_events`, `workflow_runs.failure_class`, live broker topics, admin-token middleware — so the surface area is small.
- It complements but does not block the engineer-critic harness work, which is on the critical path.
- A two-engineer week, sized: ~1 migration, 1 new table-backed service in `internal/budgets/`, 4 new HTTP routes, 2 new frontend routes/cards, and integration touch-ups in the three providers + job manager.

**Out of scope (deliberately).**
- Per-user spend quotas (no end-user concept in the operator UI).
- Predictive forecasting (the reactive primitive is enough until a few weeks of engineer v2 traffic data exists).
- External billing / chargeback integration.

---

## Suggested next-day priorities

1. Land the C1 fail-closed fix; it's a one-line default flip plus a docs update.
2. Open a tracking issue for the cost-guardrail feature and slot it after engineer v2 phase 3.
3. Wire `make ci` into `test.yml` (H5) and add `make web-build` to it (M9).
4. Fix the H2/H3/H8 race-condition + cancellation issues — small, mechanical, easy to land.
