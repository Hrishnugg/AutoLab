# Daily Repo Audit — 2026-11-25

Scope: full repo static audit across backend (Go), frontend (React/TS), security, database/migrations, and testing/CI. Read-only; no code changed.

Method: five parallel subagent passes against `/home/user/AutoLab` at commit `a1afd1e` (branch `claude/happy-franklin-69ikm6`). `go vet ./...` passes clean; gofmt diff clean. The report below is the merged punch list, deduped and ranked.

## Severity legend
- `P1`: major workflow blocker (none found today)
- `P2`: meaningful defect worth landing this week
- `P3`: minor defect, data-quality issue, or UX ambiguity
- `P4`: informational note

## Headline

Nothing P1. The most consequential finding, surfaced independently by the backend and security passes, is that the admin-token middleware **fails open** when `OPERATOR_ADMIN_TOKEN` is unset — a forgotten env var silently disables every `/admin/*` write without a startup warning. Everything else is tractable, bounded, and in several categories the suite is genuinely clean (SQL injection, command injection, path traversal, secrets-in-tree, React hook hygiene, migration numbering).

## P2 — meaningful defects

### Admin routes fail-open on missing env var
`internal/httpserver/router.go:194-197`. The `requireAdminToken` middleware is only installed when `OPERATOR_ADMIN_TOKEN` is non-empty. CLAUDE.md calls this "backward compat for tests/dev", but a prod deployment that forgets the env var exposes `ApproveProposal`, `CancelExperiment`, `RebuildManifest`, and `IssueAdminToken` unauthenticated with no observable signal. Inside the middleware, the `envToken == "" && handler == nil` branch at `router.go:37-43` is unreachable dead safeguard. Recommend: fail-closed in prod (keyed off an `APP_ENV` or explicit `--allow-open-admin` dev flag) and a loud `logger.Warn` at startup when unset.

### Frontend list routes bypass zod schemas at the fetch boundary
Many top-level route queries cast directly to typed interfaces (`as`) instead of going through `fetchApiParsed`: `routes/research`, `routes/discovery`, `routes/entities`, `routes/artifacts`, `routes/audit`, `routes/dashboard`, `routes/engineer-sessions`, `routes/experiments`, `routes/jobs`, `routes/llm`, `routes/manifests`, `routes/memory`. Schema files exist under `web/src/lib/schemas/` — adoption is incomplete. This is exactly the shape of the regression the 2026-04-17 QA pass caught in proposals.

### Missing `isError` rendering in large list routes
`routes/research/index.tsx`, `routes/entities/index.tsx`, `routes/discovery/index.tsx`, `routes/llm/index.tsx` only branch on `isLoading`; a failed query renders as empty with no operator feedback.

### `memory_chunks.embedding` ivfflat index without tuning
Migration 000001 declares `ivfflat (embedding vector_cosine_ops)` with the default 100 lists. Suboptimal recall/latency beyond ~10k rows and there is no `ANALYZE` hook. Recommend migrating to `hnsw (embedding vector_cosine_ops)` — pgvector ≥0.5 defaults — and dropping the manual `lists` tuning.

