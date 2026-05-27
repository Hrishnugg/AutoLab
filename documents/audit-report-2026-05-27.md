# AutoLab Daily Audit Report

**Date:** 2026-05-27
**Branch reviewed:** `claude/happy-franklin-xyANo`
**HEAD:** `8f794e7` (feat(workspace): add engineer v2 slice 2 scaffolder)
**Reviewers:** four parallel audit agents — backend (Go), frontend (React), security/infra, docs/roadmap.

---

## Executive Summary

The codebase is in good structural health. Backend passes 35/36 test packages, frontend has ~98% route test coverage, and there are no high-severity security findings. The active workstream is the **engineer-critic harness (Slice 1 & 2 landed)**; phases 2–6 remain (~6 weeks of work).

Three small but real issues should be fixed soon:

1. **Frontend has no ErrorBoundary applied to any route**, despite a well-implemented component existing. One uncaught render error currently crashes the whole shell.
2. **Workspace scaffolder tests fail in this environment** due to a `code-sign` shim intercepting `git commit`. Pure environment issue, but blocks `go test ./internal/workspace/...` for any contributor without the corporate signing stub.
3. **CLAUDE.md has drifted** in two minor numbers (17→18 live-update topics; 30→~22 control-plane subselects). Easy fixes; worth doing before they confuse future readers.

A **major feature recommendation** is included at the end: a *Decision Explainer* surface that synthesizes Scout/Architect/Reviewer/Council/Critic outputs into operator-facing narratives. It directly addresses an observability gap that will become acute once the Critic harness ships.

---

## 1. Backend (Go) — `internal/`

### Critical issues
None. Context propagation is correct, all 47 SELECT queries are parameterized, all 73 `rows.Next()` loops have matching `defer rows.Close()`, and broker fanout uses non-blocking send with a drop counter (`internal/live/broker.go:193-201`).

### Slice 1 (de5fe8a — engineer contracts) — clean landing
- Migrations 000031–000036 add `engineer_sessions`, `engineer_iterations`, `critic_reviews`, plus columns for success criteria and git SHAs. Schema sound: proper PKs, FKs, indexes on `(experiment_id)` and `(session_id)`.
- `internal/research/engineer_contracts.go` (801 LOC) covered by `engineer_contracts_test.go` (281 LOC: lifecycle, usage accumulation, termination).
- `internal/architect/success_criteria.go` (137 LOC) persists both human-readable and structured specs; 218 lines of tests.
- Config grew 680→988 LOC to inline per-model provider configs. Verbose, but the right call.

### Slice 2 (8f794e7 — workspace scaffolder) — code is fine, test env is not
- 1800+ LOC of new workspace code (scaffolder, hydrate, agents, opencode, paths, disk, venv). Path validation is strict — `LayoutForExperimentRejectsUnsafeInputs` covers 9 attack vectors.
- Git commands use `exec.CommandContext`; file I/O wraps errors cleanly.
- **2 of 17 tests fail**: `TestMaterializeCreatesDirsAndGit` and `TestCommitAndTagCreatesTag` fail with `signing server returned status 400: missing source` / `fatal: failed to write commit object`. Root cause is an environment-side `code-sign` shim intercepting `git commit`. **Action:** add `GIT_CONFIG_GLOBAL=/dev/null` or `git -c commit.gpgsign=false` in test setup, or shell out to `git` with `--no-verify` so contributors without the signing stub aren't blocked.

### Other findings
- `internal/cache/ttl.go:66` unconditionally `close(ch)` on inflight broadcast — currently safe because no path receives twice, but worth a one-line comment noting the invariant.
- `internal/strategic/` is 1623 LOC; getting close to needing a sub-package split if allocation logic grows.
- Coverage gaps: `internal/automation/` has only 1 test file; `internal/ingest/` root package untested (sub-packages covered); `internal/httpserver/` has no dedicated tests (covered transitively).

### Provider parity
All seven analysis providers (openai, anthropic, gemini, deepseek, kimi, mock) implement the interface correctly. DeepSeek/Kimi correctly delegate compose/draft/review to the OpenAI base and only override `ReviewStrategicCouncil`.

---

## 2. Frontend (React/Vite) — `web/`

### Critical issue
**No route applies `<ErrorBoundary>`** despite a well-factored component at `web/src/components/error-boundary.tsx` (98 LOC). Neither `web/src/router.tsx` nor any route under `web/src/routes/` wraps content. Any uncaught render error will crash the whole shell instead of showing the glass-pill fallback. **Fix:** wrap content in `RootLayout` (`web/src/components/layout/root-layout.tsx`) once, so every route inherits it.

### Smaller issues
- **`as unknown` regression in manifest payload parsing** — 4 sites bypass zod despite the recent "Zod schemas become source of truth" commit (6aa4401):
  - `web/src/routes/proposals/index.tsx:240`
  - `web/src/routes/threads/index.tsx:186`, `:190`
  - `web/src/routes/manifests/$manifestId.tsx:61`

  Each site re-defines local `asRecord()` / `readString()` / `readNumber()` helpers. **Fix:** add `web/src/lib/schemas/manifest-payload.ts` with proper zod schemas and consolidate defensive helpers into `web/src/lib/defensive.ts`.

