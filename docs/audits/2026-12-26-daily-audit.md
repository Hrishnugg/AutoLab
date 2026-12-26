# AutoLab Daily Audit — 2026-12-26

Author: automated daily code review (four parallel subagents: backend bug-hunt,
frontend bug-hunt, architecture / feature survey, build-and-CI health).
Scope: full repo at commit `a1afd1e` on branch `claude/happy-franklin-3g4n39`.

## Executive summary

The repo is in healthy structural shape — tests pass, no secrets leak, parameterized SQL throughout, thoughtful graceful-shutdown wiring, and a route-level error boundary + live-updates hub on the web side. The audit still turned up one **critical auth gap**, two **user-visible P1 UI bugs**, two **concurrency data races**, and a cluster of observability / layering concerns that are now worth tackling as a group. CI is green but the lint gate is bypassed by a single misformatted file, which calls into question whether the gate is actually running on `main`. The most structurally important architectural signal is that the cost-reporting surface shown to operators is **synthesised from stubs**, not from real telemetry, and that gap now blocks cost-sensitive work downstream.

**Headline items to fix this week:**

| # | Area | Finding | Severity |
| - | ---- | ------- | -------- |
| 1 | Backend / Auth | MCP engineer endpoint accepts any bearer with a valid session UUID — opaque token never validated. | P1 |
| 2 | Frontend | Proposal Review Approve/Reject/Revision buttons are rendered with no `onClick`. | P1 |
| 3 | Frontend | `buildGlobalHeadline` ternary is inverted; every global manifest shows the stable placeholder copy. | P1 |
| 4 | Backend / Concurrency | `LocalPythonProvider.GetRun` and `sdkModalClient.GetRun` race `waitForCompletion` writes under the same mutex. | P1 |
| 5 | Ops / CI | `internal/scout/service.go` fails `gofmt -l .`; `make lint` and the CI `gofmt diff` step both fail locally. CI green on main implies the gate is bypassed. | P1 (CI hygiene) |
| 6 | Architecture | `experiment_runs.cost_cents` and all "run cost" dashboard tiles are computed from `budget / 2` (Modal) and `budget / 5` (local_python) stubs; `llm_runs` has no `cost_cents` column at all. | P1 (observability) |

---

## Finding summary (46 total)

### Critical (P1) — 8

**C1. MCP bearer "token" not validated server-side**
- `internal/mcpserver/session.go:29-49`, `internal/engineer2/dispatcher.go:610-616`
- The dispatcher mints `session:<sessionID>:<48-hex random>` and writes it as the opencode Bearer. On the server, `sessionFromRequest` parses out the session UUID but never compares the opaque part to a stored secret. Any party who can reach `/api/v1/mcp/engineer` and knows a session UUID can call `autolab_declare_ready_for_review`, `autolab_declare_blocked`, or `autolab_request_architect_revision`.
- Fix: persist `sha256(opaque)` on the `engineer_sessions` row at dispatch; constant-time-compare on each tool call. Alternatively gate the MCP mount behind the admin token when listening on a non-loopback interface.

**C2. Proposal decision buttons are no-ops**
- `web/src/routes/proposals/index.tsx:366-374`
- Reject / Request Revision / Approve render without `onClick`, `type`, `disabled`, mutation, or aria-label. Operators clicking Approve on a `council_required` proposal see nothing happen.
- Fix: wire the three buttons to the proposal review admin endpoints via `useMutation`, or gate them behind a flag with a disabled explanatory tooltip.

**C3. Manifest global headline ternary inverted**
- `web/src/routes/manifests/index.tsx:405-408`
- `return manifest.summary ? stableHeadline : trimManifestSummary(manifest.summary);` — when a summary exists, the placeholder renders; when it's empty, `trimManifestSummary('')` returns "".
- Fix: swap the branches.

**C4. Data race in `LocalPythonProvider.GetRun`**
- `internal/providers/local_python.go:157-204`, `299-325`
- `waitForCompletion` writes `run.status / finishedAt / waitErr / failureSummary` under `p.mu`; `GetRun` and `CancelRun` read the same fields without the lock. `-race` will fail; operators may see torn snapshots.
- Fix: hold `p.mu` across the `run.*` reads, or copy to locals under the lock.

