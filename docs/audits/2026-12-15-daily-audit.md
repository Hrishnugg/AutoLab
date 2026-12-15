# Daily Audit — 2026-12-15

**Branch:** `claude/happy-franklin-6btc59` at `a1afd1e`
**Scope:** full-repo code review and coder audit, five parallel subagents (backend Go, frontend React/TS, security, tests + DB/migrations, architecture + feature opportunity)

---

## Executive summary

Overall health is **solid**. `go vet`, `gofmt`, `make test`, `make web-lint`, and `vitest` are all green. Zero TODO/FIXME/HACK markers in production source. SQL is parameterized throughout, the admin-token gate uses sha256 + constant-time compare, and the git-URL whitelist closes the obvious prompt-injection vectors in `internal/engineer/`.

The dominant themes across the five reviews are:

1. **Concurrency hygiene in long-lived compute providers** (`local_python`, `modal`) — map-scoped reads outside the mutex that writes them. Latent data races; `go test -race` is not in the CI gate and would surface both immediately.
2. **Control-plane boundary trust** — admin routes fail *open* when `OPERATOR_ADMIN_TOKEN` is unset, and the frontend bakes `VITE_OPERATOR_TOKEN` into the client bundle, so any browser that loads the operator UI holds a usable admin bearer.
3. **Dead-but-live schema** — `budget_policies` has existed since migration 000001 with cost caps, kill-switch thresholds, and human-approval gates. Zero Go code references it. This is the single largest "already-built-but-unwired" surface in the repo.
4. **`internal/research` undertested at 0.4% coverage** despite owning every operator-visible query and the control-plane overview cache.
5. **CLAUDE.md is nine migrations stale** (claims 000001–000029; repo has 000001–000038).

Everything above is fixable in days-to-weeks, none of it is bleeding today.

---

## Build / test status

| Gate | Status | Notes |
|---|---|---|
| `make lint` (go vet + gofmt) | PASS | Clean. |
| `make test` | PASS | All packages green, no observed flakes in one run. `-race` not enabled. |
| `make web-lint` | PASS | 0 errors, 22 `react-hooks/exhaustive-deps` warnings (mostly `?? []` churn and two ref-in-cleanup warnings at `web/src/lib/live-updates.tsx:319,433`). |
| `npx vitest run` | PASS | 27 files / 91 tests / ~33s. |

---

## Findings by severity

### Critical

None blocking today.

### High

1. **Admin routes fail *open* when `OPERATOR_ADMIN_TOKEN` is unset.** `internal/httpserver/router.go:194-197` — the middleware only installs when `adminToken != ""`. A prod deploy that forgets the env gets fully unauthenticated `/api/v1/admin/*`, including `IssueAdminToken` (an attacker can mint their own token). CLAUDE.md documents this as "legacy behavior"; README claims "fail closed with 503 admin_token_not_configured." The two docs disagree. Fail closed in non-test builds.

2. **`VITE_OPERATOR_TOKEN` is baked into the client bundle.** `web/src/lib/api-client.ts:8`. Vite compiles `VITE_*` env vars into static assets, so every browser that loads the operator UI receives a working admin bearer. Replace with a server-side login that sets an httpOnly cookie, or at minimum move to a per-operator exchange endpoint.

3. **Data race in `LocalPythonProvider`.** `internal/providers/local_python.go:157-203, 206-224, 299-325` — `waitForCompletion` writes `run.status`, `run.finishedAt`, `run.waitErr`, `run.failureSummary`, `run.costCents` under `p.mu`; `GetRun` and `CancelRun` acquire the mutex only long enough to fetch the pointer, then read every one of those fields unprotected while the writer is still running. Torn reads and stale statuses in production; undefined behavior per the Go memory model.

4. **Same data race in `ModalProvider`.** `internal/providers/modal.go:317-352, 458-485`. Fix identically — snapshot fields inside the lock before unlocking.

