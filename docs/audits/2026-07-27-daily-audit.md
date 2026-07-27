# AutoLab Daily Audit — 2026-07-27

Branch reviewed: `main` at `a1afd1e` (parity with `claude/happy-franklin-sqbow8`)
Scope: full repository — `internal/` Go services, `web/` React operator UI, `migrations/`, `.github/workflows/`, provider layer, auth surface.
Reviewers: five parallel subagents (backend, frontend, security, testing/CI, feature scout).

## Severity legend

- **P1** — blocker or user-visible regression risk; fix before shipping the next feature.
- **P2** — meaningful defect; schedule this week.
- **P3** — minor / hygiene; batch into an afternoon-cleanup PR.

---

## 1. Headline findings

| # | Area | Severity | Summary | Anchor |
|---|------|----------|---------|--------|
| 1 | Frontend | **P1** | Proposal review action buttons (Reject / Request Revision / Approve) are decorative — no `onClick`, no mutation | `web/src/routes/proposals/index.tsx:366-374` |
| 2 | Backend | **P1** | `LocalPythonProvider.GetRun` does not return `ErrProviderRunNotFound`; every restart bricks the engineer sync loop | `internal/providers/local_python.go:160` |
| 3 | Backend | **P1** | `LocalPythonProvider` has a data race on `run.status/finishedAt/waitErr` — writer in `waitForCompletion`, reader in `GetRun` | `internal/providers/local_python.go:172,186,191,195,299-321` |
| 4 | Security | **P2** | SSRF: `fulltext.downloadPDF` fetches whatever `metadata.pdf_url` says (attacker-controlled via ingest) — no scheme/host allowlist, no private-CIDR block | `internal/fulltext/service.go:180-206` |
| 5 | Security | **P2** | Live WebSocket broker fans out all 17 pipeline topics to any localhost connection with no admin-token check | `internal/api/live.go:21-46` |
| 6 | Backend | **P2** | Operator-token audit attribution unwired: nine admin handlers hardcode `ActorRef: "human"` instead of reading `OperatorNameFromContext(ctx)` | `handlers_experiments.go:272,317`, `handlers_strategic.go:195`, `handlers_discovery.go:183`, `handlers_taste.go:556`, `operator_control.go:380,424,457,500` |
| 7 | Backend | **P2** | `workflow_runs` dispatch scan missing `(status, workflow_kind, scheduled_for)` index — every claim sorts | `internal/research/workflow_runs.go:402-410` |
| 8 | Frontend | **P2** | Schema drift accepted in place (dual snake_case + PascalCase shapes) — masks server regressions | `web/src/lib/schemas/threads.ts:37-45`; `web/src/routes/llm/index.tsx:39-48` |
| 9 | Frontend | **P2** | `/jobs` summary tiles trigger a 4 000-row scan on every broker event via broad live invalidation | `web/src/routes/jobs/index.tsx:77-101,184-220` |
| 10 | Frontend | **P2** | `/experiments/:id` bypasses zod for proposal-title and thread-slug fetches — server envelope change silently crashes the route | `web/src/routes/experiments/$experimentId.tsx:116-124` |
| 11 | Backend | **P2** | `GetArtifactContent` reads full blob into memory before serving — large workspace_manifest OOMs the backend | `internal/api/operator_control.go:220-238` |
| 12 | Backend | **P2** | In-memory job manager uses `context.Background()` for memory-only jobs; ignores shutdown and never reaps | `internal/jobs/manager.go:479` |
| 13 | Frontend | **P2** | `/research` search bar is a decorative `<div>` (not an `<input>`) — accessibility trap and functionally dead | `web/src/routes/research/index.tsx:121-127` |
| 14 | Frontend | **P2** | `/admin/tokens` revoke mutation has no `onError`, no per-row spinner, disables all rows on any in-flight — silent failures | `web/src/routes/admin-tokens/index.tsx:53-58,204-212` |

## 2. Backend Go — additional notes

