# AutoLab Daily Audit — 2026-06-12

## Method

Five parallel read-only audit agents covered:

1. **Pipeline services** — `internal/{scout,architect,reviewer,council,strategic,engineer,engineer2,critic,chronicler,manifests,ingest,automation}`
2. **Infrastructure & API** — `internal/{api,app,httpserver,jobs,live,cache,providers,research,llmtrace,memory,config}` + `cmd/lab`
3. **Frontend** — `web/src/`, routes, lib, components, vitest + Playwright config
4. **Database & migrations** — `migrations/000001`–`000038`, `scripts/seed.sql`, and `internal/research/` queries
5. **Tests, CI, docs, hygiene** — Makefile, `.github/workflows/`, `scripts/`, `docs/`, `.env.example`, root specs

Two agent findings were filtered after spot-verification: the `gpt-5.4` model default flagged as a "non-existent model" is intentional per `CLAUDE.md` and `.env.example`; the admin-token "open when env unset" pattern is **documented** legacy behavior at `router.go:189-193`, not a bypass — listed below as a hardening recommendation rather than a critical bug.

---

## Executive Summary

The codebase is in healthy shape overall: 34/37 internal packages have tests, CI runs `make ci` on every PR, secrets are not checked in, and dependencies are current. Recent engineer2 / critic / mcpserver / opencode work landed cleanly and is reasonably well-tested.

The most pressing risk surface clusters around **context propagation in engineer2** (cancellation does not flow into supervised sessions, risking goroutine leaks and budget overruns) and **operational visibility for long-running JSONB-heavy operator queries** (no GIN indexes on `workflow_runs` / `llm_runs` payloads). Below is the prioritized punch list.

---

## Findings by Severity

### Critical (fix this sprint)

| # | Area | File:Line | Finding |
|---|------|-----------|---------|
| C1 | engineer2 | `internal/engineer2/dispatcher.go:327` | `runSupervisedSession` creates `context.WithCancel(context.Background())` instead of using the passed-in `ctx`. Caller cancellation and deadlines are silently dropped, allowing supervised sessions to outlive their expected timeout. |
| C2 | engineer2 | `internal/engineer2/dispatcher.go:335-341` | Goroutine spawned for supervised session has no shutdown semantics tied to caller context — combined with C1, on cancellation the goroutine continues to completion. Resource leak under load. |
| C3 | cache | `internal/cache/ttl.go:33-70` | `SingleValue.Get` records `loadErr` but does **not** clear `c.fetched` on failure. Subsequent callers receive the stale value + the cached error rather than re-attempting. A single transient DB blip can poison the control-plane overview cache for the full TTL window. |
| C4 | engineer2 | `internal/engineer2/session.go:193,199,215,221,273`; `post_run_supervisor.go:57,75` | Multiple `context.Background()` calls in error paths during workflow completion. Loses deadline information and prevents graceful shutdown propagation. |

### High

| # | Area | File:Line | Finding |
|---|------|-----------|---------|
| H1 | DB indexing | `migrations/000001_initial.up.sql:137-139` + `internal/research/operator_control.go:566-568,782-783` | `workflow_runs.{input_payload,output_payload}` and `llm_runs.{request_payload,response_payload,structured_output}` have no GIN indexes. Operator dashboard queries that materialize these columns will degrade >10× past ~100k rows. |
| H2 | DB FK | `migrations/000018` (proposals.current_manifest_id) | `ON DELETE SET NULL` allows silent orphaning when manifests are deleted. `GetProposalOperatorRecord` does not guard against NULL in subselects. Consider `ON DELETE RESTRICT` + explicit operator workflow for manifest deletion. |
| H3 | WebSocket | `internal/live/live.go:39,63` | Reader goroutine calls `conn.ReadJSON()` with only the 45s read deadline. A slow / partial-frame client holds a goroutine for the full window. With many slow clients goroutines accumulate; broker has no per-client connection bound. |
| H4 | providers | `internal/providers/openai_analysis.go:468,521` | `call.RequestPayload` and `call.ResponsePayload` persisted in `analysis_calls` may include full system prompts and structured-output schemas. `llm_runs` is exposed to operators via `/api/v1/admin/llm-runs`. Prompts (potentially containing prompt-engineering IP, internal heuristics, or operator-injected context) flow to anyone with an admin token. Consider a redaction layer or a separate `llm_runs_admin_only` access tier. |
| H5 | DB rollback safety | `migrations/000038_git_artifact_kinds.down.sql:3-4` | Down migration `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')`. Permanent data loss on rollback with no archival step. |
| H6 | frontend | `web/src/routes/jobs/index.tsx:243-248` and `web/src/routes/jobs/$jobId.tsx:166` | Mutations invalidate broad `['jobs']` / `['audit']` keys but not the specific job detail query. Operator-initiated retries from the detail page wait for the next live event or the 5s poll, causing a stale-state window. |
| H7 | frontend | `web/src/lib/live-updates.tsx:254-265` | WebSocket message-parse errors are caught silently; subscribers can stop receiving updates on a single malformed frame. `fallbackIntervalMs` is opt-in per page, so most screens have no safety net. |
| H8 | tests | `internal/ingest/` | Zero `*_test.go` files. Discovery sources, arxiv parsing, and the OpenAlex/GitHub/HuggingFace adapters are covered only via the integration suite. Regressions here block the entire pipeline upstream. |

