# AutoLab Daily Audit Report — 2026-06-23

**Branch audited:** `claude/happy-franklin-mxxjcv` (HEAD `a1afd1e`)
**Tree state:** clean, last commit 2026-06-08 (`Merge pull request #14 ... engineer-v2-slice4c-signal-lifecycle`)
**Auditors:** five parallel subagents — backend (Go), frontend (web/), infra/DB, tests, security.

---

## 1. Executive Summary

Mechanically the codebase is clean — `go vet ./...` and `gofmt -l .` are quiet, no `panic`/`log.Fatal` in production paths, no TODO/FIXME in any test file, structured logging and context propagation are largely disciplined. The headline risks are not bugs in the code that exists; they are **deployment defaults that fail open** and an **in-flight engineer v1→v2 migration that left dead/unreachable branches in production wiring**.

Top-priority items, in order, are:

1. **`OPERATOR_ADMIN_TOKEN`-unset opens every admin write path, including token issuance** — confirmed independently by the security, infra, backend, and API-handler subagents.
2. **MCP signal endpoints accept any session UUID without secret verification.**
3. **SSRF in `POST /api/v1/admin/research-items/{id}/hydrate-full-text`.**
4. **Engineer v1 dispatcher is permanently unreachable in production** when sessions are enabled, while still maintained and tested.
5. **Two concrete frontend bugs** on core operator flows: the proposal Approve/Reject/Request-Revision buttons have no handlers, and `buildGlobalHeadline` on the manifest detail page inverts its condition.

The rest of this report is the consolidated findings, organized by area.

---

## 2. Critical Issues (Cross-Cutting)

### 2.1 Admin auth fails open when env token is empty
`internal/httpserver/router.go:194-197` only installs the `requireAdminToken` middleware when `adminToken != ""`. `.env.example:20` ships the var empty by default. Every `/api/v1/admin/*` write — including `POST /admin/tokens` (mint new operator tokens), `POST /admin/engineer/dispatch`, `POST /admin/proposals/{id}/approve`, allocation overrides, plus `POST /experiments/{id}/{cancel,pause,rerun}` — is reachable unauthenticated in this state. README.md:27 advertises this as "fail closed with 503"; the 503 branch in `router.go:38-43` is unreachable because the middleware is never installed.

**Compounding factor:** An unauthenticated attacker can hit `POST /admin/tokens` to mint a per-operator token, then retain persistent access via the DB token path (`internal/api/auth_validator.go:27-31`) even after the env var is later hardened.

**Fix:** Refuse to start when both env-token is empty AND no DB tokens exist, or gate the legacy open behavior on an explicit `APP_ENV=development` flag. Log a loud warning at boot otherwise.

### 2.2 MCP engineer-signal tools accept any session UUID
`internal/mcpserver/session_helpers.go:14-35` parses `Authorization: Bearer session:<sessionID>:<opaque>` and uses only `<sessionID>`; the `<opaque>` half is never compared against anything. The MCP handler is mounted outside the admin group at `/api/v1/mcp/engineer` (`router.go:109-111`). Any client that learns a session UUID (visible via the un-gated `/api/v1/engineer-sessions`) can call `autolab_declare_ready_for_review`, `autolab_declare_blocked`, or `autolab_request_architect_revision` for that session (`internal/mcpserver/tools_signals.go:29-64`), driving the engineer state machine.

**Fix:** persist a per-session secret on creation; constant-time-compare on each MCP call.

### 2.3 SSRF in PDF hydration
`POST /api/v1/admin/research-items/{id}/hydrate-full-text` → `internal/fulltext/service.go:180-205` does `httpClient.Do(req)` against a `pdfURL` extracted from `research_items.metadata.pdf_url`. No scheme/host allowlist, no IP filter, up to 10 default redirects. PDF URL flows from upstream metadata (arxiv/openalex/web ingest, GitHub/HF). Combined with §2.1, this becomes unauthenticated SSRF — point it at `http://169.254.169.254/...` or internal services. Response is capped at `PDF_MAX_BYTES` but the request still completes.

**Fix:** allowlist hosts (arxiv, openalex, github.com, huggingface.co); reject private/loopback IPs after DNS resolution; cap redirects ≤2 with re-validation.

