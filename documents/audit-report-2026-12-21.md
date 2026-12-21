# AutoLab Daily Audit — 2026-12-21

Automated repo-wide review run by five parallel subagents (Go backend, web frontend, security, tests + migrations, feature scouting). Branch under review: `claude/happy-franklin-fa5xwp` at `a1afd1e` (clean working tree; no commits in the last 48 h). Repo footprint: 246 Go files across 37 `internal/` packages, 110 TS/TSX files in `web/src`, 38 migration pairs.

Two findings in this report were spot-checked against source (the admin-middleware install condition at `internal/httpserver/router.go:195` and the single-flight ctx contamination at `internal/cache/ttl.go:57`); the rest are reported as the reviewing agents filed them and should be confirmed before any fix is merged.

---

## 1. Headline findings (most important)

### H1 — Admin middleware only installed when `OPERATOR_ADMIN_TOKEN` is set
`internal/httpserver/router.go:194–197` gates the whole admin middleware group on `if adminToken != ""`. A DB-only deployment (per-operator tokens via `operator_tokens`) that omits the env var — believing DB auth suffices — exposes every `/api/v1/admin/*` write and `/experiments/{id}/{cancel,pause,rerun}` with no gate at all. The code comment flags this as intentional for "backward compat with tests and dev-without-env setups," and `CLAUDE.md` restates it, but nothing refuses to boot, warns on startup, or surfaces the open state in `/healthz`. Attack path: fingerprint AutoLab on a known port → `POST /api/v1/admin/engineer/dispatch` with any body → full compute-provider execution unauth'd. Fix is small: refuse to start (or force "safe mode" that keeps reads but 503s writes) when no admin token and no `operator_tokens` rows exist, and emit a startup WARN in all other open-mode cases.

### H2 — Single-flight cache poisons waiters with primary caller's context
`internal/cache/ttl.go:57` runs the loader with the first caller's `ctx`, then stores whatever error comes back in `c.loadErr` (line 60). If the primary caller's HTTP client disconnects before the loader finishes, pgx returns `context.Canceled`, that error is written to `c.loadErr`, and every concurrent waiter at line 51 returns `context.Canceled` even though their own contexts are healthy. This cache backs the 30-subselect `/control-plane/overview` endpoint — the dashboard. Effect: one operator closes a tab mid-refresh and every other operator's dashboard fails for the length of one fetch. Fix: run `load` under a detached context derived from the parent's values only, or on `ctx.Err()` don't store the error; retry the loader for the next caller.

### H3 — Operator-visible mutations have no `onClick`
`web/src/routes/proposals/index.tsx:365–374` renders Approve / Request Revision / Reject as fully styled buttons with no handler and no mutation wired. Operators click the page's primary CTAs and nothing happens — no error, no network call, no toast. The council and strategic-council routes expose working approval paths, but this list is the common entry point. Either wire to the existing `POST /api/v1/admin/proposals/{id}/approve` or disable the buttons with a tooltip until wired.

### H4 — Manifest explorer hero card ternary is inverted
`web/src/routes/manifests/index.tsx:405–408`: `manifest.summary ? stableHeadline : trimManifestSummary(manifest.summary)` returns the canned stable string whenever a summary exists, and the empty-trimmed fallback otherwise. So the actual chronicler-produced summary is never shown on the `/manifests` hero card. Trivial swap of the ternary branches.

### H5 — `ApproveProposal` silently swallows DB errors in the manifest/strategic-council fan-out
`internal/api/handlers_proposals.go:297–316` gates the cascade on `if threadID, err := h.lookupProposalThreadID(...); err == nil`. Any non-nil error (not just `pgx.ErrNoRows`) skips manifest refresh + strategic-council submission, the 202 still returns, and nothing is logged. Result: an approved proposal with no downstream work queued, no alarm. Minimum fix: `errors.Is(err, pgx.ErrNoRows)` discriminator + `slog.Error` on everything else.

### H6 — `/jobs` summary refetches 20 × 200 workflow runs on every live `jobs` event
`web/src/routes/jobs/index.tsx:77–123` paginates up to 4 000 rows for a handful of counters, and the `['jobs']` prefix invalidation in `useLiveSubscription` triggers it on every live event. During active discovery that's multiple refetches per second → hundreds of MB of client traffic and flickering tiles. Either compute these counters server-side (add to `/admin/metrics` or `/control-plane/overview`) or scope the subscription's invalidation to narrower keys.

