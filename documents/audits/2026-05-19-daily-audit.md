# AutoLab Daily Audit — 2026-05-19

**Branch reviewed:** `claude/happy-franklin-nvKwj` (HEAD `8f794e7` "feat(workspace): add engineer v2 slice 2 scaffolder")
**Scope:** Full repo — Go backend, React frontend, database/migrations, security posture, tests/CI.
**Method:** Four parallel read-only audit subagents over `internal/`, `web/`, `migrations/`, `.github/workflows/`.

---

## Executive Summary

The codebase is healthy and moving fast — engineer v2 slice 2 (workspace scaffolder) landed cleanly with passing tests, and the per-operator token system (migration `000030`) is now wired end-to-end. However, **four critical gaps are converging into a security posture problem**: (1) the legacy "no `OPERATOR_ADMIN_TOKEN` = open admin routes" fallback in `internal/httpserver/router.go`, (2) `/api/v1/ws` accepts WebSocket connections with **no token check at all**, (3) DB-backed integration tests are gated behind an env var and never run in CI, and (4) `context.Background()` is sprinkled through provider code in places where deadlines should propagate.

There is no single fire to put out, but the day's most useful single piece of work is the **Hardened Operator Trust Pipeline** (proposed at the end of this report) which closes the unauth admin / unauth-WS gaps and adds a tamper-evident audit chain — naturally bookending the per-operator-token work from migration `000030` and giving engineer v2 (which executes real code) a trustworthy audit surface before it gets the keys.

---

## Critical Findings

### Security / Auth

| ID | Location | Issue |
|----|----------|-------|
| C-1 | `internal/httpserver/router.go:178-185` | When `OPERATOR_ADMIN_TOKEN` is unset, admin POST/PUT/DELETE endpoints stay open. Comment says "legacy back-compat" — but `/admin/experiments/{id}/cancel`, `/admin/discovery/sync`, `/admin/council/run`, `/admin/tokens` all become unauthenticated. Dev/test envs without the var ship completely open admin. |
| C-2 | `internal/api/live.go:15-19, 134-146` | `/api/v1/ws` enforces localhost origin but does **not** check `X-Operator-Token`. Any browser on localhost can subscribe to `audit`, `control-plane`, `council` topics and watch admin activity in real time. |
| C-3 | `internal/httpserver/router.go:36-41` | When env token is empty AND DB-backed handler is nil, middleware returns 503 instead of 401. Easy to ship an unguarded endpoint and have CI go green because requests get 503, not 401. |

### Backend correctness

| ID | Location | Issue |
|----|----------|-------|
| C-4 | `internal/providers/modal.go:459, 495` | `waitForCompletion()` and `syncOutputs()` use `context.Background()`. Cancellations and request deadlines do not abort Modal waits — if a sandbox hangs, the engineer sync loop blocks indefinitely. |
| C-5 | `internal/providers/modal.go:542` | `copyProcessStream()` silently drops `io.Copy` errors when capturing stdout/stderr. Lost logs mask Modal failure root-causes. |
| C-6 | `internal/engineer/capability.go:66, 320` | GPU/CPU detection uses `context.WithTimeout(context.Background(), 2*time.Second)` with no parent context — orphaned detection goroutines linger past shutdown. |
| C-7 | `internal/jobs/manager.go:281` | Handler panic is recovered but no outer wrapper marks the job failed. A panicking handler leaves the job state in `"running"` permanently. |

### Frontend type safety

| ID | Location | Issue |
|----|----------|-------|
| C-8 | `web/src/lib/api-client.ts:120` | `JSON.parse(text) as T` for untyped `fetchApi<T>`. 17+ routes (experiments, research, taste, …) bypass zod and trust backend shape — any API drift causes silent type violations. |
| C-9 | `web/src/routes/admin-tokens/index.tsx:21, 30` | Token issue/revoke mutations have no `onError`. Token issuance failures are masked behind a synthesized `Error` that hides the real `ApiError`. |
| C-10 | `web/src/routes/experiments/index.tsx:53-60` and ~8 sibling list routes | No error-state branch — `isError` is never read, so network failure renders a blank table. |

### Test / CI integrity