### 2.4 Engineer v1 dispatcher unreachable in production
`internal/automation/discovery.go:241-255` picks `engineer2Dispatch` if non-nil, otherwise `engineerDispatch`. `app.go:579` always wires v1; `app.go:566-568` wires v2 when `EngineerSessionsEnabled`. With both configured (the production default), the v1 branch is unreachable — `engineer_dispatched` is permanently 0 in logs (line 295), and v1 candidate selection plus `Dispatch` side-effects (fallback launches, blocked counters) never run. Either v1 has behavior v2 doesn't (silently disabled) or it is dead code that should be deleted.

### 2.5 `local_python` provider drops context, leaks cancel, fails sentinel contract
`internal/providers/local_python.go:102-115`:
- The inbound `ctx` is discarded — `runCtx := context.Background()`.
- `defer func() { if err != nil { cancel() } }()` means the timeout `cancel` **never fires on the success path** — the inner `waitForCompletion` goroutine outlives the closure.

Also `internal/providers/local_python.go:160` returns a bare `fmt.Errorf("local python run %q not found", …)` instead of wrapping `providers.ErrProviderRunNotFound`, so the engineer sync loop (`internal/engineer/service.go:317`) will 500 instead of marking the run failed/retryable.

`internal/providers/mock.go:40-44` fabricates synthetic success for any non-empty ID — the not-found sentinel can never fire there either.

### 2.6 Frontend: broken core operator flows
- **Proposal Approve/Reject/Request-Revision buttons have no handlers** — `web/src/routes/proposals/index.tsx:365-374`. They render but do nothing.
- **`buildGlobalHeadline` logic inverted** — `web/src/routes/manifests/$manifestId.tsx:405-408` returns the stable headline only when `manifest.summary` is truthy and the trimmed summary when it's falsy. The hero on `/manifests/$manifestId` shows the wrong text whenever a summary exists.

---

## 3. Backend (Go) — Other Findings

### Code quality
- `internal/api/handlers.go:74-100` — `NewHandler` is a **27-positional-argument** constructor. Reorders are silent bugs; adding a service requires touching every test plus the wiring. Move to options struct or domain-split handlers.
- `internal/api/handlers.go:101-108` — taste interfaces via `any(...).(taste.Comparator)` discard the boolean, silently nilling out runners on misconfiguration.
- `internal/research/operator_control.go:915-944` — the control-plane overview is a **28-subselect single `QueryRow`**. Cached for 15s, but the cold-cache path serializes 28 sequential `count(*)`. Worth `EXPLAIN`-ing on seeded data and verifying every `WHERE status=...` has supporting indexes.
- `internal/jobs/manager.go:62-78` — variadic `stores ...*research.Store` hides a required dep; every caller passes exactly one.
- `internal/jobs/manager.go:397-435` — `classifyWorkflowFailure` substring-matches lowercased `err.Error()`. Brittle across LLM/provider error text changes.
- `internal/api/live.go:23,27` — raw `http.Error` instead of the `{code,message,error}` envelope.
- `internal/api/operator_control.go:159, :222-228, handlers_experiments.go:263/308, handlers_council.go:139, handlers_strategic.go:189` — all bucket errors via `strings.Contains(err.Error(), …)`. Single error-text change flips status codes.
- `internal/api/operator_control.go:198-239 GetArtifactContent` — `h.artifactStore.ReadURI` returns the full byte slice into memory; no streaming, no size cap. Large artifacts OOM.

### Concurrency / context propagation
- `internal/providers/modal.go:459, :495` — `process.Wait` and `readRemoteFile` use `context.Background()` inside goroutines; unkillable.
- `internal/engineer2/dispatcher.go:342` — literal `_ = ctx`; caller's context dropped before launching supervisor goroutine.
- ~20 `context.Background()` sites in `internal/engineer2/{session,supervisor,post_run_supervisor,dispatcher}.go`. Many pair with `_ = store.CompleteWorkflowRun(...)` so write errors are also dropped.
- `internal/api/live.go:59-81` — WS reader goroutine's drain-then-send dance is fragile; better expressed as buffered=1 channel + non-blocking send.

