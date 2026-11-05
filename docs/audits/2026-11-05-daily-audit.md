# AutoLab Daily Audit — 2026-11-05

**Repo:** `github.com/Hrishnugg/AutoLab`
**Branch inspected:** `main` (HEAD `a1afd1e`, Merge PR #14)
**Scope:** full repo — Go backend (`internal/`, `cmd/`, 245 Go files), React frontend (`web/`, 110 TS/TSX files), SQL migrations (38 numbered pairs), CI/scripts, docs, deps.
**Methodology:** read-only. Four audit subagents in parallel covered (1) Go backend, (2) frontend, (3) database & migrations, (4) CI / scripts / security / docs. This report synthesizes and de-duplicates their findings.

Nothing in the working tree was modified.

---

## Executive summary

AutoLab is in **solid shape** overall:

- `go build ./...` and `go vet ./...` pass clean.
- **Zero TODO/FIXME/XXX/HACK comments** across the entire Go source and frontend `web/src/`. Unusual discipline.
- Operator-token auth is cryptographically sound (`subtle.ConstantTimeCompare`, sha256-only persistence, `crypto/rand` issuance).
- All 38 migrations have paired up/down files; recently-added columns (000029–000038) are referenced in Go.
- Frontend has zero `any`, zero `@ts-ignore`, broad `ErrorBoundary` coverage, and `useLiveSubscription` on 20 of 22 route files.

The audit found **no Critical issues** and **seven High-severity** items — all tractable, most one-to-three line fixes. The most urgent cluster is around **unbounded request-body decoding** on public endpoints (`/api/v1/client-errors`), **detached cleanup contexts** in `engineer2` subprocess management, and **missing audit-events** for operator-token mint/revoke.

Section 5 proposes a major feature: **Operator Cost Budgets & Burn-Rate Alerting**.

---

## 1. Consolidated findings

### Critical
*(none)*

### High

| # | Area | Finding | Location |
|---|---|---|---|
| H1 | API (DoS) | `POST /api/v1/client-errors` decodes bodies with no `http.MaxBytesReader` and is **unauthenticated**. Attackers can POST arbitrarily large JSON and consume server memory + log pipeline bandwidth. | `internal/api/handlers_admin.go` `RecordClientError` |
| H2 | API (defense in depth) | Same unbounded-decode pattern across ~15 other POST/PUT handlers (admin surface is token-gated, but a global body cap middleware would harden every route in one place). | `internal/api/handlers_*.go` |
| H3 | Compute providers (runaway subprocess) | `run.process.Wait(context.Background())` and `runCtx := context.Background()` in Modal / `local_python` detach from caller context. If `spec.Timeout` is zero the Python subprocess is not tied to any cancellation. | `internal/providers/modal.go:459`, `internal/providers/local_python.go:102-108` |
| H4 | engineer2 (misleading signature) | `runSupervisedSession(ctx ..., ...)` discards the passed ctx with `_ = ctx` and creates a fresh `WithCancel(context.Background())`. Intentional (sessions outlive dispatch), but the signature lies — callers assume cancellation propagates. | `internal/engineer2/dispatcher.go:326–343` |
| H5 | OpenCode supervisor (TOCTOU) | `pickPort()` binds to `127.0.0.1:0`, reads the port, closes, hands the number to `opencode serve`. Under contention another process can grab the port in the race window. | `internal/opencode/supervisor.go:216` |
| H6 | CI (least privilege) | `.github/workflows/test.yml` and `e2e.yml` have no `permissions:` block. Effective `GITHUB_TOKEN` scope defaults to the repo setting, which in many orgs is `contents: write`. | `.github/workflows/*.yml` |
| H7 | Supply chain | CI runs no vulnerability or secret scans (no `govulncheck`, `npm audit`, gitleaks, or CodeQL). | CI gate |
| H8 | Audit trail | Operator-token issuance and revocation never write to `audit_events` (log-only). Every other admin write path does. This is arguably the most security-sensitive action in the system. | `internal/api/handlers_admin_tokens.go:50–94` |

### Medium

| # | Area | Finding | Fix sketch |
|---|---|---|---|
| M1 | API contract | Frontend uses zod-validated `fetchApiParsed` on **10** call-sites but raw `fetchApi<T>` (unchecked assertion) on **42**. 20 zod schemas exist but are not wired in. `/api/v1/control-plane/overview` has a schema that is not used by dashboard / council / manifests. | Sweep `fetchApi<T>` → `fetchApiParsed` using existing schemas; start with overview. |
| M2 | engineer2 cleanup | `CompleteWorkflowRun(context.Background(), ...)` and similar on failure/termination paths detach from the parent ctx **without a deadline**. A wedged DB can block termination indefinitely while the session lock is held. ~12 call-sites. | Wrap each in `context.WithTimeout(context.Background(), 30*time.Second)`. `supervisor.go:456` already follows this pattern. |
| M3 | Shutdown deadlines | `a.shutdown(context.Background())` on two code paths in `internal/app/app.go` lines 1315 and 1338 ignore `cfg.ShutdownTimeout`. SIGTERM can hang past the configured budget. | Mirror the third branch at line 1325. |
| M4 | Docs drift (admin auth) | README says admin routes "fail closed with 503 admin_token_not_configured" when `OPERATOR_ADMIN_TOKEN` is unset. The router only installs the middleware when the token is set, so the 503 branch is unreachable and admin routes **stay open** in dev. CLAUDE.md and AGENTS.md match reality; README is the outlier. | Decide which posture is correct and reconcile. Recommend tightening the router to fail-closed and matching README. |
| M5 | Docs drift (migration/seed counts) | CLAUDE.md says "000001–000029" migrations (actually 000001–000038) and "13 operator-visible tables" for `make seed` (actually 23). AGENTS.md is current. | One-line updates. |
| M6 | Docs drift (Makefile targets) | CLAUDE.md omits `make smoke-engineer2`, `engineer2-workspaces-size/clean`, `test-db-integration`, `migrate-audit`. Also omits `internal/engineer2/`, `internal/critic/`, `internal/workspace/`, `internal/opencode/`, `internal/mcpserver/` from "Key Directories". | Sync CLAUDE.md with AGENTS.md. |
| M7 | Lint depth | `make lint` is `go vet` + `gofmt -d`. No `golangci-lint`, so errcheck, ineffassign, staticcheck, unused, and gosec are not gated. | Add `golangci-lint` to CI. |
| M8 | DB indexes | Many FK columns lack covering indexes: `llm_runs.workflow_run_id`, `llm_runs.prompt_version_id`, `taste_scores.version_id`, `proposals.thread_id`, `proposals.source_research_item_id`, `proposal_reviews.llm_run_id`, `experiments.proposal_id`, `experiments.thread_id`, `discovery_entries.{proposal_id,experiment_run_id}`, `reports.{proposal_id,experiment_id}`. Forces seq scans on cascade propagation and common joins. | Add covering indexes; cheap. |
| M9 | DB indexes (audit) | `audit_events` is only indexed on `(event_type, created_at DESC)`. The "history for target X" query in `internal/research/operator_control.go:295-310` filters on `(target_kind, target_id)` → seq scan. | `CREATE INDEX idx_audit_events_target ON audit_events (target_kind, target_id, created_at DESC) WHERE target_id IS NOT NULL;` |
| M10 | DB constraints (brittle) | `workflow_kind` and `role` CHECK constraints are re-stated on every migration that adds a value (18 touches). A typo on a future migration silently drops an earlier-approved kind. | Convert to a PG `ENUM` with `ALTER TYPE ... ADD VALUE`, or move to a lookup table. |
| M11 | DB rollback (data loss) | `migrations/000038_git_artifact_kinds.down.sql` deletes `artifacts` rows with the new kinds before narrowing the CHECK. Silent data loss on rollback. | Save-to-temp-table pattern, or at least a `NOTICE` warning. |
| M12 | pgvector tuning | `idx_memory_chunks_embedding` is `ivfflat` with default `lists=100` built on an empty table; no `ivfflat.probes` tuning anywhere in app code. | Set `lists` explicitly, `REINDEX` post-seed, or migrate to HNSW. |
| M13 | Semantic memory | `internal/memory/service.go:192` uses an **FNV-hash pseudo-embedding** — not a real LLM embedding. 1536-dim vectors satisfy pgvector but semantic search doesn't work. Flag if this is meant to be production-grade. | Wire a real embedding provider; see §5 proposed feature. |
| M14 | Swallowed errors | `operator_tokens.go:164` loses the error on `UPDATE operator_tokens SET last_used_at`; `providers/modal.go:542` on `io.Copy(file, stream)`; `engineer2/session.go:864` on `CreateAuditEvent(...)`; `operator_tokens.go:157-159` makes a DB outage look like "bad token". | `slog.Warn` + propagate where meaningful. |
| M15 | Validation gap (TS) | `tsconfig.app.json` does not set `"strict": true`. Given zero-`any` discipline, enabling it would likely pass with minimal fixes. | Flip strict on. |
| M16 | Live updates | `engineer-sessions/index.tsx` and `engineer-sessions/$sessionId.tsx` do not call `useLiveSubscription`. Sessions page only refreshes on tab focus. | Subscribe to `experiments`/`jobs` topics. |
| M17 | Test coverage (web) | 27 test files vs 110 TS/TSX = ~24%. Untested: `admin-tokens/index.tsx` (security-adjacent), `engineer-sessions/$sessionId.tsx`, `lib/api-client.ts` contract/401 paths, `lib/use-cursor-query.ts`, `lib/use-engineer-session.ts`, `lib/telemetry.ts`. | Prioritize `admin-tokens` and `api-client`. |
| M18 | Test coverage (Go) | `internal/ingest/`, `internal/postgres/` have no tests. Low ratio in `internal/research/` (0.39), `internal/discoverymesh/`, `internal/app/`. | Testdb harness already exists; drop-in unit tests. |
| M19 | Dep drift | `mark3labs/mcp-go v0.48.0` → upstream **v1.5.0** (mcpserver on an effectively-EOL major); `jackc/pgx/v5 v5.8.0` → **v5.12.0**; `ledongthuc/pdf` pinned to a pseudo-version (unmaintained — supply chain concern for arXiv PDF ingest). `golang.org/x/exp` pinned at a July-2023 pseudo-version. | Prioritize mcp-go; evaluate PDF parser replacement (`unidoc`, `pdfcpu`). |
| M20 | Pagination | `ListOperatorTokens` has no LIMIT. Revoked tokens are preserved; grows forever under mint/revoke churn. | Add `LIMIT 500` or offer pagination. |
| M21 | Large files | `internal/research/discovery_mesh.go` (2,105 LOC), `internal/engineer/service.go` (1,672), `internal/strategic/service.go` (1,623), `internal/taste/service.go` (1,384), `internal/app/app.go` (1,359), `internal/engineer2/session.go` (1,063). Reviewability hotspots. | Target next refactor. |

### Low

- **L1 — `type="button"` missing** on three buttons in `web/src/routes/memory/index.tsx` (71, 143, 170). Harmless today (not inside a `<form>`) but brittle. Sweep all 15 ungated `<button>` nodes in the codebase.
- **L2 — `aria-label` is sparse** (5 occurrences in `web/src`). `FilterPillGroup`, `InlinePillGroup`, `TabPill` manage visibly-selected state without `aria-pressed`.
- **L3 — `.env.example` ships `AUTOLAB_RESEARCH_ROOT=$HOME/research/autolab`** with literal `$HOME`. `scripts/dev-backend.sh` intentionally does not expand shell variables. Add a one-line comment to `.env.example`.
- **L4 — `operator_tokens.operator_name`** is unbounded TEXT with only `char_length > 0`. Add `<= 128`.
- **L5 — 000034 nullable workspace columns** can be tightened post-backfill.
- **L6 — 000031 mixes schema additions with CHECK reshaping.** Future hygiene: one concern per migration.
- **L7 — `scripts/smoke-engineer2.sh` greps `opencode providers list | grep -qi "OpenAI"`** — brittle if upstream output changes.
- **L8 — Zero-test packages** `internal/ingest/` (186 LOC Service) and `internal/postgres/` (74 LOC pool) are drop-in targets.
- **L9 — Hardcoded `dev-operator-token-e2e`** in `e2e.yml`. Test-only, already covered by the `dev-operator-token-*` secret-redact pattern.
- **L10 — `scrollToSection` in `memory/index.tsx:165-166`** silently no-ops if sections are conditionally rendered.
- **L11 — `useLiveSubscription` dev-only warning** on empty queryKeys (`live-updates.tsx:418`).

### Info

- **Secrets hygiene is clean.** No AWS/GCP key patterns in sources. `.env.example` is placeholders-only. `.gitignore` excludes `.env`, `.env.local`, `web/node_modules/`, `/*.png`, `.data/`, `coverage.out`. No `curl | sh` anywhere.
- **Operator-auth middleware is sound** where installed. `auth_validator.go` uses `subtle.ConstantTimeCompare`; `operator_tokens.go` hashes with sha256, stores only the hash + 8-char prefix, uses `crypto/rand`, and compares in constant time. Revoke is a soft-delete that filters `revoked_at IS NULL`.
- **CI workflows carry an inline "Security note"** confirming no untrusted event-payload fields are shell-interpolated.
- **Scripts use `set -euo pipefail`** and double-quote all path expansions.
- **Secret redactor** in `handlers_admin.go` covers bearer tokens, `api_key=`, `password=`, and the dev-token prefix. Tested at `internal/api/redact_test.go`.
- **Parameterization is uniform.** No `fmt.Sprintf` SQL and no user-input concatenation anywhere in `internal/research/`.
- **Transactions** use `pgx.BeginFunc` in 13 files for multi-step writes.
- **Zero `dangerouslySetInnerHTML`, zero `localStorage`/`sessionStorage`** in frontend.
- **ErrorBoundary** is applied once at the root layout keyed on pathname (`web/src/components/layout/root-layout.tsx:14`); caught errors route to the `/api/v1/client-errors` telemetry sink.
- **All recently-added columns are referenced** in Go (000029 failure diagnostics, 000037 engineer_tool_calls, 000038 git artifact kinds).
- **Pool config** `DB_MAX_CONNS=25`, `DB_MIN_CONNS=5`, bounded ping timeouts.
- **Test file ratios:** backend 37.5% (92/245), frontend ~24% (27/110).

---

## 2. Cross-cutting themes

1. **Context detachment.** `context.Background()` appears in subprocess waits (H3), supervised-session wrappers (H4), cleanup paths (M2), and shutdown branches (M3). A single pass to introduce "detached-with-deadline" helpers would clean all of these in one go. Suggestion: `internal/ctxutil.DetachedTimeout(parent, 30*time.Second)` returning a new context + a logger hook that records when the detach happened.

2. **Schema vs. reality.** The frontend has 20 zod schemas but only uses 10 at call-sites (M1). The backend has an OpenAPI-worthy surface documented in CLAUDE.md § "Current API" but no generator. Both sides would benefit from a single source of truth (see §5, option B).

3. **Audit-event coverage is inconsistent.** Token mint/revoke (H8), proposal rerun, and thread creation are missing; every other admin write path records. If operator accountability matters this gap should close.

4. **Docs drift.** README vs CLAUDE.md vs AGENTS.md disagree on three items (M4, M5, M6). AGENTS.md is the freshest; the daily-audit convention should probably promote it to the source of truth and have the others refer to it.

5. **Memory-search is a Potemkin.** FNV-hash pseudo-embeddings (M13) satisfy pgvector dimensionality but return nonsense neighbors. For a system whose UI exposes "semantic search," this is user-visible.

---

## 3. Recommended quick wins (highest value / lowest cost)

1. **H1 fix** — wrap `RecordClientError` body in `http.MaxBytesReader(w, r.Body, 64<<10)`. One line. Closes the one public DoS surface.
2. **H6 fix** — add `permissions: contents: read` to both CI workflows. Two lines.
3. **H8 fix** — add `operator_token.issued` / `operator_token.revoked` audit events. ~20 lines.
4. **M4 fix** — reconcile README's admin-auth paragraph with the actual router behavior (and pick a posture — recommend fail-closed).
5. **M5/M6 fix** — bump CLAUDE.md migration count (29 → 38), seed-table count (13 → 23), and sync Makefile / Key-Directories sections to AGENTS.md.
6. **H7 start** — add `govulncheck ./...` as a CI step.
7. **Dashboard schemas** — wire the existing `OverviewSchema` into the three `/control-plane/overview` consumers (dashboard, council, manifests). One edit, three surfaces hardened.
8. **M8 indexes** — add 10 covering FK indexes in a single migration. Low risk, high value under load.

Each is a 1-to-20-line change; all together are a half-day of work.

---

## 4. Proposed major feature

### Operator Cost Budgets & Burn-Rate Alerting

**Motivation.** AutoLab already **tracks** per-provider LLM cost (`experiment_runs.cost_cents` + 1h/24h/7d rollups in `ControlPlaneMetrics`), but it does not **enforce** anything. For a system that fans paper discovery → scout → architect → reviewer → council → engineer out to half a dozen paid LLM providers plus Modal compute, a single mis-provisioned polling interval or a runaway Council retry loop can silently burn through a month's budget overnight. Operators today find out when the OpenAI dashboard sends a 90% alert — which is both too late and detached from what caused the burn.

Two audits independently flagged cost-adjacent concerns: M13 (fake embeddings imply nobody has measured embedding spend) and M19 (unmaintained PDF parser is also a per-paper compute cost). The groundwork is already in place.

**Shape of the feature.**

1. **Budget model (new table `operator_budgets`, migration 000039).**
   - Scope: global · provider · pipeline-stage · experiment · thread.
   - Period: rolling 1h / 24h / 7d / 30d.
   - Limits: `soft_cents` (warn), `hard_cents` (refuse-dispatch).
   - Action on breach: `warn_only` · `pause_dispatch` · `cancel_in_flight`.

2. **Enforcement at dispatch.** `internal/engineer/dispatcher` and the pipeline-stage runners check `budget_remaining(scope, period) >= estimated_cost` before launching a run. On breach, they emit a `budget_exceeded` job failure with `failure_class="budget_hard_cap"` — a natural fit for the diagnostics introduced in 000029.

3. **Burn-rate telemetry.** `ControlPlaneMetrics` extended with `burn_rate_1h`, `burn_rate_24h`, `projected_breach_eta_seconds`. The live broker publishes on a new topic `budgets` whenever any scope crosses 50 %, 80 %, or 100 %.

4. **Operator UI.** New `/budgets` route with:
   - A table of active budgets with sparkline burn curves.
   - A per-provider donut showing 24h spend vs cap.
   - An "at current rate, cap breaches in HH:MM" countdown.
   - Form to create / edit / pause budgets (behind the existing admin-token gate — and, this time, with an audit event, closing H8's sibling gap).

5. **CI eval anchor.** A nightly `make budget-smoke` that spins up the mock-provider pipeline with a $0.10 hard cap and asserts refuse-dispatch fires at the right moment. Also protects the regression surface.

**Why this now.**

- Builds purely on existing infrastructure (metrics endpoint, broker, admin-token gate, failure-diagnostics taxonomy, audit events, `useLiveSubscription`).
- Sits exactly on the "operator control surface" seam the recent engineer2 work has been widening.
- Has a clear, measurable success criterion: "a runaway Architect loop can no longer silently burn $200 of OpenAI credits overnight."
- Answers the audit gaps around token-mint audit trails (operators will actually need accountability once budgets can be edited), the context-detachment issues in H3/H4 (we need to be able to actually cancel in-flight work at hard-cap), and the fake-embeddings hiding real spend (we'll see the number the moment budgets are on).

**Rough sizing.**

- Migration + store: half a day.
- Dispatch guards: one day across the six pipeline stages.
- Metrics + broker topic: half a day.
- `/budgets` route + `OperatorBudgetSchema` + edit form + audit events: one day.
- CI smoke + tests: half a day.

**~3.5 engineer-days** end-to-end, parallelizable between backend and frontend. First operator-facing feature where "audit trail fully covered from day 1" can be the deliberate default.

---

*End of 2026-11-05 daily audit.*

*Generated by [Claude Code](https://claude.ai/code)*
