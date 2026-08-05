# AutoLab Daily Audit — 2026-08-05

- **Branch reviewed:** `claude/happy-franklin-bhera5` (even with `origin/main` at `a1afd1e`)
- **Repo state:** working tree clean; no unmerged commits vs `main`
- **Last real code activity:** 2026-06-08 (CI stability commits on top of engineer2 slice4c)
- **Audit method:** four parallel Explore subagents — backend Go, frontend, security, infra/DB/CI — reading excerpts and grepping, not full files
- **Prior report of this shape on record:** none; this is the first in the `docs/audits/` series

## Severity legend

- **P0** — active security exposure or data-integrity risk; fix before next deploy
- **P1** — will bite operators in a real workflow; fix this sprint
- **P2** — should fix soon; not blocking
- **P3** — polish, hygiene, drift

---

## P0 — active exposures

### P0.1 · Admin plane fails **open** when `OPERATOR_ADMIN_TOKEN` is unset — and the README says it does the opposite

`internal/httpserver/router.go:194-197` installs `requireAdminToken` only when the env token is non-empty:

```go
r.Group(func(r chi.Router) {
    if adminToken != "" {
        r.Use(requireAdminToken(handler, adminToken))
    }
    r.Post("/experiments/{id}/cancel", handler.CancelExperiment)
    ...
})
```

If `OPERATOR_ADMIN_TOKEN` is empty, the middleware is **not installed at all** — 26 admin write endpoints (including `RunEngineerDispatch`, `ApproveProposal`, `UpdateAllocationPolicy`, `IssueAdminToken`) are reachable by any network peer. The intended fail-closed path in `router.go:38-42` (`503 admin_token_not_configured`) can never fire because it lives *inside* the middleware that never gets installed.

`README.md:27` documents this the wrong way around:

> If the backend starts without a token set, admin routes fail closed with `503 admin_token_not_configured`.

`CLAUDE.md:79`, `AGENTS.md:85`, and `.env.example:18` all correctly describe the legacy fail-open behavior. An operator following the README will deploy without the token, believe they are protected, and be wrong.

`cfg.AppEnv` is read at `internal/config/config.go:556` but never inspected anywhere (grep confirms zero references), so there is no environment-based safety net.

**Fix**: install the middleware unconditionally when either an env token or an `operator_tokens` row exists; add a startup guard `if cfg.AppEnv == "production" && cfg.OperatorAdminToken == "" && !hasOperatorTokens { return errors.New("...") }`; correct the README.

### P0.2 · MCP session bearer token is **not verified** — anyone with a session UUID can drive it

Two subagents flagged the same defect independently. The MCP endpoint at `/api/v1/mcp/engineer` (`internal/httpserver/router.go:109-111`) accepts `Authorization: Bearer session:<sessionID>:<opaque>`. The `<opaque>` random component is generated at `internal/engineer2/dispatcher.go:610-616` and passed to the OpenCode launch prompt, but:

- `internal/mcpserver/session.go:44-47` splits the token and retains **only** `parts[1]` (the session UUID).
- `internal/mcpserver/session_helpers.go:14-35` and `internal/mcpserver/tools_signals.go:99-137` look the session up by UUID alone.
- No stored per-session secret exists in the DB. Nothing is compared.

Consequence: any caller who learns a session UUID — via UI screenshot, log leakage, or (with P0.1 also present) the unauthenticated `/api/v1/engineer-sessions` list — can call `autolab_declare_ready_for_review`, `autolab_declare_blocked`, and `autolab_request_architect_revision`, driving iteration lifecycle transitions on someone else's engineer session.

**Fix**: persist a sha256 hash of the opaque suffix on `engineer_sessions` at dispatch, and constant-time compare on every MCP tool call. Same pattern the per-operator token system already uses in `internal/research/operator_tokens.go:52-55, 143-166`.

### P0.3 · `SignalBus.Publish` can panic — send on closed channel — during graceful `Kill`

