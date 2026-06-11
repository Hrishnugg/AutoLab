# AutoLab Daily Audit — 2026-06-11

Branch: `claude/happy-franklin-1ydbh1`
HEAD at audit: `a1afd1e` (Merge PR #14 — engineer-v2 slice4c signal lifecycle)
Migrations applied: `000001`–`000038`
Auditor: Claude (parallel sub-agent fan-out across backend, pipeline services, frontend, data/security)

## Severity Legend
- `P1` — major workflow blocker or correctness bug
- `P2` — meaningful defect, contract risk, or operator-visible regression risk
- `P3` — minor defect, drift, or hardening opportunity
- `P4` — informational note

---

## Cross-Cutting Themes

1. **Confidence pipeline contamination.** Reviewer service emits axis scores in 0..100 space without passing them through `confidence.Normalize` before they reach downstream council/strategic aggregators that assume 0..1. This silently miscalibrates every escalation path.
2. **Engineer / Engineer2 dual stack risk.** The two execution stacks now coexist; reviewed-workspace launches in the legacy stack do not feed back into Engineer2 supervision, creating a class of orphaned runs if the parent session dies mid-flight.
3. **Schema/error-code drift between Go and the operator UI.** Only ~25% of frontend fetches enforce a zod schema, and `formatApiError` maps roughly 8 of ~60 backend error codes — both will surface as silent UX failures as the backend continues to grow.
4. **Migration hygiene drift.** Migrations have moved from 000030 (last documented in CLAUDE.md) to 000038. Several `CREATE TABLE` statements lack `IF NOT EXISTS`, and constraint churn on `workflow_runs` enum CHECKs is significant.
5. **Documentation drift.** `CLAUDE.md` references 000029/000030 as the latest schema landmarks; eight subsequent migrations are undocumented. Seed script consistency was not re-verified against 000031–000038.

---

## Findings — Backend (Go services & API)

| Severity | File:Line | Finding | Suggested Fix |
|---|---|---|---|
| P1 | `internal/providers/local_python.go:114` | `cancel()` only fires on the error path; on success the run context is never cancelled and the wait goroutine leaks. | Replace conditional cleanup with `defer cancel()` immediately after `context.WithCancel`. |
| P2 | `internal/api/live.go:56` | `subscriptionUpdates` channel is never closed; if the reader goroutine exits before the handler, a write panics; if the handler exits first, the goroutine deadlocks. | `defer close(subscriptionUpdates)` from the writer; main loop handles closed channel via `ok` flag. |
| P3 | `internal/providers/modal.go:459,495` | `waitForCompletion` uses `context.Background()` for sandbox file I/O, so a stuck Modal sandbox hangs the goroutine indefinitely. | Plumb a bounded `context.WithTimeout` from the caller for output reads. |
| P3 | `internal/httpserver/router.go:114` | WebSocket route is mounted outside the `middleware.Timeout` group at line 116, leaving it exposed to slow-client resource exhaustion. | Apply a write/read deadline or per-connection idle timeout on the upgrader. |
| P4 | `internal/api/live.go:23,27` | Two early-return paths in the WS handler use `http.Error` instead of `writeError`, breaking the JSON error envelope contract. | Replace with `writeError(w, http.StatusServiceUnavailable, "live_broker_not_configured", "")`. |

**Top backend concerns**
- Context-leak pattern in compute providers.
- WebSocket channel safety + missing timeout middleware.
- Inconsistent error envelope on the live endpoint.

---

## Findings — Pipeline Services

| Severity | File:Line | Finding | Suggested Fix |
|---|---|---|---|
| P1 | `internal/reviewer/service.go:256–299` | Reviewer axis confidence is heuristically computed in 0..100 space and persisted without `confidence.Normalize`, polluting council/strategic aggregation. | Normalize per-axis scores before `UpsertProposalReview`. |
| P2 | `internal/engineer/reviewed_launch.go:42–196` | `LaunchReviewedWorkspace` dispatches a full run that bypasses the Engineer2 supervisor; if the session exits before the run completes, the post-run critic hook is never invoked. | Either route the run id back through `engineer2.dispatcher.HandlePostRun`, or fail fast if the parent session is not healthy. |
| P2 | `internal/council/service.go:235` | Partial round failures log but never persist `retry_evidence` / `failure_class` to `experiment_runs`, so operators cannot detect retry-worthy LLM hiccups. | Call `ApplyExperimentRunSync` with `failure_class="council_round_partial_failure"` and `retryable=true`. |
| P2 | `internal/strategic/service.go:279–298` | Per-seat strategic-round errors are swallowed; the `strategic_council_sessions` row never records failure metadata. | Classify and write `failure_class`/`failure_stage` on the session record. |
| P2 | `internal/critic/service.go:144` (engineer2 iteration verdicts) | Critic confidence is stored without normalization. | Normalize before persist. |
| P3 | `internal/engineer2/post_run_supervisor.go:123` | `os.ReadFile` over the workspace runs without a timeout — a slow disk blocks post-run routing. | Use a context with deadline and check `ctx.Done()` between reads. |
| P3 | `internal/engineer/engineer.go` (Sync/Dispatch) | Provider callbacks not cancellable from the supervisor's signal channel; shutdown may stall on a long `GetRun`. | Propagate `session.Context()` into provider calls. |

**Top pipeline concerns**
- Reviewer→Council→Strategic confidence corruption (P1).
- Reviewed-workspace launches silently orphaned when Engineer2 session dies.
- Strategic council failures invisible to operators (no failure metadata persisted).

---

## Findings — Operator Frontend (`web/`)

| Severity | File:Line | Finding | Suggested Fix |
|---|---|---|---|
| P1 | `web/src/lib/format.ts:84–94` | `API_ERROR_MESSAGES` covers ~8 codes; backend `internal/api/errors.go` emits ~60 (e.g., `pause_unsupported`, `not_ready`, `experiment_not_found`, `council_round_partial_failure`). Users see raw codes. | Codegen the map from the Go error constants, or at minimum back-fill every code referenced in `errors.go`. |
| P2 | `web/src/routes/**` (≈53 of 71 fetches) | Most page fetchers still use `fetchApi<T>` with a type-only cast, not `fetchApiParsed` with a zod schema. Backend drift will not be caught. | Wrap every API call in a zod-validated parser; introduce envelope schemas (`itemsOf(T)`, `withOverview(T)`). |
| P2 | `web/src/lib/live-updates.ts` | Live subscriptions on several routes (notably editor-sessions and the dashboard taste subview) omit topics that emit relevant updates (`jobs`, `prompt-versions`, `manifests`). | Cross-reference each route's `queryKey`s against the broker's publish topics; add missing subscriptions. |
| P3 | `web/src/components/error-boundary.tsx:77` | Fallback message is generic; render-time errors and API errors are indistinguishable to the operator. | Branch on `error instanceof ApiError` for the fallback copy. |
| P3 | `web/src/routes/council/index.tsx:202` (and similar mutation handlers) | Caught errors call `formatApiError` for display but never call `reportClientError`, so failed approval/escalate actions never reach the telemetry sink. | Wrap mutation `onError` with telemetry post. |
| P3 | `web/src/lib/schemas/experiments.ts:11,35,48` | `.passthrough()` on experiment envelopes hides additive/removed-field drift. | Keep `.passthrough()` only where the backend explicitly returns operator-defined metadata; tighten the core record. |

**Top frontend concerns**
- ~52 unmapped backend error codes render as raw strings to operators.
- Schema validation gap covers majority of routes; contract drift is silent.
- Live subscription topic mismatch will surface as "page looks stale until refresh" on several screens.

---

## Findings — Data Layer, Tests, Security

| Severity | File:Line | Finding | Suggested Fix |
|---|---|---|---|
| P2 | `migrations/000005`, `000013`, `000014`, `000016`, `000021`, `000023`, `000024`, `000026`, `000028`, `000030` | `CREATE TABLE` without `IF NOT EXISTS`; replay/disaster-recovery hostile. | Add `IF NOT EXISTS` retroactively in a follow-up migration or convert to a single idempotent bootstrap script. |
| P2 | `internal/api/handlers_admin.go:33` | `POST /api/v1/client-errors` accepts unlimited request volume from any origin and pushes straight to `slog`. | Add IP-based rate limiting + body size cap; consider requiring an operator session token in production builds. |
| P2 | `internal/api/handlers_admin.go:77` | Token redaction regex `[^\s&"',;)]+` may not match the `op_<24hex>` token format in all log lines (e.g., trailing comma). | Add an explicit `op_[a-f0-9]{24}` redaction pattern. |
| P2 | `Makefile:29` (`make ci`) vs `.github/workflows/test.yml` | `make ci` does not run `go mod tidy -check`, `npx tsc -b`, or Playwright; "green locally" does not match CI. | Either expand the `ci` target or document the gap explicitly. |
| P3 | `migrations/000001_initial.up.sql:357` (`audit_events`) | Filter by `actor_kind` (operator_control.go:293) has no supporting index. | Add `CREATE INDEX ... ON audit_events(actor_kind, created_at DESC)` in a new migration. |
| P3 | `internal/ingest/`, `internal/postgres/` | Zero `_test.go` files. | Add at least smoke coverage for the public surface. |
| P3 | `web/src/routes/admin-tokens/index.tsx` | No vitest coverage for the token-management UI; this is the screen issuing real secrets. | Add a happy-path render test + revoke confirmation flow. |
| P3 | `scripts/seed.sql` | Last verified against migration 000030; eight migrations have landed since. | Re-verify TRUNCATE/INSERT order against the current FK topology. |
| P3 | `web/playwright.config.ts:13` | `PLAYWRIGHT_USE_SYSTEM_CHROME` toggles between bundled Chromium and system Chrome silently. | Log the resolved browser at startup; warn if the system path is used outside CI. |
| P4 | `internal/integration/`, `internal/engineer2/e2e_test.go` | Gated on `AUTOLAB_RUN_DB_INTEGRATION=1` / `AUTOLAB_RUN_ENGINEER_E2E=1`; CI does not export either. | Run them in a dedicated CI matrix entry that brings up the postgres service. |

**What is doing well**
- Constant-time admin-token compare (`internal/api/auth_validator.go:36`).
- `operator_tokens` sha256-only storage + first-8-char prefix + soft-delete revoke is implemented cleanly.
- All operator-control aggregations use parameterized SQL — no injection risk surfaced.
- Service/store separation holds across every pipeline-stage service (no rogue `pgxpool` access).

---

## Aggregate Severity Roll-up

| Area | P1 | P2 | P3 | P4 |
|---|---|---|---|---|
| Backend services & API | 1 | 1 | 2 | 1 |
| Pipeline services | 1 | 4 | 2 | 0 |
| Frontend | 1 | 2 | 3 | 0 |
| Data / tests / security | 0 | 4 | 5 | 1 |
| **Totals** | **3** | **11** | **12** | **2** |

The three P1s share a common shape: confidence-pipeline correctness (Reviewer), context lifecycle on the happy path (local_python provider), and frontend error legibility (~52 unmapped codes). None of them is a hard outage, but each silently degrades a class of operator decisions.

---

## Recommended Major Feature for This Cycle

### Cost-Aware Provider Orchestrator with Budget Guardrails

**Why this and not something else.** AutoLab already plugs in six analysis providers (`openai`, `anthropic`, `gemini`, `deepseek`, `kimi`, `mock`) and three compute providers (`modal`, `local_python`, `mock`), and the operator-metrics endpoint already exposes per-window LLM token sums and per-provider latency percentiles. What's missing — and what the audit kept brushing up against — is the orchestrator that *uses* those signals to make spend-aware routing decisions and to refuse work when a budget would be exceeded. Today, a misconfigured prompt or runaway loop can sink an unbounded amount of money before anyone notices.

**Proposed scope (one milestone, ~2 sprints).**
1. **Budget registry.** New table `provider_budgets` keyed by `(scope, provider, window)` where `scope ∈ {global, workflow_kind, experiment_id}`. Stores `limit_cents`, `window_seconds`, `rolling_consumed_cents`, `breach_action ∈ {warn, pause_new_dispatch, hard_stop}`.
2. **Routing middleware.** A thin `providers.Router` that wraps `AnalysisProvider`/`ComputeProvider` and consults the registry before every dispatch. On breach: emit a `cost-budget` live broker event, write an `audit_event`, and refuse the call with `ErrBudgetExceeded` (new sentinel — handled by Engineer2's failure classifier alongside `ErrProviderRunNotFound`).
3. **Failover policy.** When the primary provider returns a transient error (5xx / rate-limit / circuit-open), the router consults a configured fallback chain (`openai → anthropic → kimi` etc.) and records the chosen provider on the resulting `llm_run` row.
4. **Operator surface.** New `/budgets` route in the operator UI: per-provider gauge, breach log, in-flight pause toggle. Reuses the existing 15s control-plane cache + live broker invalidation pattern.
5. **Backstop instrumentation.** Extend `/api/v1/admin/metrics` with `budget_state` so the dashboard's Failure Watch card can show "budget pressure" alongside experiment failure counts.

**Why this lands cleanly on the current codebase.**
- Provider-pattern interface already isolates the wrap point.
- `llm_runs` and `experiments.cost_cents` are already tracked; budgets just integrate the deltas.
- The live broker already invalidates the control-plane cache, so a new `cost-budget` topic plugs into the existing UI freshness story for free.
- Pairs naturally with the audit's recommendation to classify reviewer/strategic failures — `failure_class="budget_exceeded"` is a clean addition to the migration-000029 vocabulary.

**Out of scope for this milestone:** automatic prompt-cost estimation before dispatch (would need token counting in the request path) and reinforcement-style cost-vs-quality routing (premature given mock+5 providers in the catalog).

---

## Action Items for Tomorrow

1. Open a focused PR for the three P1s — they are independent and small:
   - Normalize reviewer axis confidence at the emit boundary.
   - `defer cancel()` in `local_python` provider.
   - Back-fill the `formatApiError` code map (script-generated from `errors.go`).
2. Re-verify `scripts/seed.sql` against migrations 000031–000038 before next `make seed`.
3. Update `CLAUDE.md` migration paragraph to reference 000038 and to call out the engineer/engineer2 coexistence rule (when each is responsible for a run).
