# AutoLab Daily Audit — 2026-09-07

**Auditor:** scheduled Claude Code run on `claude/happy-franklin-mb1hik`
**Baseline commit:** `a1afd1e` (Merge PR #14 · engineer-v2-slice4c-signal-lifecycle)
**Scope:** entire repository — Go control plane, React operator UI, migrations, docs, deps, and security surface.
**Method:** five parallel review subagents (backend, frontend, security/deps, docs/API drift, feature ideation), findings consolidated below with the reviewer's own prioritization retained.

---

## TL;DR

| Dimension | Verdict |
|---|---|
| Backend (Go build, tests, vet, correctness) | **HEALTHY** |
| Frontend (lint, unit tests, build, contract hygiene) | **MINOR ISSUES** |
| Security / dependencies | **ACTIONABLE FINDINGS** |
| Documentation vs code drift | **MINOR DRIFT** |
| **Overall repo health** | **HEALTHY with actionable items** |

Two items warrant action this cycle:
1. **`npm audit fix` in `web/`** — 4 upstream vulnerabilities (1 critical `seroval`, 3 high — `postcss`, `vite`, `nanoid`). All resolve via the transitive update path.
2. **Admin-token fail-open backdoor** — when `OPERATOR_ADMIN_TOKEN` is unset, admin writes remain open (documented "legacy" behavior, but flagged as a hazard). At minimum, `README.md:27` currently states the opposite ("`503 admin_token_not_configured`") and must be reconciled with `CLAUDE.md:79` and the code (`internal/httpserver/router.go:195-197`).

Everything else is background hygiene: docs drift (migration range on `CLAUDE.md:68` still says `000001–000029` but head is `000038`), zod-boundary bypass in ~40 frontend fetch sites, and a handful of engineer2 teardown paths using unbounded `context.Background()`.

---

## 1. Backend — Go control plane

### Build & test health
- `make build` **PASS** (`go build -o ./bin/lab ./cmd/lab` clean).
- `make test` **PASS** — 41 packages, 0 failures; slowest `internal/providers` (14.9s), `internal/workspace` (2.0s). Packages with `[no test files]`: `cmd/lab`, `internal/ingest`, `internal/postgres`. DB-touching packages use `internal/testdb`, so no live Postgres was required.
- `go vet ./...` clean, `gofmt -l` clean, `make lint` clean.

### Findings

**P2 — silently ignored provider gap.** `ReviewCritique` returns `"not yet implemented"` for three of five real analysis providers. If the critic service is ever routed to any of them, calls hard-fail at runtime with no capability guard.
- `internal/providers/deepseek_analysis.go:55`
- `internal/providers/kimi_analysis.go:55`
- `internal/providers/gemini_analysis.go:244`
- Caller: `internal/critic/service.go:83` (no fallback check).

**P3 — unbounded `context.Background()` on shutdown paths.** A stuck DB call during teardown blocks the goroutine indefinitely. Wrap each in a short `context.WithTimeout`.
- `internal/engineer2/session.go:193,199,215,221,777,818`
- `internal/engineer2/post_run_supervisor.go:57,75`
- `internal/engineer2/dispatcher.go:272,298`

**P3 — compute-provider background contexts never expire.**
- `internal/providers/modal.go:459,495` — `run.process.Wait(context.Background())` and remote-file reads.
- `internal/providers/local_python.go:102` — `runCtx := context.Background()` used when `spec.Timeout == 0`. A misconfigured 0-timeout run has no upper bound.

**P3 — discovery-mesh completion swallowed.** `internal/discoverymesh/service.go:392` calls `CompleteDiscoveryTask` with `context.Background()` and ignores the returned error; DB cleanup failure goes unlogged.

**P4 — legacy sync helper drops error.** `internal/jobs/manager.go:162,209` (`Get`, `List`) discard the store error and only surface `ok bool`. Keeps API-compat but hides transient DB failures. Deprecate in favor of `GetContext`/`ListContext`.

**P4 — `capability.go` short-lived background contexts.** `internal/engineer/capability.go:66,320` use `context.WithTimeout(context.Background(), 2*time.Second)` in request-scoped paths; derive from the caller's ctx instead.

**Clean areas:**
- No new TODO/FIXME/XXX/HACK comments in `internal/` or `cmd/`.
- No SQL injection surface — every `fmt.Sprintf` around SQL interpolates only `$N` placeholder numbers or column names; values thread through pgx params.
- Long-lived goroutines (17 audited across api/live, scout, strategic, council, discovery, jobs, engineer2, opencode) either respect ctx cancellation or bound on `sync.WaitGroup`.

### Provider layer sanity
- `AnalysisProvider` (9 methods, `internal/providers/analysis.go:323`) satisfied by all five real providers. `deepseek_analysis.go:10` and `kimi_analysis.go` embed `*OpenAIAnalysisProvider` and only override `Name()`, `ReviewStrategicCouncil`, and `ReviewCritique` (stub).
- `ComputeProvider` (`internal/providers/compute.go:58`) implemented by `MockProvider`, `LocalPythonProvider`, `ModalProvider`. All wired in `internal/app/app.go:242-259`.
- No `NewNamedDeepSeekAnalysisProvider` / `NewNamedKimiAnalysisProvider` variants — role naming is hard-coded via the embedded OpenAI constructor. Not a bug; align if council seats ever need per-role names for these.

### Migration hygiene
- 38 numbers, 76 files — every id `000001` … `000038` has both `.up.sql` and `.down.sql`. Sequential with no gaps.
- Store code exercises the newest schema (000030 tokens, 000031-32 engineer sessions, 000033 critic reviews, 000034 workspace, 000036 success_criteria, 000037 tool_calls, 000038 git artifact kinds). No drift observed.

**OVERALL: HEALTHY**

---

## 2. Frontend — React operator UI

### Signals
- `make web-lint` **PASS** — 0 errors, 22 `react-hooks/exhaustive-deps` warnings.
- `make web-test` **PASS** — 27 files / 91 tests, 19.94s.
- `make web-build` **PASS** — no type errors. Rollup warning: main bundle 661 kB (gzip 174 kB) exceeds the 500 kB soft cap.

### Findings

**P2 — engineer-sessions surface has zero WebSocket coverage despite showing `<LiveBadge>`.**
- `web/src/routes/engineer-sessions/index.tsx:30,46` — React-Query fetch only, no `useLiveSubscription`.
- `web/src/routes/engineer-sessions/$sessionId.tsx:33,46,48` — same, plus ad-hoc `poll = session.status === 'running'`. Iterations, critic reviews, and tool calls never invalidate on WebSocket events.
- Fix: add `useLiveSubscription({ topics: ['jobs','experiments','audit', …], queryKeys: [...] })` in both pages, drop the polling.

**P2 — ~40 route call-sites bypass `fetchApiParsed` (zod-validated wrapper).** Only ~10 sites use it today; the rest go through raw `fetchApi<T>` — TypeScript-cast only, no runtime validation. Schemas exist in `web/src/lib/schemas/` for nearly every domain, so this is missing wiring, not missing schemas. Offenders (17 route files, exact lines cataloged in the raw audit) include: `dashboard/`, `council/`, `entities/`, `discovery/`, `taste/`, `proposals/`, `manifests/`, `experiments/`, `threads/`, `research/`, `llm/`, `artifacts/`, `memory/`, `jobs/`. Migration would give runtime `contract_violation` errors instead of silent shape drift.

**P3 — 22 `react-hooks/exhaustive-deps` warnings.** Mostly `foo ?? []` fallbacks re-created every render. Concentrated in `routes/audit/index.tsx:33`, `routes/experiments/index.tsx:32,62`, `routes/llm/index.tsx:73,127`, `routes/council/index.tsx:94,95`, `routes/entities/index.tsx:84-87`, `routes/taste/index.tsx:134-136`, `routes/artifacts/index.tsx:85`. Fix by wrapping in `useMemo`. Also `web/src/lib/live-updates.tsx:319,433` needs to capture the ref value inside the effect before cleanup uses it.

**P3 — `web/src/routes/admin-tokens/index.tsx:20-27` uses inline `safeParse` on `postApi`.** Replace with `fetchApiParsed`-shaped `ApiError('contract_violation')` so `formatApiError` maps it.

**P4 — main bundle 661 kB.** Consider `React.lazy` on the big route pages (`taste/deep-dive`, `council`, `jobs/$jobId`, `engineer-sessions/$sessionId`); the router already supports lazy routes.

**P4 — data-field error strings rendered directly.** `web/src/routes/jobs/$jobId.tsx:451` (`{job.error}`) and `web/src/routes/engineer-sessions/$sessionId.tsx:386` (`{call.error_message}`). Acceptable since these are data fields, not fetch errors, but consider `formatFailureClass`/`truncate` for consistency.

**Clean areas:**
- Global `ErrorBoundary` wraps every route via `web/src/components/layout/root-layout.tsx:14`.
- Zero TODO/FIXME/XXX in `web/src/`.

**FRONTEND: MINOR ISSUES**

---

## 3. Security & dependencies

### Findings

**P1 — `npm audit` reports 4 vulnerabilities in `web/`, all fixable via `npm audit fix`.**
- `seroval` — **critical** RCE via `fromJSON` deserialization.
- `postcss` — **high** path traversal via `sourceMappingURL`.
- `vite` — **high** `server.fs.deny` bypass.
- `nanoid` — **high** integer overflow.
- Direct pins pulling them transitively: `vite ^8.0.4`, `@vitejs/plugin-react ^6.0.1`, `vitest ^4.1.4` (`web/package.json:42,34,43`).

**P2 — Admin auth "no-token = wide open" backdoor.** `internal/httpserver/router.go:195-197`: `if adminToken != "" { r.Use(requireAdminToken(...)) }` — when `OPERATOR_ADMIN_TOKEN` is unset, the middleware is never installed and every `/api/v1/admin/*` write plus `/experiments/{id}/{cancel,pause,rerun}` is open. Documented as legacy behavior in `CLAUDE.md:79`. Recommend fail-closed unless an explicit `APP_ENV=development` (or equivalent) opt-in is set. See the P1 doc drift item below for the collateral `README.md` contradiction.

**P2 — Stale Go pins worth refreshing on next `make tidy`.**
- `github.com/jackc/pgx/v5` v5.8.0 → v5.10.0
- `github.com/go-jose/go-jose/v4` v4.0.4 → v4.1.5 (past CVE-2024-28180 vicinity — worth updating)
- `github.com/golang-jwt/jwt/v5` v5.3.0 → v5.3.1
- `github.com/go-chi/chi/v5` v5.2.5 → v5.3.2
- Deprecation notices (no fix yet): `github.com/golang/protobuf v1.5.4`, `github.com/modal-labs/libmodal/modal-go v0.7.2`.
- None currently linked to actively exploited CVEs.

**P3 — CORS preflight risk.** `internal/httpserver/router.go:83-97` `AllowedHeaders` = `Content-Type, Authorization` — does **not** include `X-Operator-Token`. Fine in same-origin dev because credentialed same-origin requests skip preflight, but this becomes a subtle regression the day the frontend moves to a different origin. Add `X-Operator-Token` to the allowlist.

**P3 — `redactSecrets` scope gap.** `internal/api/redact_test.go` confirms coverage of `sk-proj-`, bearer, `password=`, `dev-operator-token-*`. Does not redact the `op_[0-9a-f]{24}` token shape — if an operator token ever lands in a client-error stack it will not be scrubbed before `slog.Error`. Add the pattern to `internal/api/redact.go`.

**P4 — Clean areas.**
- No `sk-…`, `sk_live_`, `sk_test_`, `xoxb-`, or private-key headers anywhere outside `node_modules`. Only two synthetic `op_[…]` fixtures in `internal/research/operator_tokens_test.go:37-38`. `.env.example` has all secret slots empty.
- SQL surface: 245 `db.Query|Exec` sites; all parameterized end-to-end.
- Admin crypto: `subtle.ConstantTimeCompare` for env token (`internal/api/auth_validator.go:36`); sha256-only persistence + constant-time DB lookup for issued tokens (`internal/research/operator_tokens.go:52-55,149-160`); raw returned exactly once; `crypto/rand` used for generation.
- Admin write coverage: every `POST/PUT/DELETE` under `/api/v1/admin/*` plus `/experiments/{id}/{cancel,pause,rerun}` sits inside the guarded router group. Only ungated write is `POST /api/v1/client-errors` (intentional telemetry sink).

**SECURITY: ACTIONABLE FINDINGS**

---

## 4. Docs vs code drift

**P1 — `README.md:27` flatly contradicts `CLAUDE.md:79` + code.** README says "If the backend starts without a token set, admin routes fail closed with `503 admin_token_not_configured`." The code (`internal/httpserver/router.go:195-197`) does the opposite: when `OPERATOR_ADMIN_TOKEN` is empty, the middleware isn't installed and admin routes stay open. `CLAUDE.md` is the correct version. This is security-relevant miscommunication.

**P1 — `CLAUDE.md:68` migration range outdated.** Says "currently 000001–000029"; `migrations/` actually contains 000001–000038 (9 unmentioned: `000030_operator_tokens` through `000038_git_artifact_kinds`). Internally inconsistent — the same file at line 76 already references `000030`.

**P2 — `DEFAULT_COMPUTE_PROVIDER` default mismatch.** `CLAUDE.md:120` and `AGENTS.md:126` (and `README.md:67`) say `modal (default)`; `internal/config/config.go:578` sets the Go fallback to `"mock"`. `.env.example` overrides to `modal`, so operators using the shipped sample get modal, but a bare-env run gets mock.

**P2 — Env vars read by config but missing from `.env.example`:** `TASTE_OUTCOME_BACKFILL_INTERVAL` (config.go:385), `LOCAL_CAPABILITY_MAX_RUNTIME` (444), `LOCAL_CAPABILITY_MAX_BUDGET_CENTS` (470), `LOCAL_CAPABILITY_MAX_CPU` (484), `LOCAL_CAPABILITY_MAX_MEMORY_MIB` (488), `LOCAL_CAPABILITY_GPU_CLASSES` (533), `LOCAL_CAPABILITY_AUTO_DETECT` (534).

**P3 — `README.md` "Current API" (lines 121-162) omits many wired routes.** Missing: `/control-plane/overview`, the four `/discovery/directions*` routes, `/discovery/plans/{id}`, `/threads/{id}` + `/programs` + `/backlog`, `/proposals/{id}`, `/taste/*` (comparisons, diagnostics, outcomes, threads, portfolio), `/llm-runs*`, `/prompt-versions`, `/artifacts*/content`, `/audit-events`, `/manifests` list — plus every admin `POST /admin/*` write.

**P3 — `CLAUDE.md:53`** claims `handlers.go` holds "read routes + most writes." Writes are now split across 14 topical `handlers_*.go` files (admin, admin_tokens, council, discovery, engineer, experiments, jobs, manifests, memory, proposals, research, scout, strategic, taste, threads).

**P4 — `CLAUDE.md` "Key Directories" (lines 51-70) omits several real dirs:** `internal/critic/`, `discoverymesh/`, `discoverysources/`, `engineer2/`, `fulltext/`, `integration/`, `mcpserver/`, `opencode/`, `postgres/`, `storage/`, `testdb/`, `workspace/`.

**P4 — Cosmetic.** `AUTOLAB_ADMIN_DATABASE_URL` is in `.env.example:6` but read only by `scripts/migrate.sh`, not by `internal/config/`. `web/src/router.tsx:150` registers a singular `/manifest` route in addition to `/manifests`, undocumented anywhere.

**Confirmed in sync:** all six admin routes CLAUDE.md documents exist with the described gating; all analysis providers (openai, anthropic, gemini, deepseek, kimi, mock) and compute providers (modal, local_python, mock) have implementations wired in `internal/app/app.go`; every env var in `.env.example` (except the migrate-script-only one) is read by `internal/config/config.go`.

**DOCS: MINOR DRIFT**

---

## 5. Feature proposal — operator mid-session nudge for Engineer v2

The Engineer v2 runbook explicitly calls this gap out (`docs/operators/engineer-v2-runbook.md:123-129`):

> "Mid-session human feedback injection is not supported yet. The current operator path is: 1. Cancel or let the session terminate. 2. Revise the proposal or mark a follow-up. 3. Re-dispatch into a fresh Engineer session."

### Motivation
When an operator on `/engineer-sessions/<id>` watches an Engineer heading down a wrong path, they must kill it — discarding the per-experiment git history, `.venv`, cached datasets, prior iterations, and Critic feedback — then pay to re-warm all of that from scratch. The session detail page even labels itself "Read-only drilldown" (`web/src/routes/engineer-sessions/$sessionId.tsx:132`).

The mechanism already exists inside the process. `Session.Resume(ctx, ResumeInput{Feedback, Mode, Model})` at `internal/engineer2/session.go:372` is exactly the injection primitive the Critic already uses on a `revise` verdict (`internal/engineer2/supervisor.go:376-390`). The dispatcher holds each live session in memory via `Dispatcher.inFlight map[string]*dispatchedSession` (`internal/engineer2/dispatcher.go:68-77`). No HTTP surface bridges the two.

### Sketch
- **In:** new `POST /api/v1/admin/engineer-sessions/{sessionId}/nudge` (admin-token gated), body `{text, mode?}`. Handler resolves the live session via a `Dispatcher.LookupInFlight(sessionID)` helper, calls a new `Session.QueueOperatorNudge(feedback, mode)` that stores the pending payload under the existing session mutex.
- **In:** supervisor consumes queued operator nudges at the next iteration boundary — either merged into the Critic's next `revise` feedback, or as a superseding `Resume` if the current iteration has already returned `ready_for_review`. Rejected cleanly if the session is `blocked/completed/killed/awaiting_full_run` with a typed error code.
- **In:** each nudge writes an `engineer_nudge_submitted` audit event (attributed to the operator via `api.OperatorNameFromContext`) and a companion `engineer_iteration` row of `mode="operator_nudge"` so it appears in the existing timeline and Critic panel unmodified.
- **In:** small textarea + Nudge button on `/engineer-sessions/$sessionId` alongside the existing header, with `formatApiError` for the reject codes.
- **Out (deferred):** streaming/live chat with the Engineer, cross-session broadcast nudges, retroactive editing of prior iteration prompts.

### Effort
**M.** ~2 days of focused work: one small migration-free Go change centered on `session.go`/`supervisor.go`/`dispatcher.go`, one admin handler, one contract test, one operator UI panel with a route-level contract test.

Biggest risk: races between (a) the supervisor's own Critic-driven `Resume`, (b) an incoming operator nudge, and (c) session termination. Mitigation: funnel operator nudges through the same `session.mu`-guarded state that already gates `pendingPrompt/pendingMode/pendingModel` at `internal/engineer2/session.go:130-132`, and only accept nudges when `state.IsSteady()` and `!awaitingFullRun`. Loose contract here means submitting two `Resume` calls back-to-back and doubling authoring cost.

### Success signal
- Operators stop filing "had to cancel and restart Engineer" tickets; the runbook's "Human Feedback" section flips from "not supported" to a documented one-click flow.
- `engineer_nudge_submitted` audit events appear alongside `engineer_iteration_resumed` in `/audit`, and the follow-up iteration lands under the same session id with git history intact (verified from `git log --oneline` in the workspace and the iteration timeline).
- `critic_revise_rate_24h` at `GET /api/v1/admin/metrics` does not degrade — a plausible-looking Engineer that would previously have been killed by the operator now stays alive and hits Critic normally.

### Files an implementer would touch
`internal/engineer2/session.go`, `internal/engineer2/supervisor.go`, `internal/engineer2/dispatcher.go`, `internal/api/handlers_engineer.go`, `internal/httpserver/router.go`, `web/src/routes/engineer-sessions/$sessionId.tsx`, `docs/operators/engineer-v2-runbook.md`.

---

## Recommended action queue

1. **P1** `cd web && npm audit fix` and re-run `make web-lint web-test web-build`. Land the resulting lockfile update.
2. **P1** Reconcile `README.md:27` with `CLAUDE.md:79` — either flip the admin middleware to genuine fail-closed (preferred) or correct the README to match the current legacy behavior.
3. **P1** Update `CLAUDE.md:68` migration range to `000001–000038` and add a one-liner for the 000030-000038 additions in the Database section.
4. **P2** Consider the Engineer v2 operator-nudge proposal above (§5) for the next planning cycle.
5. **P2** Backend hygiene sweep: bound the `context.Background()` teardown paths in `internal/engineer2/`; add `NotImplemented` guard or feature-flag around DeepSeek/Kimi/Gemini `ReviewCritique`.
6. **P3** Frontend hygiene sweep: wire `fetchApiParsed` into the ~17 route files still on raw `fetchApi<T>`; add `useLiveSubscription` to the engineer-sessions pages; wrap the `useMemo` deps in the 22 warning sites.