### Missing input limits
- **Zero `http.MaxBytesReader`** in the entire codebase. Every admin POST handler reads bodies unbounded (`handlers_admin.go:46`, `handlers_admin_tokens.go:39`, `handlers.go:179`, plus strategic/manifests/discovery/council/proposals/research/memory/taste/experiments decoders).
- `POST /api/v1/client-errors` (`handlers_admin.go:33-52`) is unauthenticated and uncapped — log-amplification + memory DoS surface.
- Provider HTTP responses (`openai_analysis.go:492`, `anthropic_analysis.go:429`, `gemini_analysis.go:408`, `modal.go:529`) `io.ReadAll` without limits. The discovery clients (`releasefeeds/client.go:264`, `paperswithcode/client.go:69`) are the only ones using `io.LimitReader` correctly.

### Architectural
- **Parallel `engineer` (~4.5k LOC) vs `engineer2` (~5.5k LOC) systems.** The v2 dispatcher subsumes v1 dispatch but v1 still owns the actual sandbox launch via `engineerLaunchFullHandler` (`app.go:782-815`). The `DiscoveryLoop` only ever calls v2 in production. Either excise v1 dispatch (`engineer.Service.Dispatch`) and keep `LaunchReviewedWorkspace` as the launch seam, or document that v1 is the dispatcher when sessions are disabled and route through a single seam.
- **Engineer runtime bootstrap is fragile** — `app.go:732-825 buildEngineerRuntime` starts an opencode subprocess at startup and returns error if it fails, coupling Go server startup to a separate binary. Worth a degraded-mode flag.

### Provider compliance
- All 6 analysis providers implement the interface; DeepSeek/Kimi reuse OpenAI via struct embedding. Three return clean `"… ReviewCritique not yet implemented"` errors instead of panicking. No production panics.
- Modal correctly returns `providers.ErrProviderRunNotFound` (`modal.go:322`); engineer sync correctly catches it (`engineer/service.go:317`).

---

## 4. Frontend (web/) — Other Findings

### Quality / correctness
- `web/src/routes/entities/index.tsx:59` — `useSearch` cast `as EntityTab` with no validation; `?tab=garbage` silently renders threads tab.
- `web/src/routes/jobs/index.tsx:66-75` — `LiveDuration` per running job mounts a per-row 1 Hz timer. Linear cost in queue depth; no shared clock.
- `web/src/routes/{jobs,experiments,llm,audit}/index.tsx` — `setFilter` closures capture `filters` from prior render; rapid clicks can drop one filter when another is being set.
- `web/src/routes/council/index.tsx:169-171` — `Number.parseInt('12abc', 10)` returns `12` and passes `Number.isFinite` validation; trailing garbage silently accepted.
- `web/src/routes/experiments/$experimentId.tsx:358` — global `/admin/engineer/sync` button is grouped with experiment-scoped actions and labeled "Sync"; UX implies per-experiment but is portfolio-wide.
- `web/src/routes/artifacts/$artifactId.tsx:46-50` — direct `fetch()` bypasses the typed client and admin-token header. Diverges from envelope contract.
- `web/tsconfig.app.json` — TypeScript **`strict` is not enabled**. This is the root cause of much of the hand-walked-payload `as Record<string, unknown>` pattern below.

### Schema coverage / drift
- `fetchApiParsed` is used only on **detail routes** (~⅓ of fetch sites). Every list page (`dashboard`, `experiments`, `research`, `entities`, `discovery`, `council`, `manifests`, `artifacts`, `llm`, `audit`, `memory`) uses untyped `fetchApi`. A backend contract drift on any list endpoint surfaces as silent empty arrays, not a `contract_violation`.
- `asRecord`/`readString`/`readNumber`/`readStringArray` are **copy-pasted** verbatim across `manifests/$manifestId.tsx:10-37`, `threads/index.tsx:17-25`, `proposals/index.tsx:24-37`, `taste/index.tsx:14-22`. Pull into `lib/json.ts` or extend the zod schemas.
- `DirectionWatch`, `ScoutFinding`, `DiscoveryEntry`, `DiscoveryTask`, `ReportItem`, `ThreadBadgeResponse` are declared inline in route files with no runtime validation.

