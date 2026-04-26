# AutoLab Daily Audit — 2026-04-26

**Branch reviewed:** `claude/happy-franklin-OZGRW` (HEAD: `8f794e7 feat(workspace): add engineer v2 slice 2 scaffolder`)
**Method:** Four parallel review subagents covering backend Go services, operator frontend, database/migrations, and tests/CI/build/docs.
**Severity legend:** `P1` blocker · `P2` meaningful defect · `P3` minor / polish · `P4` informational

---

## TL;DR

The repo is in a healthy mid-sprint state: engineer v2 slices 1+2 have landed, migrations 000031–000036 are in place, and the operator UI keeps a strong validation/error-envelope discipline. One **P1** popped up: every `/api/v1/admin/*` write currently audit-logs `ActorRef = "human"` instead of the real operator name, despite the per-operator-token middleware threading the name onto the request context (regression of the work in commit `b9102eb`). Eleven handlers are affected. Other top-of-list themes: 36 vs. 29 migration-count drift in README/CLAUDE.md, two missing manifest-FK indexes, and a doc/code split between `make ci` and the actual GitHub Actions PR gate (e2e only runs in CI, not locally).

A candidate major improvement is proposed at the bottom: **Multi-Provider Cost Attribution & Fallback Orchestration**.

---

## Cross-cutting risk heatmap

| Area | Health | Top risk |
|---|---|---|
| Backend services | Good | Hard-coded `"human"` actor in audit events (P1) |
| Operator frontend | Good | `.passthrough()` overuse + a few unvalidated `fetchApi` callsites (P2) |
| Database / migrations | Good | Seed missing engineer v2 tables; two missing FK indexes (P2) |
| Tests / CI / docs | Mixed | Migration-count drift in README/CLAUDE.md; `make ci` ≠ GH PR gate (P2) |

---

## Findings — Backend Go services

| # | File:line | Sev | Issue | Fix |
|---|---|---|---|---|
| B1 | `internal/api/handlers_experiments.go:272,317`, `handlers_council.go:159`, `handlers_discovery.go:182-183`, `handlers_proposals.go:318`, `handlers_strategic.go:194-195`, `handlers_taste.go:555-556` (11 sites) | **P1** | Audit events hard-code `ActorRef: "human"` instead of `OperatorNameFromContext(r.Context())`. Per-operator token attribution exists in middleware but is never consumed by writes. | Replace every `ActorRef: "human"` with the helper from `internal/api/auth_validator.go`. |
| B2 | `internal/api/handlers.go:194` | P2 | `json.Encoder` error after `WriteHeader` falls through to `http.Error`, which then writes a second status. | Encode into a `bytes.Buffer` first, then `WriteHeader` + `Write`. |
| B3 | `internal/engineer/service.go:660-695` | P2 | `launchRunWithFallbacks` discards the original Modal error when the fallback also fails. | Wrap with `fmt.Errorf("fallback after %v: %w", primary, err)`. |
| B4 | `internal/api/handlers_admin.go:45-60` | P2 | `requireAdminToken` failures are logged without operator-name context (no attribution on auth failures). | Thread context through `writeRouterError` for failed-auth audit. |
| B5 | `internal/engineer/service.go:486,605` | P3 | `detail.Runs[0]` access guarded only at line 485; line 605 path can panic on empty slice. | Add `if len(detail.Runs) == 0 { … }` before the second access. |
| B6 | `internal/engineer/service.go:273-276` | P3 | One failing `provider.Get()` short-circuits the entire sync batch. | Continue past the candidate; mark it skipped. |
| B7 | `internal/api/handlers_experiments.go:315-322` | P3 | `recordAuditEvent` failure during `pause` is logged but client still gets `202`. | Return 500 (or queue the audit) on record failure. |
| B8 | `internal/api/live.go:59-81` | P3 | The reader goroutine can outlive its parent if the main loop exits first. | Cancel via `readDone` channel + `<-ctx.Done()` arm. |
| B9 | `internal/engineer/service.go:1102` | P3 | Workspace manifest load error swallowed during disk-copy edge case in sync. | Log at warn or fail the run. |
| B10 | `internal/api/handlers_admin.go:117-135` | P3 | Background cache invalidator goroutine never times out; relies on lifetime ctx. | Document or wire into app shutdown. |
| B11 | `internal/api/handlers.go:79-80` | P3 | A few list handlers skip `requireDB`. | Add the guard. |
| B12 | `internal/research/store_versions.go:153` | P3 | `_ = tx.Rollback(ctx)` swallows rollback errors. | Log at warn level. |
| B13 | `internal/api/handlers_admin.go:52-60` | P3 | `User-Agent` is logged unsanitized by client-error telemetry. | Truncate or hash. |
| B14 | `internal/httpserver/router.go:88` | P3 | IPv6 loopback handled with `strings.Trim("[]")`. | Use `url.Hostname()` / `net.ParseIP`. |
| B15 | `internal/engineer/service.go:144-150` | P3 | `LocalExecTimeout` / `LocalPromotionMaxRuntime` hard-coded; not env-driven. | Add config fields. |
| B16 | `internal/api/live.go:102-104` | P4 | WebSocket write errors disconnect silently with no log. | Log event-type/size on write failure. |