`internal/mcpserver/signal_bus.go:88-113` reads the subscriber channel under `RLock`, releases the lock, then sends. `Release` (lines 67-86) deletes the entry under the write lock and then `close(ch)` **outside** the lock. Interleaving:

1. `Publish` reads `ch` under RLock, releases
2. `Release` runs, deletes entry, closes `ch`
3. `Publish` sends on `ch` → **panic**

The `Kill` / `killSession` flow in `internal/engineer2/session.go:419-421` explicitly calls `signals.Release`, so this races with MCP handlers still processing a signal from the doomed engineer. No test would catch it — `signal_bus_test.go` covers only single-goroutine paths.

**Fix**: hold the write lock across the close, or replace `chan` with a `sync.Once`-guarded state machine that treats send-after-release as a no-op.

---

## P1 — real operator-facing defects

### P1.1 · `runSupervisedSession` discards the caller's context (`_ = ctx`)

`internal/engineer2/dispatcher.go:326-343` creates `runCtx` from `context.Background()` and explicitly ignores the parameter:

```go
runCtx, cancel := context.WithCancel(context.Background())
_ = ctx
```

Cancelling the automation loop's context — or the HTTP request that triggered dispatch — does **not** cancel the supervised session. It runs until natural completion or `Dispatcher.Stop()` at process shutdown. The parent has no ability to cancel work it started.

### P1.2 · `Dispatcher.Stop()` can hang forever on a placeholder reservation

`internal/engineer2/dispatcher.go:310-318` writes a placeholder `dispatchedSession{cancel: func() {}, done: make(chan struct{})}`. Only the real replacement written later by `runSupervisedSession` closes `done`. If `Stop()` runs during the window between `reserveExperiment` (line 194) and `runSupervisedSession` (line 305) — spanning `prepareSession`, git init, workspace materialization, opencode session creation, and DB writes — it calls the no-op cancel and then blocks on `<-item.done`. The ctx-cancel escape only unblocks the caller with `ctx.Err()`; the goroutine keeps holding resources.

### P1.3 · `requireAdminToken` middleware nil-derefs when handler is nil but env token is set

`internal/httpserver/router.go:35-56` guards only `envToken == "" && handler == nil`, then unconditionally invokes `handler.ValidateOperatorToken(...)` at line 45. `ValidateOperatorToken` dereferences `h.research` (`internal/api/auth_validator.go:27`), so a nil handler with a non-empty env token panics per request. The doc comment claims this exact scenario is safe. Guard should be `envToken == "" || handler == nil`.

### P1.4 · `buildGlobalHeadline` returns the wrong branch — global manifest banner renders empty when a summary exists

`web/src/routes/manifests/index.tsx:405-408`:

```ts
return manifest.summary ? stableHeadline : trimManifestSummary(manifest.summary);
```

Inverted ternary. When `manifest.summary` is truthy it returns the stable headline; when empty it calls `trimManifestSummary('')` and returns `''`. Effect: the "Current Global Manifest" hero either ignores real summary text or renders as an empty `<h2>`. Almost certainly meant `manifest.summary ? trimManifestSummary(manifest.summary) : stableHeadline`.

### P1.5 · Experiments Status filter silently drops `pending` / `paused`

`web/src/lib/schemas/search.ts:100-102` uses `JobStatusValues` (`queued|running|succeeded|failed|cancelled`). `web/src/routes/experiments/experiments-constants.ts:1-9` renders filter chips including `pending` and `paused` and **not** `queued`. Selecting Pending or Paused writes `?status=pending`; `optionalEnum` treats it as unknown and returns `undefined`, so the filter is silently discarded and the list keeps showing everything. Either the schema needs its own enum or `STATUS_OPTIONS` needs to align.

### P1.6 · Local dev seed does not populate any engineer2 tables

