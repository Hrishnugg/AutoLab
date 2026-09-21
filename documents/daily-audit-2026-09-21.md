# AutoLab Daily Audit — 2026-09-21

Automated repo audit and coder review. Four parallel review passes: Go backend, React frontend, build/test/CI health, and docs & spec alignment. Findings below are ranked most-severe first within each section, with file:line references where relevant.

## Rollup

| Area                | Verdict                                                                                     |
| ------------------- | ------------------------------------------------------------------------------------------- |
| Go build / vet / test / fmt | PASS. All packages compile and test clean; no gofmt drift; no vet findings.          |
| Frontend            | Healthy overall — no `any`, no `@ts-ignore`, WS lifecycle is thorough, ErrorBoundary + telemetry wired end-to-end. 8 convention-drift findings. |
| Backend             | 5 high-value findings (auth posture + audit attribution). 8 minor debt items. No SQL-injection surface, zero TODO/FIXME/XXX, `rows.Close()` hygiene good. |
| Docs                | CLAUDE.md is meaningfully stale relative to AGENTS.md and the code. Roadmap tracker frozen at 2026-03-29. `documents/` folder did not exist before today. |
| Migrations / .env   | Sequential 000001–000038, no gaps. `.env.example` fresh (178 lines).                        |
| CI workflows        | `test.yml` + `e2e.yml` intact; recent commits are e2e stabilization, not disablement.       |

## 1. Backend — high-value findings

1. **Admin routes fail OPEN when `OPERATOR_ADMIN_TOKEN` is unset.**
   `internal/httpserver/router.go:194-197` installs `requireAdminToken` only when `adminToken != ""`. Framed as dev/test back-compat, but in production a forgotten env var silently disables auth on every `/admin/*` write and on `experiments/{id}/{cancel,pause,rerun}`. The DB-token path from migration 000030 would still work — the middleware should fail-closed unless an explicit `AUTH_OPTIONAL=true` opt-in is set.

2. **Audit events do not attribute the real operator.**
   The middleware threads the resolved operator name onto `r.Context()` via `WithOperatorName`, but nearly every admin handler hardcodes `ActorRef: "human"`:
   - `internal/api/handlers_experiments.go:271-272, 316-317`
   - `internal/api/handlers_discovery.go:182-183`
   - `internal/api/handlers_strategic.go:194-195`
   - `internal/api/handlers_taste.go:555-556`
   - `internal/api/operator_control.go:379-380, 423-424, 456-457, 499-500`
   Only `handlers_admin_tokens.go:55, 89` reads `OperatorNameFromContext`, and even there just for `slog`, not the audit row. This defeats the point of per-operator tokens at the audit boundary.

3. **Token issuance / revocation is not audit-logged in the DB.**
   `internal/api/handlers_admin_tokens.go:56-61, 90-93` writes only to `slog.Info`. Issuing or revoking admin authority is exactly what should be persisted via `CreateAuditEvent` with operator attribution.

4. **`/api/v1/ws` has no auth, only an Origin check.**
   `internal/api/live.go:26-29, 134-146` accepts any localhost origin and streams the full control-plane broker feed (proposals, experiments, jobs, council, etc.). Anything on the host — SSH-tunnel port-forward, malicious local dep — can subscribe. `LiveWebSocket` should share the admin-token gate or use a signed handshake.

5. **CORS `AllowedHeaders` is missing `X-Operator-Token`.**
   `internal/httpserver/router.go:94` lists only `Content-Type, Authorization`. Cross-origin admin writes from Vite dev (:5173 → :8080) trigger a preflight the browser rejects; today masked by Vite's proxy, silently broken for direct browser calls. Also `AllowCredentials: true` + permissive `AllowOriginFunc` is dev-only posture with no comment.

## 2. Backend — minor / debt