**C5. Same race in `sdkModalClient.GetRun`**
- `internal/providers/modal.go:317-352`, `458-485`
- Identical pattern: `waitForCompletion` writes under `c.mu`, `GetRun` reads outside the lock, `CancelRun` reads `run.sandbox` after releasing.
- Fix: copy fields into locals while holding `c.mu` in both methods.

**C6. `VITE_OPERATOR_TOKEN` ships in the client bundle**
- `web/src/lib/api-client.ts:8`, `web/src/routes/admin-tokens/index.tsx:94-97`
- Any token placed in `VITE_OPERATOR_TOKEN` is baked into deployed JS and is recoverable from view-source. The admin-tokens UI actively encourages operators to paste their personal token into `.env.local`, defeating the attributable-per-human design of migration 000030.
- Fix: back the operator UI with a short-lived httpOnly session cookie after a human sign-in; stop bundling the token.

**C7. `gofmt` violation blocks CI lint gate (but gate is green on main)**
- `internal/scout/service.go:671-696`
- Extra tab indent on the `return ...Params{…}, ...Params{…}, nil` struct-literal block; `gofmt -l .` flags it, `make lint` and `.github/workflows/test.yml:38-45` would both fail locally.
- Fix: `gofmt -w internal/scout/service.go`. Then audit *why* CI is green with the violation in place — if the gate step is being skipped, every PR's lint check is useless.

**C8. Cost telemetry is fictional**
- `internal/providers/modal.go:609-618`, `internal/providers/local_python.go:365-369`, `migrations/000001_initial.up.sql:128-143`
- `experiment_runs.cost_cents` is set to `budget / 2` (Modal) or `budget / 5` (local_python); `llm_runs` has no `cost_cents` column, so neither the dashboard nor `/admin/metrics` can report actual LLM spend. Operators are making decisions on fabricated numbers.
- Fix: migrate `llm_runs` to carry cost, add a `providers/pricing` package, replace the Modal estimate with real `cpu_seconds` / `gpu_seconds` × rate-card reconciliation. (See Feature Proposal below.)

### Important (P2) — 24

**Backend (B9–B19).**

- B9. `SingleValue` cache passes the first caller's request `ctx` into `load`; a closed browser tab poisons every coalesced `/control-plane/overview` call. Fix: run the loader with `context.Background()` + bounded timeout; waiters still honour their own ctx. `internal/cache/ttl.go:33-70`.
- B10. `LocalPythonProvider.LaunchRun` leaks `context.WithTimeout` cancel on the success path. `internal/providers/local_python.go:102-115`.
- B11. Broker fires `onDrop` synchronously while holding `b.mu.Lock()` — footgun for any future handler that reaches back into the broker. `internal/live/broker.go:188-203`.
- B12. CORS `AllowedHeaders` omits `X-Operator-Token`; direct cross-origin admin writes will fail preflight. `internal/httpserver/router.go:93-94`.
- B13. `Dispatcher.Stop` can block on a stub-reserved slot inserted by `reserveExperiment` before `runSupervisedSession` swaps in the real cancel/done. `internal/engineer2/dispatcher.go:310-343`.
- B14. `dispatcher.runSupervisedSession` discards the caller `ctx` (`_ = ctx`), breaking cancellation chaining. `internal/engineer2/dispatcher.go:326-343`.
- B15. `engineer/reviewed_launch.go` passes a potentially dash-prefixed SHA to `git log` / `git format-patch` with no `--` separator and no `^[0-9a-fA-F]{7,40}$` validation. `:417-453`.
- B16. `engineer/workspace.go` path-joins experiment/run IDs without using the shared `workspace.validateIDSegment`; traversal is only prevented by current callers. `:72-87`.
- B17. `copyDir` follows symlinks blindly during template materialization. `internal/engineer/workspace.go:287-307`.
- B18. `local_python` runs `pip install -r requirements.txt` from the LLM-authored workspace with no pinning, allowlist, or `--require-hashes`. Supply-chain hazard on anything but a dev VM. `:266-290`.
- B19. `engineer/reviewed_launch.go` buffers full `git format-patch` output in memory with no size cap. `:391-414`.