**What's healthy.** Error wrapping is disciplined (`%w` everywhere), defer-close patterns are consistent, the provider interfaces and `ErrProviderRunNotFound` sentinel are textbook, the operator-token middleware uses constant-time compare and threads context cleanly, and ctx propagation through long-running ops is uniform.

---

## Findings — Operator frontend (`web/`)

| # | File:line | Sev | Issue | Fix |
|---|---|---|---|---|
| F1 | `web/src/lib/schemas/*.ts` (34 sites) | **P2** | Heavy use of `z.object(...).passthrough()` masks server-side shape drift; defeats the goal of zod-as-source-of-truth. | Drop `.passthrough()` unless the server explicitly emits forward-compatible extras. |
| F2 | `web/src/routes/research/index.tsx:77`, `routes/discovery/index.tsx`, `routes/taste/index.tsx`, `routes/taste/deep-dive.tsx`, `routes/experiments/index.tsx:54`, `routes/artifacts/$artifactId.tsx` | **P2** | Several pages still call `fetchApi<T>` with a generic instead of `fetchApiParsed(schema)`. | Define list/detail schemas and migrate. |
| F3 | `web/src/lib/live-updates.tsx:191` | P2 | Throttle uses `now - lastInvalidatedAt < throttleMs` without a guard set; double-fire possible inside the same window. | Track in-flight invalidations in a `Set` keyed by query. |
| F4 | `web/src/routes/admin-tokens/index.tsx:20-26` | P3 | `issueToken` validates manually instead of via `fetchApiParsed`. | Switch to `IssueOperatorTokenResponseSchema`. |
| F5 | `web/src/routes/dashboard/index.tsx:98-103` | P3 | `experimentDetailQueries[index]?.data` couples to list order; WS-driven reorder can mis-render. | Key by `experiment.id` in a `Map`. |
| F6 | `web/src/routes/experiments/$experimentId.tsx:114-123` | P3 | Dependent queries fire with `proposal_id` undefined on first render. | Add `enabled: Boolean(exp?.proposal_id)`. |
| F7 | `web/src/components/error-boundary.tsx:77` | P3 | `formatApiError` invoked on bare `Error`; `code` may be undefined. | `instanceof ApiError` guard before formatting. |
| F8 | `web/src/lib/telemetry.ts:31` | P3 | `error.stack` shipped to backend may include filesystem paths. | Sanitize / truncate stack frames. |
| F9 | `web/src/routes/dashboard/index.tsx:270` | P3 | Icon-only navigation button has no accessible name. | `aria-label="Next stage"`. |
| F10 | `web/src/routes/admin-tokens/index.tsx:140` | P3 | Token-display input has `aria-label` only, no visible `<label>`. | Add `<label htmlFor>`. |
| F11 | `web/src/routes/experiments/index.tsx:62` | P3 | Empty list and "still loading" share the same UI string. | Distinguish on `isLoading`. |
| F12 | `web/src/router.tsx:193-213` | P4 | Four routes defined inline rather than via named imports. | Cosmetic — extract for consistency. |

**What's healthy.** Route-level `ErrorBoundary` plus `reportClientError` is robust with rate-limit + non-blocking POST; live-update plumbing has thoughtful throttling/visibility/backoff and tests; `validateSearch` everywhere uses strict zod with empty-coerce-to-undefined; admin-token gating is consistently applied; `z.infer` keeps types and schemas in lockstep where it's used.

---

## Findings — Database & migrations

