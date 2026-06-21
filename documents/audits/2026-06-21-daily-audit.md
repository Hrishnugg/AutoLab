# Daily Repo Audit — 2026-06-21

Branch audited: `claude/happy-franklin-ew0ion`
Tip: `a1afd1e` (Merge PR #14 — engineer v2 slice 4c signal lifecycle)

## Overall Health: YELLOW

Build, lint, and tests are green across both Go and the React frontend. The
yellow rating is driven by three substantive findings that span the recent
engineer2 / per-operator-token work: audit attribution is silently broken,
the new `engineer-sessions` and `admin-tokens` UIs ship without live
invalidation or test coverage, and there is no production-deploy story for
auth (admin routes open when `OPERATOR_ADMIN_TOKEN` is unset) or CORS
(localhost-only). None of these are exploits in dev, but they all
undermine features that just landed.

---

## 1. Backend (Go)

### Build & test status

| Check                 | Result | Notes                                                            |
| --------------------- | ------ | ---------------------------------------------------------------- |
| `make lint`           | PASS   | go vet + gofmt clean                                             |
| `go vet ./...`        | PASS   | no output                                                        |
| `gofmt -d .`          | PASS   | no diffs                                                         |
| `go test ./...`       | PASS   | all packages; slowest `internal/providers` 15.075s (real fixtures), all others < 1s |

### Findings

- **HIGH — Audit attribution broken in 9 handlers.** CLAUDE.md states the
  admin middleware threads the resolved operator name into context so
  handlers can attribute audit events via
  `api.OperatorNameFromContext(ctx)`. Only `handlers_admin_tokens.go:55,89`
  actually does this. These 9 sites still hardcode `ActorRef: "human"`:
  - `internal/api/handlers_experiments.go:272`, `:317` (Cancel, Pause)
  - `internal/api/operator_control.go:380`, `:424`, `:457`, `:500`
    (DeleteAllocOverride, ReplanThread×2, RerunExperiment)
  - `internal/api/handlers_taste.go:556`
  - `internal/api/handlers_discovery.go:183`
  - `internal/api/handlers_strategic.go:195`

  Net effect: per-operator tokens (migration 000030) ship without their
  main payoff — every action still audits as `actor_ref="human"`.

- **MED — Parent context dropped by engineer2 dispatcher.**
  `internal/engineer2/dispatcher.go:326-343` `runSupervisedSession` builds
  `runCtx` from `context.Background()` then `_ = ctx` discards the
  caller's context. `Stop()` is the only cancellation path; a parent
  timeout/cancel will not stop a launched supervised session.

- **LOW — Stale fail-closed comment.** `internal/httpserver/router.go:35-43`
  describes a "no DB + no env token → 503" path that cannot fire because
  the middleware is only installed when `adminToken != ""` (line 195).
  Either install unconditionally or update the comment.

- **LOW — Broker `Publish` holds write-lock during fanout**
  (`internal/live/broker.go:188-203`). `sub.dropped++` and the `onDrop(...)`
  callback both run under the write lock. Currently bounded (slog.Warn) but
  a slow `onDrop` handler would block all publishers and subscribers.

- **LOW — `decodeJSONBody` swallows EOF only**
  (`internal/api/handlers.go:172-187`). Tolerates empty body but cannot
  distinguish "missing field" from "empty body"; a minor source of silent
  default-fill bugs.

- No SQL-injection risk found. Every `fmt.Sprintf` in store code
  interpolates only column names and `$%d` placeholders; values pass
  through pgx bind.

- No TODO/FIXME/HACK markers in `internal/`.

### Recent merge concerns

- `a1afd1e` (Engineer v2 critic harness, PR #14): added
  `internal/engineer2/dispatcher.go` (677 lines) and `session.go`
  (1063 lines) with the parent-context-drop above. Tests only exercise
  `Stop()` for cancellation, not parent-context propagation.
- `18f2eba` (chronicler fix): `CompleteWorkflowRun` paths look well-tested
  (+86 test lines).
- Heavy Playwright/CI churn (`4d7f69f` … `bf5258f`) does not affect
  backend semantics.

---

## 2. Frontend (web/)

### Build & test status

| Check          | Result | Notes                                                  |
| -------------- | ------ | ------------------------------------------------------ |
| `npm run lint` | PASS   | 0 errors, 22 warnings (all `react-hooks/exhaustive-deps`) |
| `npx vitest run` | PASS | 27 files, 91 tests, 26s                                |
| `npm run build`  | PASS | TS clean, 788ms                                        |

Bundle: `dist/assets/index-7BxG-Lnt.js` is **661 kB / 174 kB gzip**, over
Vite's 500 kB threshold. No route-level code-splitting.

### Findings

- **HIGH — Dashboard swallows query errors.**
  `web/src/routes/dashboard/index.tsx:54-67` issues four `useQuery` calls
  (overview, experiments, reports, threads) with **no `isError`/`isLoading`
  handling**. Failures render as empty sections. Should mirror the
  `admin-tokens` pattern.

- **HIGH — Dashboard bypasses the zod boundary convention.** Same file
  (`:56,61,66,77,85`) uses raw `fetchApi<Type>()` casts for
  `ControlPlaneOverview`, `ExperimentListItem`, `ReportItem`,
  `ExperimentDetail`, `ThreadBadgeResponse`. `ReportItem` and
  `ThreadBadgeResponse` are declared inline instead of in
  `src/lib/schemas/`. Drifts from `fetchApiParsed` used everywhere else.

- **MED — `admin-tokens` route has no test file.** Every other route
  under `src/routes/*/` has a `*.test.tsx`. Token issuance/revocation is
  unverified.

- **MED — `admin-tokens` has no `useLiveSubscription`.** List will not
  reflect another operator's issue/revoke until manual refetch. Needs an
  `operator-tokens` broker topic or at least `staleTime: 0` + polling.

- **MED — `engineer-sessions` (index + `$sessionId.tsx`) has no
  `useLiveSubscription`.** Detail page polls only when
  `status === 'running'`; idle/completed sessions never refresh. New
  feature ships without live invalidation entirely.

- **MED — `admin-tokens` reimplements `fetchApiParsed`.**
  `:20-27` `issueToken` throws a generic `Error` rather than `ApiError`,
  so `formatApiError` falls through to message-only handling.

- **MED — `live-updates.tsx:319,433` capture `useRef.current` at
  effect-cleanup time** (eslint warnings). Latent: if the ref mutates
  between mount and cleanup, the wrong values are cleared/unregistered.

- **LOW** — `dashboard:273` `(experiment.status || 'queued') as JobStatus`
  is an unchecked widening cast.

- **LOW** — 14 `react-hooks/exhaustive-deps` warnings across `artifacts`,
  `audit`, `council`, `entities`, `experiments`, `llm`, `taste` — all
  from the `query.data?.items ?? []` pattern feeding `useMemo`.

- **LOW** — No `React.lazy` / route-level chunking.

### UX / accessibility notes

- `admin-tokens:88-118` — the "new token reveal" banner has no live region
  (`role="status"`/`aria-live`); screen readers won't announce the
  once-only secret.
- `admin-tokens:204-211` — Revoke button is destructive, single-click, no
  confirmation; accidental click loses access for that operator.
- `dashboard:261-271` — `role="button"` div pattern; prefer a real
  `<button>` for keyboard + AT semantics.
- `admin-tokens:60-68` — clipboard write has no fallback for non-secure
  contexts beyond a string "Copy failed".

---

## 3. Security & configuration

### Secrets / credentials

- `.env.example` (lines 1-179): every secret slot is empty. No real
  values.
- `git ls-files` returns only `.env.example`; no `.env`, `.env.local`,
  `*.pem`, `*.key`, or `credentials*` tracked.
- Pattern grep for `sk-…`, `AKIA…`, `ghp_…`, `xox[bp]-…`,
  `op_[0-9a-f]{24}` returns only synthetic fixtures in
  `internal/research/operator_tokens_test.go:37-38`.

### Auth / token

- `internal/api/auth_validator.go:36` env-fallback uses
  `subtle.ConstantTimeCompare`. Correct.
- `internal/research/operator_tokens.go:143-166` DB validation hashes the
  presented token (sha256) and looks up by `token_hash`. The lookup key
  is a 256-bit hash of a 96-bit secret — not exploitable via timing.
  Subsequent `ConstantTimeCompare` at line 160 is correct defensive code.
- Token generation (`generateOperatorToken`, line 41) uses `crypto/rand`
  with 12 bytes (96 bits).
- Error messages in `router.go:39-49` are generic; no token echoing.
- **Backward-compat hole**: `router.go:195` only installs the middleware
  when `adminToken != ""`. If `OPERATOR_ADMIN_TOKEN` is unset, admin
  routes are **completely open**. Documented as legacy behavior — but a
  footgun for misconfigured prod deploys.

### Injection / traversal

- All `internal/research/*.go` SQL `fmt.Sprintf` builders use numbered
  placeholders only. Safe.
- `internal/engineer/workspace.go:72` builds paths from
  `experiment.ID`/`run.ID` (server-generated UUIDs). No explicit
  validation, low practical risk.
- `internal/providers/local_python.go:117` uses
  `exec.CommandContext(runCtx, command[0], command[1:]...)` — slice form,
  no shell. Trust boundary is the template registry.

### CORS / rate limiting

- `internal/httpserver/router.go:83-97` CORS `AllowOriginFunc` only allows
  `localhost`/`127.0.0.1`/`::1`. **No production hostname story.**
- **No rate limiting anywhere.** Grep for `rate.?limit|throttle` across
  `*.go` returns zero matches. Token issuance, every admin write, and
  `/client-errors` (unauthenticated log sink) have no throttling.

### Posture: YELLOW

Core auth crypto, secret hygiene, and SQL parameterization are sound.
Yellow driven by: (a) admin routes silently opening when
`OPERATOR_ADMIN_TOKEN` is unset, (b) no rate limiting on
unauthenticated `/client-errors` or admin endpoints,
(c) localhost-only CORS with no prod-deploy story.

---

## 4. Suggested follow-ups (lowest-effort, highest-payoff)

In rough order:

1. Replace the 9 hardcoded `ActorRef: "human"` sites with
   `api.OperatorNameFromContext(r.Context())` — completes the
   per-operator-token rollout for real.
2. Add `useLiveSubscription` to `admin-tokens` and `engineer-sessions`
   routes; add an `operator-tokens` broker topic.
3. Add `isError`/`isLoading` handling and zod parsing to
   `dashboard/index.tsx`; move inline types into `src/lib/schemas/`.
4. Add a `*.test.tsx` for `admin-tokens` covering issue + revoke happy
   paths.
5. Fix `runSupervisedSession` to honor caller context, or document why
   `_ = ctx` is intentional.
6. Decide on a prod CORS / rate-limit story for any non-localhost
   deployment.

---

## 5. Major feature proposal — Thread Budget Burn-Down + Guardrails

A single proposal is warranted today; two more are noted in the appendix
but #1 is the recommended next major build.

### Problem

Threads carry a `target_budget_cents` (set via Strategic Council,
overridable at `/council`), but there is **no cumulative spend rollup**
per thread, **no "approaching cap" surface**, and **no enforcement**.
`internal/research/metrics.go:29-30` only tracks global
`experiment_cost_cents_last_24h/7d`. Today an over-budget thread is only
caught after the fact when a single run's `BudgetCents` policy fires
(`internal/engineer/policy.go:89`). The
`docs/archive/final-vision-convergence-plan.md` names "stronger cost
accounting" as the cross-cutting prerequisite to safe autonomy.

### Why now

Engineer2 just activated default discovery dispatch and the critic
harness landed in PR #14 (merge `a1afd1e`). Spend will start scaling
without a safety net.

### Rough shape

- **DB**: materialized view (or trigger-maintained rollup table)
  `thread_spend_rollup(thread_id, spent_24h, spent_7d, spent_total,
  last_run_at)` joining `experiments → experiment_runs.cost_cents`.
  Invalidate on broker `experiments` events; reuse the `cache` package
  pattern from `/api/v1/control-plane/overview`.
- **API**: extend `GET /api/v1/control-plane/threads/{id}` and council
  overview with `spent_cents` + `pct_of_target`. Add
  `GET /api/v1/admin/budgets/alerts` (threads at >75% / >100%).
  Pre-dispatch guard in `internal/engineer/service.go` that fail-closes
  if `thread.spent + run.budget > thread.target` (operator override
  available, audit-logged).
- **UI**: budget burn-down column + warning chip in `/council`
  allocation table; dashboard tile "Threads near budget cap"; opt-in
  auto-pause toggle on `thread_allocations`.

**Effort**: M. **Strategic value**: HIGH.

### Other candidates considered (lower priority today)

- **Retryable-Failures Operator Queue + One-Click Rerun-All.** Migration
  000029 + `efbcd96` exposed
  `failure_class / retryable / recommended_operator_action`, but
  operators must still drill into individual experiments to rerun.
  Effort S–M, value HIGH. Good companion to (1) — would batch through
  the existing rerun path.
- **Proposal Regression Detection vs Thread History.** Architect now
  emits `success_criteria` (migration 000036). No automated comparison
  of new proposal vs prior approved proposals in the same thread.
  Effort M–L, value MED. Worth queuing after (1) and the
  retryable-failures queue.