**Frontend (F20–F29).**

- F20. Experiments status filter silently drops `pending` / `paused` — `experiments-constants.ts` has chips the zod `ExperimentsSearchSchema.status` does not. `optionalEnum` coerces to `undefined`, so clicking "Paused" reverts to "All".
- F21. Admin-tokens Revoke fires on a single click with no confirmation and no undo. `web/src/routes/admin-tokens/index.tsx:204-211`.
- F22. Research page's "Search papers…" placeholder is a `<div>` with no input / handler. `web/src/routes/research/index.tsx:120-128`.
- F23. `fetchJobSummary` and `fetchArtifactCatalog` walk up to 4000 / 2000 items every mount and on every live update, just to compute totals. `web/src/routes/jobs/index.tsx:103-123`, `web/src/routes/artifacts/index.tsx:28-46`.
- F24. Dashboard / Experiments / Research / Discovery / Entities / Council list queries destructure only `{data, isLoading}` — on backend 5xx the UI spins on "Loading…" forever.
- F25. Table rows accept Enter but not Space; entities Experiments tab has no keyboard handler at all. `web/src/routes/experiments/index.tsx:133-141`, `web/src/routes/entities/index.tsx:212-220, 286-294, 350-356`.
- F26. NavBar dropdown lacks `aria-expanded` / `aria-controls` / `role="menu"` / Escape-to-close. `web/src/components/layout/nav-bar.tsx:100-136`.
- F27. Memory search input desyncs when URL changes by back/forward or `?q=` link. `web/src/routes/memory/index.tsx:26-32`.
- F28. Artifact preview fetch bypasses the shared API client (no `VITE_API_URL`, no `formatApiError`). `web/src/routes/artifacts/$artifactId.tsx:45-51`.
- F29. Proposal detail: main payload validated via `fetchApiParsed`, but `proposal-reviews` and `council-escalations` sidecar queries are not. Backend contract drift would crash the review-card builder instead of surfacing at the fetch boundary. `web/src/routes/proposals/index.tsx:178-188`.

**Architecture (A30–A32).**

- A30. Six `internal/api/handlers*.go` sites reach straight into `*pgxpool.Pool` with inline SQL, bypassing `research.Store` — including a 50-line lateral-join SELECT in `handlers_experiments.go:84`. Layering break amplifies every store schema change.
- A31. `api.NewHandler` takes 22 positional arguments and uses `any(...).(iface)` type assertions on sibling parameters to recover dependencies. A `HandlerDeps` struct would convert nil-panic risk into compile errors.
- A32. `internal/research` is an 18.5 k-line "god store" with per-domain files at 1–2 k LOC each (`discovery_mesh.go` 2105, `strategic_council.go` 1153, `taste_build4.go` 1207, `operator_control.go` 1144, `thread_programs.go` 1142). Domain logic is intermingled with row mappers.

**Ops / CI (O33–O34).**

- O33. DB-backed integration tests never run in CI. The e2e workflow provisions Postgres and seeds it, but only Playwright runs against the stack — `AUTOLAB_RUN_DB_INTEGRATION=1 go test` is gated behind `make test-db-integration` which no workflow invokes.
- O34. Backend workflow builds `./...` but never `go build -o ./bin/lab ./cmd/lab`; only e2e produces the release binary.

### Minor (P3) / tech debt — 14