### `scripts/seed.sql` is stale for engineer v2
TRUNCATE list stops at the mig-29 world; no fixtures for `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `source_documents`, `memory_chunks`, `architect_thread_programs`, `discovery_source_constraints`. CASCADE wipes them from `experiments` but there are zero INSERTs, so `/engineer-sessions`, `/critic`, `/memory` render empty on a fresh `make seed`. QA and demo loops silently lose coverage.

## P3 — minor defects

### Backend
- `internal/live/broker.go:183-203` holds the write lock across fan-out and invokes `onDrop` under lock; a drop handler that calls back into `b.Stats()` would deadlock. Document the contract or copy the subscriber slice before releasing the lock.
- `internal/engineer2/dispatcher.go:326-343` discards the caller ctx with `_ = ctx` and roots work in `context.Background()`. The intent is correct (sessions outlive the request and `Stop()` cancels them), but the discard needs a comment or the arg should be dropped from the signature.
- `internal/research/operator_tokens.go:160-162` returns `("", false)` on DB error, turning transient DB failures into 401s instead of 5xx. Log and propagate.
- `internal/api/errors.go` defines 11 `Err*` constants but ~90% of handlers mint raw inline code strings (`"invalid_decision"`, `"direction_watch_not_found"`, `"missing_direction_key"`, …). Drift risk vs. `web/src/lib/format.ts formatApiError`.
- `internal/api/live.go:144-145` hard-codes the WebSocket origin allowlist to `localhost / 127.0.0.1 / ::1`; route through config.
- `internal/app/app.go:1189+` wires strategic-council role → provider hard-coded (Anthropic=novelty, Gemini=pragmatism). No interface indirection — cannot swap without recompile.

### Security
- `internal/fulltext/service.go:181,243` fetches `pdf_url` verbatim from `research_items.metadata` and passes it to `http.Get` with no SSRF allowlist. Today only ingest providers write that metadata, so the real-world exploitability is low, but harden before user-supplied sources land: restrict to `https://`, resolve + reject RFC1918/metadata-service IPs, cap redirects.
- `docker-compose.yml:6-8` ships `lab`/`lab` credentials and binds `5432:5432` to `0.0.0.0`. Dev-only but on a shared/remote workstation this opens the DB to the LAN. Bind to `127.0.0.1`.

### Database
- Migration 000035 down drops `git_sha` and `iteration` columns, silently discarding data on revert; no comment flag.
- Migration 000038 down `DELETE`s rows with `artifact_kind IN ('git_log','git_format_patch')` before shrinking the CHECK. Destructive on downgrade; works as intended but undocumented in the file.
- `operator_tokens` not truncated by `scripts/seed.sql` — intentional (preserves bootstrap tokens) but undocumented.

### Frontend
- `routes/manifests/$manifestId.tsx:61`, `routes/proposals/index.tsx:240`, `routes/threads/index.tsx:186,190` cast `manifest.payload` via `as unknown` then coerce with `asRecord`. Candidates for narrow zod schemas.
- `formatApiError` adopted in only 4 routes (`jobs`, `admin-tokens`, `experiments/$id`, `council`); other routes surface raw `err.message`.
- Only 5 files use `aria-label`/`aria-labelledby` across 42 `<button>` sites. Most buttons carry text, but icon-adjacent buttons in the nav-bar menu and filter chips should be re-audited.

### Testing / CI
- `ENGINEER_SESSIONS_ENABLED=false` in `e2e.yml` hides the entire engineer v2 surface from e2e. The `ci: disable engineer sessions in generic e2e` commit looks like a workaround, not a tracked fix.
- `make ci` resolves to `fmt lint test web-lint web-test` — omits `web-e2e` despite documentation implying otherwise.
- Integration tests under `internal/integration/` are gated by `AUTOLAB_RUN_DB_INTEGRATION=1`; that gate is set nowhere in `.github/workflows/`, so the tests exist but never run in CI.
- `t.Parallel` is used zero times in the entire Go suite — real time-on-CI tax.
- `admin-tokens` route has no vitest file; the new token-management screen (migration 000030) ships untested in the web suite.

## P4 — notes

- CLAUDE.md states "migrations/ — Sequential numbered SQL migrations (currently 000001–000029)" but the tree ships through 000038. Stale by at least nine migrations.
- Several hot files are approaching single-file complexity cliffs: `internal/research/discovery_mesh.go` (2,105 LOC), `internal/engineer/service.go` (1,672), `internal/strategic/service.go` (1,623), `internal/app/app.go` (1,359). Not a bug, but worth earmarking for splits during the next maintenance window.

## Clean categories (explicit confirmation)

- No `fmt.Sprintf` into SQL anywhere in `internal/`; pgx parameter binding used consistently.
- All `exec.Command` call sites use arg arrays (no `sh -c`); `GitRepoCloner.Clone` is guarded by the strict `normalizeGitHubRepoURL` allowlist.
- Workspace path materialization uses server-generated UUIDs — no path-traversal surface.
- No `sk-` / `ghp_` / `AKIA` matches in-tree; `.env` + `.env.local` are in `.gitignore`.
- Admin env token uses `subtle.ConstantTimeCompare`; DB tokens stored as `sha256(raw)`; raw never persisted.
- CORS locks origin to `localhost`/`127.0.0.1`/`::1` — appropriately strict.
- React hooks: no stale dep arrays, no state mutation, subscriptions clean up correctly, no `dangerouslySetInnerHTML`, no `TODO`/`FIXME`/`console.log` in `web/src/`.
- Migration numbering has no gaps, every up has a matching down, CHECK constraints track status/role/stage/verdict enums, FKs use sensible `CASCADE`/`SET NULL`/`RESTRICT`.
- Row-iteration hygiene (`defer rows.Close`, `rows.Err()`) consistent across all sampled stores.