- **`web/src/routes/admin-tokens/index.tsx`** (222 LOC) is the only route with no test file. Token issuance/revoke is admin-critical; deserves coverage.

- **Memoization gaps** on the three largest routes:
  - `taste/index.tsx` (538 LOC) — uses `useMemo`, good.
  - `proposals/index.tsx` (402 LOC) — computes `buildReviewCards()` and parses manifest on every render.
  - `threads/index.tsx` (442 LOC) — parses manifest records inline on every render.

  These routes have fast live subscriptions, so wasted work compounds.

### Strengths worth keeping
- Zero `as any`, zero `// @ts-ignore`, zero `any` type annotations in the diff.
- 40 usages of `useLiveSubscription` across routes, all passing `topics`, `queryKeys`, `fallbackIntervalMs` consistently.
- `formatApiError` in `web/src/lib/format.ts` covers 9 known error codes.
- Tailwind 4 via Vite plugin; semantic tokens (`text-primary`, `bg-forest`, etc.), no hardcoded colors found.

### a11y notes (minor)
- Filter pill buttons (`filter-bar.tsx`) lack `aria-pressed` state on toggle.
- Nav button at `nav-bar.tsx:103` correctly has `aria-label="Open navigation"`.
- No color-only state observed.

---

## 3. Security & Infrastructure

### High-severity findings
**None.** Token validation uses sha256 + constant-time compare (`internal/research/operator_tokens.go`, `internal/api/auth_validator.go`). No plaintext token in logs (only prefix + metadata in `handlers_admin_tokens.go`). CORS is locked to localhost.

### Medium
- **CORS `AllowedHeaders` omits `X-Operator-Token`** (`internal/httpserver/router.go:92`). Works today because the header is included via the wildcard preflight cache, but explicit is better. Add it.
- **Discovery store builds WHERE clauses via `fmt.Sprintf` over a `[]string` of clauses** (`internal/research/store_discovery.go:126-141`). Each filter value is still parameterized ($N placeholders), so no SQL injection — but the assembly style makes auditability harder. Consider a small query-builder helper.

### Low / informational
- `internal/research/operator_tokens.go:160` does a `subtle.ConstantTimeCompare` on already-sha256-hashed values, which is redundant (the lookup is O(1) on hash anyway). Not a bug; can be simplified.
- Migration 000030 (`operator_tokens`) uses bare `CREATE TABLE` (no `IF NOT EXISTS`). Safe because the table is new, but other migrations use `IF NOT EXISTS` — worth normalizing.
- Local Python provider passes args as a slice to `exec.CommandContext` (no shell), and workspace paths use `filepath.Join` + `filepath.Rel` with explicit validation. Sandbox surface is acceptable.

### Stale / risky deps
- `golang.org/x/exp v0.0.0-20230725093048-...` is ~2.7 years old. Likely an indirect; worth checking `go mod why` and bumping if pgx or modal-go has dropped it.
- `web/package.json` pins Vite at `^8.0.4` — if this is meant to be Vite 6, fix the pin; if it's an internal fork, document it.

---

## 4. Docs Accuracy

### Drift items in `CLAUDE.md`
| Claim | Reality | Action |
|---|---|---|
| "17 live-update topics" | `internal/live/broker.go` defines 18 topic constants | Update count |
| "30-subselect control-plane overview" | `ControlPlaneOverview` aggregates ~20–25 fields across 9 card groups | Update to "~25-subselect" or just drop the number |
| Quickstart says `web/.env.local` setup but doesn't mention `cd web && npm install` | First-timers will hit a missing-deps error | Add the install step to README quickstart |

Everything else in CLAUDE.md checks out: admin token flow, migration 000030, error envelope shape, provider list, `/api/v1/admin/metrics` and `/admin/live-stats` endpoints all match the code.

### Spec → implementation gaps still open
From `automated-research-lab-spec.md`:
1. Full five-member Council (currently pragmatist + skeptic only; Novelty Evaluator, Bridge Builder, Strategist unbuilt).
2. Taste ground-truth: convergence detection and predictive backtesting exist as stubs; only internal consistency is partially wired.
3. Taste backtesting/convergence operator UI (endpoints exist, no dashboard).
4. Portfolio allocation enforcement (strategic targets exist; no hard gates at dispatch).
5. Self-improvement loop (sandbox, staged rollout, rollback) — all gated on humans today.
6. Chronicler per-thread digests.
7. External publication pipeline (deferred to v2).
8. Adversarial robustness testing of taste signals.

