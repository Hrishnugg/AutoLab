# Daily Repository Audit — 2026-07-28

**Repo:** `Hrishnugg/AutoLab`
**Branch audited:** `claude/happy-franklin-spz8cv` (tip `a1afd1e`, merge of engineer-v2 slice-4c signal-lifecycle PR #14)
**Method:** Four parallel read-only subagents — backend Go, frontend React, security & auth, architecture & tech-debt. This document is the synthesis of their findings.
**Total findings surfaced:** 2 Critical · 8 High · 15 Medium · ~15 Low/Nits.

---

## 1. Executive Summary

The engineer-v2 stack has landed and is wired into `internal/app/app.go` as the default dispatch path, but two independent audits converged on the same root problem: **the MCP endpoint that engineer-v2 workers call has effectively no authentication**, and the admin gate that would otherwise cover it silently disables itself when `OPERATOR_ADMIN_TOKEN` is unset. Together these are the highest-signal security issues in the repo today.

Beyond that, `CLAUDE.md` is 9 migrations and one entire subsystem behind reality, one of the most consequential operator UI surfaces (the Proposals action bar) is inert DOM, and Engineer v1's dispatcher is still shipping even though the discovery loop no longer reaches it. None of these individually block the pipeline, but each of them will bite a new contributor or a production tenant.

Recommendation at the end of this document (§7): **land an "engineer-session credential + gate hardening" feature** that closes both critical findings with one coherent primitive.

---

## 2. Critical Findings

### C-1. MCP `/api/v1/mcp/engineer` accepts any bearer as valid session auth
- **Files:** `internal/mcpserver/session.go:29-49`, `internal/mcpserver/session_helpers.go:14-35`, `internal/httpserver/router.go:109-111`; token minted at `internal/engineer2/dispatcher.go:610` and never persisted.
- **Surfaced by:** Backend #2 and Security #1 (independent).
- **Failure mode:** `sessionFromRequest` parses `Authorization: Bearer session:<session_id>:<opaque>` but only checks that a non-empty third segment exists. `GetEngineerSessionContext` is then looked up by session id alone. Session ids are enumerable via the public `GET /api/v1/engineer-sessions`.
- **What breaks:** any anonymous caller reaching `/api/v1/mcp/engineer` can invoke the write tools (`autolab_declare_ready_for_review`, `autolab_declare_blocked`, `autolab_request_architect_revision`) to inject state into the pipeline, or the read tools (`autolab_fetch_proposal_context`, `autolab_get_critic_feedback`, `autolab_fetch_prior_experiment`) to exfiltrate context the operator UI otherwise gates.
- **Currently mitigated by** the mount being bound to loopback in typical dev deploys — but that mitigation is brittle, and the code reads as if authentication exists.

### C-2. Admin routes are fail-open when `OPERATOR_ADMIN_TOKEN` is unset
- **File:** `internal/httpserver/router.go:194-197`.
- **Failure mode:** `requireAdminToken` is only installed when `adminToken != ""`. Drop the env var (e.g. after migrating to DB-only tokens) and the entire admin gate — including `POST /admin/tokens`, `/experiments/*/cancel`, etc. — disappears. Documented in `CLAUDE.md` as "legacy behavior," which is a fair note in a spec but a fair trap in production.

---

## 3. High Findings

### H-1. `Dispatcher.Stop` can hang indefinitely on shutdown
`internal/engineer2/dispatcher.go:194, 316, 134-154`. `reserveExperiment` inserts a placeholder session whose `done` channel is never closed. If `Stop()` fires between the reservation and `runSupervisedSession`, the outer wait blocks until the caller's context expires.

### H-2. Live WebSocket origin allowlist blocks every non-loopback deploy
`internal/api/live.go:134-146`. `isAllowedLiveOrigin` only permits `localhost`, `127.0.0.1`, `::1`. Any production reverse-proxy origin returns 403 and the entire live-update stream is dark for the operator UI.

### H-3. `local_python` compute provider executes LLM-authored `command` and `entrypoint_env` unchecked
`internal/providers/local_python.go:99-124`, `internal/engineer/spec.go:82-85`, `internal/engineer/select.go:33-34`. `compute_estimate.command` and `.entrypoint_env` are Architect-authored and reach `exec.CommandContext(...)` with no binary allowlist and no env-var denylist. A prompt-injected Architect can emit `["/bin/sh","-c","..."]` or set `LD_PRELOAD`/`PYTHONSTARTUP` and RCE the control plane host.

### H-4. Proposals review actions are inert DOM
`web/src/routes/proposals/index.tsx:365-374`. Reject / Request Revision / Approve buttons have no `onClick`, no `type="button"`, no `aria-*`. The single most consequential surface on the operator UI is fake. Ship-blocker for any tenant that expects to actually approve proposals through the web app.

### H-5. `CLAUDE.md` is nine migrations and one subsystem out of date
`CLAUDE.md:68` claims migrations 000001–000029; real is 000001–000038 (README and AGENTS are correct). Also no mention of `internal/engineer2/`, `internal/critic/`, `internal/opencode/`, `internal/mcpserver/`, `internal/workspace/`, nor any of the `ENGINEER_SESSIONS_ENABLED`/`AUTOLAB_MCP_*`/`OPENCODE_*`/`CRITIC_*` env block. A new contributor onboarding from CLAUDE.md will miss the entire engineer-v2 runtime.

### H-6. `JobsPage` summary pulls up to 4,000 rows to compute 5 counters
`web/src/routes/jobs/index.tsx:77-123`. `fetchJobSummary` loops the cursor endpoint up to 20 × 200 = 4,000 jobs each dashboard load. `/api/v1/admin/metrics` already returns queue depth server-side.

### H-7. Dashboard N+1 for experiment cost
`web/src/routes/dashboard/index.tsx:74-104`. Fires `useQueries` GETs to `/api/v1/experiments/{id}` for the top-5 rows purely to read `latest_run.cost_cents`. Should be included in the list endpoint.

### H-8. `ExperimentDetailPage.runAction` uses a manual promise, not `useMutation`
`web/src/routes/experiments/$experimentId.tsx:195-209`. No retry semantics, error state doesn't reset on unmount, and `sync` doesn't invalidate `['engineer-sessions']` although it mutates them.

---

## 4. Medium Findings (Rollup)

**Backend:**
- Supervisor event-forwarding goroutine can leak on early return — `internal/engineer2/supervisor.go:129-141`.
- `SetEngineerSessionOpenCodeSessionID` failure leaves an orphan opencode session — `internal/engineer2/session.go:228-230`.
- Race + TOCTOU between `waitProcess` and `waitReady` — `internal/opencode/supervisor.go:167-200` plus `pickPort()`.
- MCP tool-output truncation slices UTF-8 mid-rune — `internal/opencode/ingest.go:290-294`.
- Float→int64 nanosecond overflow — `internal/opencode/ingest.go:325-328`.
- `Session.ObserveTurn` silently drops `tokensIn`/`tokensOut` — `internal/engineer2/session.go:634-642`.

**Security:**
- `GET /api/v1/artifacts/{id}/content` is public; ids enumerable via public list — `internal/httpserver/router.go:162`, `internal/api/operator_control.go:198-239`.
- Live WebSocket has no token — anyone with a localhost origin can subscribe to `llm`, `council`, `experiments`, `jobs`, `audit` — `internal/api/live.go:15-46`.
- `GET /api/v1/llm-runs/{id}` returns full request/response payloads unauthenticated — `internal/llmtrace/trace.go:28-56`, router.go:158.

**Frontend:**
- `useLiveSubscription` thrashes register/unregister every render because inputs are new identities — `web/src/lib/live-updates.tsx:405-410`.
- Threads schema tolerates snake_case AND PascalCase for the same fields — `web/src/lib/schemas/threads.ts:32-46` (masks a server-side marshalling inconsistency in `/api/v1/threads/{id}`).
- `.passthrough()` on every zod schema, and many read-heavy pages skip zod entirely — defeats the point of `fetchApiParsed`.
- No route-level `errorComponent`, no catch-all 404 — `web/src/router.tsx`.
- `admin-tokens/index.tsx` has zero tests (only untested route).

**Architecture:**
- `internal/engineer/service.go` (1672 LOC) still ships an `engineer.Service.Dispatch` that the discovery loop no longer reaches at runtime; no `// Deprecated:` marker.
- `internal/app/app.go` is 1360 lines, `New()` alone is 570, touching ~35 packages.
- `provider_configs` and `budget_policies` tables from migration 000001 are dead — no Go, script, or web reference.
- DeepSeek and Kimi analysis providers only override `ReviewStrategicCouncil`; `ReviewCritique` returns `"not yet implemented"` and no dedicated tests exist — silent runtime error if critic ever routes to them.

---

## 5. Low / Nits

- `fmt.Sprintf` calls with no format verbs — `internal/engineer2/post_run_supervisor.go:266-269`.
- `writeMu` is superfluous — `internal/api/live.go:47` (all writes single-goroutine).
- `_ = ctx` sentinel — `internal/engineer2/dispatcher.go:342`.
- `POST /api/v1/client-errors` is unauthenticated and unrate-limited; `redactSecrets` is regex-list best-effort.
- Recent Reports cards on the dashboard aren't clickable.
- MemorySearchPage `<input>` has no `<label>`/`aria-label`; multiple `<button>`s lack `type="button"`.
- Cast-back on parsed data at `web/src/routes/proposals/index.tsx:190`.
- `ArtifactDetailPage` preview uses raw `fetch`, bypasses shared error envelope.
- `/admin/tokens` not linked from `NavBar`.
- NavBar menu missing Escape-to-close and arrow-key nav.
- Row `onClick` handlers only handle `Enter`, not `Space`, on entities/experiments/threads.
- Model-name drift in `.env.example` / CLAUDE.md (`OPENAI_ANALYSIS_MODEL=gpt-5.4`, Anthropic council `claude-sonnet-4-5` vs. critic `claude-sonnet-4-6`).

---

## 6. Testing & Documentation Gaps

**Test coverage weakest at:**
- `internal/postgres/` — 0 tests. Pool bootstrap and readiness untested.
- `internal/httpserver/` — 1 file. CORS, admin-token gate, MCP mount routing all untested (and the gate is security-critical).
- `internal/app/` — 1 shallow test for ~1360 lines. No coverage of `buildCriticBootstrap`, `buildCouncilMembers`, `buildStrategicMembers`, `engineerMCPBaseURL`, or shutdown sequence.
- `internal/opencode/supervisor.go` — 46 lines of tests; no lifecycle test.
- `internal/engineer2/post_run_supervisor.go` — 54-line test for 296 lines of verdict-routing.
- `internal/mcpserver/signal_bus.go` — no dedicated test.
- `internal/critic/` — happy-path only.
- `internal/live/broker.go` — 1 test file; per-subscriber drop counters and slow-consumer eviction need stress.
- `internal/jobs/manager.go` — subtle panic-recovery + `shouldRequeueOnShutdown` path uncovered.
- 92 test files exist but only 18 use `internal/testdb`; several still call `pgxpool.New` directly (e.g. `internal/integration/build3_thread_program_test.go`).

**Documentation drift to fix first:** `CLAUDE.md` (H-5). It's the most-loaded doc for new contributors and is currently misleading.

---

## 7. Recommended Next Major Feature

**"Engineer session credential + admin gate hardening" — one package, closes both criticals.**

Two of the four subagents (backend and security) independently proposed exactly this as the highest-leverage next investment, from different angles. Combining them yields a well-scoped feature:

Introduce a new `internal/security` package that:

1. **Fails startup rather than serving open admin routes.** In `router.New`, if `adminToken == ""` AND the DB-backed `operator_tokens` table has zero active rows, refuse to start. Closes C-2 without changing operator workflows; forces intent for the DB-only mode.
2. **Adds `engineer_sessions.mcp_token_hash`** — a new column and matching migration (000039). At dispatch time in `engineer2/dispatcher.go:610`, generate a per-session random secret, store only `sha256(secret)`, and hand the raw secret to the opencode worker as the third segment of its bearer. Have `sessionFromRequest` look up the session by id, then constant-time-compare `sha256(presented_suffix)` against the stored hash before writing `SessionID` onto the request context. Reuses the exact pattern already in `internal/api/auth_validator.go`. Closes C-1 and makes it safe to expose `/api/v1/mcp/engineer` beyond loopback.
3. **Adds a `RunSpecValidationResult` guard** in `internal/engineer/select.go` / `spec.go`: allowlist `Command[0]` to `python`, `python3`, and the venv wrapper resolved by `resolveCommandBinary`; denylist `LD_PRELOAD`, `LD_LIBRARY_PATH`, `PYTHONSTARTUP`, and `PATH` in `entrypoint_env`. Closes H-3.
4. **Ships a `POST /api/v1/admin/engineer-sessions/{id}/revoke-mcp-token`** admin endpoint (and a link in the sessions operator drilldown that already exists under engineer-v2) so operators can rotate a leaked credential in place.

**Why this over alternatives** (e.g. splitting `app.go`, deprecating engineer v1, or a Proposals rewrite): the tech-debt items are important but low-urgency, and the Proposals-actions fix is a one-day frontend patch (H-4) that doesn't need to be dressed as a feature. The credential story, by contrast, is the piece that keeps blocking every other honest deployment story — the MCP mount cannot leave loopback until it's fixed, the admin gate cannot safely be DB-only until it fails closed, and the local_python provider cannot be exposed to any non-trusted Architect until the RunSpec is validated. All three land in one focused package with a single migration.

**Rough scope estimate:** ~4 files under `internal/security/`, one migration, ~30 lines of change in `internal/httpserver/router.go`, ~40 lines in `internal/engineer2/dispatcher.go`, ~60 lines in `internal/mcpserver/session.go`, ~20 lines of new admin handler wiring, ~150 LOC of tests. One PR, one release note, no breaking API changes for existing operator UI clients.

---

## 8. Immediate To-Do (if any of this is shipped today)

If only one change lands from this audit, it should be **wiring the Proposals action bar (H-4)** — it's a one-file frontend fix that unblocks the pipeline's operator surface. The security fixes need the design in §7 and should not be rushed into a same-day patch.

*— End of report. Next scheduled audit: 2026-07-29.*