| # | File:line | Sev | Issue | Fix |
|---|---|---|---|---|
| D1 | `migrations/000031_engineer_sessions.down.sql:5-48` | **P2** | Down migration restores the `prompt_versions.role` CHECK without `engineer`/`critic`; replay fails because rows already have those values. | Include `engineer`, `critic` in the restored constraint. |
| D2 | `scripts/seed.sql` | P2 | Seed never populates `engineer_sessions`, `engineer_iterations`, `critic_reviews`, or the new `experiments_workspace_*` columns / `success_criteria_json`. | Add representative fixtures so operator screens render the new surfaces post-`make seed`. |
| D3 | `migrations/000001_initial.up.sql` | P2 | `research_threads.current_manifest_id` and `proposals.current_manifest_id` are FKs but unindexed; the dashboard control-plane queries join through them. | Add `CREATE INDEX … ON research_threads(current_manifest_id)` and the proposals analogue. |
| D4 | `internal/api/handlers*.go` (mutating endpoints) | P2 | After `recordAuditEvent`, no `broker.Publish("control-plane", …)`; cache-invalidator only fires on the topics it already listens to. Verify that every mutating endpoint already publishes one of those, otherwise the dashboard sits stale until 15s TTL. | Audit each write path; either publish on the right topic or extend the cache subscription. |
| D5 | `migrations/000035_experiment_runs_git_iteration.up.sql:5-7` | P2 | Sparse unique index `(experiment_id, iteration) WHERE iteration IS NOT NULL` — confirm this matches the intended semantics. | If iteration is mandatory for these rows, add `NOT NULL`. |
| D6 | `migrations/000031,000032` | P3 | `CREATE TRIGGER` lacks an explicit drop; replay on a partially-rolled-back DB will fail. | `DROP TRIGGER IF EXISTS … ; CREATE TRIGGER …`. |
| D7 | `migrations/000034_experiments_workspace.up.sql` | P3 | `workspace_path` added without a backfill or NOT NULL note. | Document in migration comment. |
| D8 | `migrations/000036_proposals_success_criteria.up.sql` | P3 | Default `'{}'` plus `WHERE … <> '{}'` partial index is contradictory if empty means "absent". | Decide and align: either drop the default, or treat `'{}'` as present. |
| D9 | `internal/research/store.go:18` | P3 | `live` broker field is declared but never wired through. | Add `SetBroker` and call from `app.New`. |
| D10 | `internal/postgres/postgres.go:41` | P4 | `MinConns > MaxConns` is silently allowed when `MaxConns` defaults to 0. | Validate after defaults applied. |

**What's healthy.** Every migration has a `.down.sql`. `IF NOT EXISTS` is used consistently. ON DELETE behavior is explicit on the new tables. pgvector dimension is consistent at 1536. No `SELECT *` patterns. Pool initialization pings before serving. Audit-event `actor_kind`/`actor_ref` columns exist on every mutating path (the bug is that the writes pass `"human"`, not that the column is unused).

---

## Findings — Tests, CI, build, docs

| # | File:line | Sev | Issue | Fix |
|---|---|---|---|---|
| T1 | `README.md:9`, `CLAUDE.md:68` | **P2** | Both docs claim "29 numbered SQL migrations" / "currently 000001–000029" — actual count is 36. | Update to "36 (000001–000036)". |
| T2 | `Makefile:29`, `CLAUDE.md:13` | **P2** | `make ci` says "full PR gate" but does not run `web-e2e`; e2e only runs in `.github/workflows/e2e.yml`. Engineers running `make ci` locally believe they have parity. | Either include `web-e2e` (with a precondition warning) or amend doc to "fmt + lint + test + web-lint + web-test (e2e in GitHub Actions only)". |
| T3 | `internal/critic/` (missing) vs. `engineer-critic-harness-design.md` / `-plan.md` | **P2** | Phase-2 plan references `internal/critic/`; migrations 000031–000033 added DB scaffolding but the Go service does not yet exist. Plan and code are diverging. | Either start the service stub (even empty) so tests can guard the surface, or move the plan to `docs/archive/` if it has been re-scoped. |
| T4 | `internal/config/config.go:385`, `.env.example` | P3 | `TASTE_OUTCOME_BACKFILL_INTERVAL` is read by config but absent from `.env.example`. | Add with default `24h`. |
| T5 | `.github/workflows/e2e.yml:50,52,57` vs. `test.yml` | P3 | Action versions diverge (checkout v5/v4, setup-go v6/v5). | Pin to consistent versions. |
| T6 | `.github/workflows/test.yml:50-51` | P3 | Integration tests are skipped in CI; e2e workflow does run migrations against Postgres but unit-CI never exercises DB code. | Add a Postgres service to test.yml or document the gap. |
| T7 | `internal/engineer/service_test.go` | P3 | No test exercising the `ErrProviderRunNotFound` → `failure_class=provider_run_expired` branch despite it being a documented contract. | Add a `TestSyncHandlesProviderRunExpired`. |
| T8 | `internal/api/handlers_test.go:459` | P4 | A handful of `time.Sleep` calls in tests — small but a future flake risk. | Replace with conditional poll + timeout. |
| T9 | `operator-qa-report-2026-04-17.md` (repo root) | P4 | Latest QA report sits at the root rather than `docs/` or `docs/archive/`. | Move into `docs/`. |
| T10 | `internal/config/config.go` | P4 | 181-field `Config` struct with no automated `.env.example` drift check. | Long-term: codegen or pre-commit script comparing struct tags to `.env.example`. |