### Medium

| # | Area | File:Line | Finding |
|---|------|-----------|---------|
| M1 | concurrency | `internal/council/service.go` (~`collectVotes`) and `internal/strategic/service.go:327-332` | Parallel vote collection has no per-vote timeout. A slow analyzer provider blocks the full round; a stuck goroutine has no cancellation hook. |
| M2 | jobs | `internal/jobs/manager.go:96-112,125` | `Submit()` spawns goroutines without a timeout context and `SubmitPersisted` calls `CreateWorkflowRun` without an explicit DB-call timeout. Connection-pool exhaustion risk under failure modes. |
| M3 | live broker | `internal/live/broker.go:196-201` | `onDrop` callback fires on every dropped event, not per burst. A slow subscriber can emit hundreds of drop notifications per second into the metrics/log path. |
| M4 | a11y | `web/src/components/ui/{filter-bar,status-dot}.tsx`; `web/src/routes/admin-tokens/index.tsx` | Filter pills lack keyboard handlers; status dots are icon-only with no `aria-label`; only the admin-token reveal has aria annotations. Slows screen-reader / keyboard-only triage. |
| M5 | docs drift | `CLAUDE.md` vs `AGENTS.md` | CLAUDE.md claims 29 migrations (actual: 38), omits `engineer2`, `critic`, `mcpserver`, `opencode`, `discoverymesh`. AGENTS.md is current. Either retire one or merge. |
| M6 | seed.sql | `scripts/seed.sql` | Does not cover `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls` (migrations 000031-000037). Fresh-clone dev environments boot without representative engineer2 fixtures. |
| M7 | DB defaults | `workflow_runs.scheduled_for`, `experiment_runs.{started_at,finished_at}` | Nullable without `DEFAULT now()` or explicit handling docs. `operator_control.go:781` consumes the column without NULL coalescing — display ordering can flicker. |
| M8 | smoke tests | `make smoke-live-planning`, `make smoke-engineer2` | Manual only; CI relies on unit + Playwright. Pipeline-level regressions in the discovery → chronicler path won't surface until production. |
| M9 | router | `internal/httpserver/router.go:194-197` | When `OPERATOR_ADMIN_TOKEN` is unset, admin write routes are unprotected (documented behavior at `router.go:189-193`). Intentional legacy fallback, but worth tightening once tests are migrated — e.g., require an explicit `ADMIN_ROUTES_OPEN=1` opt-in for dev. |
| M10 | provider parity | `internal/architect/` and `internal/reviewer/` | Heuristic (no-analyzer) and LLM paths are not exercised by parity tests. Behavior divergence between them is unobservable today. |

### Low

- `internal/api/handlers.go:237-245` — `appendQueryFilter` interpolates column names via `Sprintf` (parameter values are positional and safe; column names are caller-controlled). Add an allowlist as defense-in-depth.
- `cmd/lab/main.go:23,29` — `context.Background()` not bound to signal cancellation. Confirm the in-app shutdown context covers everything.
- Naming inconsistency: `council_escalations.council_role` vs `strategic_council_votes.seat_role` (same concept).
- Large route files (`web/src/routes/jobs/index.tsx`, 493 lines; `jobs/$jobId.tsx`, 495 lines) mix data-fetching with presentation. Split helps test surface and reload speed.
- TanStack Query `staleTime: 30_000` in `web/src/main.tsx:16` is long vs the 3–5s polling on hot screens; non-hot screens may show stale state during pipeline transitions.

---

## Recommended Action Order