5. **`LocalPythonProvider` does not wrap `ErrProviderRunNotFound`.** `internal/providers/local_python.go:159-161, 208-210`. On process restart the in-memory `runs` map is empty; `errors.Is` in `internal/engineer/service.go:317` won't match, and the engineer sync loop 500s instead of taking the documented `provider_run_expired` recovery path. Modal does this correctly at `modal.go:322`.

6. **`POST /api/v1/client-errors` is unauthenticated, unlimited, and un-rate-limited.** `internal/api/handlers_admin.go:33-63`. Each hit runs three regex redactions over free-text fields and emits `slog.Error`. Trivial log-flood / disk-exhaustion vector. Add `http.MaxBytesReader` (~16 KB) and a token-bucket limiter.

7. **Audit trail attribution is incomplete.** Only `handlers_admin_tokens.go:55, 89` read `OperatorNameFromContext`. `CancelExperiment`, `RerunExperiment`, `ApproveProposal`, `RunScout`, `RunArchitect`, allocation overrides, etc. record no operator name on their audit events — per-operator tokens exist but can't be traced back to the human who ran a sensitive write.

8. **Admin-token Revoke in the UI is one-click with no confirmation.** `web/src/routes/admin-tokens/index.tsx:204-212`. A misclick locks the current operator out of `/admin/*`, including the possibility of revoking their own active token. Add a two-step confirm and visually mark the row that matches the active `VITE_OPERATOR_TOKEN` prefix. Also clear `revealedToken` state on unmount.

### Medium

9. **Engineer2 dispatcher leaks the per-session context cancel.** `internal/engineer2/dispatcher.go:326-343` — the goroutine never `defer cancel()`s. On normal completion, `releaseExperiment` deletes the map entry before `Stop` fires, so that `cancel` is never invoked. Also the parent `ctx` is deliberately discarded (`_ = ctx` at :342), detaching supervision from app lifecycle.

10. **Supervisor goroutines detach on early error return.** `internal/engineer2/supervisor.go:127-146` — `failSession` returns without cancelling the two child goroutines (event reader at :129, `DispatchPendingPrompt` at :144). Possible goroutine leak and spurious writes to `TerminateEngineerIteration` / `CompleteWorkflowRun` after the session has been torn down. Wrap `runCtx, cancel := context.WithCancel(ctx); defer cancel()` at the top of `Supervisor.Run`.

11. **`useLiveSubscription` re-registers on every live event.** `web/src/lib/live-updates.tsx:422-435` depends on `context`, a `useMemo` whose deps include `lastUpdateAt` (:391), which changes on every flush. On a busy dashboard that is hundreds of synchronous map mutations per minute. Split into stable-callbacks and status-only contexts.

12. **Most routes bypass zod validation.** `fetchApiParsed` exists at `web/src/lib/api-client.ts:148` but 15+ callers still use raw `fetchApi<T>()` with hand-written types (dashboard, council, discovery, experiments detail, proposals). Backend `research.PromptVersion` has no `json:` tags (`internal/research/store_versions.go:25-34`), so the API serializes PascalCase keys and `web/src/routes/llm/index.tsx:330-353` already carries a `normalizePromptVersion` dual-casing shim — proof the drift is live.

13. **No `MaxBytesReader` anywhere.** `decodeJSONBody` (`internal/api/handlers.go:172`) and every `json.NewDecoder(r.Body).Decode` call will happily consume gigabytes.

14. **No `CREATE INDEX CONCURRENTLY` anywhere across 38 up-migrations.** Every index build takes a write lock. Fine while tables are small; blocking once `experiment_runs` / `llm_runs` / `audit_events` grow. Specifically `000026_architect_thread_programs.up.sql` adds 6 indexes on `proposals` / `experiments`, and `000029` adds two partial indexes on `workflow_runs` / `experiment_runs`.

15. **`000038_git_artifact_kinds.up.sql:3-21`** does `DROP CONSTRAINT` + `ADD CONSTRAINT ... CHECK` on `artifacts` without `NOT VALID` — full-table validation scan under ACCESS EXCLUSIVE.