| ID | Location | Issue |
|----|----------|-------|
| C-11 | `.github/workflows/test.yml:48-51` | Three DB integration suites (Build 3, Build 5 operator control plane, taste version activation) are gated on `AUTOLAB_RUN_DB_INTEGRATION=1` and explicitly skipped in CI. Database-backed flows have zero CI validation. |
| C-12 | `internal/httpserver/router.go` | Load-bearing routing/middleware file has zero direct tests. Combined with C-1/C-3 this means auth-gate regressions are nearly invisible until production. |
| C-13 | `web/src/lib/live-updates.tsx` (517 lines) | Unit-tested but not exercised end-to-end. Reconnect, message ordering, and subscription cleanup are never validated against a real broker — the most state-heavy file on the frontend has the thinnest integration coverage. |

---

## Notable Findings

**Schema parity / validation**

- `web/src/lib/schemas/` uses `.passthrough()` on all 34 schemas — undeclared fields slip through unchallenged. Recommend a dev-mode `.strict()` wrapper to surface drift early.
- `ExperimentListItem`, `ResearchItem`, `TasteBacktestRun` have no schemas at all; consumers fetch with `fetchApi<{ items: T[] }>` and trust the cast.
- `handlers_proposals.go:287-289` defaults `approved_by` to the string `"human"` when not provided, instead of calling `OperatorNameFromContext(ctx)` like `handlers_admin_tokens.go:55` does. Audit trail loses operator attribution.

**Backend hygiene**

- `internal/live/broker.go` event buffer hardcoded to 256 with no backpressure signal to publishers (only a dropped-events counter). Under fan-out load, slow subscribers silently lose events.
- `internal/engineer/workspace.go` hardcodes `0o644` / `0o755` and uses `"engineer@autolab.local"` as the git author. No tie-back to the issuing operator in commit history.
- `internal/providers/mock_analysis.go` is 1140 lines — should be split by stage (scout / architect / reviewer mocks) and moved to `testdata/`.
- `internal/config/config.go` (988 lines, one function 543 lines) — split by domain.

**Database**

- `migrations/000028_taste_build4_evaluation.up.sql:1` drops a constraint without `IF EXISTS`. Reapplication will fail.
- `internal/research/operator_control.go:284-360` — `ListAuditEvents` and similar functions call `s.db.Query()` without `context.WithTimeout()`. Audit-table scans on a disconnected client can run for the 15-minute request timeout.
- Embedding dimension fixed at `vector(1536)` everywhere with no version column. Migrating to a different embedding model requires a full backfill with no rollback path.

**Tests**

- 66 `time.Sleep`/`time.After`/`waitFor` occurrences across the test surface; no `t.Parallel()` anywhere in Go tests — all 72 suites run sequentially, masking concurrency bugs and lengthening CI.
- Provider implementations (OpenAI, Anthropic, Gemini, local-python, mock) lack a shared contract test that exercises cancellation, timeout, and error classification uniformly.
- Playwright suite is 7 smoke tests. Untested flows: proposal lifecycle, artifact CRUD, thread interaction, admin-token CRUD, real-time WS updates, error recovery.

**Frontend polish**

- `web/src/routes/discovery/index.tsx`, `taste/deep-dive.tsx` (490+ lines each), `council/index.tsx` (750 lines) need sub-component extraction for testability.
- Tailwind color tokens used inconsistently (`bg-white/50`, `bg-white/70`, `text-text-primary`, ad-hoc `bg-forest`/`bg-coral`). No central token file.
- 0 of 9 shared UI components in `web/src/components/` have tests.

---

## Engineer v2 Status

Slice 1 (`de5fe8a`) landed the data model: `engineer_sessions`, `engineer_iterations`, `critic_reviews` migrations; `EngineerDispatchCandidate` / `EngineerSyncCandidate` DB contracts; architect `success_criteria` table.

Slice 2 (`8f794e7`) added the Scaffolder: materializes git repos under `.data/workspaces/{experiment-id}/{run-id}/`, generates `agents.md` / `opencode.json`, tracks disk usage, hydrates PDF/metadata seeds. All 11 workspace integration tests pass.

**Still incomplete:**
- OpenCode daemon integration (no `internal/opencode/` service yet)
- MCP server exposition (no `/api/v1/mcp/engineer` handler)
- Critic service (`internal/critic/` unimplemented despite `critic_reviews` table existing)
- Iteration persistence hook (no SSE consumer)
- Engineer→Workspace wiring in dispatch (`engineer/service.go` still on v1 path)
- UI screens for engineer iterations / critic verdicts

---

## Recent Migrations (last five)