## Suggested fix order

1. Fail-closed admin middleware + startup warning (half-day).
2. Push existing `lib/schemas/*` zod schemas through the remaining list-route queries and add `isError` rendering (one day; also closes a known regression class).
3. Refresh `scripts/seed.sql` with engineer v2 / critic / memory fixtures (half-day).
4. Migrate `memory_chunks.embedding` to HNSW (one migration, one day with ANALYZE + perf check).
5. Hook CI to run integration tests behind a dedicated job, and either re-enable engineer sessions in e2e or write dedicated engineer-v2 e2e specs.

---

## Potential major feature — Budget Guardrails & Circuit Breakers

The system already tracks cost extensively — `ControlPlaneMetrics` in `internal/research/metrics.go` surfaces LLM token sums over 1h/24h/7d windows per provider and `experiment.cost_cents` over 24h/7d — but there is no **enforcement** layer. The automation loop spends freely as long as providers accept requests. The product spec is explicit that "hard budget controls from day one" is a core principle; this is the missing half of that commitment.

### What the feature looks like

1. **Configurable budget envelope.** Operator-managed policy: per-provider token budget, per-day USD cap, per-stage cap (scout vs. architect vs. critic). Stored in a new `budget_policies` table, surfaced in a new `/admin/budget` route.
2. **Live burn-rate meter.** The `/control-plane/overview` dashboard gains a "Budget" tile fed by the existing metrics windows: today's burn vs. cap, projected EOD, rolling 7-day average. Reuses the 15s TTL cache + broker invalidation already in place.
3. **Soft and hard thresholds.** At 70% of cap → `slog.Warn` and a broker event on `control-plane`; at 90% → pause the discovery loop; at 100% → hard-pause the automation loop entirely (new `automation.PauseReason` = `budget_exhausted`), reject new workflow_run inserts with structured error `budget_exhausted`, and emit an `audit_event`.
4. **Resume-only flow.** Once hard-paused, only an operator token with a specific permission bit can resume. Resume writes an audit event with operator name (already threaded via `OperatorNameFromContext`).
5. **Dry-run + simulator.** Operator UI shows "what would have been paused" based on live counters when a policy is drafted but not yet activated — makes tuning safe.

### Why now

- Aligns with the explicit day-one principle in the spec that is currently unimplemented.
- Builds on already-shipping plumbing: `ControlPlaneMetrics`, `audit_events`, broker invalidation, admin-token operator attribution. No new infrastructure, one new table.
- The engineer v2 dispatcher + OpenCode sessions can now spin up long-running LLM interactions with critic review loops — the cost ceiling per experiment is materially higher than it was three migrations ago. The lack of a kill switch is becoming a real operational risk, not a theoretical one.
- Operators asked for "autonomy but accountability" (per README and spec §1). Budget guardrails are the most legible form of that promise.

### Scope sketch (rough)

- New migration `000039_budget_policies.up.sql` (table + indexes).
- New store `internal/budget/` with policy CRUD and window-evaluators.
- New admin endpoints `GET/POST /api/v1/admin/budget/policies` + `POST /api/v1/admin/budget/{id}/activate`.
- Hooks in `internal/automation/` and `internal/jobs/` to consult the budget before scheduling + before dispatch.
- Frontend: `/admin/budget` route with policy editor, burn-rate chart (reuse Recharts), live state badge; `/dashboard` tile.
- Tests: unit on evaluators, integration behind `AUTOLAB_RUN_DB_INTEGRATION=1`, vitest for the frontend editor.

Estimated effort: ~1.5 engineer-weeks end-to-end, mostly glue. Can land behind an `ENABLE_BUDGET_GUARDRAILS` flag so it ships inert and operators opt in once policy tuning is done.