16. **NavBar dropdown is keyboard/screen-reader hostile.** `web/src/components/layout/nav-bar.tsx:103-135` — no `aria-expanded`, no `aria-haspopup`, no `aria-controls`, no `role="menu"`, no Escape-to-close, no focus trap. This is the *only* global nav; the inaccessibility blocks SR users from the whole operator UI.

17. **Engineer-sessions list polls every 5s unconditionally.** `web/src/lib/use-engineer-session.ts:20-38` — make `refetchInterval` a predicate on `sessions.some(s => s.status === 'running')` like the per-experiment hook already does at line 68-70.

18. **WebSocket `/api/v1/ws` requires only origin match.** `internal/api/live.go:21`. Any local process (browser extension, sidecar) can subscribe to the entire proposals/experiments/council/jobs/discovery/manifests/reports stream. No admin-token check.

19. **`internal/providers/local_python.go:117`** runs `exec.CommandContext(runCtx, command[0], command[1:]...)` where `command` comes from the LLM's `compute_estimate.command`. Not shell-interpreted, but still arbitrary binary + args. If `DEFAULT_COMPUTE_PROVIDER=local_python` is ever reachable through a prompt-injection path, an LLM response executes host-level code. Whitelist to python binaries only.

20. **CORS `AllowedHeaders` omits `X-Operator-Token`.** `internal/httpserver/router.go:94`. Cross-origin admin writes fail preflight; a prod frontend on a non-localhost origin cannot call admin routes at all.

21. **`internal/research` package coverage is 0.4%.** Every DB write and the operator-overview cache sit here. `operator_control.go` (1144 LOC) has zero direct unit tests. Highest-leverage single test target in the repo.

22. **Admin-middleware test is only 49 lines.** `internal/api/auth_validator_test.go:1-49` for the dual-path (per-operator sha256 lookup + env fallback) deserves table-driven coverage of (no env / env only / DB only / both active / revoked / malformed / operator-name context propagation).

23. **Failure-classification taxonomy is persisted but never driven.** Migration 000029 added `failure_class`, `failure_stage`, `retryable`, `recommended_operator_action`; `internal/engineer/service.go:1624-1662` populates them faithfully. But `grep AutoRetry|auto_rerun|retryable.*true` across non-test source returns zero hits — `retryable=true` is never acted on. `POST /experiments/{id}/rerun` is manual-only.

24. **Critic-revise-rate alert is log-only and pull-triggered.** `internal/api/handlers_admin.go:157-182`. No background check, no outbound notification.

25. **Correlated-subselect smells in `operator_control.go`.** `internal/research/operator_control.go:793-796, 868-871` — four correlated SELECTs for `research_threads` / `proposals` / `experiments` / `discovery_tasks` target labels. Timeline/activity queries at lines 316, 390, 476, 642, 848 only have 5 `LIMIT`s across ~12 queries.

### Low / nice-to-haves

- `anthropic_analysis.go:56`, `gemini_analysis.go:56` use bare `&http.Client{Timeout:…}` while `openai` uses the hardened `newProviderHTTPClient` with dial/TLS timeouts.
- `modal.go:459` `run.process.Wait(context.Background())` can block forever if a sandbox stalls.
- `redactSecrets` (`handlers_admin.go:70-82`) catches `Bearer`/`token=`/`password=` but misses Anthropic `sk-ant-*`, OpenAI `sk-proj-*`, Modal token pairs, Gemini `AIza*`, GitHub `ghp_*`.
- `council/index.tsx:197` hard-codes `updated_by: 'operator-ui'` — audit log loses the real human even though the admin-token middleware already knows it.
- Experiment Pause/Cancel/Rerun buttons (`experiments/$experimentId.tsx:331-362`) fire on single click with no confirm; Cancel is destructive.
- `WorkflowKindSchema` (`web/src/lib/schemas/jobs.ts:7-24`) is a strict enum — any new backend kind trips `contract_violation`. Use `z.string()` or `.catch(...)`.
- `scripts/seed.sql` TRUNCATEs 13 operator-visible tables — add a safety env guard inside the script.
- `handlers_admin.go:200` passes raw `err.Error()` into a 503 body on the readiness probe; low-risk but could echo DB-driver phrasing externally.
- `internal/providers/local_python.go:102-115` `_ = cancel` on the timeout context discards the cancel on success path.
- No HTTPS/HSTS enforcement at the app layer — `OPERATOR_ADMIN_TOKEN` traverses the wire in plaintext; reverse proxy must terminate TLS.
- `audit_events` has only a single `event_type, created_at` index — queries by `operator_name` will seq-scan.
- `llm_runs` has only `created_at` indexed; the `(provider, status, created_at)` composite would help the `/admin/metrics` percentile windows in `internal/research/metrics.go`.
- CLAUDE.md references migrations "000001–000029" but repo has 000001–000038. Documentation drift.
- README (line 27) says admin routes fail closed with 503; CLAUDE.md says they stay open. Resolve.