| File | Effect |
|------|--------|
| `000036_proposals_success_criteria` | Adds `success_criteria_json` JSONB + partial index to `proposals`. Safe, idempotent. |
| `000035_experiment_runs_git_iteration` | Adds `git_sha TEXT`, `iteration INT` with indexes. Idempotent. |
| `000034_experiments_workspace` | Adds `workspace_path`, `workspace_git_root`. No FK/data constraints. |
| `000033_critic_reviews` | Creates `critic_reviews` table (FKs CASCADE on `engineer_iterations`, SET NULL on `workflow_runs`, `llm_runs`). Confidence numeric-range constraint. |
| `000032_engineer_iterations` | Creates `engineer_iterations`. UNIQUE `(session_id, iteration_number)`. Indexed on status. |

All five include proper indexes and constraints. No data loss. No missing `ON DELETE` rules.

---

## Coverage Inventory

**Backend packages with zero tests:** `internal/httpserver/`, `internal/ingest/` (top-level service.go; sub-packages tested), `internal/postgres/`.
**Frontend routes with zero tests:** `admin-tokens/`, `memory/`, `council/`, `manifests/`, `entities/`, `threads/`, proposal detail routes. 0/9 shared components tested.
**E2E (Playwright) covered:** dashboard, jobs, research, audit, council, manifests, root redirect.
**E2E missing:** proposal lifecycle, artifact CRUD, thread flow, admin-token CRUD, WS subscription/update behavior, error-recovery paths.

---

## Proposed Major Improvement — Hardened Operator Trust Pipeline

Engineer v2 will soon execute real code via MCP and write commits back to workspaces. Before that happens, the trust pipeline that authorizes those actions and records them needs to be airtight. Today it has three holes — independent fixes individually, but a coherent feature when shipped together.

**Scope:**

1. **Authenticated WebSocket with per-topic ACLs** (`internal/api/live.go`). Require `X-Operator-Token` or a short-lived token query param on the WS handshake; reuse the existing `requireAdminToken` middleware logic. Add a topic→permission map so subscribers to `audit`, `council`, `control-plane` must be admin-class while `jobs`, `experiments`, etc. stay broadly readable. Track subscriptions per operator-id in `live-stats`.
2. **Eliminate the "no env = open admin" fallback** (`internal/httpserver/router.go:178-185`). Make `OPERATOR_ADMIN_TOKEN` (or at least one DB-backed operator token) a hard requirement; fail fast at boot if neither is configured. Replace tests' implicit reliance on the unguarded mode with a test-harness token issued via the existing `/admin/tokens` flow.
3. **Tamper-evident audit chain** (`migrations/000037_audit_event_chain.up.sql` + `internal/research/audit_*.go`). Add `sequence_num BIGINT` (per actor, monotonic) and `prev_hash TEXT` / `event_hash TEXT` columns to `audit_events`. On insert, compute `event_hash = sha256(prev_hash || canonical(payload))`. Expose a `GET /api/v1/admin/audit/verify` endpoint that walks the chain and reports the first gap or hash mismatch. Surface the verification status on the existing audit page.

**Why now:**
- Closes three Critical-tier findings in one stroke (C-1, C-2, plus the audit-trail attribution gap).
- Migration `000030` already gave us per-operator identity; this turns that identity into a trustworthy, verifiable audit record.
- Engineer v2 will dispatch autonomous code execution within the next few slices — operators need to be able to prove what was authorized and by whom before that gets turned on.
- Each piece is self-contained (~200-400 LOC) and can be reviewed independently; the three together compose a single shippable feature with a clear demo (an "audit verified" badge on the operator dashboard).

**Out of scope (intentionally):**
- Cryptographic signing of audit events with operator keys (chain hash without signature is sufficient for tamper-evidence; full signatures are a larger follow-on).
- Multi-region replication / consensus on the chain.
- Re-authentication / token-rotation UX (current `/admin/tokens` covers revocation).

---

## Action Items (suggested priority order)

1. C-1 / C-2 / C-3 — close admin & WS auth holes (covered by proposed feature above).
2. C-4 / C-5 / C-6 — replace `context.Background()` in `modal.go` and `capability.go` with the request/parent context.
3. C-11 — re-enable DB integration tests in CI with a Postgres service container.
4. C-8 / C-9 / C-10 — migrate remaining frontend fetches to `fetchApiParsed` and add `onError` / error-state branches on list routes.
5. C-7 — wrap `jobs.Manager` handler invocation so a panic transitions the job to `failed` instead of stranding it in `running`.
6. C-12 — add a `router_test.go` covering middleware ordering and the auth gate.
7. Engineer v2 slice 3 — start the Critic service against the existing `critic_reviews` table.