### Component drift
- `compactTitle` / `compactSlug` / `formatStatusLabel` / `formatCents` / `formatCompactExperimentName` reimplemented in nearly every route, sometimes with subtle differences. Belong in `lib/format.ts`.
- `SectionLabel` re-declared identically in dashboard, council, jobs, manifests, discovery, jobs-detail, manifest-detail. No shared component.
- `MetaPair` re-declared in `experiments/$experimentId.tsx`, `jobs/$jobId.tsx`, `proposals/index.tsx`.
- `InlinePillGroup` reimplemented in discovery/llm/audit while `FilterPillGroup` already exists in `components/ui/filter-bar.tsx`.
- `StatusPill` reimplemented in two engineer-sessions routes; no shared pill.

### Live updates
- `useLiveSubscription` discipline is good — registers/unregisters via context's `useEffect` cleanup, `LiveUpdatesProvider` tears down sockets/timers properly.
- Dashboard subscribes to 9 topics with no throttle; if many tabs are open the broker is the bottleneck.
- `web/src/lib/use-engineer-session.ts:36` — hard `refetchInterval: 5_000` polls forever even when the tab is hidden and live updates are healthy.

---

## 5. Infrastructure / DB / CI — Findings

### Migrations
- **No `CREATE INDEX CONCURRENTLY` anywhere.** Migration 000029 adds four `NOT NULL DEFAULT ...` columns to `workflow_runs` and `experiment_runs` in a single ALTER plus partial indexes; `ACCESS EXCLUSIVE` lock will land on whatever rows exist.
- Migration 000027 drops the uniqueness guarantee from 000011. Down reinstates the unique index, but if duplicates were inserted while 000027 was applied, the down migration fails. Not documented.
- **Silent data-loss on rollback:** 000031, 000032, 000034 drop columns without warning comments. `000038_git_artifact_kinds.down.sql:3-4` silently `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')` — unrecoverable.
- **Missing FK indexes:** `experiment_runs.parent_run_id` (000012:23), `workflow_run_id` (000032:4, 000033:4), `llm_run_id` (000033:14). Cascade deletes on parents will full-scan.

### CI
- **No security scanning** — no `gosec`, `govulncheck`, CodeQL, `npm audit`, container scan, or Dependabot. No `dependabot.yml`.
- `.github/workflows/test.yml:36-44 backend` runs `go mod tidy` and fails on diff — fragile across Go toolchain versions.
- `make ci` does **not** include `make web-e2e` or `go build` — drift from `test.yml`.
- Workflow version drift — `test.yml` uses `actions/checkout@v4`/`setup-go@v5`/`setup-node@v4`; `e2e.yml` uses `@v5`/`@v6`/`@v5`.
- No `golangci-lint`.

