# AutoLab Daily Audit — 2026-10-02

- **Branch**: `claude/happy-franklin-zo7wkr` (clean, in sync with `origin/main`)
- **Last commit on `main`**: `a1afd1e` (merge of PR #14 engineer-v2 slice4c-signal-lifecycle)
- **Scope**: full repo code review across backend Go, React/TypeScript frontend, SQL migrations + stores, CI/dev-infra/docs
- **Method**: four parallel subagents, one per surface; synthesized here

---

## 1. Overall Health

The tree is in good shape operationally: `go vet`, `go build`, `gofmt`, and `tsc --noEmit` are all clean; `go test ./... -short` passes all 44 packages in ~15 s; CI (test + e2e workflows) is wired on every PR; `make setup-dev` is idempotent and dependency scripts exist. There are **no open `TODO/FIXME/XXX/HACK` markers in `internal/`**.

Risk is concentrated in three themes rather than any one blocker:

1. **Concurrency / cancellation hygiene** in the compute providers and the `engineer2` dispatcher — unlocked reads of mutex-protected fields, a defused `context.WithTimeout` cancel, a request `ctx` dropped on dispatch, an unbounded `process.Wait`.
2. **Frontend ↔ backend contract drift** — three missing enum values, three nullable schemas that reject `null`, `GET /api/v1/prompt-versions` leaking PascalCase, list endpoints bypassing zod entirely. Same shape of bug the 2026-04-17 QA cycle already caught once.
3. **Stale documentation / stale fixtures** — CLAUDE.md still references "migrations 000001–000029" (actually 000038), `scripts/seed.sql` has no fixtures for engineer-sessions / critic-reviews / council-votes added since migration 000020.

Nothing in this audit is `P1`; the top items are `P2`.

---

## 2. Correctness / Bugs (concrete, file:line)

### Backend (highest-impact)

- `internal/engineer/template.go:27-32` — template loader resolves paths via `runtime.Caller(0)`, so any production binary moved off its build host cannot find a template. **P2** for anyone running `make dispatch` from a shipped binary.
- `internal/providers/local_python.go:106-115` — `cancel()` from `context.WithTimeout` is only deferred on the error path; happy-path exits via `_ = cancel` and leak the timer.
- `internal/providers/local_python.go:157-203` and `internal/providers/modal.go:317-352` — `GetRun` reads `run.status`, `run.cancelRequested`, `run.failureSummary`, etc. **without the mutex**, while `waitForCompletion` writes them under the lock. Data race.
- `internal/providers/modal.go:462-485` — `waitForCompletion` holds `c.mu` across `syncOutputs` (four remote sandbox file reads). Every concurrent `GetRun` / `CancelRun` stalls globally.
- `internal/providers/modal.go:459` — `run.process.Wait(context.Background())` is unbounded; a stuck sandbox pins the goroutine forever.
- `internal/engineer2/dispatcher.go:326-343` — `runSupervisedSession` explicitly drops the request ctx (`_ = ctx`) and uses `context.WithCancel(context.Background())`. Operator cancellation on `/admin/engineer/dispatch` cannot stop the launched session.
- `internal/engineer2/dispatcher.go:310-343` — `reserveExperiment` installs a `cancel: func(){}` placeholder; if `Stop` runs between reserve and overwrite, the no-op wins.
- `internal/engineer2/session.go:634-642` — `ObserveTurn` discards `tokensIn, tokensOut` parameters; budget accounting under-reports usage.
- `internal/automation/discovery.go:156-275` — every stage aborts the whole cycle on first error; one flaky arXiv call skips scout → architect → engineer-sync → chronicler → memory for the interval.
- `internal/automation/discovery.go:88` — `manifestRebuild` injected as a required dependency but `runCycle` never invokes it.
- `internal/research/operator_tokens.go:157-159` — `ValidateOperatorToken` returns `("", false)` on any DB error; the middleware silently falls through to env comparison. Tokens appear to "stop working" during transient outages with no error path.
- `internal/engineer/service.go:502-504`, `internal/api/operator_control.go:159, 223-226, 490`, `internal/api/handlers_experiments.go:263, 308` — error dispatch via `strings.Contains(err.Error(), <literal>)`. Rewording any downstream error silently breaks a branch. Promote to sentinel errors.
- `internal/api/handlers.go:101-108` — chain of `any(x).(taste.Comparator)` type assertions with the `ok` discarded; a nil backfiller crashes the first caller.
- `internal/engineer2/post_run_supervisor.go:266-269` — `fmt.Sprintf` with no format args (dead `%` or missing).

### Frontend (highest-impact)

- `web/src/lib/schemas/jobs.ts:7-24` — `WorkflowKindSchema` enumerates 22 kinds but backend emits `critic_review`, `engineer_session`, `engineer_iteration` (`internal/engineer2/post_run_supervisor.go:33`, `supervisor.go:306`, `session.go:169`, `session.go:758`). Any such job breaks `fetchApiParsed(..., JobDetailSchema)` on `web/src/routes/jobs/$jobId.tsx:159`.
- `internal/research/store_versions.go:25-34` — `PromptVersion` has no `json` struct tags, so `GET /api/v1/prompt-versions` streams `{"ID","Name","Role",...}` PascalCase. Frontend papers over it with a per-route shim (`web/src/routes/llm/index.tsx:39-48`); no zod, no `fetchApiParsed`.
- `web/src/lib/schemas/audit.ts:10`, `web/src/lib/schemas/artifacts.ts:11`, `web/src/lib/schemas/experiments.ts:29-30` — three fields are `.optional()` but server emits `null` (payload / metadata / metrics / provider_metadata). Should be `.nullable().optional()`. `internal/api/handlers_experiments.go:195-196` has no `omitempty`.
- `web/src/lib/use-cursor-query.ts:17-21` — `useCursorQuery` calls `fetchApi` directly, so `/jobs`, `/artifacts`, `/audit`, `/llm` list payloads are **unvalidated** at the boundary. This hides the enum/null drift above.
- `web/src/routes/dashboard/index.tsx:56-85` — every dashboard query uses `fetchApi`; `ControlPlaneOverviewSchema` exists but is unused.
- `web/src/routes/dashboard/index.tsx:273` — casts experiment status (`active`, `completed`) to `JobStatus`; `StatusDot` falls to its grey default and operators see no distinction.
- `web/src/lib/schemas/search.ts:12-19` — `WorkflowKindValues` has only 6 kinds; the `/jobs` URL filter dropdown cannot target `scout_source_scan`, `architect_thread_plan`, `taste_*`, etc.
- `web/src/lib/use-engineer-session.ts` — relies on 5 s `refetchInterval` with no `useLiveSubscription` on `experiments`/`jobs`/`audit`, so live events don't drive the engineer-sessions page.
- `cd web && npm run lint` fails with `Cannot find package '@eslint/js'`. CI runs it from `npm ci`, so this is a local-only breakage, but the dependency should be explicit in `web/package.json`.

### Schema / data model

- `migrations/000001_initial.up.sql:289-310` — `provider_configs` and `budget_policies` have zero references anywhere under `internal/` (grep: 0 hits). Dead or forgotten.
- `experiments.workspace_path` + `experiments.workspace_git_root` (000034) and `experiment_runs.workspace_uri` (000012) duplicate the same concept across tables; unclear owner.
- `idx_manifests_scope_thread_version_unique` is created in 000011, dropped in 000018, recreated in 000027's **down**, dropped again in 000027's **up**. Any mixed up/down sequence is fragile.
- `scripts/seed.sql` TRUNCATE+INSERTs 23 tables but omits every operator-visible kind added since migration 000020: `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `council_escalations`, `council_votes`, `thread_program_plans`, `thread_backlog_items`, `scout_evidence`, `research_item_observations`, `discovery_direction_plans`, and most `taste_*` tables. The Engineer v2 UI renders empty against a fresh `make seed`.

### Migration hygiene

- Enum-check churn: `workflow_runs_workflow_kind_check` is `DROP+ADD`-ed in 000015, 000016, 000018, 000019, 000020, 000021, 000026, 000028, 000031 — **nine times**. `proposals_status_check` four times, `prompt_versions_role_check` four times. Every change briefly blocks writers and is easy to desync between up and down. Consolidate into a lookup table or Postgres `DOMAIN`.
- Zero migrations use `CREATE INDEX CONCURRENTLY`. Fine on an empty dev DB; every new index on `audit_events`/`llm_runs`/`workflow_runs`/`experiment_runs` will take `ACCESS EXCLUSIVE` once prod has data.
- `migrations/000003_source_document_identity.up.sql:3-7` and `migrations/000038_git_artifact_kinds.down.sql:3-4` are destructive (`DELETE FROM …`) without snapshot paths.

### Hot-path query gaps

- `audit_events` indexes only `(event_type, created_at DESC)`. `ListAuditEvents` orders by `created_at DESC, id DESC`; unfiltered pages seq-scan. No index on `actor_kind`, `target_id`, or `target_kind`.
- `llm_runs` has only `idx_llm_runs_created_at`. `ListLLMRuns` filters on `model_provider`, `model_name`, `status`, plus joined `pv.role` / `wr.workflow_kind` — none indexed.
- `experiment_runs` has no `(status, updated_at)` index despite the overview filter `status IN (...) AND updated_at >= NOW() - '24 hours'`.
- `COALESCE(column,'') = $N` in `internal/research/operator_control.go:463, 467` defeats any future index on `pv.role` / `wr.workflow_kind`.
- `internal/research/store_memory.go:164, 168` — pgvector `vector_cosine_ops` + `<=>` are correct, but `migrations/000001_initial.up.sql:329-330` creates the ivfflat index with **no `WITH (lists = …)`**; pgvector default is very small and recall degrades fast. Also no `idx_memory_chunks_source_document_id` despite the FK column.

---

## 3. Architecture Concerns

- **`internal/research` is 18k+ LOC in a flat package.** `discovery_mesh.go` (2105), `manifest_context.go` (1314), `taste_build4.go` (1207), `taste_calibration.go` (1162), `strategic_council.go` (1153), `thread_programs.go` (1142). Every change recompiles 28 non-test files and services depend on a single fat `*research.Store` instead of the narrow interfaces modeled in `engineer2`.
- **`internal/engineer` and `internal/engineer2` live in parallel.** `internal/automation/discovery.go:241-255` branches on which dispatcher exists; `engineer/service.go` is 1672 LOC. No cutover plan or kill-switch is visible for the legacy path.
- **`api.NewHandler` takes 23 positional dependencies** (`internal/api/handlers.go:74-100`). A `Deps` struct would halve that surface.
- **Broker publish holds write lock across callback** — `internal/live/broker.go:188-203` runs `b.onDrop` under `b.mu`; any logger / metric that re-enters the broker risks deadlock.
- **Admin middleware wiring**: `internal/httpserver/router.go:194-197` installs the gate only when `OPERATOR_ADMIN_TOKEN` is non-empty. Documented, but a new deployment can open every admin write by accident. Consider failing-closed by default and requiring an explicit `ADMIN_OPEN=true` for the legacy test path.

---

## 4. Security

- Env-fallback-off = open admin (as above). Flip to fail-closed.
- Workspace path construction (`internal/engineer/workspace.go:72`) and template name (`internal/engineer/template.go:32`) concatenate directly into `filepath.Join` without the `validateIDSegment` helper that already exists at `internal/workspace/paths.go:66-82`. Trusted inputs today; no defense-in-depth.
- Operator-token DB-error swallow (above) is both a correctness and an attribution bug.
- CORS pinned to localhost in `internal/httpserver/router.go:83-97` is fine for dev; prod deployment needs re-tuning.
- No raw SQL injection found. Every `fmt.Sprintf` into SQL interpolates fixed column names or `$N` placeholders; user data goes through `args`.

---

## 5. CI / Build / Dev Experience

- **CI gaps**: no `-race` on `go test` (concurrency-heavy codebase), no `-coverprofile`, no `govulncheck`, no `npm audit`, no `trivy`, no Dependabot config. `web/` has no `npm run build` step outside e2e. Integration tests (`internal/integration/`) are permanently skipped (gated on `AUTOLAB_RUN_DB_INTEGRATION=1`, which no job sets).
- **Recent CI churn** suggests Playwright flakiness: `4d7f69f ci: disable e2e video for system chrome`, `19dc469 ci: disable engineer sessions in generic e2e`, `2622c0c ci: run e2e against system chrome`, `e2d4045 ci: use playwright chromium headless shell`, `bf5258f ci: stabilize playwright e2e install`. Nothing currently disabled, but engineer-sessions coverage is intentionally off in e2e.
- **Smoke tests nowhere in CI**: `make smoke-live-planning` and `make smoke-engineer2` only run manually.

---

## 6. Documentation

- `CLAUDE.md` says "Sequential numbered SQL migrations (currently 000001–000029)"; actual range is **000001–000038**. The paragraph on migration 000029 also fails to mention 000030-operator_tokens, 000031-engineer_sessions, 000032-engineer_iterations, 000033-critic_reviews, 000034-experiments_workspace, 000035-experiment_runs_git_iteration, 000036-proposals_success_criteria, 000037-engineer_tool_calls, 000038-git_artifact_kinds. Low-effort refresh.
- `AGENTS.md` is a Codex-targeted mirror and will have drifted alongside CLAUDE.md.
- Top-level has four long planning docs (`automated-research-lab-implementation-plan.md`, `engineer-critic-harness-design.md`, `engineer-critic-harness-plan.md`, `operator-qa-report-2026-04-17.md`) that would be at home under `docs/archive/`.
- No `web/.env.example`; `setup-dev.sh` only writes `VITE_OPERATOR_TOKEN`. Operators discover `VITE_API_BASE_URL` and friends from code.

---

## 7. Test Coverage Gaps

- `internal/research` (biggest gap) — `discovery_mesh.go`, `manifest_context.go`, `taste_build4.go`, `taste_calibration.go`, `strategic_council.go`, `thread_programs.go` have **no companion `_test.go`**. Where tests exist, they are small (≤3 funcs each).
- `internal/ingest` — zero test files in `internal/ingest/` itself (only `internal/ingest/arxiv/` has one).
- `internal/postgres` — zero tests.
- `internal/chronicler` (2), `internal/jobs` (2), `internal/memory` (2), `internal/critic` (2), `internal/confidence` (1) — low function counts for pipeline-stage packages.
- `internal/engineer/service.go` (1672 LOC) — the Modal→local_python fallback matrix, `retryPendingLaunch`, and `recordRunFailure` are lightly exercised.
- `internal/providers/modal.go` (674 LOC) has a 93-line test; concurrency hot paths are not stress-tested.
- `web/src/routes/admin-tokens/index.tsx` — no test; this page issues and revokes operator tokens.
- `web/src/routes/engineer-sessions/$sessionId.tsx` — no test; every other `$paramId.tsx` has one.
- `fetchApiParsed` contract-violation handling is itself untested, and 18 of 22 web tests are 38–60 line render-smoke.

---

## 8. Top-Priority Recommendations

1. **Fix compute-provider concurrency** (`modal.go`, `local_python.go`): snapshot `runState` under the lock, move remote IO outside the lock, deadline on `process.Wait`, defer `cancel()` on happy path. Low diff, directly protects against drift that is already racy today.
2. **Universal `fetchApiParsed` on list endpoints** — change `useCursorQuery` to accept and apply a schema; add zod to the dashboard; align the enum values (`WorkflowKindSchema`/`WorkflowKindValues`). Add `json` struct tags to `research.PromptVersion`. This single workstream closes the entire schema-drift family in one pass.
3. **Replace `strings.Contains(err.Error(), …)` with sentinel errors** across `engineer/service.go`, `api/operator_control.go`, `api/handlers_experiments.go`. Promote `ErrNoActiveRun`, `ErrNoManifestScope`, etc. to typed values in their origin packages.
4. **Backfill `scripts/seed.sql`** for every operator-visible kind added since 000020. Add the row counts to the final `UNION ALL` so missing fixtures are visible in `make seed` output.
5. **Add targeted indexes** for `audit_events (created_at DESC, id DESC)`, `audit_events (actor_kind, created_at DESC)`, `llm_runs (model_provider, created_at DESC)`, `experiment_runs (status, updated_at DESC)`, `discovery_entries (created_at DESC)`. Create them `CONCURRENTLY` and comment the migration explicitly.
6. **Harden CI**: add `-race`, `-coverprofile`, `govulncheck`, `npm audit`, and un-skip at least one `internal/integration` run against the Postgres service the e2e workflow already stands up.
7. **Refresh CLAUDE.md's migration section** and move the four stale planning docs into `docs/archive/`.
8. **Fail-closed admin middleware**: inverse of the current wiring. `OPERATOR_ADMIN_TOKEN` must be set, or admin writes return `503 admin_token_not_configured` (which is already what the README promises).

---

## 9. Suggested Major Feature — "Contract-first API" with generated types

Across the four audits, the single most repeated failure mode is **frontend–backend contract drift**. This cycle alone surfaces: three missing `WorkflowKindSchema` enum values; three nullable/non-nullable mismatches; a PascalCase JSON leak from the `prompt-versions` endpoint; four pages whose list endpoints bypass zod entirely; a stale `WorkflowKindValues` enum in the router filter; the dashboard casting experiment statuses to the wrong union; and historical context: the 2026-04-17 QA cycle fixed the same shape of bug in `proposals.ts`. The root cause is the same every time: the Go struct and the TypeScript zod schema are maintained by hand on both sides of the wire.

### Proposal: `internal/api/schema` + a build step that emits typed TS

Introduce a thin "contract-first" layer. The practical minimum:

1. **One generator**. `go run ./cmd/schemagen` reads a hand-written OpenAPI-ish spec at `internal/api/schema/openapi.yaml` (or walks tagged Go request/response types with reflection) and emits two artifacts:
   - `internal/api/schema/validate.go` — compile-time-asserted Go wrappers around handler returns so a missing `json:"..."` tag or an `omitempty` typo breaks `go build`.
   - `web/src/lib/schemas/_generated.ts` — one zod schema per response type, plus the inferred TS types. Hand-written schemas in `web/src/lib/schemas/*.ts` either disappear or compose from the generated base.
2. **One CI check**. `make schema-check` runs the generator and `git diff --exit-code`; a drift between Go handlers and `_generated.ts` fails PR.
3. **One cutover order**. Start with the three "greenfield" new modules that haven't yet accumulated drift (`engineer2`, `critic`, `operator_tokens`); the rest migrate at convenience without a flag day. Hand-written zod schemas remain legal until each endpoint is converted.

### Why this is the right shape of improvement to pick now

- **It addresses the dominant bug class, not a single bug.** Four pages' worth of bugs listed above collapse into one systemic fix.
- **It is incremental.** Each endpoint flips independently; there is no all-at-once migration.
- **The infrastructure already favors it.** The frontend has `fetchApiParsed`; the Go side has `writeError` and typed `ControlPlaneMetrics`/`ControlPlaneOverview` structs. The pieces are already shaped like a contract.
- **It compounds with items #2 and #6 above.** The universal `fetchApiParsed` push and the CI contract check are the same workstream.
- **Alternative major features (per-request Operator Inspector; carving up `internal/research`; v1-to-v2 engineer cutover) are each strictly larger and higher-risk than this.** They are the right next steps _after_ a schema contract exists; without one, each of them would introduce new drift surfaces of its own.

### Rough-order estimate

- Spec + generator skeleton (reflection on tagged structs): ~2 days.
- Convert `jobs`, `experiments`, `audit`, `artifacts`, `prompt-versions`, `control-plane/overview`: ~2 days each (handler + schema diff).
- CI check + docs: half a day.
- Total: 2–3 engineer-weeks to drive the frontend bug class to zero and prevent regressions.

---

## Appendix — Methodology

- Four parallel review agents: backend Go, frontend React, DB + migrations, CI / dev-infra / docs.
- Each ran `go vet`, `go build`, `gofmt -d`, `go test ./... -short`, `tsc --noEmit`, and read-only grep. No source files were modified during the audit.
- Every claim in sections 2 through 7 is anchored to a file:line reference pulled from a specific agent's report; see the subagent transcripts for the underlying evidence.