### Engineer-critic harness — concrete status
- **Done (slices 1–2):** Phase 0 data model (migrations 000031–000036), Phase 1 workspace scaffolding (1800+ LOC under `internal/workspace/`), success criteria pre-registration in Architect, Engineer contracts + validation, testdb helper, config tuning knobs.
- **Remaining (phases 2–6, ~65 tasks):**
  - Phase 2 — Critic service (~15 tasks): MCP integration of `ReviewCritique`, Go-native fresh-context critic, operator endpoint.
  - Phase 3 — Engineer harness (~12 tasks): OpenCode SDK integration, process supervisor, SSE subscriber, MCP tools (memory search, prior experiments, proposal fetch, critic feedback, `ready_for_review`), session orchestrator.
  - Phase 4 — Outer loop (~7 tasks): dispatcher spawn, iteration cap + human gate, workspace→provider handoff on `launch_full`, automation-loop integration.
  - Phase 5 — Operator UI (~6 tasks): Engineer Sessions panel on `/experiments/$id`, iteration timeline, cost breakdown, "View Workspace" link.
  - Phase 6 — Hardening + dogfooding (~6 tasks): integration testing, revise-rate metric, time-to-conclusive measurement, operator manual.
- **Realistic delivery:** mid-June 2026 at current single-task-per-commit pace.

---

## 5. Recommended Next Major Feature — Decision Explainer

### Problem
The pipeline works end-to-end, but operators cannot easily see *why* the system makes specific decisions:
- Council votes are stored but not surfaced in a readable dashboard.
- LLM traces live under `/llm-runs` and require raw JSON inspection.
- "Why did this proposal get rejected?" requires SQL-spelunking through `llm_runs` + `proposal_reviews` + `council_votes`.
- Scout escalation rationale has no audit trail beyond raw model output.
- Strategic-council allocation decisions are invisible.

### Why now
1. The Critic harness (currently being built) will multiply LLM decision points by ~10×. Without explanation surfaces, operators will go blind.
2. Taste calibration and self-improvement work both require understanding *why* the system thought something was valuable — black-box traces don't enable that.
3. The spec explicitly values transparency and trust ("Council deliberation logs", "audit trails", "discovery board"). The current UI under-delivers on those promises.
4. Doesn't block the engineer-critic harness — it actually amplifies its value.

### Scope (2–3 weeks)

**Backend — `internal/explainer/` (new):**
- `ExplainProposal(ctx, proposalID) (DecisionNarrative, error)` — joins `llm_runs`, `proposal_reviews`, `council_votes` and synthesizes `{Decision, Evidence, Confidence, Dissenting, Timeline}`.
- Extend to Scout findings, strategic-council allocations, Critic verdicts.
- New endpoint `GET /api/v1/proposals/{id}/decision-narrative` (cached 1h since underlying data is immutable post-decision).
- Weekly background job: compute Council member reputation (axis-accuracy vs. final outcome, disagreement rate, veto hit rate).

**Frontend:**
- `<DecisionExplainer proposal={...} />` component: timeline + reasoning cards on proposal detail page.
- New `/council/members` route: per-model accuracy, bias detection, disagreement rate, veto hit rate.
- Decision-explainer links on discovery board entries.

**DB:** likely no schema change — read-only joins over existing tables. Maybe add a `decision_narratives` materialized view if query cost gets ugly.

### Risks & mitigations
- *Narrative may be too verbose or ambiguous* → start with factual templated summaries (axis scores + dissent flags); iterate based on operator feedback.
- *Could become expensive if called from list views* → only compute on detail view; cache at 1h TTL keyed by `(proposalID, last_decision_at)`.
- *Council reputation metrics could surface noise as bias* → require ≥30 decisions before publishing per-member stats.

### Why this is "major" rather than polish
- Addresses a structural observability gap, not a cosmetic one.
- Fits the existing architecture (read-only over data we already store; no new LLM calls in the hot path).
- Unblocks future work — taste calibration, multi-operator workflows, and external publication all need explainability as a prerequisite.
- Clean ~2–3 week scope with measurable acceptance: "operator can answer 'why was proposal X rejected?' in <30s without opening psql."

---

## Action items (prioritized)

| # | Item | Owner area | Effort |
|---|---|---|---|
| 1 | Apply `<ErrorBoundary>` once in `RootLayout` | frontend | 30 min |
| 2 | Fix workspace scaffolder tests under code-sign env | backend | 1h |
| 3 | Centralize manifest payload zod schemas; kill the 4 `as unknown` casts | frontend | 2h |
| 4 | Add test for `web/src/routes/admin-tokens/index.tsx` | frontend | 1h |
| 5 | Add `X-Operator-Token` to CORS `AllowedHeaders` | backend | 5 min |
| 6 | Memoize heavy derivations in `proposals/index.tsx` and `threads/index.tsx` | frontend | 1h |
| 7 | Update CLAUDE.md drift (topic count, subselect count, npm-install step in README) | docs | 15 min |
| 8 | Audit `golang.org/x/exp` transitive; clarify Vite version pin | infra | 30 min |
| 9 | **Kickoff: Decision Explainer feature** (see section 5) | new workstream | 2–3 weeks |