- M35. `fmt.Sprintf` with no format args in `engineer2/post_run_supervisor.go:266-269`.
- M36. `ValidateOperatorToken` silently returns `("", false)` on DB error with no log entry. `internal/research/operator_tokens.go:156-159`.
- M37. `ValidateOperatorToken` fires `last_used_at` update on the request ctx — cancelled auth requests log `pgx: context canceled`. Use `context.WithoutCancel` or a short background ctx.
- M38. Broker publish holds a write lock across the full subscriber iteration. `internal/live/broker.go:188-203`.
- M39. `internal/engineer/service.go` is 1672 lines; `engineer2/session.go` is 1063.
- M40. Opencode supervisor logs stdout/stderr unconditionally at Debug; comment the user-visibility risk.
- M41. `copyProcessStream` swallows errors silently in `modal.go:532-543`.
- M42. `writeRouterError` ignores JSON encoder error; same in `api/errors.go`.
- M43. Frontend `LiveBadge` relative-time text goes stale during quiet pipelines — needs a 15-30 s tick. `web/src/components/ui/live-badge.tsx:33-50`.
- M44. Search-schema `optionalEnum` silently drops unknown URL params with no dev-mode warning. `web/src/lib/schemas/search.ts:69-77,125-137`.
- M45. Several map renders use index-suffixed keys that defeat stable-id reorder (memory results, engineer session issues).
- M46. CI / tooling: action version drift (`test.yml` v4/v5/v4 vs `e2e.yml` v5/v6/v5), no `make coverage` or Codecov upload, `make web-test`/`make web-lint` have no `npm install` guard, frontend uses `^` on bleeding-edge tooling majors (Vite 8, Vitest 4, ESLint 9), no shellcheck / actionlint / sqlfluff in CI.

---

## Test coverage observations

- 42 Go packages pass; 3 with no test files (`cmd/lab`, `internal/ingest`, `internal/postgres`). 7 integration tests gated on `AUTOLAB_RUN_DB_INTEGRATION=1` / `AUTOLAB_RUN_ENGINEER_E2E=1`. All intentional.
- Missing targeted tests: race scenario for `GetRun` × `waitForCompletion` in both compute providers; `SingleValue` first-caller-cancel case; `broker.SetDropHandler` re-entrancy; `sessionFromRequest` contract (prioritize given C1); `buildGlobalHeadline`; proposal-decision-button wiring; `parseSearch` unknown-enum fall-back; memory URL-vs-input desync.
- Playwright `golden-path.spec.ts` covers 7 happy-path visibility checks; no admin-token issuance, no experiment control actions (pause/cancel/rerun), no strategic-council override editor, no WebSocket-driven invalidation. Consider adding a `node tests/mockBackend` fixture that can toggle failure states.
- No contract test between `web/src/lib/schemas/*.ts` and Go handler response shapes; a round-trip fixture piped through `fetchApiParsed` would catch silent drift.

---

## Positive notes

- Admin-token resolution is well thought through: DB-first with env break-glass, `subtle.ConstantTimeCompare`, sha256-at-rest, partial-index on active rows, `token_prefix` for UX.
- Parameterized SQL everywhere across `internal/research/`; `fmt.Sprintf` in query bodies only uses `$N` placeholders.
- `jobs/manager.go:397-466` and `engineer2/session.go:519-544` structured failure classification turns arbitrary error strings into operator-actionable classes.
- `redactSecrets` applied on the client-errors telemetry sink with tests covering common patterns.
- `fetchApiParsed` + zod at the fetch boundary; schemas live in a single `web/src/lib/schemas/`.
- `live-updates.tsx` is thoughtful: per-subscription throttle, hidden-tab queue that drains on resume, exponential backoff with jitter, dev-mode warnings for empty subscriptions.
- Route-scoped `ErrorBoundary` keyed by pathname resets on navigation and shows a readable message plus reload affordance.
- Migrations: 38/38 up+down pairs, destructive statements only in `.down.sql`. `scripts/migrate.sh` uses checksum tracking and a `pg_advisory_xact_lock` to serialize applications. `scripts/dev-backend.sh` has a careful `.env` loader that preserves existing env, handles CRLF, and `exec`s.
- No hard-coded secrets. CI workflows run entirely with mock providers and hard-code only throwaway dev tokens.
- `workspace.validateIDSegment` is a tight path guard; the engineer v1 workspace just needs to route through it (B16).

---

## Doc drift (discovered during audit)

