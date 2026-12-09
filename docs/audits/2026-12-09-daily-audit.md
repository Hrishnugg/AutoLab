# Daily Audit — 2026-12-09

## Summary

CI gates green: `make lint` clean, `go test ./...` 42/42 packages passing, `npm run lint` 0 errors (22 `react-hooks/exhaustive-deps` warnings, pre-existing), `npx vitest run` 91/91 tests across 27 files. Working tree clean on `claude/happy-franklin-nuoy3u`, last commit `a1afd1e` (merged PR #14, engineer-v2 slice 4c signal lifecycle).

Repo is in healthy shape across the three dimensions audited — backend Go services, operator frontend, and migrations/CI/infra. No regressions introduced by PR #14; the just-landed engineer2 session supervisor and critic routing look structurally sound and test-covered. Findings below are a mix of correctness hazards, operability gaps, and infra hygiene — nothing acutely broken.

Three dimensions audited in parallel by subagents. Each dimension found work worth doing; the standout themes are:

1. **Operator attribution is wired at the middleware but never consumed by audit emitters.** DB-token operator identity is dropped on write to `audit_events`. The highest-privilege endpoints (token issuance/revoke, admin triggers) also lack audit rows entirely.
2. **Migrations are structurally correct but operationally risky.** The runner wraps every file in a transaction, which makes `CREATE INDEX CONCURRENTLY` impossible; several recent in-place `ALTER TABLE` and `CREATE INDEX` migrations would lock high-traffic tables.
3. **Frontend zod-at-the-boundary discipline has drifted.** The 6aa4401 convention is enforced on detail pages but most list routes still use raw `fetchApi<T>()` with hand-written generics.

---

## Backend findings (Go)

Overall: clear service boundaries, consistent `log/slog` and context propagation, parameterized queries throughout, constant-time env-token compare, and defense-in-depth around the admin gate. Engineer2 session supervisor + critic routing (PR #14 and preceding) are cohesive and heavily tested.

1. **Operator attribution dropped at every audit site.** `httpserver/router.go:52` threads `api.WithOperatorName(ctx, name)` onto every admin request and `internal/api/auth_context.go:23` exposes `OperatorNameFromContext`, but every call to `recordAuditEvent` in `handlers_experiments.go:272,317`, `handlers_taste.go:556`, `handlers_discovery.go:183`, `handlers_strategic.go:195`, `operator_control.go:380,424,457,500` hardcodes `ActorRef: "human"`. The per-operator token system exists for attribution but never actually attributes. Fix: read `OperatorNameFromContext(r.Context())` (fall back to `"human"`) at every audit emission.
2. **Token issue/revoke are not audited at all.** `internal/api/handlers_admin_tokens.go:32-95` emits only `slog.Info`; no `audit_events` row for the single highest-privilege operation on the system. A compromised bootstrap token minting a long-lived operator token leaves only a rotatable log line behind. Fix: write `audit_events` rows (`ActorKind="human"`, `TargetKind="operator_token"`, `TargetID=token.ID`) for both handlers.
3. **Admin triggers pass straight through to services without audit.** `RunEngineerDispatch`, `RunEngineerSync`, `RunChronicler`, `RunScout`, `RunArchitect`, `RunReview`, `RunCouncil`, `RunMemoryEmbedding`, `RebuildManifest`, `TriggerArxivIngest`, `TriggerDiscoverySync`, `HydrateResearchItemFullText` (various `handlers_*.go`) are unaudited. A destructive memory re-embed or chronicler run leaves no durable record. Fix: wrap each with `recordAuditEvent`.
4. **Overview cache invalidator goroutine leaks on shutdown.** `cmd/lab/main.go:23` passes `context.Background()` to `app.New`, and `internal/app/app.go:666` `StartOverviewCacheInvalidator(ctx, liveBroker)` captures it. Process exits anyway, but tests calling `New` repeatedly leak a broker subscriber each time. Fix: plumb a cancellable ctx or start the invalidator from `Run`.
5. **Engineer2 reservation entries have never-closed `done` channels.** `internal/engineer2/dispatcher.go:310-343` installs a placeholder `dispatchedSession{done: make(chan struct{})}` during `reserveExperiment`. If setup fails before `runSupervisedSession` overwrites it, deferred `releaseExperiment` just deletes the entry. A concurrent `Stop` snapshotting the map before the delete waits on a `done` that is never closed. Fix: close `done` in the deferred release, or defer the insert until the real cancel/done exist.
6. **Supervisor event forwarder can block forever on a full buffer.** `internal/engineer2/supervisor.go:127-141` selects only on `eventCh <- event` and `ctx.Done()`. Dispatcher creates `runCtx` from `context.Background()` at `dispatcher.go:327` and only cancels on `Stop`. On a terminal verdict/signal that returns from `Run` without cancelling, an opencode stream still delivering can wedge the goroutine. Fix: also select on a per-run `stop` channel closed by `Run`, or always cancel `runCtx` on supervisor exit.
7. **Error identity by string match.** `internal/engineer/service.go:502-506,263` and `internal/api/handlers_experiments.go:263` both branch on `strings.Contains(err.Error(), "no active run found")`. Producer at `service.go:1551` is a plain `fmt.Errorf`. Refactor of the message silently breaks both the rerun path and the HTTP 409 mapping. Fix: `var ErrNoActiveRun = errors.New(...)` + `errors.Is`.
8. **`ValidateOperatorToken` swallows non-`ErrNoRows` errors.** `internal/research/operator_tokens.go:143-166` returns `("", false)` with no log on any DB failure. Under a flapping DB every admin write becomes 401 with no server-log signal. Fix: `slog.Error` the unexpected error path.
9. **Supervisor hits DB per opencode event.** `internal/engineer2/supervisor.go:243-249` `handleEvent` calls `session.IterationRef(ctx)` → `ListEngineerIterationsBySession` for every streamed event. Not a bug, but a chatty hot spot. Fix: cache the iteration ref, refresh on `createIteration`/`Resume`.

Clean subsystems: `internal/live/broker.go`, admin gate in `internal/api/auth_validator.go` + `internal/httpserver/router.go`, sha256/hash-only token storage in `internal/research/operator_tokens.go`, dynamic SQL builders in `operator_control.go` and `manifest_context.go` (whitelisted column names only), the WebSocket path, `internal/opencode/ingest.go` lock discipline, and the critic/chronicler/engineer2 reviewed-workspace handoff touched by PR #14.

---

## Frontend findings (web/)

Overall solid. New surfaces (`/engineer-sessions` drilldown + `EngineerSessionPanel`, `/admin/tokens` manager) are zod-validated at the fetch boundary, route through `api-client`, and ship vitest coverage. No `dangerouslySetInnerHTML`, no `as any`, no `@ts-ignore`, no token leak, no raw-URL interpolation, no subscription leaks in the live broker.

1. **`/admin/tokens` has no nav entry.** `web/src/components/layout/nav-bar.tsx:21-52` omits the route registered at `router.tsx:224-228`. Operators reach token issuance only by typing the URL. Fix: add a "Governance" or "Admin" nav link.
2. **Engineer session header never refreshes.** `web/src/lib/use-engineer-session.ts:40-54` + `routes/engineer-sessions/$sessionId.tsx:31-33` — `useEngineerSessionDetail` takes no `refetchInterval`, the route has no `useLiveSubscription`, and `poll` is derived from `session?.status === 'running'` — a value the session blob never updates. Operator opens a running session; status terminates; header still reads "running" and dependent polls hammer a done session. Fix: status-driven poll on the detail hook, or `useLiveSubscription` on `experiments` with an `engineer_session` ref.
3. **Revoke failures vanish silently.** `web/src/routes/admin-tokens/index.tsx:53-58,202-213` reads `issueMutation.isError` but never `revokeMutation.isError`. A `404 token_not_found` or `401` on revoke gives the operator no feedback. Fix: render `formatApiError(revokeMutation.error, 'Revoke failed')`.
4. **Experiment detail header skips zod.** `web/src/routes/experiments/$experimentId.tsx:114-125` uses raw `fetchApi<{ proposal: { proposal: { title: string; summary?: string } } }>` instead of `fetchApiParsed`. Commit 6aa4401 removed exactly this pattern; these secondary queries were missed. Any envelope rename crashes the page instead of surfacing `contract_violation`. Fix: schemas in `lib/schemas/*` + `fetchApiParsed`.
5. **Admin-token copy-failed sticks forever.** `web/src/routes/admin-tokens/index.tsx:60-68` — success branch clears `copyFeedback` after 1500 ms; failure branch never clears. Safari private / iframe users see "Copy failed" permanent. Fix: `.finally` or a second timer.
6. **Artifact preview bypasses `api-client`.** `web/src/routes/artifacts/$artifactId.tsx:46` uses raw `fetch('/api/v1/artifacts/...')` — no `BASE_URL`, no `ApiError`. Works today on same-origin dev; breaks under `VITE_API_URL=` cross-origin. Fix: route through `fetchApi` or add a `fetchApiText` helper.
7. **`CopyPath` swallows clipboard failures silently.** `web/src/components/panels/engineer-session-panel.tsx:166-173` fires `void navigator.clipboard?.writeText(value)` with no feedback. Firefox private / HTTP dev makes `clipboard` undefined; click silently does nothing. Fix: `.catch()` + inline toast/indicator.
8. **Jobs dashboard paginates 4,000 rows to compute four counters.** `web/src/routes/jobs/index.tsx:77-123` walks up to 20 pages × 200 jobs for `running/failed/queued/succeeded` on every mount, scaling linearly with `workflow_runs` depth. Fix: dedicated summary endpoint, or lean on the server-cached control-plane snapshot.
9. **`useEngineerSessionsList` polls every 5 s unconditionally.** `web/src/lib/use-engineer-session.ts:20-38` — `refetchInterval: RUNNING_REFETCH_INTERVAL_MS` runs even when nothing is running. Fix: function-of-data interval, mirroring `useEngineerSessionForExperiment`.
10. **List routes still bypass zod.** Council, dashboard, discovery, entities, experiments list, llm, manifests, proposals, taste, threads — all use raw `fetchApi<T>()` with hand-written generics, bypassing the 6aa4401 boundary rule. Backend shape drift surfaces as a downstream `undefined` crash rather than a clean `contract_violation` at the fetch site. Fix: migrate each list route to `lib/schemas/*` (one per PR).

Clean areas: `error-boundary.tsx`, rate-limited `telemetry.ts` (no token leak), `live-updates.tsx` teardown, `api-client.ts` admin-token header gating + dev-only 401 hint, engineer schemas, operator-token schemas (match Go JSON tags), metrics schema parity, jobs failure-diagnostics panel, engineer-session-panel + engineer-sessions tests.

---

## Infra, migrations, CI findings

Migration hygiene is solid structurally: 38 numbered migrations, each with a matching up/down pair, no gaps, no duplicates, `DROP ... IF EXISTS` on down files. `scripts/migrate.sh` is unusually thorough — own `schema_migrations` table with checksum pinning, `audit` mode diffing a fresh build against the live schema, automatic baselining on match. CI covers backend lint/test, frontend lint/typecheck/test, plus a real-stack e2e; no `continue-on-error: true`.

1. **CHECK-constraint rewrites rescan under `AccessExclusiveLock`.** `migrations/000038_git_artifact_kinds.up.sql:1-21` (plus 000012, 000013, 000014, 000015, 000017, 000018, 000019, 000020, 000021, 000022, 000025, 000026, 000028, 000031) use `ALTER TABLE ... DROP CONSTRAINT ... ADD CONSTRAINT ... CHECK (...)`, which blocks all reads and writes on the table for the rescan. On a real artifact store this freezes dispatch and run sync. Fix: `ADD CONSTRAINT ... NOT VALID` + separate `VALIDATE CONSTRAINT` (`ShareUpdateExclusiveLock` only).
2. **`CREATE INDEX` without `CONCURRENTLY` on populated tables.** `migrations/000029_operator_control_plane.up.sql:33-39`, `migrations/000034_experiments_workspace.up.sql:5-7`, `migrations/000035_experiment_runs_git_iteration.up.sql:5-11` (includes a `UNIQUE INDEX`), `migrations/000036_proposals_success_criteria.up.sql:4-7`. Each builds under `ShareLock`, blocking all writes to the target table. Operator UI tails and the engineer sync loop stall. Fix: a `CREATE INDEX CONCURRENTLY` variant (needs finding 3 first).
3. **Migration runner wraps every file in a transaction, so `CONCURRENTLY` is structurally impossible.** `scripts/migrate.sh:254-261`. Postgres rejects `CREATE INDEX CONCURRENTLY` inside a transaction, so even a well-intentioned author hits an immediate apply error. Fix: detect an `-- @migrate:concurrent` pragma or filename suffix, run those statements outside the surrounding `BEGIN`/`COMMIT`, still record the row at the end.
4. **Unindexed foreign keys on `ON DELETE SET NULL` relations.** `migrations/000012_engineer_workspaces_and_artifacts.up.sql:23` (`experiment_runs.parent_run_id`), `migrations/000032_engineer_iterations.up.sql:4` (`engineer_iterations.workflow_run_id`), `migrations/000033_critic_reviews.up.sql:4,14` (`critic_reviews.workflow_run_id`, `critic_reviews.llm_run_id`). A parent delete or update sequentially scans each child; `llm_runs` and `workflow_runs` are the two highest-churn tables. Fix: partial indexes `WHERE <col> IS NOT NULL` on each.
5. **Action-version drift between CI workflows.** `.github/workflows/test.yml:23-26,61-65` pins `checkout@v4`, `setup-go@v5`, `setup-node@v4`; `.github/workflows/e2e.yml:52-63,130` pins `checkout@v5`, `setup-go@v6`, `setup-node@v5`, `upload-artifact@v4`. Two active workflows resolving to different action majors diverge on caches, Node fetch strategy, and `setup-go` internals. Fix: unify, ideally pinning to commit SHAs.
6. **e2e workflow bypasses the project's own migrator.** `.github/workflows/e2e.yml:72-77` shells out to `psql` in a for-loop over `migrations/*.up.sql` instead of `./scripts/migrate.sh apply`. `schema_migrations` bookkeeping, the `pg_advisory_xact_lock(26041936)` guard, checksum tracking, and baseline logic are never exercised by CI — a `migrate.sh` regression ships green. Fix: `./scripts/migrate.sh apply`.
7. **Engineer v2 env vars drift between `.env.example` and CLAUDE.md.** `.env.example:153-178` defines `AUTOLAB_RESEARCH_ROOT`, `AUTOLAB_MCP_ENABLED`, `OPENCODE_*`, `ENGINEER_*`, `CRITIC_*`. None listed in CLAUDE.md "Critical Environment Variables"; some materially affect spend (`ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS=2500`) or alerting (`CRITIC_REVISE_RATE_ALERT=0.3`). A new operator relying on CLAUDE.md as a checklist misses them. Fix: either append to CLAUDE.md or trim CLAUDE.md to a pointer at `.env.example`.

Clean areas: migration pair coverage (38/38, no gaps/dupes), seed/column alignment, Go/Node version alignment (1.25.5 / Node 24 across workflows and `go.mod`), docker-compose, no `continue-on-error: true`, no real credentials in `.env.example`, Makefile targets route through tracked scripts.

---

## Major feature proposal: Operator Audit Trail

Three of the top backend findings (attribution dropped, token admin unaudited, service triggers unaudited) all point at the same gap: the `audit_events` table exists, the per-operator token system exists, the middleware threads identity into context — but the audit emitters never consume it, and the highest-privilege operations never emit at all. This is the single most leveraged place to spend a day right now.

Proposed slice:

1. **Attribution backfill (backend, half day).** Add a `recordAuditEvent` helper variant that pulls `ActorRef` from `OperatorNameFromContext(r.Context())` (fallback `"human"`). Convert the ~10 existing call sites. Add audit rows for the token issue/revoke handlers and for every admin trigger (`RunEngineerDispatch`, `RunScout`, etc.) using the same helper. Add a Go unit test that asserts each admin route, when exercised with a DB-issued token, writes an `audit_events` row whose `ActorRef` equals the token's `operator_name`.
2. **`/api/v1/admin/audit` list endpoint (backend, few hours).** Filterable by `actor_ref`, `target_kind`, `action`, time range; cursor-paginated; gated by the same middleware. Schema already exists on `audit_events`; this is a pgx query + chi handler.
3. **`/admin/audit` operator route (frontend, half day).** Timeline view with filters matching the API, per-operator drilldown link, CSV export for compliance. Wire it into `nav-bar.tsx` alongside the `/admin/tokens` entry (this also resolves frontend finding #1). Use `fetchApiParsed` with a schema in `lib/schemas/audit.ts` and route-level `useLiveSubscription` on a new `audit` broker topic for near-real-time updates.
4. **Broker topic + publish on insert (backend, small).** Publish `UpdateEvent` on topic `audit` whenever `recordAuditEvent` inserts, so the dashboard gets live tail without polling.

Together this closes three audit findings, gives a real dashboard where there is currently none, makes the per-operator token system actually visible end-to-end, and takes roughly two engineer-days. It's also a natural prerequisite for anything compliance-adjacent (SOC2, ISO) and for post-incident forensics on destructive admin actions.

---

## CI gate snapshot

| Gate | Result |
| --- | --- |
| `make lint` (go vet + gofmt diff) | PASS |
| `go test ./...` | PASS (42 packages, all `ok`) |
| `npm run lint` (eslint) | 0 errors, 22 `react-hooks/exhaustive-deps` warnings (pre-existing) |
| `npx vitest run` | 91/91 tests, 27 files |
