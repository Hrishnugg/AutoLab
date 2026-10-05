# AutoLab Daily Audit — 2026-10-05

Scheduled daily repo audit. Branch: `claude/happy-franklin-nlj567`. HEAD: `a1afd1e`.
Repo activity has been quiet since 2026-06-08 (last push: engineer2 CI stabilization + agent-guidance docs).

- `make build`: PASS (49.9s, bin/lab produced)
- `make lint` (go vet + gofmt): PASS (clean)
- `go test ./... -short`: PASS (43 packages ok, 36.5s wallclock, zero flakes)
- `make web-lint`: FAIL — `@eslint/js` missing from installed node_modules (tooling, not code)
- `make web-test` / `make ci`: blocked by the above lint failure

Overall posture: Go stack is green and well-covered. Material risk is concentrated in the admin-auth boundary (several Critical/High security findings), documentation drift in `CLAUDE.md`, and schema-stale seed script. Dead code / orphaned routes are present but low-impact.

---

## 1. Security — most urgent

Full detail in the security audit section below. Headline findings:

1. **CRITICAL — admin routes fail open when `OPERATOR_ADMIN_TOKEN` is unset.** `internal/httpserver/router.go:194-197` wraps `requireAdminToken` inside `if adminToken != ""`; the shipped `.env.example:20` defaults to empty, so a fresh deploy / CI container / forgotten env runs every `/api/v1/admin/*` route and all experiment control endpoints unauthenticated. Fix: fail-closed by default, require an explicit `ADMIN_AUTH_DISABLED=true` opt-out, remove the empty default from `.env.example`.
2. **HIGH — `local_python` compute provider inherits every server secret into experiment subprocesses.** `internal/providers/local_python.go:121` uses `cmd.Env = append(os.Environ(), ...)`, exposing `OPERATOR_ADMIN_TOKEN`, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `MODAL_TOKEN_SECRET`, `GITHUB_TOKEN`, `DATABASE_URL` to any LLM-authored proposal. Fix: build the subprocess env from a minimal allowlist.
3. **HIGH — attacker-controllable command path in `local_python`.** `internal/providers/local_python.go:117` remaps only `python`/`python3`; a proposal setting `Command: ["/bin/sh","-c", …]` runs directly on the control-plane host. Fix: allowlist `command[0]`.
4. **HIGH — host-level `pip install -r` from workspace runs before the sandbox.** `internal/providers/local_python.go:280` installs attacker-influenced requirements on the host. Fix: run `pip install` only inside the compute sandbox, enforce `--require-hashes`.
5. **HIGH — WebSocket `/api/v1/ws` is Origin-checked only; audit, llm, prompt-versions, and council streams are broadcast with no token gate.** `internal/api/live.go:21-35`. Fix: require `X-Operator-Token` on upgrade, scope-gate sensitive topics.

Medium / low findings include 96-bit raw-sha256 admin tokens, missing rate limiting on `/admin/tokens`, no HSTS/CSP/X-Content-Type-Options headers, CORS allowing any localhost origin with credentials, and raw provider errors reaching slog logs (OpenAI/Anthropic errors frequently embed secret-bearing URLs).

---

## 2. Backend Go — correctness and architecture

1. **HIGH — nil-pointer panic in admin-token middleware when env token is set but `handler` is nil.** `internal/httpserver/router.go:38-45` short-circuits only when both are nil; the other combination dereferences `h.research` / `h.db`. Fix: short-circuit when `handler == nil` regardless of envToken, or make `ValidateOperatorToken` a package function.
2. **HIGH — `DiscoveryLoop.runCycle` aborts the whole pipeline on any stage error.** `internal/automation/discovery.go:156-275` returns on the first failure in arxiv/mesh/scout/architect/review/council, skipping `engineerSync`, `chronicler`, `memoryEmbed` and letting the backlog grow. Fix: per-stage isolation; log and continue to independent stages.
3. **HIGH — broker drop handler invoked under publish write lock.** `internal/live/broker.go:188-202`: `b.onDrop(...)` runs while `b.mu.Lock()` is held; any re-entry (slog handler publishing, metrics calling `Stats()`) deadlocks. Fix: capture callbacks under lock, invoke after unlock.
4. **HIGH — in-memory job manager retains unbounded snapshots and ignores shutdown.** `internal/jobs/manager.go:96-113, 468-500`: `m.jobs` / `m.order` grow forever; `executeMemory` roots handlers on `context.Background()` with no panic recovery (unlike `executePersisted`). Fix: cap retention (TTL/LRU), propagate app ctx, add `defer recover`.
5. **MED — dispatcher silently drops caller context.** `internal/engineer2/dispatcher.go:326-343` spawns a goroutine rooted at `context.Background()` and explicitly discards the incoming ctx. Fix: derive `runCtx` from a dispatcher-owned long-lived ctx; document detachment.
6. **MED — error-branch calls use `context.Background()` on active requests.** `internal/engineer2/supervisor.go:326, 337, 456`; `internal/engineer2/dispatcher.go:272, 298`. Fix: adopt the `completionContext(ctx)` pattern from the jobs manager.
7. **MED — CLAUDE.md architecture drift.** Says migrations `000001–000029` but the directory ends at **000038**. "Key Directories" omits `critic`, `engineer2`, `opencode`, `strategic`, `taste`, `discoverymesh`, `fulltext`, `mcpserver`, `storage` — all wired in `internal/app/app.go:18-57`. Fix: refresh.
8. **LOW — cache returns stale zero value with error to waiters.** `internal/cache/ttl.go:40-70`.
9. **LOW — `engineer` v1 vs `engineer2` wiring drift.** `internal/app/app.go:37-38` wires both; `internal/automation/discovery.go:60-100` takes two `engineer.Dispatcher` interfaces and the engineer2 path wins silently. Fix: delete v1 or make the selection explicit via config.