### Defaults / docs
- `docker-compose.yml:6-8` and `.env.example:4` ship `lab/lab` Postgres credentials bound to `0.0.0.0:5432`. Dev-OK, but the compose file is a likely template for prod and the README does not warn.
- `scripts/setup-dev.sh:79` generates tokens with 48 bits of entropy via `openssl rand -hex 12`. Acceptable for dev; do not reuse in prod.
- `CLAUDE.md:108` says migrations are "currently 000001–000029"; actual head is **000038**.
- `CLAUDE.md:62` claims `scripts/seed.sql` repopulates **13** operator-visible tables; actual is **23**.
- `README.md:27` asserts admin routes "fail closed with 503". **False** — see §2.1. CLAUDE.md:79 correctly notes routes "stay open" — internal contradiction.
- `AGENTS.md` is a stale `sed s/Claude/Codex/` of CLAUDE.md and references a non-existent `.Codex/launch.json` directory.
- CLAUDE.md does not mention `engineer2`, `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `operator_tokens`, or any of migrations 000030–000038.

---

## 6. Test Coverage — Findings

### Highest-risk gaps (rank-ordered)
1. **`internal/api` package — only 1 of 21 source files has handler tests.** `handlers_test.go` (744 LOC, 24 funcs) covers a subset. No tests for `operator_control.go` (572 LOC), `handlers_taste.go` (717 LOC), `handlers_admin.go` (205 LOC), `handlers_admin_tokens.go`, `handlers_council.go`, `handlers_discovery.go`, `handlers_jobs.go`, `handlers_manifests.go`, `handlers_memory.go`, `handlers_proposals.go`, `handlers_research.go`, `handlers_scout.go`, `handlers_strategic.go`, `handlers_threads.go`.
2. **`internal/research` (18,506 LOC) vs ~10 thin test files.** `store_experiments.go` (748 LOC), `store_proposals.go` (594), `store_scouts.go` (574), `strategic_council.go` (1153), `taste_build4.go` (1207), `taste_calibration.go` (1162), `thread_programs.go` (1142), `workflow_runs.go` (588), `manifest_context.go` (1314) have no direct test files. `operator_control.go` (1144 LOC) has one 18-line scout-specific test.
3. `internal/scout/` — only 72 LOC, 3 funcs for the entire Scout triage stage.
4. `internal/chronicler/` — 130 LOC, 2 funcs.
5. `internal/reviewer/` — 119 LOC vs `council/service_test.go` (438 LOC); legacy reviewer surface looks neglected.
6. `internal/automation/discovery.go` — 370 LOC; thin coverage of failure/retry semantics.
7. `internal/postgres/postgres.go` — zero tests.

### Quality concerns
- **Integration tests gated on `AUTOLAB_RUN_DB_INTEGRATION=1`** at `internal/integration/build3_thread_program_test.go:31`, `build5_operator_control_plane_test.go:58`, `engineer2_chronicler_handoff_test.go:22`, `taste_version_activation_test.go:15`, `engineer2/e2e_test.go:45,48`. CI without the flag silently exercises only mocked paths.
- **Skip-on-missing-binary** silently no-ops in many envs: `engineer/service_test.go:458`, `engineer2/dispatcher_test.go:44`, `engineer2/session_test.go:528`, `engineer2/e2e_test.go:740,749,752`, `workspace/scaffolder_test.go:155`, `opencode/supervisor_test.go:18`.
- **Wall-clock sleeps**: `internal/api/live_test.go:56,95` (25ms), `handlers_test.go:498,610` (10ms), `research/engineer_mcp_test.go:297`, `research/store_reports_test.go:163,182` (1ms for ordering), `engineer2/supervisor_test.go:940`, `providers/openai_analysis_test.go:323`, `providers/local_python_test.go:63,77,106`, `cache/ttl_test.go:44,80`.
- **No TODO/FIXME in any test file** (good).

### Frontend / E2E
- `web/src/routes/admin-tokens/` has **zero tests** despite handling token issuance/revocation (222 LOC).
- Route tests follow an identical 3-case template (empty / 5xx / happy). No tests for filtering, sorting, mutations, approval flows, or WS-driven cache invalidation.
- Only 1 component-level test (`engineer-session-panel.test.tsx`); `error-boundary.tsx` and the rest of `components/{layout,panels,ui}` untested.
- Only 2 of 20 schemas in `web/src/lib/schemas/` have tests (`engineer`, `metrics`).
- `web/e2e/golden-path.spec.ts` covers **7 page-load assertions only** — no interactions, mutations, approvals, or detail pages.
- `scripts/live_planning_smoke.py` (670 LOC) tolerates "missing features by marking steps as SKIP rather than failing hard" — silent passes likely.

---

## 7. Security Posture — Other Findings

- **Frontend bundles `VITE_OPERATOR_TOKEN` as a static header**: any XSS or third-party script exfiltrates the live admin token. Single shared secret means revocation impacts all operators.
- **CORS allow-credentials with `localhost`/`127.0.0.1`/`::1` allowlist** (`router.go:83-97`): any malicious dev tool listening locally can pivot. Tighten to the actual Vite dev origin.
- `internal/engineer/reviewed_launch.go:434-442` and `:445-453` pass `readySHA` positionally to `git log`/`git format-patch`. Validate as 40-hex before exec to defend against future regressions.
- `internal/workspace/hydrate.go:86` `git clone --depth=1 <repoURL>` — `normalizeGitHubRepoURL` rejects non-`https://github.com/owner/repo` URLs; add explicit `--` separator and `-c protocol.allow=never` for defense-in-depth.
- `internal/api/live.go` `wsUpgrader` `CheckOrigin` whitelists localhost only — production behind a proxy is silently rejected.
- `internal/api/handlers_admin.go:70-93 redactSecrets` is good defense-in-depth on client telemetry. Coverage acknowledged as non-exhaustive.