6. **Scout goroutine fan-out is unbounded.** `internal/scout/service.go:180-202` spawns one goroutine per candidate; a large batch fires N concurrent LLM calls. Add a semaphore.
7. **engineer2 cleanup paths swallow errors with `context.Background()`.** `internal/engineer2/session.go:193, 199, 215, 221, 273, 777, 818, 820` and `supervisor.go:326, 337, 456`. Legitimate outer-context-dead cleanups, but a terminal DB write failure leaves `workflow_runs` inconsistent with no log. Wrap in `logger.Warn` on error.
8. **Test-gap.** `internal/ingest/service.go` (186 LoC) and `internal/postgres/postgres.go` (74 LoC) have no `*_test.go`. `internal/discoverymesh/agenda_hybrid.go` (1122 LoC) and `planner.go` (430 LoC) lack dedicated tests (may be exercised indirectly by `service_test.go`).
9. **File-size / responsibility bloat.** `internal/engineer/service.go` = 1672 LoC, `internal/research/discovery_mesh.go` = 2105 LoC, `internal/research/manifest_context.go` = 1314 LoC, `internal/app/app.go` = 1359 LoC. Candidates for per-verb splits.
10. **Redundant hash compare in `ValidateOperatorToken`.** `internal/research/operator_tokens.go:149-165` selects `WHERE token_hash = $1` and then `subtle.ConstantTimeCompare`s the same hash. The compare is theatrical; the sha256 lookup already dominates timing.
11. **`writeError` inconsistency.** `internal/api/handlers_admin.go:200` returns `err.Error()` directly on readyz failures instead of the code+message envelope everything else uses.

## 3. Backend — clean

- Zero `TODO/FIXME/XXX/HACK` across `internal/` — genuinely impressive discipline.
- No SQL-injection surface. Every dynamic clause sampled uses numbered `$N` placeholders with parameter binding.
- `rows.Close()` hygiene is good; earlier scan hits that looked like leaks were `r.URL.Query()`, not DB.
- Only one `BeginTx` (`internal/research/store_versions.go:148`), with correct `defer tx.Rollback` + explicit commit.
- Only `panic(` calls are in `internal/testdb/testdb.go:287` and one test setup fallback.
- `engineer` vs `engineer2` is not half-done drift — they are wired in parallel by design (`internal/app/app.go:38, 82-84, 148-152, 777-799`): `engineer` handles launch/dispatch, `engineer2` handles OpenCode-driven authoring iterations.

## 4. Frontend — findings (~8)

The operator UI is in good shape: no `any`, no `@ts-ignore`, WS reconnect + jitter + offline/online/visibility + destroyedRef cleanup is thorough, ErrorBoundary + telemetry pipeline is end-to-end with a rate limit, `VITE_OPERATOR_TOKEN` is never console-logged, router registers every nav route.

1. **`fetchApi<T>` (unparsed) still used in ~20 places** — a direct bypass of the "zod at the fetch boundary" claim in CLAUDE.md. Notable sites: `web/src/routes/dashboard/index.tsx:56,61,66,77,85`; `council/index.tsx:68,73,78,83,88,101,108`; `manifests/index.tsx:40,45,50`; `proposals/index.tsx:180,186`; `threads/index.tsx:148`; also llm/discovery/taste/memory/jobs/artifacts index pages. `fetchApiParsed` is fully adopted only in engineer-session, admin-tokens, jobs/$jobId, artifacts/$artifactId, manifests/$manifestId, and partially in experiments/$experimentId.
2. **Raw `fetch()` at `web/src/routes/artifacts/$artifactId.tsx:46`** bypasses `api-client` entirely for artifact preview text — skips shared envelope handling and dev warn hooks.
3. **`formatApiError` covers only 9 codes** at `web/src/lib/format.ts:84-94`. The backend emits 60+ codes (`missing_experiment_id`, `no_active_run`, `pause_unsupported`, `active_run_exists`, `experiment_not_found`, `proposal_not_found`, `thread_not_found`, `engineer_session_not_found`, `invalid_decision`, `invalid_portfolio_tier`, `token_not_found`, `direction_watch_not_found`, `taste_backtest_not_found`, `live_broker_unavailable`, …). Everything else falls through to the raw server `message` — readable, but not the curated UX CLAUDE.md implies.
4. **Detail pages filed as `index.tsx` violate the `$paramId.tsx` convention.** `web/src/routes/proposals/index.tsx` mounts at `/proposals/$proposalId` via `useParams`; same for `threads/index.tsx`. Neither has a listing route registered in `web/src/router.tsx`.
5. **ErrorBoundary is applied once at the root** (`web/src/components/layout/root-layout.tsx:14`), keyed on `routeKey`, not "one per route" as CLAUDE.md states. Key-remount gets similar behavior — doc/code drift, not a defect.
6. **`/admin/tokens` route is registered but not linked from the nav bar** (`web/src/components/layout/nav-bar.tsx`). Operators must know the URL. The one-time-reveal banner (`admin-tokens/index.tsx:88`) also has no auto-hide / clipboard-clear.
7. **Fallback-poll effect depends on the whole `context` object** (`web/src/lib/live-updates.tsx:437-449`), so the interval is re-created on every live event. Correct (prior cleanup fires), but wasteful and can prevent the interval from ever actually elapsing under a steady event stream.
8. Nit: `web/src/lib/live-updates.tsx:191` reads `now-lastInvalidatedAt` (no surrounding spaces).