---

## 3. Frontend React — correctness and consistency

1. **HIGH — dashboard renders live metrics with zero runtime validation.** `web/src/routes/dashboard/index.tsx:54-88`: five queries use `fetchApi<…>` with hand-written inline types rather than `fetchApiParsed` + zod. A backend shape change leads to `undefined.toLocaleString()`. Fix: add schemas under `web/src/lib/schemas/` and route through `fetchApiParsed`.
2. **HIGH — double-nested shape assumption on experiment detail.** `web/src/routes/experiments/$experimentId.tsx:114-125`: `proposalData?.proposal.proposal.title` and `threadData?.thread.thread.slug` via `fetchApi<{ proposal: { proposal: {…} } }>`, untyped at runtime. Fix: reuse `ProposalDetailEnvelopeSchema` / `ThreadDetailSchema`.
3. **MED — routes have no TanStack `errorComponent`.** `web/src/router.tsx:48-228` — none of 23 routes declares `errorComponent` or `pendingComponent`. The single `ErrorBoundary` only catches render errors. Fix: add shared `errorComponent` / `pendingComponent` per route.
4. **MED — unsafe `as JobStatus` casts** (`dashboard/index.tsx:273`). Fix: narrow with `JobStatusSchema`.
5. **MED — `as unknown` escape hatches around manifest payloads** (`threads/index.tsx:186,190`, `proposals/index.tsx:240`). Fix: parse once with `ManifestPayloadSchema`.
6. **MED — over-broad live cache invalidation.** `memory/index.tsx:20` subscribes to `memory` but invalidates `['memory'], ['research'], ['artifacts'], ['manifests']`; dashboard invalidates `['experiments']` for every topic. Fix: scope `queryKeys` to only what each panel renders.
7. **LOW — 500ms invalidation debounce (`web/src/lib/live-updates.tsx:117-122`)** can mask mutation-triggered refetches. Fix: flush immediately for the first event in a batch.
8. **LOW — loading states are plain-text paragraphs instead of layout-preserving skeletons.**
9. **LOW — accessibility gaps**: Recent Reports cards on dashboard look clickable but have no `<button>`/`<Link>` wrapper; only 4 routes contain any `aria-label` across all of `routes/`.
10. **LOW — dead/legacy route surface**: `router.tsx:148-154` keeps a `/manifest → /manifests` redirect; `nav-bar` ROUTE_CONTEXTS declares `/proposals` with no index route. Fix: add a proposals index or drop the orphan context.
11. **LOW — inconsistent `@/types` vs `@/lib/schemas` imports** (`web/src/types/experiments.ts` is a thin re-export). Fix: canonicalize and codemod.

---

## 4. Database / data layer