---

## Area summaries

### Backend (Go)
Compiles clean, every package green, zero vet diagnostics. Architecture is well-factored: provider interfaces, confidence normalization at emit boundaries, structured failure classes, 15s overview cache with event-driven invalidation. The main gap is concurrency hygiene inside the two long-lived compute providers — plus a goroutine-lifecycle loose end in `engineer2` that only tests avoid because the supervisor is mocked out.

### Frontend (React / TS)
Solid: TanStack Router + Query, zod at the fetch boundary where it is used, route-level `ErrorBoundary`, thoughtful live-updates provider (throttling, hidden-tab buffering, exponential-backoff reconnect, online/offline handling). No `dangerouslySetInnerHTML`, guarded `JSON.parse`, clean subscription cleanup. Weak spots: partial `fetchApiParsed` adoption, admin writes without confirmation, inaccessible global nav, and the live-updates context thrash described at finding #11.

### Security
Fundamentals are good — parameterized SQL, hashed tokens, constant-time compare, git-URL whitelist. No hardcoded secrets in tree. The dominant risk is at the control-plane boundary: fail-open admin gate (#1), client-embedded operator token (#2), and unlimited unauthenticated telemetry sink (#6). Fix those three plus the audit-attribution gap (#7) and this moves from "decent internal tool" to "defensible public control plane."

### Tests + Database
38 migrations with matching downs, sequential numbering intact. The structural risks are the lack of `CONCURRENTLY` on index builds, a destructive `DELETE FROM artifacts` in `000038.down.sql`, and hot-table index gaps on `audit_events` / `llm_runs`. Test coverage is bimodal: `confidence` 100%, `cache` 94%, `arxiv` 85%, `workspace` 79% — but `internal/research` 0.4%, `engineer2` 4%, `jobs` 8%, `critic` 11%, `api` 15%. The data layer that owns every operator-visible query is the least-tested package in the repo.

### Architecture
Unusually disciplined. Zero TODO/FIXME/HACK markers in Go or TS source. Interface design is healthy. Two multi-package observations: (a) the `engineer` → `engineer2` migration is a *scoped add-on* (engineer2 only reimplements authoring/dispatch; `LaunchReviewedWorkspace` still delegates to legacy `engineer.Service` at `internal/app/app.go:828-840`) and the "v2" branding oversells the swap — a shared `enginecommon` types package would clean up the cross-package leakage of `engineer.DispatchResult` from `engineer2.Dispatcher`. (b) The `budget_policies` table has existed since migration 000001 and is completely unreferenced in Go.

---

## Feature proposal: enforced budget policies + auto-throttle

### What
The lab tracks per-run and per-provider cost but doesn't enforce spend ceilings or trigger mitigation when drift happens. The schema for this has existed since migration 000001 and is unused. Build a budget-policy enforcement layer that reads `budget_policies`, gates dispatch against remaining per-thread / portfolio budgets, and runs a background monitor that pauses the automation loop (and/or auto-downgrades the analysis provider) when a ceiling is crossed.

### Why now
- **Dead schema already there:** `migrations/000001_initial.up.sql:299-310` defines `budget_policies(scope, max_run_cost_cents, max_thread_cost_cents, requires_human_approval, kill_switch_threshold)`. Zero Go references.
- **Cost data already flows:** `internal/research/metrics.go:117-122` aggregates `cost_cents` over 24h / 7d; `internal/providers/modal.go:65` reports per-run `CostCents`; `llm_runs.cost_cents` is summed in `internal/research/operator_control.go:931-932`.
- **Failure vocabulary already names it:** `engineer_budget_exceeded` (`internal/engineer/service.go:1638-1639`) — but only per-session, not portfolio-wide.
- **Alerting hook exists but is passive:** log-only, pull-triggered (`internal/api/handlers_admin.go:170-182`).
- **The spec calls for it:** `automated-research-lab-spec.md` §4.4 (portfolio allocation) and §6.3 (modification budget) both imply enforced ceilings.
- **Small blast radius:** the only chokepoint that needs the check is dispatch — `internal/engineer2/dispatcher.go:97` and `internal/engineer/service.go:LaunchReviewedWorkspace`.

### Shape (M, ~1–2 weeks)
- New package `internal/budget/` with `Policy`, `Evaluator.CanLaunch(ctx, scope, estimatedCents)`, `Evaluator.RecordSpend(ctx, …)`, backed by a `research.BudgetPolicyStore`.
- Dispatcher hook in `engineer.Service.LaunchReviewedWorkspace` and `engineer2.Dispatcher.dispatchCandidate` — reject with `failure_class="budget_blocked"` matching the existing taxonomy.
- Background monitor in `internal/automation/` sibling to `discovery.go`: polls aggregated spend vs `kill_switch_threshold`; on trip, either pauses the discovery loop via a shared gate or shifts `DEFAULT_ANALYSIS_PROVIDER` down a tier.
- Admin API: `GET/PUT /api/v1/admin/budget-policies` (reuse operator-token middleware), plus a budget card on the control-plane overview endpoint.
- Frontend: new `web/src/routes/budgets/` sibling to `admin-tokens/`; wire via the existing `control-plane` live-update topic.
- Tests: dispatcher unit tests for the block path; extend `make smoke-live-planning` for a tripped kill switch.

### Risks
- **False positives pausing the pipeline mid-experiment.** Mitigation: let in-flight runs finish; block only new dispatches. Add a `dry_run` boolean on the policy row before the kill switch is enabled.
- **Cost attribution precision.** `llm_runs.cost_cents` depends on provider impls reporting honestly; `estimateModalCostCents` (`internal/providers/modal.go:609-613`) can return 0. The evaluator should degrade gracefully (log + proceed) when cost is missing, rather than block.

### When to skip
If outgoing LLM spend is already bounded by upstream org-level quotas (OpenAI / Anthropic), external caps may already protect the lab and an internal mechanism duplicates them. Also skip if a per-tenant billing module is on the near roadmap — that would supersede a per-policy table.

---

## Recommended next actions, ranked by leverage

1. **Add `-race` to `make test` (or a `make test-race` CI job).** One command surfaces findings #3 and #4 immediately.
2. **Fail closed on `/admin/*` when `OPERATOR_ADMIN_TOKEN` is unset** (#1), and resolve the README / CLAUDE.md contradiction.
3. **Move `X-Operator-Token` out of the client bundle** (#2) — minimally to a `/api/v1/session` exchange that sets an httpOnly cookie.
4. **Cap and rate-limit `/api/v1/client-errors`** (#6).
5. **Wire `OperatorNameFromContext` into audit events for every gated write** (#7). One-line changes per handler.
6. **Sync CLAUDE.md to current migrations** (000038) and reconcile the admin-gate paragraph with README.
7. **Table-driven test suite for `internal/research/operator_control.go` and `metrics.go`** with a `pgxpool` double (#21) — single highest-ROI testing investment.
8. **Decide on the budget-policy feature** above or explicitly table it; the dead schema should not remain dead.

---

_Compiled from five parallel audit subagents. No code changes made. All findings reference `file:line` — the next audit should diff against this one._