1. **C1 + C2 + C4 — engineer2 context propagation.** Single PR, tight scope. Pass `ctx` through `runSupervisedSession`, derive the cancellation context from it (`context.WithCancel(ctx)`), and tie the spawned goroutine's lifetime to the dispatcher's shutdown channel. Add a regression test that cancels the parent context mid-session and asserts goroutine exit.
2. **C3 — cache error invalidation.** One-line fix: on `loadErr != nil`, reset `c.fetched = false` (or skip caching the failed result entirely). Add a unit test for transient-error → retry behavior.
3. **H1 — JSONB GIN indexes.** Add as migration 000039: `CREATE INDEX CONCURRENTLY idx_workflow_runs_payloads_gin ON workflow_runs USING gin (input_payload, output_payload);` plus the equivalent for `llm_runs`. Use `CONCURRENTLY` to avoid table locks.
4. **H4 — provider payload redaction.** Add a `RedactedPayload()` view for the admin LLM-runs endpoint and gate raw payload access behind a higher-tier scope on `operator_tokens`.
5. **H8 — ingest unit tests.** Lift the integration-test scenarios into per-source unit tests with mocked HTTP clients.
6. **M5 — retire CLAUDE.md or merge into AGENTS.md.** Pick one source of truth, link from README.

The remaining medium / low items are good candidates for a "polish week" once the critical/high block is cleared.

---

## Proposed Major Feature — Cost-Aware Experiment Budgeting

Three signals from this audit converge on the same gap:

- Config already defines `ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS` (default 2500) and `CRITIC_REVISE_RATE_ALERT` (0.3) — both are wired in name but the enforcement plumbing is partial.
- `llm_runs` tracks token sums per provider and surfaces them in the `/admin/metrics` snapshot (1h / 24h / 7d), but per-experiment / per-session attribution is not aggregated.
- Engineer2's supervised-session loop (the same loop with the context bug from C1) can iterate indefinitely under the critic's "revise" verdict; there is no spend ceiling between the loop and the budget config.

**Feature shape:**

1. **Per-session ledger.** A new `experiment_cost_ledger` table joining `experiment_runs` ↔ `llm_runs` ↔ `engineer_iterations` with `tokens_in`, `tokens_out`, `cost_cents` (computed from `providers/<name>/pricing.go`), and `tool_call_cents`. Populate via a trigger on `llm_runs` insert and on `engineer_tool_calls` insert (migration 000037 is already in place).
2. **Budget gate.** In the engineer2 supervisor's per-iteration loop, before launching the next iteration, check the running ledger against the experiment's `budget_cents` (sourced from the proposal or falling back to the global default). Three modes:
   - **Soft warn** at 80% — emit a `budget_warning` live event, surface a banner on the experiment detail page.
   - **Pause** at 100% — set the session to `paused_budget_exceeded` and require operator approval via a new `POST /api/v1/admin/experiments/{id}/budget/extend` endpoint.
   - **Hard kill** at 150% — terminate the session and mark the experiment failed with `failure_class=budget_exhausted`, leveraging the existing structured failure diagnostics from migration 000029.
3. **Operator UI.** A "Budget" tab on the experiment detail page showing the ledger timeline, projected burn rate (token rate × time-to-completion estimate), and a per-iteration cost breakdown. Reuse the live-update subscription pattern from the engineer sessions panel.
4. **Cross-experiment dashboard.** Extend `/admin/metrics` with rolling cost-per-experiment p50/p95, top-10 most expensive open experiments, and per-provider spend trend.

**Why this and not the others:** the data model and config knobs are already mostly there, so this is high-leverage. It also directly mitigates the runaway-iteration risk that the engineer2 context bugs (C1/C2/C4) expose — once those are fixed, the budget gate is the right next layer of defense. Other candidates (structured operator runbooks tied to `failure_class`, proposal-template versioning) are valuable but more speculative and less load-bearing than a hard spend ceiling on an autonomous ML loop.

**Rough sizing.** ~1 sprint: migration + ledger trigger (~1.5d), supervisor gate + tests (~2d), `/admin` endpoint + RBAC (~0.5d), UI tab + dashboard widgets (~2d), e2e + smoke (~1d).

---

## Audit Stats

- Files inspected (sampled): ~120 Go files, ~40 frontend files, 38 migration pairs, 4 CI workflows.
- Total findings: 4 Critical, 8 High, 10 Medium, 5 Low.
- Verification spot-checks performed by main agent: 2 (filtered 2 false positives).