## 5. Build / test / CI health

- `go build ./...` clean. `go vet ./...` clean. `gofmt -l .` clean. `go test ./... -count=1 -short` all packages OK. Slowest: `internal/providers` 16.1s; everything else <1s.
- `go` packages without tests (informational, not failures): `cmd/lab`, `internal/ingest`, `internal/postgres`.
- Web lint / vitest not exercised in this sandbox (`web/node_modules` not present; `npm ci` would take several minutes and is done in CI). The eslint config and lint script themselves look fine; a normal install restores them. `.github/workflows/test.yml` runs `npm ci` first, so CI is unaffected.
- CI workflows (`test.yml`, `e2e.yml`) are both intact; recent CI churn is Playwright/e2e stabilization (`19dc469`, `2622c0c`, `e2d4045`, `bf5258f`), not disablement. Integration tests are gated by `AUTOLAB_RUN_DB_INTEGRATION=1` and skipped in CI by design.
- Migrations: 76 files under `migrations/` (38 up + 38 down), sequential 000001–000038, no gaps. Newest: `000038_git_artifact_kinds`.
- `.env.example` present, 178 lines, matches CLAUDE.md variables.

## 6. Docs & spec alignment

Meaningful stale spots:

- **CLAUDE.md drift.**
  - Line 68 says "currently 000001–000029" — repo is at **000038**.
  - "Key Directories" lists ~10 packages; `internal/` actually contains **32**. Present-but-undocumented and load-bearing: `internal/engineer2/`, `critic/`, `opencode/`, `mcpserver/`, `workspace/`, `automation/`, `discoverymesh/`, `discoverysources/`, `taste/`, `fulltext/`, `ingest/`, `integration/`, `storage/`, `postgres/`, `testdb/`.
  - Workspace path in CLAUDE.md is v1 only (`.data/workspaces/{experiment-id}/{run-id}/`); Engineer v2 uses `$AUTOLAB_RESEARCH_ROOT/<thread_id>/<experiment_id>/` per `docs/operators/engineer-v2-runbook.md:64-73`.
  - Missing env vars: `OPENCODE_*`, `ENGINEER_SESSIONS_ENABLED`, `CRITIC_*`, `AUTOLAB_MCP_*`, `AUTOLAB_RESEARCH_ROOT`.
  - Council is described as 3-seat; strategic council is 5-seat now (README, spec-feature-parity-audit).
  - `AGENTS.md` is the up-to-date sibling — CLAUDE.md needs an AGENTS.md-parity refresh.