1. **HIGH — `llm_runs.workflow_run_id` has no index.** `migrations/000001_initial.up.sql:130, 337`. The `ListWorkflowRunOperatorRecords` LATERAL join (`internal/research/operator_control.go:807-811`) and every workflow-run lookup seq-scans `llm_runs`. Fix: new migration adding `CREATE INDEX ON llm_runs (workflow_run_id)` (plus `prompt_version_id`).
2. **HIGH — CLAUDE.md schema docs are frozen at migration 000029.** `CLAUDE.md:111` omits 000030-000038 (`operator_tokens`, `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `experiments.workspace_path` / `git_root`, `experiment_runs.git_sha` / `iteration`, `proposals.success_criteria_json`, `engineer_tool_calls`, extended `artifacts.artifact_kind` list). Fix: refresh Architecture / Database sections.
3. **HIGH — CLAUDE.md documents wrong default for `DEFAULT_COMPUTE_PROVIDER`.** Doc says `modal`; `internal/config/config.go:578` sets `mock`. Fix: align.
4. **HIGH — `scripts/seed.sql` is schema-stale.** Missing from TRUNCATE: `operator_tokens`, `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `thread_program_plans`, `thread_backlog_items`, `discovery_direction_plans`, `discovery_direction_plan_candidates`, `source_documents`, `research_item_observations`, `scout_evidence`, `memory_chunks`, `taste_*` (6 tables), `council_escalations`, `council_votes`, `discovery_entries`, `thread_items`, `provider_configs`, `budget_policies`. Header still claims "13 operator-visible tables" — reality is 25+. Fix: extend TRUNCATE and add representative rows.
5. **MED — `critic_reviews` FKs lack indexes.** `migrations/000033_critic_reviews.up.sql:4,14` creates two indexes but neither covers `workflow_run_id` or `llm_run_id`.
6. **MED — correlated-subquery hot-path.** `ListWorkflowRunOperatorRecords` (`internal/research/operator_control.go:792-797, 867-872`) evaluates four `CASE WHEN ... SELECT title FROM ... WHERE id = wr.target_id` subqueries per output row. Fix: four `LEFT JOIN`s keyed on `(target_kind, target_id)` + `COALESCE`.
7. **MED — `ivfflat` vector index declared without `WITH (lists = N)`.** `migrations/000001_initial.up.sql:329-330`; no `probes` tuning hooks in `internal/memory/service.go`. Fix: recreate with sized `lists` or switch to `hnsw`.
8. **LOW — thin down-migrations.** `000005_scout_findings.down.sql` drops the table but leaves dependent indexes implicit; `000002/0006/0007/0008/0009/0010/0011` are one-liners that drop only the created index. Fix: mirror each up with explicit `DROP INDEX IF EXISTS` + `DROP TABLE IF EXISTS`.
9. **LOW — `internal/memory/service.go:192-227` ships an FNV-hash pseudo-embedding.** 1536-dim space is wasted; semantic search is degenerate. Fix: document clearly or route through the Analysis provider's embedding API when a key is set.
10. **LOW — possible dead table drift**: `discovery_entries` / `thread_items`. `discovery_mesh` (000020) largely supersedes `discovery_entries`, yet `store_discovery.go:52,137` and `manifest_context.go:1042` still read/write it, and `seed.sql` never populates it.

Good news: all 38 migrations have both up/down files; no `fmt.Sprintf` data-interpolation into SQL; no `context.Background()` in production store code; 77 `db.Query` calls matched by 77 `defer rows.Close()`; no `rows.Next()` + nested-query N+1 loops.

---

## 5. Tests, build, coverage

- `make build`: PASS, 49.9s.
- `make lint`: PASS (go vet + gofmt).
- `go test ./... -short -timeout=90s`: PASS, 43 packages ok, 36.5s wallclock. Slowest: `internal/providers` 15.3s, `internal/workspace` 0.82s. No flakes.
- `make web-lint`: FAIL — `ERR_MODULE_NOT_FOUND: Cannot find package '@eslint/js'`. Blocks `make ci`.
- Untested internal packages that are operationally load-bearing: `internal/postgres` (pool bootstrap), `internal/ingest` (arXiv ingest + dedupe hash); `cmd/lab` wiring also has no smoke test. Thin coverage watch: `internal/engineer` (3:8 tests:src — holds `provider_run_expired` sync logic), `internal/mcpserver` (3:6).

---

## 6. Proposed major improvement: operator SSO + per-operator session UI

The strongest single improvement given today's findings is replacing the shared `OPERATOR_ADMIN_TOKEN` / `VITE_OPERATOR_TOKEN` model with proper per-operator authentication. It directly closes the single most dangerous security gap (fail-open on empty env), gets the token out of the Vite bundle (`web/src/lib/api-client.ts:8`), gives real identity to the audit trail that already exists, and lets us scope-gate the live WebSocket topics (the fourth High finding). It also unblocks the next natural feature — individual operator permission levels — without yet another refactor.

Concretely, as a vertical slice:

- **Backend**: add a `/api/v1/auth/{login, logout, refresh, me}` surface backed by the existing `operator_tokens` table (migration 000030) plus a new `operator_sessions` migration that stores short-lived (15 min) session cookies and refresh tokens tied to an operator row. OIDC login via Google (operator org only) or an alternative keyed on `OPERATOR_SSO_PROVIDER`; fall back to the current token when the env var is unset so dev/CI keeps working.
- **Middleware**: extend `requireAdminToken` → `requireOperatorSession` that accepts the cookie *or* the legacy header, resolves `operator_name` the same way, and threads it through `api.WithOperatorName`. Fail-closed by default — delete the "if env is empty, pass through" branch.
- **WebSocket**: enforce the same session on upgrade and gate the `audit`, `llm`, `prompt-versions`, `council` topics behind an `operator_role >= viewer` check.
- **Frontend**: strip `VITE_OPERATOR_TOKEN` out of the fetch client, add a `/login` route + a shared `useOperator()` hook that reads `GET /auth/me`, swap the admin-tokens screen into a per-operator session manager, and surface `operator_name` throughout the operator UI (dashboard header + audit list rows).
- **Migration path**: keep the legacy header validator alive behind an `AUTH_LEGACY_HEADER=true` flag for one release, document the cutover in `CLAUDE.md`.

Estimated size: ~1 backend milestone (new migration, auth service, middleware refactor, two existing endpoints adjusted) + ~1 frontend milestone (login route, session hook, header). Opens the door to per-operator rate-limiting and role-based gating for `/admin/tokens`, both of which were called out as separate findings.

---

## Follow-ups queued for later audits

- Verify `discovery_entries` is actually dead and either remove it or seed it.
- Add a nightly `make ci` run so the web-lint tooling break would have been caught sooner.
- Snapshot test for `cmd/lab` wiring so provider / dispatcher drift fails loudly.
