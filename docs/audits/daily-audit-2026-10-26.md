# AutoLab Daily Audit — 2026-10-26

Branch audited: `claude/happy-franklin-e757h1`
Base: `a1afd1e` (Merge PR #14 — engineer-v2-slice4c-signal-lifecycle)
Scope: full repository — Go backend, React/TypeScript frontend, tests + CI + infra, architecture.

Scratchpad sources (session-local, not committed):

- `scratchpad/backend-audit.md`
- `scratchpad/frontend-audit.md`
- `scratchpad/tests-infra-audit.md`
- `scratchpad/architecture-and-feature-audit.md`

---

## 1. Executive summary

| Area          | Status | Headline                                                                                            |
|---------------|--------|-----------------------------------------------------------------------------------------------------|
| Backend (Go)  | YELLOW | Build/vet/test-compile all pass; four HIGH findings in compute providers (data races + mutex misuse). |
| Frontend      | GREEN  | 0 lint errors, 91/91 vitest, 0 `any`; one CRITICAL inert-button bug on the proposal approval screen.  |
| Tests/CI/Infra| GREEN–YELLOW | 42/42 Go packages pass; 38/38 migrations contiguous; DB-integration suite silently skips in CI.   |
| Architecture  | YELLOW | Engineer v2 reconciler missing — restarts orphan running sessions. Research store is a 15 kLoC god object. |

Overall rating: **YELLOW**. Nothing is on fire — build is green across the board and migrations are clean — but there are two user-visible bugs (frontend approval buttons inert; operator UI will serve torn/stale compute-run fields under load) and one systemic reliability hole (no reconcile-on-boot for in-flight engineer2 sessions) worth prioritizing this week.

---

## 2. Must-fix findings (CRITICAL / HIGH)

### Frontend — CRITICAL

**F1. Proposal approve/reject buttons are inert.** `web/src/routes/proposals/index.tsx:365-375` renders Approve / Request Revision / Reject with no `onClick`, no `type="button"`, and no mutation hook imported. The primary proposal-approval control surface does nothing when clicked. Operators pressing "Approve" see no transition and no error. Suspected placeholder awaiting a backend mutation endpoint — but ships this way to any operator today.

### Backend — HIGH

**B1. Data race in `sdkModalClient.GetRun`.** `internal/providers/modal.go:325-349` reads `run.status`, `run.failureSummary`, `run.startedAt`, `run.finishedAt`, `run.costCents`, `run.request.*` with no lock, while `waitForCompletion` (modal.go:458) writes those same fields under `c.mu.Lock()`. Concurrent `GET /api/v1/experiments/{id}` + a run completion produce torn reads — operator UI will see missing failure summaries or nil `finishedAt`. `go test -race` on an integration test would flag this.

**B2. Data race in `LocalPythonProvider.GetRun`.** `internal/providers/local_python.go:172-198`. Same shape as B1 — unlocked reads of `run.status`, `run.failureSummary`, `run.finishedAt`, `run.cancelRequested`, `run.waitErr`, while `waitForCompletion` writes under `p.mu`. Dev-mode (`DEFAULT_COMPUTE_PROVIDER=local_python`) uses this path.

**B3. `syncOutputs` runs while holding the client-wide mutex.** `internal/providers/modal.go:462-485` holds `c.mu.Lock()` across remote-file reads over the Modal SDK and local disk writes. All concurrent `LaunchRun` / `GetRun` / `CancelRun` on this client block for the sync window (seconds to minutes). Compute dispatcher stalls under modest load.

**B4. `context.WithTimeout` cancel leaked on the happy path.** `internal/providers/local_python.go:102-115`. Pattern of `_ = cancel` after a `defer func() { if err != nil { cancel() } }()` silences `vet lostcancel` without fixing the leak. Timer+goroutine stay until the deadline expires on every successful run; `exec.CommandContext` still kills on real timeout, but the `*timeCtx` and its closures accumulate in RSS proportional to concurrent in-flight runs.

### Tests/CI — HIGH

**T1. DB-integration tests silently skip in PR CI.** `.github/workflows/test.yml` never sets `AUTOLAB_RUN_DB_INTEGRATION=1`, so every test under `internal/integration/` is a no-op in CI. A buggy pgx query is caught only if Playwright e2e happens to exercise it. Fix: add a job to `test.yml` with a pgvector service container, apply migrations, and run `AUTOLAB_RUN_DB_INTEGRATION=1 go test ./internal/integration/...`.

---

## 3. MEDIUM findings

### Backend

- **M-B1. Admin middleware NPE guard.** `internal/httpserver/router.go:35-56` — the `envToken == "" && handler == nil` guard only short-circuits when *both* are missing; a non-nil env token with `handler == nil` falls through and NPEs on first admin call. Defensive-only (`NewRouterWithOptions` always passes a real handler), but worth a nil guard.
- **M-B2. DB-only admin-token deployments silently leave `/admin/*` open.** `router.go:194-231`. Admin middleware is installed only when `OPERATOR_ADMIN_TOKEN` is non-empty. A deployment that issues only per-operator tokens but leaves the env fallback unset gets zero auth on `/admin/*` writes. CLAUDE.md documents the break-glass requirement, but there is no startup assertion. Add a boot-time WARN or hard-fail.
- **M-B3. `ValidateOperatorToken` swallows DB errors silently.** `internal/research/operator_tokens.go:157-159` returns `("", false)` for any non-`ErrNoRows` DB error without logging. Transient DB hiccups look identical to bad tokens in audit trails. Add `slog.Warn` with the error.
- **M-B4. `LocalStore.Save` lacks path-containment check.** `internal/storage/local.go:20-44` joins `absoluteRoot` with caller-provided `relativePath` without validating the result stays under root. No live exploit — all callers thread trusted DB-sourced ids — but `ReadURI` already does containment and `Save` should too.
- **M-B5. Fragile `strings.Contains(err.Error(), ...)` error routing.** `internal/api/operator_control.go:222-231`'s `GetArtifactContent` maps storage errors to HTTP codes by substring-matching. Any wrapping change in `storage.LocalStore` silently reclassifies 404 → 500. Replace with sentinel `errors.Is` checks.

### Frontend

- **M-F1. Dashboard and experiment-header fetches bypass zod.** `web/src/routes/dashboard/index.tsx:56,61,66,77,85` and `web/src/routes/experiments/$experimentId.tsx:116,122` call `fetchApi<...>` with inline generics for 5 queries. Schemas exist (`overview.ts`, `ProposalDetailEnvelopeSchema`) but aren't used; a backend shape change produces undefined-access crashes caught only by the global `ErrorBoundary`.
- **M-F2. Proposals page fetches skip schemas.** Same pattern on `web/src/routes/proposals/index.tsx:180,186,194` for `proposal-reviews`, `council/escalations`, `/manifests/${id}`. Schemas exist and are unused.
- **M-F3. Dead query-key invalidation.** `web/src/routes/experiments/$experimentId.tsx:187-188` — `invalidateQueries({ queryKey: ['experiments'] })` already covers `['experiments', 'detail', id]`; the second call is dead work.
- **M-F4. Orphan cache slot.** `web/src/routes/entities/index.tsx:76` keys `['experiments', 'list', {}]` which never matches the real `['experiments', 'list', filters]` used elsewhere, so entities and experiments screens double-fetch.

### Tests/CI/Infra

- **M-T1. `internal/ingest/service.go` (186 LOC) has no tests.** Core ingest with SHA-256 fingerprinting + dedup — a regression could corrupt `source_documents`.
- **M-T2. `internal/postgres/postgres.go` (74 LOC) has no tests.** DSN/pool construction regression goes unnoticed.
- **M-T3. No `.down.sql` reversibility gate in CI.** `scripts/migrate.sh audit` and the matching `.down.sql` of every migration are never exercised. A broken down-migration is discovered only during a prod rollback attempt.
- **M-T4. `migrations/000003` is destructive.** Bare `DELETE FROM source_documents` for dedup before adding a UNIQUE index. The down-migration cannot restore deleted rows — a one-shot operation, worth flagging in a runbook so an operator doesn't assume rollback-safety.
- **M-T5. CLAUDE.md migration count is stale.** CLAUDE.md says "000001–000029"; actual count is 000001–000038. Fix doc.

---

## 4. LOW findings (summary — see scratchpad sources for file:line detail)

Backend: `broker.onDrop` invoked under write lock; no-op `subtle.ConstantTimeCompare` in token path; `fmt.Sprintf`-spliced `WHERE` clauses in manifest context (not an injection vector today); oversized files (`discovery_mesh.go` 2105 LOC, `engineer/service.go` 1672, `strategic/service.go` 1623, `taste/service.go` 1384, `app/app.go` 1359); `Publish` holds a write lock across all subscriber sends.

Frontend: 22 `react-hooks/exhaustive-deps` warnings — all stem from `const items = data?.items ?? []` passed to deps; one `window.setTimeout` without cleanup on token-copy toast; operator action regions lack `role="status"` / `aria-live` for screen-reader announcement of long-running admin actions; action buttons missing `aria-label`.

Tests/CI: workflow action-version drift (`test.yml` v4/v5 vs `e2e.yml` v5/v6); CI runs `go vet` + `gofmt` directly rather than `make lint`; no `govulncheck` or `npm audit` scheduled.

---

## 5. Build/test metrics

| Signal                          | Value                                                              |
|---------------------------------|--------------------------------------------------------------------|
| `go build ./...`                | PASS                                                               |
| `go vet ./...`                  | PASS                                                               |
| `go test ./... -short`          | 42/42 packages pass; 4 packages have no `*_test.go`                 |
| Slowest package                 | `internal/providers` ~16.9 s                                        |
| TODO/FIXME in Go sources        | 0 (two markers live in docs: engineer-critic-harness-plan.md and the web lockfile) |
| Non-test Go LOC under audit     | 60,324                                                             |
| Top-5 largest Go files (LOC)    | discovery_mesh.go 2105, engineer/service.go 1672, strategic/service.go 1623, taste/service.go 1384, app/app.go 1359 |
| `npm run lint` (web)            | PASS — 0 errors, 22 warnings                                        |
| `npx vitest run` (web)          | PASS — 91/91 tests, 27/27 files                                     |
| `any` / `<any>` / `as any` in `web/src` | 0                                                           |
| `as unknown` casts in `web/src` | 3 (manifest payload widening, intentional)                          |
| Migrations                      | 000001–000038, 38 up + 38 down, contiguous                          |
| Branches                        | current `claude/happy-franklin-e757h1`                              |

---

## 6. Suggested follow-ups (ranked)

1. **Fix proposal approval buttons** (F1). Wire `onClick` + `type="button"` + a review-decision mutation. Highest user-visible impact, smallest patch.
2. **Fix compute-provider data races and mutex misuse** (B1 / B2 / B3). Introduce a per-`run` mutex or a `copyUnderLock` helper; move `syncOutputs` outside the critical section.
3. **Repair `context.WithTimeout` cancel plumbing in `LocalPythonProvider.LaunchRun`** (B4).
4. **Add a backend DB-integration CI job** (T1). The pgvector service container is already proven out in `e2e.yml`; copy the setup.
5. **Boot-time guard for admin-token misconfiguration** (M-B2) — WARN or hard-fail when the middleware would be skipped while DB admin tokens exist.
6. **Introduce zod schemas for the dashboard, experiment-header, and proposals-page fetches** (M-F1, M-F2) — the schemas largely already exist; this is a routing change, not new code.
7. **Add `.down.sql` reversibility and `migrate.sh audit` to CI** (M-T3). Catch broken downs before an outage asks for one.
8. **Backfill tests for `internal/ingest` and `internal/postgres`** (M-T1, M-T2).
9. **Update CLAUDE.md's migration-count line** (M-T5) and note that `000003` is destructive.

---

## 7. Proposed major feature — Engineer v2 session reconciler + supervisor rehydration on boot

**Problem.** `internal/engineer2/dispatcher.go` holds live sessions in a per-process `inFlight` map. Nothing in `internal/app/app.go` scans `engineer_sessions` for rows with `status in ('running','awaiting_review','awaiting_full_run','blocked')` at startup. If the backend restarts — deploy, OOM, operator cycling `make run` — the OpenCode daemon stays alive but nothing re-subscribes to its SSE stream, nothing re-arms post-run critic routing, and the DB row sits in `running` forever. The operator readiness runbook already lists "stuck session triage" step 4 as a manual workaround ("cancel the experiment or disable v2 temporarily"); that step is a hole where a feature should be.

**Why now.** Engineer v2 is default-on (`ENGINEER_SESSIONS_ENABLED=true`), slices 4a/4b/4c just landed, failure diagnostics shipped last week, and the sessions UI is live. The team is cycling the backend constantly during this phase — this is the single most impactful reliability hole in the stage currently under heavy development, and no in-flight slice duplicates the work.

**Scope — files and interfaces that change.**

- `internal/research/engineer_contracts.go` — extend `ListEngineerSessions` with a status filter; add `GetEngineerSessionRuntime(ctx, sessionID) → {opencode_session_id, directory, iteration cursor}`; add a `LastIngestedMessageID` column on `engineer_iterations` (one migration, 000039).
- `internal/opencode/client.go` — add `AttachSession(ctx, sessionID, directory)` plus a resumable SSE reader on `EventSubscriber` that starts from the last `message.updated` id the DB saw. Today the client only exposes `CreateSession` / `Prompt` / `Abort`.
- `internal/engineer2/supervisor.go` — split "start" from "attach": factor out the loop body so it can run against a pre-existing opencode session keyed by the DB iteration cursor rather than a fresh prompt.
- `internal/engineer2/dispatcher.go` — add `Dispatcher.Reconcile(ctx context.Context) error` that walks non-terminal sessions, rebuilds a `*Session`, invokes `SessionSupervisor.Run` in attach mode, repopulates `inFlight`, and marks truly abandoned rows as `failed/failure_class=supervisor_lost` with `recommended_operator_action=rerun` so the existing failure-diagnostics UX keeps working.
- `internal/engineer2/post_run_supervisor.go` — resubscribe to the post-run queue for rows found in `awaiting_full_run` so the Critic re-runs if the compute run finished during downtime.
- `internal/app/app.go` — call `dispatcher.Reconcile(ctx)` after `engineerRuntime` starts and before background jobs begin; respect a new `ENGINEER_RECONCILE_ON_BOOT` toggle in `internal/config/` (default on).

**Milestones (1 engineer, ~4–6 days total).**

1. Store support + status filter + iteration-cursor column (one additive migration). Covers "what should I resume and where did ingest leave off?"
2. Attach-and-resume path in opencode + supervisor. New `AttachSession` on `opencode.Client`, new `OpenEventStreamFrom(ctx, sessionID, cursor)` on `EventSubscriber`, refactor `Supervisor.Run` into `startNewSession` / `attachExisting`. Acceptance: `supervisor_test.go::TestResumeFromCursor`.
3. Dispatcher reconcile loop + app wiring + failure classification. Terminal transition for opencode-side missing sessions marks the row failed with `failure_class="supervisor_lost"` so the existing diagnostics UI stays applicable. Acceptance: `internal/engineer2/e2e_test.go::TestReconcileRecoversRunning` using the mock analysis + mock opencode client.

**No operator-UI changes required** — the existing `/engineer-sessions` dashboard already renders anything the reconciler produces.

---

## 8. Items the audit did not cover

- Python workers under `/workers/` — not reviewed in depth.
- No repeat-run flake sampling of `go test` or vitest.
- No `govulncheck` or `npm audit` sweep.
- No manual Playwright e2e run.
- Operator-UI accessibility was spot-checked, not formally scored.
- The large design docs at the repo root (spec, implementation plan, technical design, engineer-critic plan) were only skimmed for context.