---

## 2. Security findings (verify before shipping fixes)

- **S1 (H1 above).** Admin middleware install condition — covered.
- **S2.** No startup warning when admin routes are open (`internal/app/app.go:672–677`). Companion to H1; fix together.
- **S3.** `/api/v1/admin/metrics` and `/admin/live-stats` are ungated by design (`internal/httpserver/router.go:181`). They expose LLM cost totals, token sums, per-provider latency percentiles, and queue depth. Also triggers the uncached multi-CTE aggregation on every anonymous hit — DoS amplifier. Treat as business-sensitive and gate, or at minimum add a coarse per-IP rate limit.
- **S4.** No rate limiting anywhere. The most abusable anonymous endpoints are `POST /api/v1/client-errors` (log-flood), `GET /api/v1/memory/search` (pgvector query), `GET /api/v1/admin/metrics` (expensive aggregation), and `GET /api/v1/ws` (unbounded subscriber count). Add a lightweight token-bucket middleware keyed by remote IP for unauth'd endpoints.
- **S5.** `internal/fulltext/service.go:181/243` fetches whatever `metadata.pdf_url` an ingested feed provides — no scheme allowlist, no RFC1918/metadata-IP block, no redirect cap. Attack: a compromised upstream feed inserts an AWS metadata URL → operator hits hydrate → server fetches credentials. Admin-gated (so important rather than critical), but still a server-side-request-forgery primitive. Add a resolver hook that rejects non-public addresses.
- **S6.** `internal/discoverysources/releasefeeds/client.go:245/333` follows `<loc>` URLs from sitemap responses recursively, then fetches each entry. Catalog is hard-coded but the *contents* are attacker-influenceable if any catalog origin is compromised. Same SSRF mitigations as S5.

No SQL injection, no unsafe path traversal, no secret leakage in `llmtrace`, no wildcard CORS, and `operator_tokens` hashing / one-shot-return / revoke semantics check out.

---

## 3. Go backend findings

