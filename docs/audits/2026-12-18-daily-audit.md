# Daily Code Audit — 2026-12-18

Run by the "Daily Code Review + Potentiation" routine. Four subagents reviewed the backend, frontend, security surface, and test/architecture posture in parallel. Working tree is clean on branch `claude/happy-franklin-8v05az`; `HEAD` is `a1afd1e` (engineer2 slice 4c merge).

## Summary

- **Build + typecheck + lint + tests all green.**
  - Go: `go build ./...`, `go vet ./...`, `gofmt -l` all clean. `go test ./... -count=1 -timeout=3m` → 272 PASS / 0 FAIL / 55 SKIP across 44 packages. All 55 skips are legitimate env/binary gates, not disabled tests.
  - Web: `npm run lint` passes with 22 `react-hooks/exhaustive-deps` warnings; `tsc --noEmit` clean; `vitest run` passes 91/91.
- **One real security finding (HIGH):** the MCP engineer bearer token's "opaque" portion is never compared against anything stored for the session; combined with the public `GET /api/v1/engineer-sessions` list endpoint, it is a session-forgery path.
- **No TODO/FIXME/XXX anywhere under `internal/`** — unusually clean.
- **Dead-weight observation:** engineer v1 and engineer2 both fire every discovery cycle. This is the one piece of architecture that can actively waste money today.

## Backend audit

### Build/lint status
- `go build ./...`: PASS
- `go vet ./...`: PASS
- `gofmt -l`: clean

### Findings (severity-ordered)

- **[MED] `internal/engineer2/dispatcher.go:310-343`** — `reserveExperiment` inserts a placeholder `dispatchedSession{cancel: func(){}, done: make(chan struct{})}` into `inFlight`. If `Stop(ctx)` runs between reservation and `runSupervisedSession` overwriting the entry, Stop ranges the map, calls the no-op cancel, and then blocks on `<-item.done` which is never closed. Dispatcher shutdown hangs on any in-flight dispatch race until the caller's ctx deadline fires.
- **[MED] `internal/engineer2/session.go:228-230`** — After `SetEngineerSessionOpenCodeSessionID` fails inside `Start`, the function returns without the paired `CompleteWorkflowRun(failed)` + `TerminateEngineerSession` cleanup that every neighboring error path performs (lines 193-204, 215-226). Leaves an orphan `running` engineer_session + workflow_run row, and the just-created opencode session is not aborted either.
- **[MED] `internal/engineer2/supervisor.go:127-141`** — On ctx cancellation the stream goroutine can still be parked inside `stream.Next()` (SSE read). It only unblocks when `defer stream.Close()` fires on the main goroutine's return. If `ssestream.Stream.Close()` does not sever the TCP read, the goroutine lives on until the next inbound frame — a slow-leak on crashed upstreams.
- **[MED] `internal/engineer2/supervisor.go:127-220`** — When `Run`'s stream terminates with buffered events still in `eventCh` (cap 256), the `select` may pick `streamErrCh` first and return via `failSession`, dropping the final `message.updated` / `session.idle`. Observable as missing ingest events / stale iteration state on stream-end races.
- **[LOW] `internal/engineer2/session.go:634-642`** — `ObserveTurn(tokensIn, tokensOut, costCents)` discards both token params; only cost + turn count are recorded. Any caller relying on token-based budgeting silently reads zero.
- **[LOW] `internal/engineer2/dispatcher.go:272, 298`** — `markRunFailed` and `Kill` have their returns swallowed with `_ =`. If the DB/store call fails here the experiment_run row stays in `running` with no retry path.
- **[LOW] Cleanup uses unbounded `context.Background()`** — session.go:193/199/215/221/273/777/818/820, supervisor.go:326/337, dispatcher.go:272. Intentional to survive caller-ctx cancellation, but none carry a timeout except `killSession` (supervisor.go:456, 15s). A wedged DB during shutdown can block indefinitely.
- **[LOW] `internal/engineer2/post_run_supervisor.go:266`** — `fmt.Sprintf("Review stage: post_run")` has no verbs; `Sprintf` → `fmt.Sprint` or a literal string.

## Frontend audit