**P2 — Fragile error-string matching for control flow.** `strings.Contains` on error text used across `engineer/service.go:502-506`, `handlers_experiments.go:263,308`, `operator_control.go:222-233`. Replace with `errors.Is` against sentinel errors (`ErrNoActiveRun`, `ErrActiveRunExists`, `ErrRunNotFound`).

**P2 — Router middleware nil-guard.** `httpserver/router.go:38-45` short-circuits only when both handler and envToken are unset; if handler is nil and envToken is set, the middleware panics on `handler.ValidateOperatorToken`. Unreachable via `NewRouterWithOptions` today, but the middleware itself should be defensive.

**P3 — Discovery loop aborts full cycle on any stage error.** `internal/automation/discovery.go:149-303` — a scout hiccup skips downstream engineer/chronicler stages. Wrap stage errors with `errors.Join` so one flaky stage doesn't stall the pipeline.

**P3 — `pgx.ErrNoRows` compared with `==` in multiple files** (`workflow_runs.go:179,249,457` and more). Use `errors.Is` — pgx v5 wraps in some paths already.

**P3 — Analysis providers lack 429/503 retry with jitter.** `openai_analysis.go:481-489` retries once on transport error and once on `incomplete` status; a rate-limit response becomes a hard failure that kills the discovery cycle. Add jittered retry inside `runStructuredJSONAttempt`.

**P3 — Broker `onDrop` runs while holding the write lock** (`live/broker.go:198`). A slow drop handler stalls all publishers.

**P3 — Overview-cache invalidator has a fixed 256-entry buffer** (`handlers_admin.go:117-136`). Under a publish storm it silently drops events, leaving `/control-plane/overview` stale beyond the 15s TTL until the next miss.

**P3 — `RequeueRunningWorkflowRuns` on startup has no fencing.** Safe today (single-instance), but a second backend racing shutdown could steal jobs.

## 3. Frontend — additional notes

**P3 — Missing `useLiveSubscription` on `/engineer-sessions/:id`** (`web/src/routes/engineer-sessions/$sessionId.tsx:28-95`). Only polls via `poll = session.status === 'running'`; inconsistent with every other detail page and unlike them shows no "Live" badge.

**P3 — Embedded `\n` for visual line-wrap** in recommendation labels (`web/src/routes/discovery/index.tsx:386-390`). Screen readers read "prop new line ose". Use CSS `word-break` instead.

**P3 — `/artifacts/:id` preview uses raw `fetch()`** (bypasses `BASE_URL` and `ApiError` envelope; failure renders as generic "Preview unavailable").

**P3 — Repeated inline title-strip regexes** (`^Report:`, `^Experiment:`, `^Thread:`, `^Reproduce and extend:`) at ~12 sites. Belongs in `web/src/lib/format.ts` as `compactEntityTitle` — a Go-side wording change is currently a hunt.

**P3 — Single root ErrorBoundary.** A crash in one Council card blanks the whole page; per-panel boundaries would keep the rest usable.

**P3 — Eager router imports.** `router.tsx` statically imports every page including the 750-line Council route, 495-line JobDetail, 538-line Taste. Convert heavy routes to `React.lazy` — the initial bundle currently carries every screen.

**P3 — Dashboard fan-out.** `web/src/routes/dashboard/index.tsx:74-88` fires one experiment-detail and one thread-badge request per visible row on every `['experiments']` / `['threads']` invalidation. 5 rows × broker chatter = 8+ dependent requests per event.

## 4. Security — summary

- **P1**: none.
- **P2 SSRF (fulltext)** — see finding #4. `research_items.metadata.pdf_url` is attacker-controlled via ingest; `downloadPDF` follows redirects, has only a byte cap. Add scheme/host allowlist and reject private CIDRs post-DNS.
- **P2 Unauthenticated WebSocket broker** — see finding #5. Any local process can subscribe to LLM prompt/response content, cost figures, and pipeline state that admin GET endpoints require a token to read. Fix: require `X-Operator-Token` via query param or subprotocol before `Subscribe`.
- **P3** — `OPERATOR_ADMIN_TOKEN=""` leaves admin routes open (legacy behavior, `router.go:195`); documented in CLAUDE.md but a misconfiguration hazard.
- **P3** — CORS `AllowedHeaders` omits `X-Operator-Token` (`router.go:94`). Functional bug (preflights fail cross-origin), not a security hole.
- **No findings** on: token handling, SQL injection, XSS, secrets in repo, workspace path traversal.