- **Roadmap docs frozen.** `docs/archive/roadmap-tracker.md`, `spec-feature-parity-audit.md`, `final-vision-convergence-plan.md`, `scout-mesh-vision.md` are all stamped 2026-03-29 and never mention engineer2/critic/opencode/MCP/session-supervisor. Living under `docs/archive/` makes the freeze intentional, but no refreshed roadmap has replaced them.
- **Filing inconsistency.** `operator-qa-report-2026-04-17.md` sits at repo root; `operator-qa-report-2026-04-16.md` is in `docs/archive/`. Pick one home.
- **Absolute paths.** `README.md:83` and `docs/archive/roadmap-tracker.md:217` hard-code `/Users/hrishihari/Projects/AutoLab/...` — dead links on any other machine.
- **`documents/` folder did not exist** before this run; created today as the home for daily audits.

Shipped but never entered the roadmap tracker: Engineer v2 harness, Critic, OpenCode session supervisor, session-scoped MCP, per-operator tokens, success-criteria proposals, failure taxonomy.

## 7. Proposed major feature — self-improvement loop

Grounded in the docs audit and the spec: the **self-improvement loop** described in Spec §6 is the lab's defining differentiator that still has zero code. Every primitive it needs already exists:

- `prompt_versions` table and versioning surface — ready to be the change target.
- `llm_runs` full-trace table — ready to be the training signal.
- Reviewer / Critic outcomes + `failure_class` (migration 000029) — ready to be the label.
- `experiment_runs` cost + latency + review score aggregates in `internal/research/metrics.go` — ready to be the objective.
- Council escalation + `operator_control` audit trail — ready to be the human-in-the-loop for staged rollout.

Proposed shape (concrete enough to slot into an existing slice):

1. **Signal collector (`internal/selfimprove/collector.go`)** — for each terminal experiment/run, extract a triple `(prompt_version_id, outcome_score, cost_signal)` where outcome_score is a normalized blend of Reviewer decision + Critic health + experiment success rate. Runs on the same background loop as chronicler.
2. **Candidate generator (`internal/selfimprove/proposer.go`)** — takes a rolling window (e.g. 7d) of underperforming prompt versions, asks an analysis provider for a targeted rewrite with the specific failure_class breakdown as context. Emits a `prompt_version` row with `status=proposed` and provenance linking back to the failing runs.
3. **Shadow evaluator (`internal/selfimprove/shadow.go`)** — reuses the existing job manager to run the candidate prompt against a fixed replay set of past `llm_runs` and score the delta before it goes live. Rejects regressions automatically; escalates ties to the operator.
4. **Staged rollout gate** — extends `thread_allocation_overrides` (migration 000029) to a per-prompt canary flag: 10% → 50% → 100%, with auto-rollback if `outcome_score` drops beyond a threshold in the canary window.
5. **Operator surface** — a `/self-improve` route showing proposed candidates, their shadow-eval deltas, rollout state, and a one-click promote/revert. Reuses the admin-token gate and the audit-event trail (fixing finding #2 above along the way).

Why this ranks above the other candidates surfaced (long-lived Architect programs, broader compute providers, Taste v2, mid-session engineer2 feedback): the alternatives all deepen an existing pillar. This one *turns on a pillar that is currently at 0%* while reusing plumbing that is already built. It is also the one improvement whose value compounds monthly — every experiment the lab runs becomes training data for the next prompt.

Rough sizing: ~2 slices. Slice 1 = collector + candidate generator behind a feature flag with no rollout logic (safe to ship dark). Slice 2 = shadow evaluator + staged rollout + operator route.

## 8. Recommended follow-ups for the coming week

Ordered by leverage:

1. Fix the fail-open admin auth (backend #1) and add real operator attribution to audit rows (backend #2, #3). Small, contained, high-value security cleanup.
2. Refresh `CLAUDE.md` to AGENTS.md parity (docs).
3. Sweep `fetchApi<T>` → `fetchApiParsed` in the ~20 identified routes (frontend #1).
4. Add `X-Operator-Token` to CORS `AllowedHeaders` and gate `/api/v1/ws` (backend #4, #5).
5. Add a semaphore to Scout goroutine fan-out (backend #6).

Nothing on the audit blocks a release today; the auth-posture fixes should land before any deployment outside the operator's LAN.