- `CLAUDE.md` says "migrations currently 000001–000029"; actual range is 000001–000038 (`ls migrations/`). Please update, or make the sentence range-less.
- `AGENTS.md` and `CLAUDE.md` both describe the `live` broker as 17 topics; `internal/live/broker.go:34-61` defines 16 topics plus a RefKind set.
- `roadmap-tracker.md` still lists "wait for the Paper design pass" as next step although Build 5B operator-control UI has shipped.
- `.env.example` entries that drift:
  - `PAPERSWITHCODE_API_URL=https://huggingface.co/papers/trending` (a Hugging Face URL, not Papers with Code — rename client or fix URL).
  - `AUTOLAB_RESEARCH_ROOT=$HOME/research/autolab` — shell-syntax `$HOME` does not expand under `os.Getenv`; on a fresh clone you get a literal `$HOME` directory under cwd.
  - `ENGINEER_TOKENS_PER_TURN` / `ENGINEER_TOKENS_PER_ITERATION` appear unreferenced from `internal/config/config.go`.
  - `KIMI_*` is kept as a back-compat alias for `MOONSHOT_*` with no precedence comment.
- `docs/operators/engineer-v2-runbook.md` assumes `opencode` on `PATH` with no "panel-boots-without-live-LLM" fallback.

---

## Quick wins (≤ half a day each)

1. `gofmt -w internal/scout/service.go` and verify the CI gate actually ran it.
2. Add `X-Operator-Token` to `AllowedHeaders` in `httpserver/router.go`.
3. Startup WARN when `OPERATOR_ADMIN_TOKEN` is unset (current behavior is silently-open admin routes).
4. Fix the two P1 frontend ternary / mutation-wiring bugs (C2 & C3) — fewer than 20 lines combined.
5. Hold the mutex across reads in both compute providers' `GetRun` / `CancelRun` (C4, C5).
6. Change `SingleValue.load(ctx)` → `load(context.Background())` with a derived timeout; add a race regression test for the first-caller-cancel case (B9).
7. Sync `CLAUDE.md` migration range and live-topic count to reality.
8. Clean up `.env.example` drift (paperswithcode URL, `$HOME` literal, unreferenced `ENGINEER_TOKENS_*`).
9. Add `make coverage` and `make test-db-integration` steps; align action versions across the two workflows.
10. Replace `api.NewHandler`'s 22 positional args with a `HandlerDeps` struct; downgrade several nil-panic risks to compile errors.

---

## Major feature proposal for this cycle

Three candidates were rank-ordered by the architecture lane; the top recommendation is to **land honest cost governance now**, with two strong runners-up queued behind it.

### Proposal — Real cost governance: token→dollars accounting + per-thread budget gates

**Problem.** The cost surface in the operator dashboard is lying. `providers/modal.go:609-618` estimates `experiment_runs.cost_cents` as `budget / 2`, `local_python.go:365-369` as `budget / 5`, and `llm_runs` has no `cost_cents` column at all (`migrations/000001_initial.up.sql:128-143`). Every "total run cost / last 7d" tile and every `/admin/metrics.experiment_cost_cents_*` number is therefore the sum of fictional estimates. Two downstream workstreams are blocked by this:

- **Build 6 (bounded self-improvement)** is explicitly gated on "stronger cost accounting" in the convergence plan. A self-improvement loop that cannot measure its own regressions is unsafe by definition.
- **Build 4 (portfolio-aware taste)** needs real spend per thread to allocate across moonshot / core / micro-experiment tiers.

Meanwhile the operator UI already ships `thread_allocations.target_budget_cents` and a dashboard tile that advertises accurate cost telemetry — the UX is writing cheques the backend can't cash.

**Proposal (two phases).**

*Phase 1 — Honest LLM cost (small to medium).*
1. Migration 000039: add `input_cost_cents`, `output_cost_cents`, `cost_cents` to `llm_runs`.
2. New `internal/providers/pricing` package: versioned per-provider / per-model rate cards (cents per million tokens in/out). Admin endpoint + nightly audit log to flag missing rate cards; a WARN when a model is called with no rate card.
3. Populate the new columns in `providers.AnalysisCall` across all six adapters (openai/anthropic/gemini/deepseek/kimi/mock).
4. Extend `ControlPlaneCostOverview` and `/admin/metrics` with per-provider LLM cost over 24h/7d; surface in the dashboard "cost" tile and a new per-provider breakdown row.