## 5. Testing & CI

CI is green. Nothing is disabled outright and no `--no-verify` bypasses. But five recent commits touch `.github/workflows/e2e.yml` chasing Playwright/Chromium install variance, and `19dc469` disables `ENGINEER_SESSIONS_ENABLED` in the generic e2e — the engineer v2 feature landing across recent commits is now excluded from regression coverage. `4d7f69f` disabled Playwright video, weakening failure evidence.

**Top untested critical paths** (subset of the 10 identified):

1. `internal/api/operator_control.go` — `PutThreadAllocationOverride` L266, `DeleteThreadAllocationOverride` L355, `ReplanThread` L405, `RerunExperiment` L472; the entire operator-owned override machinery from migration 000029.
2. `internal/api/handlers_admin_tokens.go` L16/L32/L70 — token issue/list/revoke untested. Security-critical, silent regressions here break auth without failing CI.
3. `internal/httpserver/router.go:35` `requireAdminToken` — no direct middleware test.
4. `internal/scout/service.go` — 3 tiny tests for a 1 079-LoC file; `Run`, `EvaluateCandidateEvidence`, `evaluateObservationWithProvider` untested (the LLM↔DB seam).
5. `internal/engineer2/dispatcher.go` — one test that skips when git is absent; net zero coverage on CI runners without git.
6. `internal/ingest/service.go` — no `_test.go` at all.
7. `internal/memory/service.go` — only chunk-splitting and embed-dimension covered; the actual pgvector path is untested.

**Weak patterns**: `TestXxxRequiresDatabase` tests in `internal/api/handlers_engineer_test.go` assert only 503 status; the meaningful counterparts skip unless `AUTOLAB_RUN_DB_INTEGRATION=1`, which is not set in `test.yml`. `internal/engineer2/e2e_test.go` (812 LoC) is skipped entirely without two env vars. Short-sleep flake smells at `live_test.go:56,95`, `handlers_test.go:498,610`, `local_python_test.go:77`, `supervisor_test.go:940`.

**5 highest-leverage tests to add next**:

1. `internal/httpserver/router_admin_middleware_test.go` — table-driven: DB token wins over env, env fallback, revoked/missing → 401, operator-name threads via `WithOperatorName`.
2. `internal/api/handlers_admin_tokens_test.go` — issue returns raw once + prefix populated; revoke idempotent; list never leaks raw.
3. Web `web/src/lib/schemas/*.test.ts` parity suite — round-trip seeded backend fixtures through `overview.ts`, `proposals.ts`, `manifests.ts`, `search.ts`, `taste.ts`, `council.ts`.
4. `internal/api/operator_control_test.go` — `PutThreadAllocationOverride` merge precedence and DELETE idempotency, plus `recordAuditEvent` assertion.
5. Non-git reviewed-launch test in `internal/engineer/reviewed_launch.go` — cover precondition validation and failure classification with git shelled behind a stub.

## 6. Recommended cleanup PR (afternoon-sized)

1. Wrap `ErrProviderRunNotFound` in `LocalPythonProvider.GetRun` and `MockComputeProvider.GetRun` — kills finding #2.
2. Add an `RLock`-scoped snapshot method on `localPythonRun`; use it from `GetRun`/`waitForCompletion` — kills finding #3.
3. Migration 000077: composite index `(status, workflow_kind, scheduled_for)` on `workflow_runs` — kills finding #7.
4. Sweep all admin handlers to use `api.OperatorNameFromContext(ctx)` in place of the hardcoded `"human"` — kills finding #6.
5. Introduce `engineer.ErrNoActiveRun` / `ErrActiveRunExists` / `ErrRunNotFound` and replace `strings.Contains` control flow in the engineer service + handlers.
6. Standardize `errors.Is(err, pgx.ErrNoRows)` project-wide.
7. Extract cursor-list handlers (Taste, operator control, Council) into a small generic — ~20 repeated shapes today.
8. Frontend: pull the four `^Report:` / `^Experiment:` / `^Thread:` / `^Reproduce and extend:` strippers into `format.ts` as `compactEntityTitle`.
9. Frontend: convert heavy routes (Council, JobDetail, Taste) to `React.lazy`.

