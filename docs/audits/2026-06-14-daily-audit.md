# AutoLab Daily Audit — 2026-06-14

**Auditor:** Claude (claude-opus-4-7)
**Branch reviewed:** `claude/happy-franklin-td3epq` (HEAD `a1afd1e`)
**Method:** Four parallel exploration sub-agents covering backend Go, React frontend, database/infra, and security/tests/feature-gap analysis. Findings consolidated and de-duplicated below.

---

## 1. Executive Summary

The codebase is healthy at a structural level: ~38 sequential migrations applied cleanly, well-segregated `internal/` packages, modern frontend stack (React 19 / TanStack / Tailwind 4), and pluggable provider interfaces. Recent work on **engineer v2** (session lifecycle, critic harness, failure diagnostics) has substantially expanded surface area without commensurate consolidation of the older `engineer` package.

Highest-leverage themes today:

1. **Reliability gaps in the engineer v2 session loop** — goroutine lifecycle and lock-then-unlocked-read patterns in `internal/engineer2/`.
2. **Down-migration correctness regression** — `000031_engineer_sessions.down.sql` rolls back the `prompt_versions_role_check` enum without preserving the engineer/critic roles that downstream migrations depend on. Rollback would corrupt the schema.
3. **No request body size limits** on JSON handlers — uniform memory-exhaustion risk across the admin API.
4. **Frontend monoliths** — `routes/council/index.tsx` (~750 lines) and `routes/taste/deep-dive.tsx` (~590 lines) are difficult to maintain and unmemoized.
5. **`engineer/` vs `engineer2/` duplication** — two parallel implementations (3.3k vs 10k LOC) with no clear deprecation marker.

---

## 2. Top Findings by Severity

### Critical

| ID | File | Issue |
|----|------|-------|
| C-1 | `migrations/000031_engineer_sessions.down.sql:5-17` | Down migration restores `prompt_versions_role_check` **without** `'engineer'`/`'critic'`; rolling back corrupts schema since later migrations (and live data) reference those roles. |
| C-2 | `internal/engineer2/supervisor.go:129-141` | Event stream goroutine can leak on early ctx cancellation — the `eventCh` send blocks after the consumer has exited. |
| C-3 | `internal/engineer2/session.go:578-581`, `:401-407` | `submitPostRun` / `Kill` read `s.closed` and `s.postRunCh` after releasing `s.mu`; concurrent writer can flip state between unlock and read. |
| C-4 | `internal/jobs/manager.go:162,209,366,479` | Public `Get`/`List` swallow caller context by passing `context.Background()` to DB calls; cancellation from HTTP layer is lost. |

### High

| ID | File | Issue |
|----|------|-------|
| H-1 | `internal/api/handlers_admin_tokens.go:39`, `internal/api/handlers.go:179-184` | `json.NewDecoder(r.Body).Decode(...)` without `io.LimitReader`; large bodies can OOM the process. |
| H-2 | `migrations/000038_git_artifact_kinds.down.sql:3-4` | Down migration performs bare `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')` — destructive and irreversible. |
| H-3 | `scripts/seed.sql:14-38` | TRUNCATE/INSERT list omits `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls` (added by migrations 000031–000037). `make seed` leaves new operator UI screens empty. |
| H-4 | `internal/httpserver/router.go:38-42` | When no admin token is configured at all, gated routes return 503; should be 401 (or fail-closed altogether) — currently leaks availability signal. |
| H-5 | `web/src/lib/live-updates.tsx:73-81` | Multiple timer refs (delayed-entry, reconnect, flush) lack a `destroyedRef` guard inside callbacks; unmount mid-reconnect can fire handlers on torn-down state. |
| H-6 | `web/src/routes/council/index.tsx` | 750-line component with 6 disjoint `useState` hooks and no per-section ErrorBoundary — hard to test, hard to recover from partial failures. |
| H-7 | `web/src/routes/manifests/$manifestId.tsx:61`, `routes/threads/index.tsx:186`, `routes/proposals/index.tsx:240` | Manual `as unknown` / `asRecord` casts on manifest payloads bypass zod boundary; backend payload-shape changes break silently. |
| H-8 | `internal/engineer/workspace.go:72` | `filepath.Join(absoluteWorkspaceRoot, experiment.ID, run.ID)` without explicit ID validation — DB-trusted today, but no regex enforcement against `..`/`/` if IDs ever come from a less-trusted source. |