### Lint / typecheck / test status
- `npm run lint`: PASS, 0 errors, **22 warnings** (all `react-hooks/exhaustive-deps`), clustered in `routes/entities/index.tsx` (7), `routes/council/index.tsx` (4), `routes/taste/index.tsx` (3), `routes/experiments/index.tsx` (2); two ref-in-cleanup warnings in `lib/live-updates.tsx` (lines 319, 433).
- `tsc --noEmit`: PASS.
- `vitest run`: PASS, 91/91, 13.2s.

### Findings (severity-ordered)

- **[HIGH] `web/src/routes/artifacts/$artifactId.tsx:46`** — Raw `fetch()` bypasses `fetchApiParsed`. The only direct `fetch` in the route tree; skips the `{code,message,error}` envelope decoding, the 401 admin warning, and emits a generic `Error('Failed to fetch artifact preview')` that `formatApiError` cannot humanize.
- **[HIGH] `web/src/routes/admin-tokens/index.tsx:204-212`** — Destructive one-click revoke. No confirmation dialog and no undo; a stray click silently invalidates a teammate's credential. Also no live-subscription or key-driven refetch on `audit`/`admin-tokens` topics, so two operators revoking concurrently race.
- **[HIGH] `web/src/routes/experiments/$experimentId.tsx:329-363`** — Pause / Cancel / Rerun / Engineer-sync all fire on single click with no confirmation; Cancel on a running experiment with budget already burned is irreversible. Buttons rely on color (coral) alone for severity signaling.
- **[MED] `web/src/routes/dashboard/index.tsx:54-67`** — Three `useQuery` calls (`overview`, `experiments`, `reports`) don't destructure `isLoading`/`isError`; the page silently renders empty cards on fetch failure. Only one "Loading pipeline status..." placeholder exists on line 242, scoped to the overview feed.
- **[MED] `web/src/routes/entities/index.tsx:84-87` and similar** — 14 of the 22 lint warnings are "fallback-coalesced arrays make `useMemo` deps change every render" (`const items = data?.items ?? []` then `useMemo(..., [items])`). Memos bust on every render; in `entities` and `council` the memo bodies walk 1000-item lists.
- **[MED] `web/src/lib/live-updates.tsx:319,433`** — Refs read in effect cleanups without a snapshot; currently safe (refs are initialized once) but one future assignment would leak timers / fail to unregister a subscription.
- **[MED] `web/src/routes/admin-tokens/index.tsx:20-27`** — Token issuance hand-rolls `postApi<unknown>` + `safeParse` instead of using `fetchApiParsed`; on schema mismatch throws a plain `Error`, so the `contract_violation` ApiError mapping in `formatApiError` is skipped.
- **[LOW] `web/src/components/layout/root-layout.tsx:14`** — Only a single root `ErrorBoundary` (keyed by pathname). A crash in any route nukes the whole main area; detail pages that embed panels (`EngineerSessionPanel`, etc.) have no local boundary.
- **[LOW] `web/src/components/layout/nav-bar.tsx:103-109`** — Nav disclosure missing `aria-expanded`/`aria-controls`; no Escape-to-close or focus trap; outside-click relies on `mousedown` only.
- **[LOW] Schema drift** — `web/src/lib/schemas/experiments.ts` omits `git_sha`, `iteration`, `backlog_item_id`, `experiment_kind`, `parent_experiment_id` that `internal/research/store_experiments.go` returns. Hidden by `.passthrough()` so no runtime break, but typed consumers can't see the fields.

Clean: no `any` casts, no `@ts-ignore`, no `dangerouslySetInnerHTML`, no missing WebSocket cleanup.

## Security audit

### Overall posture