*Phase 2 — Honest experiment cost + enforcement (medium).*
5. Record `wall_seconds`, `cpu_seconds`, `gpu_seconds`, `gpu_class` from Modal `GetRun` (and `wall_seconds` + a configurable CPU-hour rate for `local_python`). Replace both `estimate*CostCents` stubs with pricing-table reconciliation.
6. New route `/api/v1/control-plane/cost` returning drill-down by thread × stage × provider; backing a new `/cost` dashboard tab.
7. Wire `thread_allocations.target_budget_cents` into a pre-dispatch gate in the scheduler: when `SUM(cost_cents) FOR thread > target_budget_cents`, block Engineer dispatches unless an operator override is present.

**Why now.**
- Build 5B (operator control) just landed; the dashboard is actively misleading. Every day of fictional cost is an audit liability.
- Both of the next convergence-plan builds (Build 4 taste, Build 6 self-improvement) are blocked on this.
- The `engineer_sessions.total_cost_cents` column already shows the data shape is familiar.
- The cost telemetry story is naturally incremental: Phase 1 (LLM cost) is a self-contained week of work with its own dashboard improvement; Phase 2 adds compute provider reconciliation and the budget gate.

**Scope.** Medium overall; ~4 day Phase 1, ~8 day Phase 2. Files affected: migration 000039; `internal/providers/pricing/` (new); every `*_analysis.go`; `internal/providers/{modal,local_python}.go`; `internal/research/{metrics.go, operator_control.go}`; a new `internal/api/handlers_cost.go`; `web/src/routes/dashboard/index.tsx` plus a new `web/src/routes/cost/`.

**Risks and mitigations.**
- *Pricing tables rot.* Treat them as versioned config with a "last reviewed at" admin field and a startup WARN if a card is >90 days old.
- *Modal's final cost arrives asynchronously.* `GetRun` needs to tolerate "pending final cost" cleanly; expose it as `cost_cents_estimated` vs `cost_cents_final` on the row so the dashboard can show both when they diverge.
- *Over-aggressive budget gate could park good work.* Ship enforcement off by default; enable per-thread via a `thread_allocation_overrides` flag; accumulate a week of observations before flipping on.
- *Judgement calls on how to price `gpu_seconds`.* Start with a conservative class→rate mapping sourced from Modal's public pricing; refine against reconciliation once the data lands.

**Runners-up (keep on the queue).**

- *Architect revision loop.* Reviewer already emits `revision_requested` and engineer2's critic has `architect_escalation` as a failure class, but `internal/architect/service.go` has no `revise` mode — proposals accumulate silently. A `RunModeRevise` plus `parent_proposal_id`/`revision_count` columns closes the loop and unlocks Build 3 (research-program ownership). Hard cap on revision count (default 3) to avoid infinite revise/reject loops.
- *Lab benchmark harness.* Start with a 100-item Scout gold set plus a replay harness that compares a candidate prompt_version against a baseline on precision/recall per recommendation. This is the prerequisite for any safe Build 6 self-improvement rollout gate — without it, the first autonomous prompt change ships without a regression story.

---

## How this audit was produced

Four parallel subagents ran against the current working tree:

1. **Backend bug-hunt** (23 findings) — correctness, concurrency, security, test-coverage gaps across `internal/`, `cmd/`, `migrations/`.
2. **Frontend bug-hunt** (23 findings) — correctness, a11y, type-safety, UX across `web/`.
3. **Architecture & features** — layering, scaling cliffs, docs drift, major-feature identification; produced the three ranked proposals above.
4. **Build / CI / ops health** — `go test`, `go vet`, `gofmt -l`, migration pairing, action versions, secret hygiene, Makefile ergonomics.

Full per-lane findings live in `.backend-findings.md`, `.frontend-findings.md`, `.architecture-findings.md`, `.ops-findings.md` next to this report (hidden intermediate files; feel free to delete once reviewed).

End of report.