### Medium

| ID | File | Issue |
|----|------|-------|
| M-1 | `internal/engineer/` vs `internal/engineer2/` | Two parallel implementations — neither marked deprecated. Decide and document the cut-over. |
| M-2 | `internal/engineer2/dispatcher.go:118-131` | `dispatchCandidate` returns a generic error with no candidate-ID context; ops can't tell why 10/20 candidates were skipped. |
| M-3 | `internal/live/broker.go:193-201` | Subscriber buffer overflow silently drops events; downstream client never learns it missed any. Surface a "lagged" signal. |
| M-4 | `internal/jobs/manager.go:110` | `go m.executeMemory()` has no panic recovery — a panic in async memory work crashes the process. |
| M-5 | `internal/engineer2/supervisor.go:100-110,151-152` | HTTP request context is reused as session-lifecycle context; client disconnect kills a multi-minute engineer iteration. Split lifecycle context. |
| M-6 | `.env.example:48-179` | 132 knobs, no clear delineation between secrets and tunables; no per-section comments. |
| M-7 | `.github/workflows/e2e.yml:52,54,59` vs `.github/workflows/test.yml` | Action versions drift (`@v5`/`@v6` vs `@v4`/`@v5`). Pin consistently. |
| M-8 | `web/src/lib/api-client.ts:97` | `response.json().catch(() => ({}))` hides malformed-payload errors; log the raw text before swallowing. |
| M-9 | `web/src/lib/schemas/*.ts` | ~31 occurrences of `z.unknown()`; payload schemas defeat the validation boundary they were intended to enforce. |
| M-10 | `web/src/routes/jobs/index.tsx:66-75` | `LiveDuration` uses a per-second `setInterval` and re-renders the whole `JobsPage`; isolate the tick or memoize the row. |
| M-11 | No CORS production strategy documented; `internal/httpserver/router.go:84-91` only whitelists localhost variants. Add env-driven allowed origins. |
| M-12 | Foreign keys without indexes — `manifests.thread_id`, `proposal_reviews.proposal_id` and friends. Quick `CREATE INDEX` win. |

### Low

| ID | File | Issue |
|----|------|-------|
| L-1 | `internal/engineer/workspace.go`, `internal/providers/local_python.go` | `fmt.Print`/`log.Printf` calls bypass slog. |
| L-2 | `internal/api/handlers.go:215` | Most error paths call `writeError` without logging; debugging is harder than it needs to be. |
| L-3 | `internal/jobs/manager.go:387` | Hard-coded 5s completion timeout; make configurable. |
| L-4 | `web/src/routes/council/index.tsx:639-643` etc. | `countHumanGateActions(actions unknown)` accepts any shape — add an early guard. |
| L-5 | `web/src/lib/format.ts:96-100` | `formatApiError` casts unknown `code` with no runtime check. |
| L-6 | Duplicate `asRecord`/`readNumber` helpers across `routes/*` — extract to `web/src/lib/payload-helpers.ts`. |
| L-7 | No granular ErrorBoundary on detail routes; only root boundary today. |
| L-8 | `AUTOLAB_RESEARCH_ROOT=$HOME/research/autolab` in `.env.example` is non-portable. |

---

## 3. Security Posture

**Strong fundamentals:** parameterized SQL (no `fmt.Sprintf` SQL concatenation found), `subtle.ConstantTimeCompare` on env-token check, sha256 hashing for per-operator tokens (raw token returned exactly once), `filepath.Abs` + `filepath.Clean` for workspace paths.

**Notable gaps (all medium):**

1. **No request body size limits** on JSON endpoints (H-1).
2. **No URL/scheme validation** on provider HTTP clients — if any provider URL ever flows from config or DB, SSRF becomes possible.
3. **No rate limiting / failed-auth alerting** on `/api/v1/admin/*`.
4. **No documented token rotation / expiry** — `operator_tokens` lacks an `expires_at`.
5. **LLM trace logging** (`internal/llmtrace/`) writes full prompts and responses without secret-scrubbing. Worth an audit pass before opening the table to a wider audience.