`scripts/seed.sql` populates 22 tables but does not touch `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `experiment_runs.git_sha/iteration`, `experiments.workspace_path/workspace_git_root`, or `proposals.success_criteria_json`. Since engineer2 is default-on (commit `a29e868`, 2026-04-28), the entire authoring surface — `/engineer-sessions`, `/engineer-sessions/<id>`, and the engineer panel on `/experiments/<id>` — renders empty against a freshly seeded dev DB. New operators can't demo the default path.

### P1.7 · Playwright e2e is **explicitly disabled** for engineer2

`.github/workflows/e2e.yml:36` sets `ENGINEER_SESSIONS_ENABLED: "false"`. Combined with the fact that `web/e2e/golden-path.spec.ts` covers 7 legacy routes and none of the engineer2 ones, the default-on subsystem has zero regression coverage in CI. The commit that added this (`19dc469`) was framed as a stability shim — it has become permanent.

### P1.8 · MCP subprocess inherits every provider API key in the parent process

`internal/opencode/supervisor.go:88-91`:

```go
cmd.Env = append(os.Environ(), "OPENCODE_SERVER_USERNAME=...", ...)
```

`os.Environ()` carries `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, `DEEPSEEK_API_KEY`, `MOONSHOT_API_KEY`, `HUGGINGFACE_TOKEN`, `GITHUB_TOKEN`, `MODAL_TOKEN_SECRET`, `OPERATOR_ADMIN_TOKEN`, and `DATABASE_URL` (with password) into a subprocess whose whole purpose is to run LLM-directed tool calls. Any OpenCode tool that exposes environment or shell exfiltrates every key. Fix by whitelisting the specific vars the subprocess actually needs.

### P1.9 · `OPENCODE_SERVER_PASSWORD` defaults to empty

`.env.example:162` ships `OPENCODE_SERVER_PASSWORD=`. `internal/opencode/supervisor.go:87-91` starts the OpenCode HTTP server with basic auth using that empty password; `internal/opencode/client.go:80-82` still calls `SetBasicAuth` even when empty. On any multi-tenant host or shared loopback, any local user can reach `127.0.0.1:4096` with `autolab:` and drive the LLM agent. Fix: refuse to start if the password is empty in non-dev environments.

### P1.10 · Unauthenticated `GET /api/v1/llm-runs/{id}` returns full prompt/response payloads

`internal/httpserver/router.go:158` routes the endpoint inside the open group. `internal/research/operator_control.go:548-580` selects `request_payload`, `response_payload`, `structured_output` and returns them verbatim through `internal/api/operator_control.go:83`. LLM payloads routinely contain proposal titles, hypotheses, and full model outputs; anyone with a run ID and network reach can enumerate all AI I/O. Should live behind the admin gate.

### P1.11 · Assistant-message buffer leaks in `Ingest` when a session never emits `session.idle`

`internal/opencode/ingest.go:27-33` maintains a process-wide `assistantMessages` map. Entries are only removed on `handleSessionIdle`. If a session is killed mid-turn (Kill, budget breach, `killSession`), entries accumulate for the process lifetime. Long-lived engineer2 fleets grow this unbounded.

### P1.12 · Engineer Sessions list polls every 5 s **unconditionally**, no live subscription

`web/src/lib/use-engineer-session.ts:36` — `useEngineerSessionsList` sets `refetchInterval: 5000` with no `enabled` gating and no visibility check, and `web/src/routes/engineer-sessions/index.tsx` never calls `useLiveSubscription`. Every operator with the page open (including hidden tabs) hammers `/api/v1/engineer-sessions` every 5 s. The rest of the app uses `fallbackIntervalMs` on `useLiveSubscription` which pauses on hidden tabs and defers to the WebSocket.

### P1.13 · Fifteen fetch sites bypass zod entirely (`fetchApi<T>` instead of `fetchApiParsed`)