### Hygiene OK
- All sampled SQL uses `$N` placeholders; dynamic `fmt.Sprintf` patterns in `store_discovery.go:126-141` only template placeholder indices, not user data.
- Operator-token storage uses sha256 + `subtle.ConstantTimeCompare`; raw token never logged.
- `internal/api/auth_validator.go:36` uses constant-time compare for env-token fallback.
- Go deps (chi 5.2.5, pgx 5.8, gorilla/websocket 1.5.3) are current. React 19 / TanStack 5 current. `typescript: ~6.0.2` in `web/package.json` is anomalous and worth verifying.

---

## 8. Suggested Major Feature: Real Operator Authentication

The three highest-severity findings in this audit (§2.1 admin fail-open, §2.2 MCP signal-tools accept any UUID, plus the frontend's bundled `VITE_OPERATOR_TOKEN` from §7) all share the same root cause: the system has no real notion of an operator identity beyond an opaque shared secret. The current `operator_tokens` table is the right primitive but is grafted onto a static-token shape.

**Proposed feature: SSO/OIDC-backed session auth.**

Shape of the work:
- Add an OIDC client (Google / GitHub / Okta — pick one for the org) to issue short-lived session JWTs minted server-side.
- Replace `X-Operator-Token` middleware with `Authorization: Bearer <sessionJWT>` verification; keep the `operator_tokens` table for machine/CI clients only.
- Frontend drops `VITE_OPERATOR_TOKEN` entirely; session token lives in an `HttpOnly` cookie or in-memory after OAuth callback.
- MCP engineer signal endpoints sign sessions with a per-session secret stored alongside the session row, with the secret returned exactly once at session creation and used as the second half of the existing `Bearer session:<id>:<opaque>` shape (which is already wire-compatible).
- Fail-closed by default at the router level — no env-var trapdoor.

**Why now:** the audit shows the security model is already a load-bearing assumption (per-operator tokens exist, are hashed, are revocable). One more migration plus an OIDC handshake closes three critical findings simultaneously, lets us drop the `VITE_OPERATOR_TOKEN` bundle field, and gives `audit_events` real human identity instead of `"env"` for half the writes.

**Estimated scope:** ~1 week. Migrations for `operator_sessions` and per-session signing key; `internal/auth/oidc.go`; router middleware swap; frontend OAuth callback page + token-refresh hook; MCP session secret check; deprecate-but-keep `VITE_OPERATOR_TOKEN` for one release.

This is the single highest-leverage change to ship next — it retires the headline risks, gives us proper audit identity for free, and unblocks any future per-operator RBAC.

---

## 9. Cleanup Pass (Lower Effort, High Value)

Things that would tighten the codebase without major design work:

1. Wrap every `decodeJSONBody` and provider HTTP response with `http.MaxBytesReader` / `io.LimitReader`.
2. Excise the unreachable v1 engineer dispatcher path (§2.4); collapse `discovery.go` to a single `Dispatcher` field.
3. Fix `local_python` context propagation and the `cancel`-on-success bug (§2.5).
4. Fix the two concrete frontend bugs (§2.6).
5. Update `CLAUDE.md`, `AGENTS.md`, `README.md` to current migration head, current seed count, and the actual admin-token behavior (§5).
6. Add `gosec` + `govulncheck` + Dependabot to CI; pin Node to a non-bleeding-edge LTS.
7. Pull `asRecord`/`readString`/`SectionLabel`/`MetaPair`/`compactTitle` into shared modules; enable `"strict": true` in `web/tsconfig.app.json`.
8. Add handler-level tests for the write endpoints in `internal/api` — at minimum the approval/cancel/rerun/dispatch paths the operator actually uses.

---

*Generated by parallel audit subagents (backend, frontend, infra, tests, security). All file:line references verified against the working tree at HEAD `a1afd1e`.*