OWASP coverage: A01 ✅, A02 ✅, A03 ✅, A04 ⚠️ (body limits), A05 ✅, A06 ⚠️ (no SCA policy), A07 ✅, A08 ✅, A09 ⚠️ (no rate-limit/alerting), A10 ⚠️ (SSRF).

---

## 4. Test Coverage

92 `*_test.go` files cover 153 Go source files (≈60% file ratio). Highest-leverage gaps:

- **`internal/scout/`** — 1 src, 1 test; no coverage of evidence merging, duplicate canonicalization, direction planning.
- **`internal/strategic/`** — Council voting and portfolio allocation lack adversarial tests (all-veto, tied votes, scoring edge cases).
- **`internal/critic/`** — Critic routing is core to engineer v2 but tested with a single harness file.
- **`internal/providers/`** real implementations (OpenAI, Anthropic, Gemini) lack error-injection tests (timeouts, malformed responses, rate-limit recovery).
- **`internal/research/`** has integration tests but no concurrent-transaction or large-pagination stress tests.
- **`internal/live/`** broker drop-counter and subscription-pruning paths aren't directly exercised.
- **Playwright** E2E covers the happy path but no chaos, no multi-user concurrency, no provider fallback, no budget-cap behavior.

---

## 5. Recommended Quick Wins (≤1 day each)

1. **Fix C-1** — make `000031_engineer_sessions.down.sql` preserve the `engineer`/`critic` roles, and add a migration round-trip test.
2. **Add `http.MaxBytesReader`** middleware (default 1 MiB, override per-route) to close H-1.
3. **Backfill seed fixtures** for engineer v2 tables (H-3) so the new UI screens have data after `make seed`.
4. **Add `destroyedRef` guards** to live-updates timer callbacks (H-5).
5. **Index foreign keys** flagged in M-12 — single migration, immediate query plan wins.
6. **Pin CI action versions** consistently across `test.yml` and `e2e.yml` (M-7).

---

## 6. Major Feature Recommendation — Cost & Budget Control Plane

**Why now.** AutoLab orchestrates LLM analysis and Modal compute on a `DISCOVERY_INTERVAL=30m` loop with no hard spend ceiling. Today, an over-eager Scout combined with a misconfigured prompt can spend hundreds of dollars before the next operator review. `/api/v1/admin/metrics` already exposes LLM token sums and per-experiment `cost_cents`, so the *measurement* primitive is in place — what's missing is *enforcement* and *forecasting*. Adding budgets now (before multi-tenancy in the longer roadmap) is the single highest-ROI hardening step for unattended operation.

**Shape of the feature.**

1. **Budget store** — new `budgets` table keyed by scope (`global`, `thread_id`, `provider`) with `period` (daily / weekly / monthly), `limit_cents`, and `soft_limit_cents`. Migration ~30 lines.
2. **Pre-flight cost estimator** — Scout/Architect/Engineer dispatch each call `budget.Check(ctx, scope, estimateCents)` before launching. Estimator combines provider pricing × predicted tokens (Scout uses paper length; Engineer uses iteration cap × avg tokens/iter).
3. **Enforcement layer** — at soft-limit: emit `budgets` live-update event + force `human_gate=true` on new proposals. At hard-limit: pause the discovery loop and mark new dispatch attempts `failure_class="budget_exceeded"` so they show up in the existing failure-diagnostics UI.
4. **Operator UI** — new `/budgets` route with: current spend vs. limit per scope, projected end-of-period spend (linear extrapolation), per-thread breakdown by provider, "approve overage" one-click action (audit-logged).
5. **Alerting hooks** — reuse the live broker: new topics `budgets.warning` / `budgets.exceeded` so the existing dashboard banner subscribes for free.

**Scope estimate.** ~450 LOC backend (`internal/budgets/`, migration, two new admin endpoints, dispatcher integration), ~250 LOC frontend (one new route + dashboard banner + schema), ~6 unit tests + 1 Playwright smoke. Realistic two-week sprint.

**Why this over the alternatives.** Idempotency/DLQ (also strong) is bigger and overlaps with the `failure_class` work already shipped in 000029. Tracing/SLOs is valuable but won't prevent the next runaway-spend incident. Cost control plugs a concrete production risk that compounds with every additional active thread.

---

## 7. Files Touched in This Audit

Read-only — no source files modified. New artifact:

- `docs/audits/2026-06-14-daily-audit.md` (this file)