**What's healthy.** CI has concurrency cancellation and explicit security hardening; `Makefile` targets are coherent; integration tests are gated correctly; pgvector migrations are sequential and idempotent; the engineer-critic plan is unusually detailed. The single biggest doc-quality risk is plan-vs-code drift, which is well within the team's normal cleanup cadence.

---

## Combined top-priority hit list

If only five things get done this week, do these:

1. **(P1, B1)** Replace the eleven `ActorRef: "human"` literals with `OperatorNameFromContext`. Restores the audit-trail value of the per-operator-token work.
2. **(P2, T1+T2)** Resync `README.md` / `CLAUDE.md` migration count and clarify what `make ci` actually covers. Cheap, high signal.
3. **(P2, D1)** Fix the `000031_engineer_sessions.down.sql` constraint so a forward-replay after rollback works.
4. **(P2, D2)** Extend `scripts/seed.sql` to cover the engineer v2 + success-criteria tables so operator UI screens render against fresh seed data.
5. **(P2, T3)** Decide and document: is the Go-side `internal/critic/` service still planned for this sprint, or should the plan move to `docs/archive/`? Either is fine; drift is the problem.

---

## Candidate major improvement — Multi-Provider Cost Attribution & Fallback Orchestration

**One-liner.** A first-class layer that attributes every analysis + compute spend back to its proposal/thread/experiment and adaptively routes the engineer harness to cheaper providers as a thread approaches its `target_budget_cents` ceiling.

**Why now.**
- Engineer v2 amplifies cost risk: each experiment can run 4–5 critic iterations × N LLM calls, easily burning a thread's quarterly budget in a single session.
- `target_budget_cents` is already persisted on the strategic side, but there is no real-time sink that ties LLM token usage to that budget — `llm_runs` logs costs without gating them.
- The provider-pattern abstraction (`AnalysisProvider`, `ComputeProvider`) is the right seam to add a wrapper without leaking concerns into call sites; the work fits cleanly in front of existing implementations.

**Concrete shape.**
- New `internal/cost/` service that wraps every `AnalysisProvider` / `ComputeProvider` call, records cost + owner (`proposal_id` / `thread_id` / `experiment_id`) in a new `cost_attribution` table, and exposes rolling 24h/7d/30d aggregates.
- Per-thread budget tracker surfaced in `ControlPlaneMetrics` with 70/90/100% threshold events on the live broker.
- Adaptive routing hook: when a thread crosses 70%, the engineer harness selects a cheaper analysis model for the critic role; at 90%, it requires operator override to start a new iteration.
- New `GET /api/v1/admin/cost-projections` returning estimated spend-to-completion per active thread, consumed by Strategic Council and the dashboard.
- UI: per-experiment "cost so far / projected" chip on `/experiments/$id`, and a "pause-on-budget" operator action.

**Estimated scope.** ~2–3 weeks single dev: 1w cost service + provider wrappers, 1w UI + metrics export, ~3–5 days hardening + tests.

**Risks.**
- Easy to miss a callsite — under-counting risks hiding cost from the operator. Mitigation: enforce a wrapping middleware at provider construction so call sites cannot bypass it.
- Provider fallback is non-trivial when structured-output schemas drift between models (Claude vs. GPT-5.4); the existing mock provider is a useful contract test.

**Alternative considered & rejected.** "Expand Architect into proposal-revision loops" is already on the Build 3 roadmap and would duplicate planned work. Cost attribution is orthogonal and unblocks safety/autonomy for every downstream Build, including the existing roadmap items.

---

*Report generated by parallel-agent audit on 2026-04-26. Inputs: 4 review subagents (backend / frontend / database / tests-CI-docs) + 1 strategic-improvement scout.*