---

## 7. Feature proposal — Cost-Guardrail Auto-Pause ("Kill Switch")

**One-line summary.** `engineer-costguard` — an experiment-run watcher that auto-pauses experiments whose cost-to-progress ratio breaches a per-thread guardrail, opens a Council recommendation, and surfaces a triaged operator queue for resume / rebudget / kill.

### 7.1 The gap it fills

- **Spec §5.5 (Compute cost governance, line 571)** — the only "resolved for v1" decision in the Open Questions log that is still unimplemented: *"experiment auto-pauses when cost-to-progress ratio looks bad → Council evaluates and makes recommendation → human researcher makes final call. This also generates calibration data for eventual automation."*
- **Parity audit §5.3** — *"no explicit kill-switch or cost-to-progress governance."*
- **Convergence plan** — *"stronger cost accounting … better operator overrides"* is a cross-cutting prerequisite for Builds 2–4.
- **Code state**: `experiment_runs.cost_cents` accumulates, `thread_allocations.target_budget_cents` exists (migration 000029), `ComputeProvider.PauseRun` is on the interface (`internal/providers/compute.go:64`), and `POST /experiments/{id}/pause` is already wired — but nothing consumes any of it automatically. Dispatch policy is set once and never re-evaluated mid-run.

### 7.2 User story

An operator wakes up to 40 running experiments across 6 threads. Overnight, an Engineer v2 authoring session on the `moe-router-scaling` thread spiraled: 3 runs burned $84 of a $60 thread budget before producing any metric deltas. Instead of finding out from the billing dashboard on Monday, the operator sees a red **Cost Guardrail** tile on `/dashboard` at 8:07 AM: "3 experiments auto-paused pending review." One click into `/experiments?filter=guardrail_paused` shows each run with its `cost_progress_ratio`, the Council's short recommendation ("kill: burn-rate 4.2× budget with zero metric improvement across 3 iterations"), and three action buttons: **Resume with raised budget**, **Kill & report**, **Send back to Architect for revision**.

### 7.3 Rough design

**Backend.**

- New package `internal/engineer/costguard/` — pure evaluator + policy config; no I/O.
  - `Evaluate(run, thread, history) → (Trip, reason string)` returning `trip_none | trip_soft | trip_hard`.
  - Progress metrics: (a) `cost_cents / promised_metric_delta`, (b) iteration count with no metric movement, (c) fraction of `target_budget_cents` consumed. Tunable weights, mocked in tests.
- Wire into the engineer sync loop (`internal/engineer/service.go` `syncRuns`) — evaluate each active run once per tick. On `trip_hard`: call `PauseRun`, set `experiment_runs.status = 'guardrail_paused'`, populate `failure_class = 'cost_guardrail'` (reuses the diagnostics fields from migration 000029), publish on the `experiments` live topic.
- New Council trigger: `strategic.RequestCostReview(threadID, runIDs)` synthesizes a scoped strategic session (`session_kind = 'cost_review'`) so the existing 5-seat Council can vote `kill | resume_with_budget | escalate_to_architect_revision`. Reuses `council_votes` and `human_gate_required` handling.
- Migration `000077_cost_guardrail_policy.up.sql`: `cost_guardrail_policy jsonb` on `thread_allocations` (+ override rows), and `cost_progress_ratio numeric`, `guardrail_reason text` on `experiment_runs`.
- New admin endpoints (token-gated):
  - `GET /api/v1/admin/cost-guardrail/queue` — paused runs awaiting decision.
  - `POST /api/v1/admin/experiments/{id}/guardrail/{resume|kill|revise}` — audit-logged via `OperatorNameFromContext`.
  - `PUT /api/v1/admin/threads/{id}/cost-guardrail-policy` — set / override policy.

