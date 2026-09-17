# AutoLab Daily Audit Report — 2026-09-17

**Repo:** `github.com/Hrishnugg/AutoLab`
**Branch under audit:** `main` (via working branch `claude/happy-franklin-2kvtmc`)
**Head commit:** `a1afd1e` (Merge PR #14 — engineer-v2 slice4c signal lifecycle, 2026-06-08)
**Method:** four parallel subagent passes (backend Go, frontend React, DB / migrations, security), each spot-checking a distinct slice of ~74k LOC of Go plus the `web/` operator UI. No files were modified.

---

## Scope

The pipeline covers ingest → scout → architect → reviewer/council → engineer/engineer2 → chronicler → manifests, with an operator UI over WebSocket-driven cache invalidation. This audit sampled:

- Every top-level `internal/*` package for surface-level correctness, concurrency, and error handling.
- Migrations 000030–000038 for schema drift, index coverage, and reversibility.
- `web/src/routes/**` and `web/src/lib/**` for contract fidelity, auth-header discipline, WS churn, and destructive-action guards.
- The full admin surface for auth-gate holes, secret leakage, SSRF, and injection.

## Severity Legend

- **P1** — critical: exploitable RCE / unauthenticated privileged action / silent data loss.
- **P2** — high: real correctness or security defect; likely to bite production.
- **P3** — medium: latent hazard, unbounded resource use, or ops footgun.
- **P4** — low: nit, drift, or documentation issue.

---

## Cross-Cutting Summary

Overall the codebase is in **good structural health**. Provider injection is disciplined, the `writeError` envelope is used consistently, `pgx` parameterization is universal (I found no `fmt.Sprintf` into SQL), operator-token storage matches the sha256+prefix contract, and the live broker plus TTL-invalidation cache do what they claim. The two `engineer2` slices landed in April–June 2026 are the most active area of change, and correspondingly the newest surface area for defects.

The **highest-severity issues cluster in one place**: the LLM → engineer → compute pipeline gives model-produced JSON too much authority over the host. `RunSpec.Command` flows verbatim into `exec.CommandContext` with no allow-list, and `EntrypointEnv` is merged into the subprocess environment unfiltered — a single prompt-injected Architect turns into local RCE with `OPENAI_API_KEY`, `MODAL_TOKEN_SECRET`, `OPERATOR_ADMIN_TOKEN`, and DB creds all sitting in the inherited env. Compounding this, admin authentication is **fail-open by default**: if `OPERATOR_ADMIN_TOKEN` is unset the middleware is never installed, so `POST /admin/tokens` (issue new operator tokens), `POST /admin/engineer/dispatch`, and every experiment cancel/pause/rerun endpoint are world-callable.

The **second cluster is background-subsystem hygiene**: the local_python / modal compute providers have real data races on their run maps, hold every run ever launched in-memory (no eviction), and use `context.Background()` for long waits so shutdown cannot cancel them. The engineer sync loop returns on the first bad candidate in a batch, so one malformed row wedges the whole tick.

The **third cluster is fixture and schema drift on the newer engineer2 tables**: `scripts/seed.sql` has fallen behind migrations 30/31/34/36/37, several FK columns are unindexed on the chronicler hot path, and the artifact unique key does not include `iteration` — collisions overwrite prior per-iteration git artifacts silently.

The **frontend is maturing well** — zod is enforced on most routes and the WS broker throttles/reconnects sensibly — but destructive operator actions (cancel experiment, revoke token) ship with **no confirmation**, and `/admin/tokens` has **no nav link**, so the operator-token program is effectively hidden. The dashboard, reports, and experiment detail side-fetches still bypass `fetchApiParsed`, defeating the schema safety net that exists elsewhere.

Nothing here is a fire drill *today* on a private local deployment, but any migration to a shared or public network requires the security items to be fixed first.

---

## Findings

### Security (from the security-posture pass)

| # | Sev | File / Anchor | Defect |
|---|-----|---------------|--------|
| S1 | **P1** | `internal/engineer/policy.go:42-128` + `internal/engineer/spec.go:82-85` + `internal/providers/local_python.go:99-124` | `RunSpec.Command` is set from LLM `estimate.Command` verbatim and executed via `exec.CommandContext`. `validateRunSpec` enforces CPU/memory/budget/image but never inspects `Command`. Prompt-injected Architect ⇒ local RCE with full inherited env. |
| S2 | **P1** | `internal/httpserver/router.go:194-197` | `if adminToken != "" { r.Use(requireAdminToken(...)) }`. Unset env ⇒ middleware never installed ⇒ every `/admin/*` route (including token issuance) is unauthenticated. |
| S3 | **P2** | `internal/engineer/workspace.go:113-115` + `internal/providers/local_python.go:121-124` | LLM-supplied `EntrypointEnv` merged into subprocess `Env` after `os.Environ()`. Attacker can set `LD_PRELOAD`, `PYTHONPATH`, or shadow keys. Escalates independent of S1. |
| S4 | **P2** | `internal/httpserver/router.go:114` + `internal/api/live.go:15-30,134-146` | `/api/v1/ws` mounted outside every auth wrapper; origin check only. Any localhost origin can subscribe to all 16 topics. |
| S5 | **P3** | `internal/httpserver/router.go:83-97` | CORS `AllowOriginFunc` trusts every localhost port with `AllowCredentials:true`. `X-Operator-Token` is not in `AllowedHeaders` today (accidental CSRF shield), but the next contributor who unblocks it will silently open the whole admin plane to any localhost origin. |
| S6 | **P3** | `internal/fulltext/service.go:180-206,233-252` | `downloadPDF` fetches `pdf_url` from `research_items.metadata_json` with no scheme/host allow-list ⇒ SSRF to `169.254.169.254` or back to `localhost:8080/admin/*` (compounded by S2). |
| S7 | **P3** | `internal/httpserver/router.go:179` + `internal/api/handlers_admin.go:33-63` | `POST /api/v1/client-errors` decodes JSON without `MaxBytesReader`, then runs 5 regex passes over the body. Cheap DoS/memory-blow. |
| S8 | **P4** | `internal/httpserver/router.go:180-181` | `/api/v1/admin/{metrics,live-stats}` sit outside the admin group — recon (LLM mix, spend, latency) is fully public. |
| S9 | **P4** | `internal/workspace/scaffolder.go:147-153`, `internal/engineer2/review_builder.go:60-65` | `git tag/diff/show` invocations without `--` sentinel. Not exploitable today (server-computed values), but any future user-derived input becomes a git flag. |
| S10 | **P4** | `internal/api/handlers_admin.go:70-93` | `redactSecrets` matches on field names only — a bare `sk-proj-…` or `ghp_…` in a rendered error message reaches the log unredacted. |
| S11 | **P4** | `internal/api/auth_validator.go:20-41` | Env-token fallback still does the DB round-trip first — weak timing oracle distinguishing env vs. DB tokens. |

### Backend Go (from the backend pass)

| # | Sev | File / Anchor | Defect |
|---|-----|---------------|--------|
| B1 | **P2** | `internal/providers/local_python.go:106-115` | `context.WithTimeout` cancel captured in a `defer func(){ if err != nil { cancel() } }()`; the referenced `err` is shadowed by later `if err := cmd.Start()...`. Cancel is never called; timer leaks. `go vet lostcancel` would fire. |
| B2 | **P2** | `internal/providers/local_python.go:157-223`, `internal/providers/modal.go:317-368` | `GetRun`/`CancelRun` read `run.status`, `run.startedAt`, `run.finishedAt`, `run.cancelRequested`, `run.spec.*` without holding the run's mutex; `waitForCompletion` writes them under lock. Race detector will fire under normal sync traffic. |
| B3 | **P2** | `internal/providers/modal.go:459,495` | `waitForCompletion` and `syncOutputs` use `context.Background()` — shutdown cannot cancel a hung Modal sandbox. |
| B4 | **P2** | `internal/providers/modal.go:294-296`, `internal/providers/local_python.go:140-142` | Provider `runs` map never evicts. Every launched run's `MaterializedRunSpec` (workspace path, command, env) lives forever ⇒ memory leak in weeks. |
| B5 | **P2** | `internal/live/broker.go:183-203` | `Publish` holds the write lock across the entire fanout **and** calls the drop-handler under the lock. Any drop-handler that touches the broker deadlocks. Benign today (only `slog.Debug`), but a latent trap. |
| B6 | **P2** | `internal/engineer/workspace.go:268-306` | `copyDir` uses `defer file.Close()` inside a `filepath.WalkDir` closure — defers execute at the outer function return, not per-file. A 5k-file template ≈ 10k open FDs before any close ⇒ hits default Linux ulimits. |
| B7 | **P3** | `internal/jobs/manager.go:96-113,468-500` | Non-persisted `Submit` path keeps every job in `m.jobs` with no eviction, runs closures under `context.Background()` (so shutdown cannot cancel), and prepends via `append([]string{id}, m.order...)` (O(N) per submit). |
| B8 | **P3** | `internal/engineer/service.go:242-269,293-427` | `Dispatch` and `Sync` return on the first candidate error. One misconfigured provider or one malformed row halts the whole tick and blocks downstream stages. Only `ErrProviderRunNotFound` is treated recoverably. |
| B9 | **P3** | `internal/automation/discovery.go:149-303` | `runCycle` is one long serial pipeline on a `time.Ticker` with no per-stage timeout. A stuck LLM in council wedges the whole loop indefinitely with no alert. |
| B10 | **P4** | `internal/cache/ttl.go:33-70` | `SingleValue.Get` returns `(stale c.value, freshErr)` to followers when the leader errors; `loadErr` is not cleared on next success. Semantics are surprising and undocumented. |
| B11 | **P4** | `internal/api/handlers_jobs.go:26-31` | In-memory jobs branch returns `{items}` only; DB branch returns `{items, next_cursor}`. Frontend zod schema assumes the DB branch — dev/test fallback will fail schema parse. |
| B12 | **P4** | `internal/providers/anthropic_analysis.go:404-407` | `RequestPayload = cloneMap(body)` persists the entire LLM request (including base64 PDFs) into `llm_runs.request_payload` forever. |
| — | test-gap | multiple | `internal/ingest/service.go` and `internal/postgres/` have **zero unit tests**; `internal/scout/service.go` (1079 LOC), `internal/discoverymesh/service.go` (1162 LOC), and `internal/engineer/service.go` (1670 LOC) have only shallow constructor / happy-path coverage. 16 of 21 `internal/api/handlers_*.go` files have no test. |

### Frontend (from the web pass)

| # | Sev | File / Anchor | Defect |
|---|-----|---------------|--------|
| F1 | **P2** | `web/src/routes/experiments/$experimentId.tsx:337-344` | Experiment **Cancel / Rerun / Sync** all fire on single click. No confirm dialog. Fat-finger aborts a live run. |
| F2 | **P2** | `web/src/routes/admin-tokens/index.tsx:204-211` | Token **Revoke** is one-click and irreversible — the raw token is only shown once, so a misclick locks out an operator. |
| F3 | **P2** | `web/src/router.tsx:224-228` vs. `web/src/components/layout/nav-bar.tsx:21-52` | `/admin/tokens` is routable but has **no nav-bar entry**. Operators must hand-type the URL, undermining the whole per-operator-token program. |
| F4 | **P3** | `web/src/routes/dashboard/index.tsx:56`, `routes/manifests/index.tsx:40`, `routes/council/index.tsx:68` | `ControlPlaneOverviewSchema` exists but no caller runs it — the three consumers use `fetchApi<T>` (compile-time cast only). Silent Go-side rename/removal breaks the dashboard with no zod signal. |
| F5 | **P3** | `web/src/routes/dashboard/index.tsx:66,77,85`, `routes/experiments/$experimentId.tsx:114-125` | `/reports`, `/experiments/{id}`, `/proposals/{id}`, `/threads/{id}` all use `fetchApi<T>` — same shape-drift risk as F4. `.optional()` fields in `web/src/lib/schemas/experiments.ts:29-30` don't accept `null` — a valid `json.RawMessage` result. |
| F6 | **P3** | `web/src/lib/use-engineer-session.ts:36` | `refetchInterval: 5s` runs unconditionally on the sessions list — regardless of session status or page focus. Duplicates the WS invalidation and drives 12 rpm/tab. |
| F7 | **P3** | `web/src/lib/live-updates.tsx:405-435` | `useLiveSubscription` `useMemo` deps are array literals constructed fresh per parent render — memo caches nothing, `useEffect` re-runs, `context.register` bumps `subscriptionVersion` on every render. Steady WS churn. |
| F8 | **P3** | `web/src/routes/experiments/$experimentId.tsx:185-193` | `invalidateExperimentData` after cancel/rerun does not invalidate `['engineer-sessions','for-experiment',id]` or `['council-escalations']` — those panels render stale until the WS event lands. |
| F9 | **P3** | `web/src/lib/use-cursor-query.ts:19-21` | `TFilters` cast to `Record<string, string|number|boolean|undefined>`. An accidentally-passed object becomes `String(v)==="[object Object]"` on the wire ⇒ puzzling 400s. No zod boundary. |
| F10 | **P3** | `web/src/lib/api-client.ts:10-15` | `isAdminEndpoint` hard-codes `/admin/*` + `experiments/{id}/{cancel,pause,rerun}`. Any new admin write off the `/admin/` prefix silently ships no header ⇒ 401. Not type-enforced. |
| F11 | **P4** | `web/src/lib/telemetry.ts:25-36` | ErrorBoundary POSTs raw stack + `contract_violation` messages (which embed response snippets). If a Go handler ever leaks a token/PII into an error path, telemetry echoes it into `slog.Error`. |
| F12 | **P4** | `web/e2e/golden-path.spec.ts` | Playwright suite is 46 lines of `expect(header).toBeVisible()`. No coverage for `/admin/tokens`, experiment cancel/rerun, proposal approve, or the operator-token gate. |
| — | test-gap | `web/src/routes/admin-tokens/`, `routes/engineer-sessions/$sessionId.tsx`, `routes/threads/$threadId.tsx`, `lib/api-client.ts`, `lib/telemetry.ts`, `lib/use-cursor-query.ts` | No vitest coverage. |

### Database & Schema (from the DB pass)

| # | Sev | File / Anchor | Defect |
|---|-----|---------------|--------|
| D1 | **P2** | `migrations/000031_engineer_sessions.down.sql:19-48` | Down-migration restores old `workflow_runs.workflow_kind_check` / `prompt_versions.role_check` that omit `engineer_session`, `engineer_iteration`, `critic_review`, roles `engineer`, `critic`. If those rows exist (any real deployment) the `ADD CONSTRAINT` fails. Contrast: 000038 down explicitly deletes first. |
| D2 | **P2** | `migrations/000004_research_item_pdf_artifacts.up.sql:12-13` vs. `internal/engineer/reviewed_launch.go:408-411` vs. `migrations/000035` | Artifact unique key `(owner_kind, owner_id, artifact_kind)` does not include `iteration`. `git_log` / `git_format_patch` per iteration collide via `UpsertArtifact` — later iterations silently overwrite earlier ones' git history. |
| D3 | **P3** | `internal/research/store_reports.go:156-162` | `ListChroniclerCandidates` LATERAL join filters on `(workflow_kind, target_kind, target_id)`. No composite index — only `(workflow_kind, status, created_at DESC)` from 000001 exists. Chronicler is a hot path. |
| D4 | **P3** | `migrations/000033_critic_reviews.up.sql:4`, `migrations/000032_engineer_iterations.up.sql:4` | `critic_reviews.workflow_run_id` and `engineer_iterations.workflow_run_id` are FKs but unindexed. Postgres does not auto-index FKs. Both are joined per chronicler tick. |
| D5 | **P3** | `internal/research/store.go:44-49` + `store_experiments.go:576-582` | `nullableInt` maps `value <= 0` to `nil`. `SetExperimentRunGitMetadata(nullableInt(iteration))` would silently NULL a legitimate `iteration = 0` rather than tripping the `CHECK (iteration IS NULL OR iteration >= 1)` from 000035. Footgun. |
| D6 | **P3** | `internal/research/store_experiments.go:680-704` | `GetExperimentDetail` selects all `experiment_runs` for an experiment with no `LIMIT`. Engineer2 produces many child runs per experiment. |
| D7 | **P3** | `internal/research/engineer_tool_calls.go:242-270` | `ListEngineerToolCallsByIteration` defaults to 100 for `limit <= 0` but has no upper cap. Compare `normalizeEngineerSessionListLimit` which caps at 100. |
| D8 | **P3** | `internal/research/operator_tokens.go:155-158` | `ValidateOperatorToken` uses the request `ctx` for the fire-and-forget `last_used_at` bump. Cancelled request ctx drops the update. |
| D9 | **P4** | `migrations/000030_operator_tokens.up.sql` | No `updated_at` column nor `set_updated_at` trigger, unlike every other recent table. Cosmetic drift. |
| D10 | **P4** | `migrations/000038_git_artifact_kinds.down.sql:3-5` | Down migration `DELETE`s all `git_log`/`git_format_patch` rows. Documented behavior but lacks the `-- WARNING: data loss` header 000012 has. |
| D11 | **P4** | `scripts/seed.sql` (multiple) | Drift: no fixtures for `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`; `prompt_versions` INSERT omits `engineer`/`critic` roles that 000031 added; `experiments`/`proposals` inserts omit 000034/000036 columns. Engineer2 flows can't demo from a fresh `make seed`. |
| D12 | **P4** | `internal/research/store_proposals.go:522-542` | `ListEngineerDispatchCandidates` per-candidate LATERAL scanning `experiment_runs` without a supporting `(thread_id, status)` index. |
| — | note | `internal/engineer2/supervisor.go:307` vs `post_run_supervisor.go:34` | Pre-launch critic writes `target_kind="experiment"`; post-run writes `target_kind="experiment_run"`. Intentional two-stage design, but any generic "critic reviews for this experiment" lookup silently misses half the data. Undocumented in code. |

---

## Prioritized Action List

**Do first (this week):**

1. **S1 + S3** — Constrain LLM execution authority. Either (a) drop `Command` from the LLM contract entirely and hard-code `python template/main.py` in the workspace materializer, or (b) allow-list `command[0] ∈ {"python","python3"}` with `--`-separated args. Apply an allow-list to `EntrypointEnv` keys (`WANDB_*`, `HF_*`, ...). This closes the RCE surface.
2. **S2** — Flip the router to fail-closed on unset `OPERATOR_ADMIN_TOKEN`. Refuse to boot unless an explicit `AUTOLAB_ALLOW_OPEN_ADMIN=1` is set (only used by unit tests). Update `.env.example` accordingly.
3. **S4** — Move `/api/v1/ws` behind the admin-token gate (or a short-lived ticket handed out by an authenticated `/admin/ws-tickets` handler).
4. **B1** — Fix `local_python.go` lost cancel. Trivial one-liner; `go vet ./...` will confirm.
5. **B2** — Add mutex reads to `GetRun`/`CancelRun` for both `local_python` and `modal`. Run `go test -race ./internal/providers/...` to gate.
6. **F1 + F2** — Add `window.confirm` (or a real Radix dialog) on experiment cancel/rerun and token revoke. Not much more than a `<ConfirmButton>` wrapper.

**Do next (within two weeks):**

7. **B4** — Evict provider `runs` map entries older than the last `KeepCompletedFor` window; add a size ceiling with LRU fallback.
8. **B6** — Fix `defer` scoping in `copyDir` (wrap each file in an inline function).
9. **D2** — Migration 000039: add `iteration` to the artifact unique key (or introduce a scoped `artifact_kind` per iteration). Backfill existing rows.
10. **D3 + D4** — Migration 000040: add composite index on `workflow_runs(workflow_kind, target_kind, target_id)` and single-column btrees on `critic_reviews.workflow_run_id`, `engineer_iterations.workflow_run_id`.
11. **F3** — Add "Governance → Operator Tokens" nav entry and one Playwright test that issues + revokes.
12. **F4 + F5** — Migrate dashboard / reports / experiment detail side-fetches to `fetchApiParsed`; widen `.optional()` to `.nullable().optional()` where the Go side emits `json.RawMessage`.
13. **S6** — Add URL allow-list + RFC1918 / loopback blocker to `fulltext.downloadPDF`.
14. **S7** — `http.MaxBytesReader(64KiB)` on `/client-errors` and truncate each field before regex.

**Cleanup (whenever):**

15. **D11** — Refresh `scripts/seed.sql` for migrations 30–38 so `make seed` demonstrates the engineer2 pipeline.
16. **F6 + F7** — Kill the unconditional 5s poll in `useEngineerSessionsList`; memoize `useLiveSubscription` inputs.
17. Test-gap remediation for `internal/ingest`, `internal/postgres`, and the 16 uncovered `internal/api/handlers_*.go` files.

---

## Suggested Major Feature — **Bounded Execution Contract v1**

The audit's #1 and #3 findings both trace to the same architectural gap: the LLM controls a superset of what a compute run should be allowed to do. Fixing them individually (S1, S3) closes the immediate RCE, but the deeper problem is that there is no *contract* between the Architect's output and the Compute Provider's input — the provider trusts whatever `RunSpec` it receives.

I propose we design and land a **Bounded Execution Contract** as this month's major feature. It is bigger than a bug fix but smaller than a rewrite, and it aligns with the pipeline architecture already in `automated-research-lab-implementation-plan.md`.

**Shape:**

- Introduce a new type `providers.BoundedRunSpec` alongside the existing `RunSpec`. Fields: `TemplateID` (enum: `pytorch-single-gpu`, `pytorch-multi-gpu`, `notebook`, ...), `Args map[string]string`, `EnvOverrides map[string]string` restricted to an allow-listed key set, `Timeout`, `BudgetCents`, `WorkspaceRef` (opaque ID, no path).
- The **template registry** maps `TemplateID` to a hard-coded `Command` and a JSON-schema for `Args`. Templates live in the repo under `templates/execution/<id>/`. Adding a new template is a code change reviewed like any other.
- The Architect emits `BoundedRunSpec` — its structured-output schema no longer contains a `Command` string.
- `internal/engineer/policy.go` validates against the template's `Args` schema, denies unknown `TemplateID`, denies `EnvOverrides` keys outside the allow-list, and rejects args that could be interpreted as flags (`^-`).
- Compute providers accept only `BoundedRunSpec`. `RunSpec` is deleted from the public API (kept internally only as the materialized form).

**What it unlocks:**

- Neutralizes the RCE surface at the contract level, not just at one validation point.
- Templates become the natural place to enforce reproducibility (pinned Python, pinned CUDA, hash-locked deps), which the roadmap in `automated-research-lab-spec.md` already calls out as a Phase 3 goal.
- Adds a real audit story: "which template did this run use?" is a first-class column, not a fragile substring match against the command line.
- Makes it possible to add a **cost-per-template** panel to the metrics endpoint, which the operator UI currently can't render because command shapes are ad-hoc.
- Enables offline replay: a `BoundedRunSpec` is enough to reproduce a run end-to-end without also serializing the LLM's command string.

**Rough scope:** ~2 sprints. Slice 1: introduce `BoundedRunSpec` + template registry, migrate `local_python` provider, keep `RunSpec` shim. Slice 2: migrate `modal` provider + Architect prompt + Reviewer schema. Slice 3: delete `RunSpec` from the public API and add the templates panel + cost aggregation.

This is the highest-leverage single feature we could land today: it closes the most severe outstanding security finding, replaces a foot-gun with an audit-friendly abstraction, and pays down architectural debt the pipeline was going to hit anyway once we started running more than one experiment shape.

---

*Report generated 2026-09-17 via four parallel subagent passes over the tree at `HEAD` (`a1afd1e`). Filed under `docs/audits/audit-report-2026-09-17.md` per the daily-audit routine.*