- **G1.** `internal/cache/ttl.go:57` — single-flight ctx contamination (H2).
- **G2.** `internal/httpserver/router.go:83–97` — CORS `AllowedHeaders` omits `X-Operator-Token`. Replaces go-chi/cors defaults, so a production browser serving the frontend from a different origin than the API fails preflight on every admin write. Dev works only because Vite proxies same-origin.
- **G3.** `internal/live/broker.go:183–203` — `onDrop` invoked while holding the broker write lock. Latent (today's handler is a `slog.Debug`), but any future handler that re-enters the broker self-deadlocks. Snapshot then unlock before dispatch.
- **G4.** `internal/jobs/manager.go:479` — in-memory fallback `Submit` runs jobs under `context.Background()`, so shutdown doesn't cancel them. Only reached without a persistent store configured, so low priority.
- **G5.** `internal/engineer2/supervisor.go:143–146` — prompt-dispatch goroutine can outlive `Run` (buffered 1-channel). Adds a local `cancel` deferred at `Run`'s end.
- **G6.** `internal/engineer2/dispatcher.go:326–343` — `runSupervisedSession` discards the request ctx (`_ = ctx`). Operators cancelling `POST /admin/engineer/dispatch` still start a full supervised session. Document or honor.
- **G7.** `internal/engineer/service.go:502–506` — `strings.Contains(err.Error(), "no active run found")` sentinel-by-string. Promote to `var ErrNoActiveRun = errors.New(...)` + `errors.Is`.

Inspected and clean: `internal/automation/discovery.go`, `internal/research/{store,store_experiments,store_proposals}.go` SQL paths, provider HTTP paths under `internal/providers/*_analysis.go` + `fulltext` + `ingest/arxiv` + `discoverysources/*/client.go` (all bodies `defer`-closed), `internal/api/live.go` WebSocket reader/writer lifecycle, persisted job manager recovery + requeue.

---

## 4. Frontend findings

- **F1.** `/manifests` hero card ternary inverted (H4).
- **F2.** `/proposals` row actions have no handlers (H3).
- **F3.** `/jobs` summary over-fetches on live events (H6).
- **F4.** `web/src/routes/artifacts/$artifactId.tsx:46–50` — raw `fetch` for preview bypasses `requestApi`, so mapped error codes become generic "Preview unavailable".
- **F5.** `web/src/routes/engineer-sessions/index.tsx` renders `LiveBadge` but the page has no `useLiveSubscription`; the badge tracks the global socket while data actually refreshes via a 5 s poll. Misleading.
- **F6.** `web/src/routes/engineer-sessions/$sessionId.tsx:30–33` — summary query has no `poll`; status pill lags state transitions until a navigation.
- **F7.** `web/src/routes/admin-tokens/index.tsx:53–58` — `revokeMutation.isError` never surfaced; silent failure.
- **F8.** `web/src/routes/dashboard/index.tsx:45–50` — live subscription invalidates `['experiments']`, `['reports']`, `['threads','detail']` via prefix match, reaching detail pages left open in other tabs. Scope narrower.
- **F9.** `web/src/routes/research/index.tsx:121–127` — "Search papers…" header box is a non-interactive `<div>`. Either make it a real input or remove it.
- **F10.** `web/src/routes/experiments/index.tsx:134–141` — clickable `<tr>` lacks `role="button"` and `aria-label`. Jobs page handles this correctly; mirror it.
- **F11.** `web/src/routes/council/index.tsx:197` — allocation-override PUT hard-codes `updated_by: 'operator-ui'`; backend now has real operator attribution via `OperatorNameFromContext`. Drop the field or let the backend win.
- **F12.** `web/src/routes/llm/index.tsx:120–127` — `stats` useMemo lists `promptVersions` in deps but doesn't use it; stale dep.

Inspected and clean: `web/src/lib/{api-client,telemetry,live-updates,format}.ts` (token handling, WS lifecycle, error mapping), `web/src/components/error-boundary.tsx` + root layout (per-pathname boundaries), all detail-page zod parsing via `fetchApiParsed`, admin-token reveal state kept out of React Query cache.

---

## 5. Tests and migrations

Coverage: 35/37 Go packages have `_test.go` siblings (gaps: `internal/ingest`, `internal/postgres`). 15/17 web routes have `.test.tsx`. All 38 migration pairs have matching up/down.

Top five test gaps where a regression would silently break an operator flow:

- **T1.** `internal/api/handlers_admin_tokens.go` — no HTTP-level test of `IssueAdminToken` / `RevokeAdminToken` / `ListAdminTokens`. A regression blocks credential rotation.
- **T2.** `internal/api/handlers_proposals.go:262 ApproveProposal` — the full fan-out (status flip → manifest refresh → strategic council → audit event) is untested. Related to H5.
- **T3.** `internal/api/operator_control.go` — `PutThreadAllocationOverride`, `DeleteThreadAllocationOverride`, `RerunExperiment`, `ReplanThread` have no HTTP tests; only reads are covered.
- **T4.** `internal/providers/{deepseek,kimi,openai_compat_chat}` — zero tests. Shape changes drop two seeded council seats silently.
- **T5.** `internal/manifests/refresher.go` `PersistedRefresher.Schedule*` — untested; a no-op regression freezes every manifest-fed operator screen.

Migration findings:

- **M1.** Important — `store_experiments.go:462 ListEngineerSyncCandidates` runs `WHERE status IN ('queued','starting','running') AND provider_run_id IS NOT NULL AND provider_run_id <> '' ORDER BY updated_at ASC` on every automation tick. Existing indexes on `experiment_runs` don't cover it. Growing seq-scan as terminal runs accumulate. Add a partial index on `(updated_at) WHERE status IN ('queued','starting','running') AND provider_run_id <> ''`.
- **M2.** Nit — `000038_git_artifact_kinds.down.sql` deletes rows on rollback (`DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')`). Document the data loss or soft-flag instead.

No NOT-NULL-without-default adds, no RENAME/DROP COLUMN, enum expansions use `DROP CONSTRAINT IF EXISTS` + re-add correctly. `scripts/seed.sql` is drift-clean; `operator_tokens` correctly excluded from truncate so seed doesn't wipe credentials.

---

## 6. Suggested fix ordering

1. **H1 + S1–S2** — close the open-admin footgun. Add a startup check + explicit warn.
2. **H2 (G1)** — detach the single-flight loader's context. One-line behavioral fix.
3. **H5** — add the error-branch log + nil-safe guard in `ApproveProposal`.
4. **H3 + H4** — pure frontend; disable/wire the proposal buttons and swap the manifest-summary ternary.
5. **H6** — move the `/jobs` summary server-side.
6. **S4** — minimal per-IP rate limit middleware for unauth'd endpoints.
7. **M1** — add the `experiment_runs` partial index.
8. **Backfill tests** in T1 / T2 / T3 to lock the behavior in before touching the handlers.

No single-agent finding on its own looks like a production incident, but H1 + S3 + S4 together mean an unauthenticated internet-reachable deployment of today's codebase is a worse story than the design doc suggests. That's the first thing to fix.

---

## 7. Potential major feature — Operator Action Inbox

**The gap.** AutoLab classifies action-required state across five services but surfaces it on five separate pages. The dashboard shows aggregate counts (`internal/research/operator_control.go:169`) but every link is a dead end: there's no "mine / unacked / aging" filter, no single queue to triage from, and crucially **no retry route wired for `workflow_runs`**. The classifier populates `retryable=true` + `recommended_operator_action="fix_configuration_or_retry"` (`internal/jobs/manager.go:411, 425, 431`), `Store.RequeueWorkflowRun` exists (`internal/research/workflow_runs.go:533`) and is only wired for shutdown, and the UI dutifully renders `retryable: yes` next to nothing clickable (`web/src/routes/jobs/$jobId.tsx:216`). Operators are told what to do, then handed no way to do it.

**The proposal.** Ship an Operator Action Inbox: one route (`/inbox`) backed by one endpoint (`GET /api/v1/operator/inbox`) that unions five action-required streams into a typed, cursor-paginated feed — human-gate proposals, open council escalations, pending / human-gate strategic sessions, retryable failed experiment runs, retryable failed workflow runs. Each item carries `{kind, id, title, age, recommended_action, assignee?, acked_at?, deep_link}`. Add two writes: `POST /api/v1/admin/inbox/{kind}/{id}/{ack|assign|snooze}` for lightweight triage, and `POST /api/v1/admin/workflow-runs/{id}/retry` calling the existing `RequeueWorkflowRun` (mirroring `/experiments/{id}/rerun`). Row-level actions do the right thing inline: Approve / Reject on proposals, Resolve on escalations, Retry on runs, Snooze / Ack anywhere.

**Why now.**
- `operator_tokens` + `operator_name` context just landed (migration 000030 + `internal/api/auth_context.go`) — assignment and ack writes finally have a real identity to attribute to.
- Failure diagnostics + the `retryable` bit landed in migration 000029 and the UI already renders them; the actionable half is missing.
- Engineer v2 (migrations 000031–000038, commits `efbcd96`, `51c66b3`, `2702d85`) added new action-required terminal states (`budget_exceeded`, post-run critic revise loops). Operator paths are multiplying faster than the triage surface.
- The 2026-04-17 QA report shows QA having to hop seven routes to validate the pipeline — this is exactly the pain.

**Rough shape.**
- New table `operator_inbox_acks (kind, target_id, acked_by, snoozed_until, assignee, notes, updated_at)` keyed by `(kind, target_id)`; one migration.
- New aggregation `research.ListInboxItems(ctx, filters)` — SQL UNION across the five source queries with shared ORDER BY `age DESC`, joined against `operator_inbox_acks`. Reuse the existing 15 s TTL cache (already broker-invalidated).
- New handlers `handlers_inbox.go` (list + ack/assign/snooze) and one line in `handlers_jobs.go` for workflow retry; wire into `router.go` under the admin middleware.
- New UI route `web/src/routes/inbox/index.tsx` — filter chips (kind, mine, unacked, aging), one row component per kind with inline action, live-subscribed to `control-plane` + `jobs` + `council` topics.
- Emit `inbox_item_acked` / `inbox_item_retried` on `TopicControlPlane` so other tabs stay in sync.
- Dashboard tile becomes a deep link to `/inbox`, plus one new `inbox_total` counter in `ControlPlaneGovernanceOverview`.

**Non-goals.** No Slack / email / push delivery. No SLA policies or auto-escalation. No cross-entity proposal→experiment→report stitching (natural follow-on).

**Risk / unknowns.** (1) Idempotency of `RequeueWorkflowRun` on in-flight runs — verify each workflow kind re-reads from DB (`hydrate_paper` and `merge_candidate` deserve a sanity check). (2) Multi-operator contention on the same inbox row — add an `updated_at` version column for optimistic locking. (3) Query cost of the UNION across five tables at scale — should be fine at fixture scale but needs composite `(status, updated_at DESC)` indexes per source, measured against the 15 s cache budget.

This feature closes the loop that `operator_tokens` opened: real human identity + real failure diagnostics + real retry primitives now exist, but there's no single pane that turns them into triage. Unblocking that is worth more than another vertical.