**Frontend.**

- New route `web/src/routes/cost-guardrail/index.tsx` — the triage queue (mirrors `/engineer-sessions` glass-panel pattern).
- Dashboard tile in `web/src/routes/dashboard/` — count + burn-rate sparkline.
- Threads detail: policy editor (thresholds, iterations-without-progress cap, hard-cap %).
- `useLiveSubscription('experiments')` invalidates queue query on `guardrail.tripped` events.
- Add `guardrail_paused` and `cost_guardrail` to `formatApiError` / status chip maps.

**Integrations with existing patterns.**

- Provider-interface friendly: `PauseRun` is unsupported on Modal today, so on Modal fall through to `CancelRun` + snapshot artifacts (already the sync-loop convention for `ErrProviderRunNotFound`).
- Cache invalidation: publish on `experiments`, `council`, `control-plane` — hitting the existing dashboard cache invalidator in `internal/cache/`.
- Metrics: extend `ControlPlaneMetrics` (`internal/research/metrics.go`) with `guardrail_trips_24h` and `avg_cost_progress_ratio_by_thread`.

### 7.4 Effort estimate

**8–10 engineer-days.** 1d migration + config, 2d evaluator + sync-loop integration + tests, 1.5d strategic Council `cost_review` mode, 1d admin endpoints + audit, 2.5d frontend (queue, tile, policy editor, live wiring), 1d Playwright e2e + docs.

### 7.5 Why now

- The two pieces this feature depends on **just landed**: engineer2 dispatch (`8ef9f63`) and failure diagnostics (`efbcd96`, migrations 000029 / 000037). Before those, cost per iteration was invisible.
- Engineer v2 is now the default authoring path (`ENGINEER_SESSIONS_ENABLED=true`) and iterates via LLM-driven sessions — burn-rate risk is materially higher than legacy v1, and there is no runtime brake.
- Strategic Council is already voting on threads (Build 1 complete); adding a `cost_review` session kind is additive.
- Per-operator tokens (migration 000030) mean cost decisions can be attributed to real humans — a spec requirement for the "human researcher makes final call" leg.
- Builds 2–4 (Scout autonomy, Architect programs, taste portfolio) all lean harder on compute; landing the brake before the accelerator is the correct sequence.

### 7.6 Risks

1. **Progress signal is noisy.** Metric deltas are absent on failed early iterations, causing false trips. Mitigation: two-strike rule (soft trip first, hard trip only after N iterations or ≥120% budget) and a shadow-mode flag (`COST_GUARDRAIL_SHADOW=true`) that logs would-trip decisions without pausing for the first week.
2. **Modal has no real pause.** Falling back to cancel-with-snapshot loses in-flight state; the artifact sync must run before cancel. Mitigation: reuse the `provider_run_expired` snapshot path already in the sync loop, and mark the run `guardrail_paused_via_cancel` so operators know a resume means a fresh launch.
3. **Council latency swamps the queue.** If every trip creates a 5-seat session, throughput bogs. Mitigation: policy tier — `moonshot` threads always go to Council, `micro-experiment` threads auto-kill on hard trip without deliberation and just publish a chronicler entry.

---

## 8. State of the pipeline

- CI: green. Recent engineer-v2 landing (`a1afd1e` merged PR #14) plus follow-up e2e stabilization — worth watching that the ENGINEER_SESSIONS_ENABLED=false generic-e2e carve-out doesn't stay permanent.
- No secrets in tree. `.env.example` is clean.
- No P1 backend or frontend regressions from the last 24 hours' merges — the two P1s are pre-existing.
- Docs staleness: `CLAUDE.md` says "currently 000001–000029" — the tree has 76 migrations. Worth a one-line refresh in the same cleanup PR.