The stated pattern is validation at the fetch boundary. High-traffic queries that break it: `dashboard/index.tsx:56,61,66,77,85`, `experiments/index.tsx:56` (schema exists but isn't wired), `council/index.tsx:68,73,78,83,88,101,108`, `entities/index.tsx:69-81`, `proposals/index.tsx:180-194`, `discovery/index.tsx:142-159`, `threads/index.tsx:148`, `llm/index.tsx:109`, `research/index.tsx:77`, `memory/index.tsx:36`, and the base `use-cursor-query.ts:18` (which powers audit + artifacts + jobs list). A regression on any list envelope would hit users, not tests.

### P1.14 · `AuditEventSchema` exists but is not wired anywhere

`web/src/lib/schemas/audit.ts:3` defines the shape; `web/src/routes/audit/index.tsx:62-66` fetches via generic-cast `useCursorQuery` with no zod parse. The schema is dead code; audit responses have zero contract enforcement.

---

## P2 — should fix soon

### P2.1 · Missing FK indexes on new engineer2 tables

- `critic_reviews.workflow_run_id` and `critic_reviews.llm_run_id` — declared as FK at `migrations/000033_critic_reviews.up.sql:4,14`. Only composite indexes on `(iteration_id, created_at)` and `(verdict, created_at)` exist. `internal/research/store_reports.go:157` does `JOIN critic_reviews cr ON cr.workflow_run_id = wr.id` — will sequence-scan.
- `engineer_iterations.workflow_run_id` — FK at `migrations/000032_engineer_iterations.up.sql:4`, no index.
- `experiment_runs.parent_run_id` — FK at `migrations/000012_engineer_workspaces_and_artifacts.up.sql:23`, no index.
- Metrics query `SELECT ... FROM critic_reviews WHERE created_at >= $1` in `internal/research/metrics.go:143-149` cannot use any existing index.

### P2.2 · All 96 `CREATE INDEX` statements are non-`CONCURRENTLY`

`grep -c CONCURRENTLY migrations/*.up.sql` → 0. Every index-add takes `ACCESS EXCLUSIVE` for the duration of the build. Landmine for the eventual scale-up.

### P2.3 · Local Python compute provider runs LLM-picked argv on the host with no sandbox

`internal/providers/local_python.go:117` runs `exec.CommandContext(runCtx, command[0], command[1:]...)`. The guard at lines 292-297 only rewrites `python`/`python3` to the venv path — `bash`, `sh`, `/usr/bin/env`, arbitrary binaries pass through. Argv form prevents shell metacharacter injection but LLM output can name any binary. Runs as the `lab` user with full host filesystem and env access.

### P2.4 · No request-body size limits anywhere

`internal/api/handlers.go:179` `decodeJSONBody` and 17 direct `json.NewDecoder(r.Body).Decode(...)` sites accept unlimited bodies. Wrap with `http.MaxBytesReader`.

### P2.5 · Missing `format.ts` mappings for backend error codes `forbidden`, `conflict`, `missing_param`, `invalid_param`

`internal/api/errors.go:11-22` declares them; `web/src/lib/format.ts:84-94` maps only eight. On 403/409, operators see `"forbidden"` or `"conflict"` literal.

Related — bespoke error codes proliferate. `handlers_engineer.go:61, 127, 149, 171` emit `invalid_session_id`/`invalid_iteration_id` when the URL param is *empty*, not invalid; meanwhile `ErrMissingParam`/`ErrInvalidParam` in `errors.go:17-18` are barely used. Handlers all invent ad-hoc codes (`missing_batch_id`, `missing_direction_key`, …) that the frontend has no mapping for.

### P2.6 · Three top-level spec docs are stale

- `automated-research-lab-spec.md` — 7 mentions of "engineer/critic", zero of `engineer2`/`opencode`/`engineer_sessions`.
- `automated-research-lab-technical-design.md` — most stale; §4.5/§4.6 describe v1 as the definitive contract. No entry for `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls` (migrations 000031–000033, 000037). No OpenCode, no MCP mount, no workspace model.
- `automated-research-lab-implementation-plan.md` — 3 hits, pre-engineer-v2.
- `CLAUDE.md` — zero mentions of `engineer2`/`opencode`/`critic`/`engineer_sessions`. Still lists engineer as "dispatch + sync".

`AGENTS.md`, `README.md`, `docs/operators/engineer-v2-runbook.md`, and the two `engineer-critic-harness-*.md` files are current.

### P2.7 · CI has no security or dependency audit job

`.github/workflows/test.yml` and `e2e.yml` are the only workflows. Neither runs `govulncheck`, `gosec`, CodeQL, `npm audit`, or a Dependabot equivalent. Given the recent additions of `mark3labs/mcp-go`, `sst/opencode-sdk-go`, `modal-labs/libmodal`, and a React 19 stack, supply-chain surface is non-trivial.

### P2.8 · `redactSecrets` in client-error telemetry misses common credential shapes

`internal/api/handlers_admin.go:70-93` redacts Bearer tokens and quoted-key assignments but misses OpenAI `sk-…`, GitHub `ghp_…`/`gho_…`, Modal `mo-…`, AWS `AKIA…`, and JWTs without an "authorization" prefix. Frontend `ErrorBoundary` posts arbitrary stack traces; a leaked key inside a trace would land unredacted.

### P2.9 · Destructive operator actions have no confirm prompt

`web/src/routes/experiments/$experimentId.tsx:329-355` (Pause/Cancel/Rerun) and `web/src/routes/admin-tokens/index.tsx:206` (Revoke) fire on a single click. Cancel and Revoke are irreversible.

### P2.10 · Engineer Session detail has no live subscription

`web/src/routes/engineer-sessions/$sessionId.tsx:28-49` polls only when status is `running`; no `useLiveSubscription`. Backend also has no `RefEngineerSession` kind in `internal/live/broker.go:34-41`, so operators must reload to see iteration/tool-call updates on a still-mounted completed session.

### P2.11 · `.env.example` is missing 7 env vars that `internal/config/config.go` actually reads

`LOCAL_CAPABILITY_AUTO_DETECT`, `LOCAL_CAPABILITY_GPU_CLASSES`, `LOCAL_CAPABILITY_MAX_BUDGET_CENTS`, `LOCAL_CAPABILITY_MAX_CPU`, `LOCAL_CAPABILITY_MAX_MEMORY_MIB`, `LOCAL_CAPABILITY_MAX_RUNTIME`, `TASTE_OUTCOME_BACKFILL_INTERVAL`. All referenced in `config.go` and `config_test.go`; none in `.env.example`. `make setup-dev` copies the example — bootstraps will silently fall back to defaults.

### P2.12 · CI reimplements `make ci` inline; the two will drift

`Makefile:31-33` defines `ci: fmt lint test web-lint web-test`. `.github/workflows/test.yml` re-runs each step as separate `run:` blocks and additionally runs `go mod tidy` and `npx tsc -b` — neither in `make ci`. Contributors running `make ci` locally will pass while CI can still fail on those two.

---

## P3 — polish and hygiene

- `.gitignore` doesn't cover `web/test-results/` or `web/playwright-report/`.
- `operator-qa-report-2026-04-17.md` is at repo root; its sibling lives at `docs/archive/`.
- Node version pin differs between workflows: `test.yml:63` uses `'24.x'`, `e2e.yml:61` uses `'24'`. `web/package.json` has no `engines` field.
- `docker-compose.yml` has no Postgres healthcheck for local dev; `make db-up && make migrate` on a cold machine can race.
- `Broker.Publish` invokes the `onDrop` callback while holding the write lock (`internal/live/broker.go:183-203`) — deadlock risk if the callback touches broker state.
- `fmt.Sprintf("Review stage: post_run")` with no format verbs at `internal/engineer2/post_run_supervisor.go:266`.
- `pickPort` TOCTOU: `internal/opencode/supervisor.go:216-223` opens `:0` for port assignment, closes, then starts opencode; another process could grab the port in between.
- `Session.CurrentIteration` (`internal/engineer2/session.go:281-293`) reissues `SELECT *` on every call including tight per-event paths in `supervisor.go:243-247` — quadratic in iterations.
- `useCallback` deps thrash in `web/src/routes/experiments/index.tsx:32-45` because `filters` is a new object each render.
- Search input in `web/src/routes/memory/index.tsx:63-70` has no accessible name (placeholder only).
- Experiments row `<tr>` is clickable but missing `role="button"` / Space handler (`web/src/routes/experiments/index.tsx:133-142`) — outlier vs the equivalent jobs/artifacts/dashboard rows which handle this correctly.
- `FilterSelect`/`FilterSelectPill` labels are effectively unassociated (`web/src/components/ui/filter-bar.tsx:50-75`, `web/src/routes/audit/index.tsx:238-258`).
- `H2/H3`: `readySHA` passed to `git` without `--` end-of-options guard (`internal/engineer/reviewed_launch.go:422-438`); `internal/engineer/workspace.go:72` builds paths without the strict `validateIDSegment` check used in `workspace/paths.go:66`.
- `X-Operator-Token` missing from CORS `AllowedHeaders` (`internal/httpserver/router.go:94`). Same-origin dev hides it; cross-origin deployments will have admin preflight rejected.
- `AdminMetrics` and `/admin/live-stats` are unauthenticated by design (`CLAUDE.md:83-85`). Documented, but they return a substantial operational fingerprint.

---

## Observations (not defects)

- **Overall security posture is solid on the primary surfaces.** SQL is uniformly parameterized. Path traversal is explicitly rejected in `internal/workspace/paths.go` and `internal/storage/local.go`. Per-operator tokens use sha256 + `subtle.ConstantTimeCompare`. CI workflows carefully avoid interpolating untrusted event fields (both workflows carry explicit security comments). No hardcoded credentials in the repo (grep for `sk-`, `AKIA…`, `ghp_…`, `xox…`, `-----BEGIN` returns zero). No `replace` directives in `go.mod`.
- **WebSocket reconnect design is good.** `web/src/lib/live-updates.tsx:268-297` uses jittered exponential backoff, invalidates active queries after re-`onopen`, cleans up on unmount, buffers on hidden tabs.
- **Broker topic coverage is complete.** All 17 topics in `internal/live/broker.go:14-32` are named by at least one `useLiveSubscription` call.
- **Go version pinning is clean** across `go.mod` (`1.25.5`), `test.yml:22`, `e2e.yml:56`.
- **Migration file hygiene is clean.** All 38 up/down pairs exist. Every `ADD COLUMN … NOT NULL` includes a `DEFAULT`. Migration 000038 uses the correct `DROP CONSTRAINT IF EXISTS` + `ADD CONSTRAINT` widening pattern.
- **Well-covered subsystems** (for reference): `internal/api/handlers*` (48 tests), `internal/engineer/service_test.go` (16), `internal/discoverymesh/service_test.go` (13), `internal/app/app_test.go` (13), `internal/providers/openai_analysis_test.go` (9).
- **Thin subsystems**: `internal/engineer2/dispatcher_test.go` (1 test), `internal/engineer2/post_run_test.go` (2 tests, 296 LOC of `post_run_supervisor.go` uncovered), `internal/opencode/supervisor.go` (1 skip-guarded test), `internal/mcpserver/signal_bus.go` (1 happy-path test — would not catch P0.3), `internal/live/broker.go` (3 tests, no concurrency race).
- **Engineer2 e2e (`internal/engineer2/e2e_test.go`, 812 LOC)** is behind `//go:build e2e`, requires `opencode`, `uv`, live OpenAI key — not in `make ci`.
- **`internal/integration/*.go` + `internal/engineer2/e2e_test.go`** gated on `AUTOLAB_RUN_DB_INTEGRATION=1`; CI could run these against the same Postgres service `e2e.yml` provisions.

---

## Test coverage picture

| Layer | Tests | Notable gap |
|---|---|---|
| Backend `internal/api/handlers*` | 48 | good |
| Backend `internal/engineer/` | 16 | good |
| Backend `internal/discoverymesh/` | 13 | good |
| Backend `internal/engineer2/dispatcher` | 1 | no `Stop()` race, no reservation collision, no `_ = ctx` behavior |
| Backend `internal/engineer2/post_run_supervisor` | 0 direct | 296 LOC uncovered |
| Backend `internal/mcpserver/signal_bus` | 1 | no publish/release race — would not catch P0.3 |
| Backend `internal/mcpserver/session` | shape only | no bearer-token assertion — would not catch P0.2 |
| Backend `internal/live/broker` | 3 | no concurrency race, no `onDrop`-under-lock |
| Backend `internal/httpserver/router` | some | no nil-handler + env-token path — would not catch P1.3 |
| Frontend routes | 1–2 per route | mostly smoke tests; only `engineer-sessions.test.tsx` deep |
| Frontend schemas | 2 of 20 | `engineer`, `metrics` only — `search.ts` (site of P1.5) uncovered |
| E2E (Playwright) | 7 legacy routes | engineer2, experiments, taste, discovery, admin-tokens, llm, entities, proposals, threads, artifacts, memory — 0 covered |

---

## Major improvement opportunity

### Trust-plane hardening for the engineer2 subsystem

**Why now.** Engineer2 has been the default authoring path since 2026-04-28 (`a29e868`). It is the surface that most touches other people's data (spawns real subprocesses, writes real workspaces, holds real API keys). Today's audit surfaces three exposures on that surface (P0.1, P0.2, P0.3), all with the same root cause — the trust boundaries that were designed for the v1 engineer weren't extended when v2 shipped. And the systems that would have caught them (Playwright regression, contract-freeze docs, seed data for the new tables, unit tests for the new race paths) also weren't extended.

**Proposed scope** — six workstreams, in priority order:

1. **Admin-plane fail-closed.** Install `requireAdminToken` unconditionally when either the env token or any `operator_tokens` row is present. Add a startup guard: `if cfg.AppEnv == "production" && no auth source exists { return error }`. Close the README/CLAUDE.md/AGENTS.md contradiction. Move `/admin/live-stats`, `/admin/metrics`, and `/api/v1/llm-runs/{id}` behind the gate (or add a lightweight `X-Diagnostic-Token` for the first two). *Estimate: ½ day.*

2. **MCP session bearer authentication.** Store `sha256(opaque)` on `engineer_sessions` at dispatch; require constant-time compare in `session.go` and every MCP tool call. Add regression tests that assert unauthenticated calls with a valid UUID fail. *Estimate: 1 day incl. migration + tests.*

3. **SignalBus race fix + broker/signal concurrency tests.** Hold write-lock across the close in `Release`, or reshape `SignalBus` around a `sync.Once`-guarded state machine. Add a race-detector-visible test that Publish/Release repeatedly with `-race`. Add the same pattern to `Broker.Publish` for the `onDrop` callback. *Estimate: 1 day.*

4. **OpenCode subprocess isolation.** Whitelist env vars passed to opencode instead of `os.Environ()` — pass only `PATH`, `HOME`, `OPENCODE_*`, and the model-specific key(s) the session actually needs. Refuse to start opencode with an empty `OPENCODE_SERVER_PASSWORD` when `APP_ENV=production`. Add a startup log line listing the exact env keys shared with the subprocess for operator visibility. *Estimate: ½ day.*

5. **Engineer2 seed + e2e coverage.** Extend `scripts/seed.sql` with representative rows in `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, plus the new columns on `experiments`/`experiment_runs`/`proposals`. Remove `ENGINEER_SESSIONS_ENABLED: "false"` from `e2e.yml` and add three Playwright specs: engineer-sessions index, session detail with iteration-switch, experiment detail with engineer panel. *Estimate: 2 days.*

6. **Documentation refresh.** Rewrite §4.5–4.6 of `automated-research-lab-technical-design.md` to describe engineer2 (workspace, opencode, MCP surface, session lifecycle, post-run critic routing). Add engineer2 entries to `CLAUDE.md` `Key Directories`. Update the pipeline diagram at `README.md:43`. *Estimate: 1 day.*

**Rough total:** ~1 week of engineering. Result: closes every P0 from today's audit, closes the four highest-impact P1s, and puts the subsystem's operator-facing surface under a real regression net for the first time.

Nothing else from this audit rises above ~½ day of individual work; this is the only theme where the fixes are worth bundling into a single named workstream.