Good hygiene overall. pgx uses bound parameters everywhere (no `Sprintf`'d SQL), the per-operator token store hashes with sha256 + constant-time compare, raw tokens are returned exactly once at issuance and never logged, `exec.CommandContext` is used with argv (no shell), git-clone URLs are strictly validated to `https://github.com/{owner}/{repo}`, Python worker invocations take payload via stdin JSON, no `dangerouslySetInnerHTML` or markdown renderer in the frontend, workspace paths are built from UUID primary keys so path traversal is not reachable, CORS is restricted to localhost origins and `X-Operator-Token` is not in `AllowedHeaders` (incidental CSRF protection), `.env`/`.env.local` are gitignored and no committed secrets were found.

### Findings (severity-ordered)

- **[HIGH] `internal/mcpserver/session.go:44-47` + `internal/mcpserver/session_helpers.go:19-27`** — MCP bearer auth ignores the opaque secret. `parts[2]` is only checked for non-empty, never compared against anything stored for the session; `currentEngineerSessionContext` then loads the session by id alone. Combined with the unauthenticated `GET /api/v1/engineer-sessions` list (`internal/httpserver/router.go:167`) which exposes live engineer-session UUIDs, any external caller to `/api/v1/mcp/engineer` can forge `Authorization: Bearer session:<leaked-uuid>:anything` and invoke MCP tools — including the writes `autolab_declare_ready_for_review`, `autolab_declare_blocked`, `autolab_request_architect_revision` (`tools_signals.go:41-`), and reads `autolab_search_memory`, `autolab_fetch_proposal_context` (`tools_readonly.go:48-`). Fix: on session creation, store `sha256(opaque)` next to the session row and compare in constant time inside `currentEngineerSessionContext`; or move `/engineer-sessions` list behind the admin middleware and treat the session UUID itself as the secret.
- **[MED] `internal/api/handlers_admin.go:33-62`** — `POST /api/v1/client-errors` is unauthenticated with no `http.MaxBytesReader` and no rate limiting (`rg -n 'MaxBytesReader|RateLimit' internal/` returns nothing). Each call decodes unbounded JSON and emits a structured `slog.Error` with attacker-controlled strings. An unauthenticated client can flood logs / disk or exhaust memory with a single large POST. Classic log-injection is mitigated by JSON-encoded slog, but availability isn't.
- **[MED] `internal/httpserver/router.go:194-197`** — Admin routes fail-open when `OPERATOR_ADMIN_TOKEN` is unset. The middleware is only installed if `adminToken != ""`, so a deployment that forgets the env var leaves every `/api/v1/admin/*` write (including `IssueAdminToken`, `RebuildManifest`, `CancelExperiment`) world-writable. Documented behavior, but inverts the usual fail-closed default.
- **[LOW] `internal/fulltext/service.go:181-191`** — Admin-gated SSRF via `pdf_url`. `downloadPDF` accepts whatever is stored in `metadata.pdf_url` and passes it to `http.NewRequestWithContext` with no scheme/host allowlist. An attacker who can seed that metadata — any discovery source that round-trips third-party fields, or admin access — can point it at `http://169.254.169.254/...`. Admin gating limits blast radius; a strict arxiv/openalex/https allowlist would close it.
- **[LOW] `web/src/lib/api-client.ts:8`** — `VITE_OPERATOR_TOKEN` is inlined into the production JS bundle. Matches the documented shared-secret design, but anyone who can load the operator frontend can read the admin token from the bundle. The per-operator `operator_tokens` flow is the better long-term path.

Categories reviewed and clean: timing-safe compares, SQL injection, command injection, path traversal in workspace materialization, XSS, secrets in repo.

## Coverage & architecture

### Test status

- **Go suite: 272 PASS / 0 FAIL / 55 SKIP** across 44 packages. 55 skips are env/binary-gated (DB integration, engineer2 e2e, opencode-binary), not disabled tests.
- **Zero-test packages:** `cmd/lab`, `internal/postgres`, `internal/ingest` (root; `ingest/arxiv/` is tested).
- **Thin test coverage** (test-file-to-source ratio):
  - `internal/postgres` 0/1
  - `internal/api` 5/21 — 21 handler files, 3 handler tests
  - `internal/engineer` 3/8 — v1 paths lightly covered
  - `internal/research` 11/28 — many store modules untested
  - `internal/providers` 8/17 — `deepseek_analysis.go`, `kimi_analysis.go`, `critic_prompt.go`, `attachments.go`, `discovery_agenda.go`, `openai_compat_chat.go`, `trace_error.go` have no tests
  - `internal/critic` 1/2 — `prompt.go` untested
- **TODO/FIXME/XXX/HACK/BUG under `internal/` and `web/src/`:** zero.

### Repo hygiene

Six stale root-level planning docs duplicate the pattern already archived in `docs/archive/`; they are pre-engineer2 artifacts whose content has since landed. Suggest moving to `docs/archive/` (or splitting the biggest one into a short post-mortem):

- `automated-research-lab-spec.md` (606 lines, 2026-03-10)
- `automated-research-lab-implementation-plan.md` (890 lines, 2026-03-12)
- `automated-research-lab-technical-design.md` (1,017 lines, 2026-03-12)
- `engineer-critic-harness-design.md` (660 lines, 2026-04-19, pre-slice-1)
- `engineer-critic-harness-plan.md` (**8,349 lines**, 2026-04-19; its runbook sibling is already in `docs/operators/`)
- `operator-qa-report-2026-04-17.md` (211 lines; its 04-16 sibling already lives in `docs/archive/`)

`AGENTS.md`, `CLAUDE.md`, `README.md` stay at root.

### Top improvement ideas (ranked)

1. **Retire engineer v1 and make engineer2 the only dispatcher.** `internal/automation/discovery.go:240-296` unconditionally fires both `engineerDispatch` and `engineer2Dispatch` in sequence every cycle, and `internal/app/app.go:148-566` wires the full v1 stack (`engineerDispatcher`, `engineerSyncer`, `engineerReader`, `engineerController`, `engineerService`) alongside v2. No feature flag; both are live. Risks: duplicate launches, double LLM spend, ambiguous attribution, confused operators. Shape: `ENGINEER_DISPATCHER=v1|v2` (default `v2`), stop constructing v1 when unset, delete the `/engineer` handler shim once no proposals pin to it, and move `internal/engineer/` behind a legacy build tag. Engineer2 slice 1-4c has landed, migrations 000035-000038 reflect the v2 data model, docs already point at `engineer-v2-runbook.md`.
2. **Expose `/admin/metrics` on the operator UI.** The endpoint is wired (`internal/research/metrics.go` `ControlPlaneMetrics`) and `web/src/lib/schemas/metrics.ts` has a zod schema with a passing test, but **no route under `web/src/routes/` consumes it.** Operators cannot see queue depth by workflow_kind, LLM token sums (1h/24h/7d), per-provider p50/p95/p99 latency, or 24h/7d cost. Shape: add `/metrics` route that calls `fetchApiParsed(metricsSchema)` and renders four tile groups; invalidate on `jobs`/`experiments`/`llm` live-events. Low risk, high payoff.
3. **Harden partial-failure paths in engineer2 with unit-level fault injection.** Every meaningful engineer2 failure mode is gated on env flags or external binaries, so CI never exercises them. The documented `providers.ErrProviderRunNotFound` → `failure_class="provider_run_expired"` contract has no in-repo test. Shape: table-driven tests in `internal/engineer2/dispatcher_test.go` with a fake `ComputeProvider` returning `ErrProviderRunNotFound`, HTTP 5xx, context deadline, and partial-write outcomes; assert the `failure_class/failure_stage/retryable` triple lands on the row.
4. **Fill the provider test gap for deepseek and kimi.** `openai`, `anthropic`, `gemini`, `mock_analysis` all have paired `_test.go` files; `deepseek_analysis.go` and `kimi_analysis.go` do not. With `DEFAULT_ANALYSIS_PROVIDER` able to promote any of these to primary, an unparsed-response regression silently poisons Scout/Architect/Reviewer. Port the `openai_analysis_test.go` pattern (httptest server, structured-output decoding, error envelope).
5. **Archive the root-level planning docs** above and split the 8,349-line `engineer-critic-harness-plan.md` into a terse post-mortem; its content is implemented and it is the single largest source of repo-root noise.

---

## Recommended Feature of the Day: **Retire engineer v1**

Both dispatchers running every automation cycle is the only architectural dead-weight that can actively cost money and corrupt audit trails today; every other item on this list is additive polish. The engineer2 slice 1-4c migrations, runbook, and discovery wiring are already in place, so the switch is a code-removal task rather than a new build, and it unlocks simpler stories for metrics, fault injection, and provider tests by cutting the engineer surface area in half.

## Suggested immediate follow-ups

1. **Patch the MCP opaque-secret bypass** (security HIGH) — quick fix: store `sha256(opaque)` on session creation, compare in constant time in `currentEngineerSessionContext`.
2. **Add confirmation dialogs to the three destructive one-click flows** (frontend HIGH) — token revoke, experiment pause/cancel/rerun.
3. **Add `http.MaxBytesReader` + simple IP-bucket rate limit to `/client-errors`** (security MED).
4. **Investigate the dispatcher-shutdown race in `engineer2/dispatcher.go:310-343`** (backend MED).

Nothing in this audit changed working-tree state; no files were edited.
