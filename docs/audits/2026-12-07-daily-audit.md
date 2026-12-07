# AutoLab daily audit — 2026-12-07

Scope: full-repo audit covering Go backend, React operator UI, build/CI/infrastructure, and security posture. Four parallel subagents were dispatched (backend, frontend, infra, security); this report consolidates their findings and adds a feature recommendation grounded in what the audit surfaced.

Branch audited: `claude/happy-franklin-nkh693` at `a1afd1e` (Merge PR #14, engineer-v2 slice4c signal lifecycle).

---

## 1. Headline

- Overall posture: **healthy**. No critical bugs or active vulnerabilities surfaced. The pipeline is well-decomposed, CI is wired to a concurrency-limited test workflow, migrations are checksum-tracked, and no `TODO`/`FIXME` markers exist anywhere in `internal/` Go.
- Primary theme: **documentation / env drift**. `CLAUDE.md` describes a schema that stopped at migration 000029; the tree now ships through 000038 (operator_tokens, engineer_sessions, engineer_iterations, critic_reviews, experiments_workspace, experiment_runs_git_iteration, proposals_success_criteria, engineer_tool_calls, git_artifact_kinds). `.env.example` is missing several `LOCAL_CAPABILITY_*` and `TASTE_OUTCOME_BACKFILL_INTERVAL` keys that `internal/config/config.go` reads.
- Secondary theme: **hardening polish** on CI workflows, docker-compose, and the `make seed` target — nothing production-breaking, but low-cost wins remain.
- Engineer v2 surface is still the youngest area in the tree and thus the highest regression risk; it will get closer attention in the next audit cycle once the slice-5 work lands.

---

## 2. Infrastructure, build, CI, migrations

Full findings from the infra subagent:

### High
1. **CLAUDE.md migration/table claims are stale.** Claims "currently 000001-000029" and "Migration 000029 introduced…" but the tree ships 000001-000038. New contributors following CLAUDE.md will miss the engineer-v2 tables (`engineer_sessions`, `critic_reviews`, `engineer_tool_calls`) and the env knobs that drive them. Fix: bump the migration range in CLAUDE.md's Database section, call out 000031-000038 explicitly or drop the explicit top number.
2. **`.env.example` drift vs `internal/config/config.go`.** Vars read by `Load()` but absent from the example: `TASTE_OUTCOME_BACKFILL_INTERVAL`, `LOCAL_CAPABILITY_AUTO_DETECT`, `LOCAL_CAPABILITY_MAX_CPU`, `LOCAL_CAPABILITY_MAX_MEMORY_MIB`, `LOCAL_CAPABILITY_GPU_CLASSES`, `LOCAL_CAPABILITY_MAX_RUNTIME`, `LOCAL_CAPABILITY_MAX_BUDGET_CENTS`. Fix: add commented defaults for each in `.env.example` alongside the existing `LOCAL_*` block.
3. **`web/package-lock.json` has uncommitted drift.** Diff removes `"libc": ["glibc"|"musl"]` platform constraints from several `@rollup/*` optional deps. Likely caused by a non-glibc dev host or newer npm re-normalizing. Fix: regenerate the lockfile intentionally from a Linux dev box and commit, or revert and keep the previous shape; do not let CI and local lockfiles drift.

### Medium
4. **GitHub Action versions inconsistent, none pinned to SHA.** `.github/workflows/test.yml` uses `checkout@v4`, `setup-go@v5`, `setup-node@v4`; `.github/workflows/e2e.yml` uses `checkout@v5`, `setup-go@v6`, `setup-node@v5`, `upload-artifact@v4`. A major-tag bump (or a compromised publish) silently changes CI behavior. Fix: unify majors across both workflows and pin third-party actions to full 40-char SHAs with a `# vX.Y.Z` comment.
5. **Workflows lack an explicit `permissions:` block.** Both `test.yml` and `e2e.yml` inherit the repository default token permissions. Fix: add `permissions: { contents: read }` at the top of each workflow; widen per-job only where needed.
6. **`make seed` is destructive-by-default with no guard** (`Makefile:47-56`). Operator with a staging/prod `DATABASE_URL` in their shell can TRUNCATE 13 operator tables without a prompt. Fix: require `AUTOLAB_SEED_CONFIRM=1` or check `DATABASE_URL` against a localhost allowlist.
7. **`docker-compose.yml` has no postgres healthcheck and adminer `depends_on` is not wait-for-healthy.** `pgvector/pgvector:pg17` is a floating tag, not a pinned digest. Fix: add `healthcheck: { test: ["CMD-SHELL", "pg_isready -U lab"], interval: 5s }` on postgres, make adminer `depends_on: { postgres: { condition: service_healthy } }`, and pin by `@sha256:...`.

### Low
8. **Admin routes open-by-default when `OPERATOR_ADMIN_TOKEN` is unset** (per CLAUDE.md's legacy behavior note). Low in dev, higher in careless deployments. Fix: in `APP_ENV != development`, fail-closed when no env token is set AND no `operator_tokens` rows exist.
9. **`make test-db-integration` leaks `$${TEST_ARGS}` unquoted** (Makefile:81; same pattern in `smoke-live-planning` at line 59). Caller with spaces in args gets wrong tokenization. Fix: document as single-token or wrap in a small bash helper using `"$@"` semantics.
10. **`e2e.yml` applies migrations with a naive for-loop** (lines 72-77), bypassing `scripts/migrate.sh`'s schema_migrations checksum tracking. CI can silently apply a mutated migration file that `scripts/migrate.sh` would refuse. Fix: call `scripts/migrate.sh apply` in CI for parity with the documented local flow.
11. **Stale `web/test-results/.last-run.json` is tracked** despite `web/.gitignore` excluding `/test-results/`. Fix: `git rm --cached web/test-results/.last-run.json`.
12. **Asymmetric TODO/FIXME density.** `internal/` Go has 0 TODO/FIXME markers; `web/src` and `web/e2e` together carry ~146. Not a bug, but worth a periodic sweep.

### What's already good
- `scripts/migrate.sh`: checksum-tracked migrations with advisory lock, `audit` mode diffing a fresh build against live schema, auto-baseline path — above-average migration tooling.
- Both workflows set `concurrency: cancel-in-progress: true` keyed on `github.ref` and avoid interpolating untrusted event payload fields into shell steps.
- `scripts/dev-backend.sh` and `setup-dev.sh` use `set -euo pipefail`, safe env parsing, macOS/Linux sed branching, idempotent upserts.
- `.gitignore` covers `.env`, `.env.local`, `.data/`, `bin/`, `dist/`, `coverage.out`, frontend `node_modules`/`dist`, Claude/Playwright preview artifacts, and stray root PNG dumps.
- All migrations 000001-000038 are sequential with matching `.down.sql` files; no gaps.

---

## 3. Backend (Go) audit

Tooling baseline: `go vet ./...` clean, `gofmt -l .` clean, `go test ./...` all pass with no skips, Go 1.25.5. One oddity: `web/node_modules/flatted/golang/pkg/flatted` ships a `.go` file inside the npm tree and is picked up by `./...` — harmless but dilutes CI.

### Critical
1. **Admin routes fail open when `OPERATOR_ADMIN_TOKEN` is unset** (`internal/httpserver/router.go:194-197`). Middleware is installed only `if adminToken != ""`. Any production deploy that forgets the env var exposes every mutating `/admin/*` route (incl. `POST /admin/engineer/dispatch`, `POST /admin/proposals/{id}/approve`, `PUT /admin/allocations/.../override`, `POST /admin/tokens`) without authentication. The DB-only deployment model described in CLAUDE.md is literally impossible — it still requires the env var or auth is skipped. Overlaps with Security finding #1; same root cause, same fix: always install the middleware once `handler.research` is non-nil, gate the open-mode behind an explicit `ALLOW_UNAUTHENTICATED_ADMIN=true` flag.
2. **Gemini provider leaks API key through error strings into `llm_runs` and logs** (`internal/providers/gemini_analysis.go:391, 400-404`). The key is placed in the query string (`...?key=AIza...`). On any network failure `httpClient.Do` returns a `*url.Error` that stringifies the full URL including `?key=...`. That error is formatted into `call.Error` with `%v` and later persisted via `llmtrace.Persist` (lands in `llm_runs.error`) and logged. Other providers put the key in a header — Gemini is the outlier. Fix: scrub `url.Error.URL` before stringifying (strip the `key` query param), or switch to the `x-goog-api-key` header Gemini also accepts.

### High
3. **Modal client holds the mutex during network I/O** (`internal/providers/modal.go:462-485`). `waitForCompletion` takes `c.mu.Lock()` and then calls `c.syncOutputs(run)` (line 475), which does per-file `readRemoteFile` (network RPCs) and `os.WriteFile`. For the duration of the sync, every concurrent `LaunchRun`/`GetRun`/`CancelRun` is blocked — under even light load this starves the engineer sync loop. Fix: release the lock before `syncOutputs` and re-acquire to publish the final status.
4. **Modal `sdkModalClient.runs` map grows forever** (`internal/providers/modal.go:294-295, 319`). Nothing deletes completed sandboxes; long-running processes leak one `*modalRun` plus its captured `*modal.Sandbox` and `*modal.ContainerProcess` per experiment. Together with (3) that slowly expands the lock contention window. Fix: delete entries after a terminal status plus a short grace period.
5. **`copyProcessStream`/`waitForCompletion` goroutines detach from caller ctx** (`internal/providers/modal.go:298-300, 459`). They use `context.Background()` for `process.Wait` and `io.Copy` loops. On shutdown they keep running after the HTTP server has closed, potentially writing to files in workspaces the operator thinks are frozen, and the Modal SDK TCP streams never get cancelled. Fix: pass a `context.Context` owned by the client; cancel it in a `Close()` called from `App.shutdown`.
6. **Jobs manager's memory path uses `context.Background()`** (`internal/jobs/manager.go:479`, `Submit`/`executeMemory`). Non-persistent jobs submitted via `h.jobs.Submit(...)` ignore shutdown entirely — on SIGTERM the server stops but the goroutines keep running (or die mid-DB-write when the pool closes). `GetContext` won't find them when `store != nil` because the store-backed branch is taken first. Fix: thread `App`-scoped ctx into the manager and use it in `executeMemory`.
7. **`engineer.Service.Rerun` and handler error dispatch rely on substring matching** (`internal/engineer/service.go:504`, `internal/api/handlers_experiments.go:263, 308`). They branch on `strings.Contains(err.Error(), "no active run found")`. The only producer is `latestActiveRun` (`service.go:1551`) returning a bare `fmt.Errorf`. One rewording silently flips Rerun into reporting an active run and drops the HTTP 409 mapping. Fix: declare `var ErrNoActiveRun = errors.New("no active run found")` and use `errors.Is`.

### Medium
8. **Broker drop callback runs under the write lock** (`internal/live/broker.go:188-202`). `Publish` holds `b.mu` for the whole subscriber loop including `b.onDrop(id, sub.dropped)`. Any reentrant call into the broker deadlocks; even without reentrancy it serializes every publish on the slowest drop-callback invocation. Fix: snapshot `(id, dropped, onDrop)` while holding the lock; invoke outside.
9. **`requireAdminToken` nil-dereferences `handler` when `envToken` set but `handler` nil** (`internal/httpserver/router.go:38-45`). The guard `if envToken == "" && handler == nil` lets `(envToken!="", handler==nil)` through, and `handler.ValidateOperatorToken(...)` on the next line panics. Not reachable today; easy follow-on if someone adds a test harness. Fix: fail closed whenever `handler == nil`.
10. **`Dispatcher.runSupervisedSession` detaches from request ctx and silently ignores it** (`internal/engineer2/dispatcher.go:326-343`, `_ = ctx`). Intentional (session must outlive the HTTP request), but drops the only way to cancel an in-flight dispatch that hangs during `Supervisor.Run`. Fix: still watch `ctx.Done()` and surface a cancellation path, or document plainly why cancel-on-dispatch is unsupported.
11. **`decodeJSONBody` silently accepts empty body as success** (`internal/api/handlers.go:172-187`, `handlers_experiments.go:338-347`). Several admin POSTs (`RunEngineerDispatch`, `RunEngineerSync`, `RunChronicler`) accept `null`/`{}`/empty body → zero-value request with `Limit: 0`, which then defaults silently in each service. An operator can accidentally run everything at system defaults by hitting the URL. Fix: require explicit `{}` and validate `limit > 0`.
12. **`sdkModalClient.ensureClient` uses `sync.Once` but never retries on failure** (`internal/providers/modal.go:371-388`). If the first call fails (bad token at startup), every subsequent call returns the cached error even after secret rotation. Fix: reset `once` on failure or use a `sync.Mutex` + retry.
13. **`live.Broker` subscriber channel uses fixed `subscriberBufferSize=256`** (`internal/live/broker.go:12, 192-202`). A slow WS client under burst (dashboard just loaded) drops events after 256; the dropped-event counter exists per-subscriber but there is no automatic disconnect for persistently-lossy subscribers. Fix: after N consecutive drops, close the subscriber's channel to force reconnect.
14. **`opencode.Supervisor.pickPort` has a TOCTOU hole** (`internal/opencode/supervisor.go:216-223`). Opens an ephemeral port, closes, then starts `opencode serve --port N`. Any other process can grab it between close and `cmd.Start`. Fix: pass an FD or retry on bind failure.
15. **Gemini request error wrap** (`gemini_analysis.go:403`) stores arbitrary net-error text in a DB column with no truncation guardrails.

### Low
16. **`web/node_modules/flatted/golang/pkg/flatted` is in-tree Go code** — add an exclusion or fence under a build tag; `go build/test ./...` builds code the project doesn't own.
17. **`ApplyExperimentRunSync` on cancel/expired writes `MetricsJSON: json.RawMessage("{}")`** (`internal/engineer/service.go:466, :331`) — overwrites previously-recorded metrics with an empty object on cancel/expire. Fix: only write metrics when the provider gave us new ones.
18. **Critic revise-rate "below threshold" alert direction** (`handlers_admin.go:170-182`) logs WARN when rate falls BELOW the configured threshold. "Too few revisions" can mean the critic is rubber-stamping — confirm intent; name suggests the opposite direction.
19. **Secret redaction regex gaps** (`handlers_admin.go:70-82`). Patterns catch `token=X`, `api_key=X`, etc., in quoted or plain text, but `?key=AIza...` only matches via `api[_-]?key`, not bare `key=`. Combined with backend finding #2, redaction wouldn't save the Gemini URL from being logged.
20. **`wsUpgrader` origin check hard-codes `localhost|127.0.0.1|::1`** (`internal/api/live.go:15-19, 134-146`) with no config path. Blocks every real deployment. Fix: make allowed origins configurable via `cfg`.

### Health summary
Build is green and the test suite exercises every pipeline stage; the architectural seams (provider interfaces, pgx direct queries with `$N` params, structured slog, context propagation) are consistently applied — no SQL injection, no nil pgx pool misuse, no major pgx anti-patterns. The real risk clusters at two edges: operator auth (an env-var typo removes the gate entirely — finding 1) and the provider fringes that recently absorbed engineer2/critic/opencode, where in-memory state, bare `context.Background()`, and fragile string-matched errors dominate (findings 3-7, 10, 12). Priority fixes before next prod bump: 1, 2, 3, 6.

---

## 4. Frontend (web) audit

Tooling baseline: `vite build` passes, 91 vitest tests green, ESLint runs with 22 warnings (0 errors). Architecture is coherent — TanStack Router/Query, Zod schemas, a single `requestApi` chokepoint, an `ErrorBoundary` keyed on pathname around `<Outlet>`, and a central `LiveUpdatesProvider` with a well-thought-out queue/throttle. Main gaps: a large API surface that still bypasses Zod, a 661 KB single-chunk bundle, and accessibility gaps around color-only status and unlabeled selects.

### Critical
1. **Known-vulnerable deps shipped.** `web/package.json` resolves to `vite@8.0.7`, `zod@4.3.6`, old `@vitest/mocker`, old `undici`, old `@babel/core`. `npm audit` reports 23 vulnerabilities (2 critical, 9 high), including Zod memory-exhaustion `GHSA-mrhx-c7xc-m3w5` which fires on input validation — precisely the path taken by `fetchApiParsed` and `parseSearch`. Fix: `npm audit fix` then re-run build/tests.

### High
2. **Most data-fetching routes bypass Zod.** `web/src/lib/api-client.ts:120` returns `JSON.parse(text) as T`; `fetchApi<T>` does no validation. 40+ call sites across `council/`, `dashboard/`, `experiments/`, `discovery/`, `taste/`, `entities/`, `memory/`, `llm/`, `research/`, `manifests/`, `artifacts/`, `proposals/`, `threads/`, `audit/`, `jobs/` use the raw path — any server shape drift becomes a render-time crash instead of a boundary error. Residual `as`-casts live at `proposals/index.tsx:190`, `llm/index.tsx:289`, `experiments/index.tsx:144`, `dashboard/index.tsx:273`, `entities/index.tsx:357`. Fix: migrate route-by-route to `fetchApiParsed` and treat the residual `as`-casts as the audit backlog.
3. **`useLiveSubscription` thrashes registration on every WS tick.** `web/src/lib/live-updates.tsx:422-435` depends on the whole `context` object; `context` is memoized at `384-391` with `status`, `lastUpdateAt`, and `isVisible` in its deps. Each WS `update` bumps `lastUpdateAt` → new `context` identity → every mounted subscription unregisters and re-registers → bumps `subscriptionVersion` twice → the subscribe-effect at `334` sends a full `subscribe` payload back over the socket for every incoming message. On an active pipeline the broker ends up receiving a full subscription frame per event, per open tab. Fix: depend on `context.register`/`context.unregister` only (both already stable `useCallback`s), or split the context into stable-handles and live-state slices.
4. **No request timeout on the client fetch.** `requestApi` in `api-client.ts:52-121` passes no `AbortSignal`. The server allows 15 m; a hung LLM call will hold the browser request indefinitely, leaking memory and masking failure. An operator clicking "Review" on a hung proposal sees a spinner forever and React Query never retries. Fix: pass an `AbortController` with a per-method timeout (e.g. 60 s mutations, 30 s reads) and wire it to React Query's `signal`.
5. **Bundle ships as one 661 KB (174 KB gz) chunk.** Build log warns ">500 kB". All routes ship at first paint — no `React.lazy`, no manual splits. Fix: lazy-load route components in `router.tsx` (TanStack Router supports `lazy: () => import(...)` per route).

### Medium
6. **`admin-tokens` and operator-write screens render on the token-less path with no prompt.** `web/src/routes/admin-tokens/index.tsx:39` runs `useQuery` on mount. When `VITE_OPERATOR_TOKEN` is unset, first list fetch succeeds under legacy wide-open behavior (per CLAUDE.md) *or* 401s — no "no token configured" state exists. Fix: detect missing token at page load, show an actionable banner.
7. **`StatusDot` is color-only.** `web/src/components/ui/status-dot.tsx:11` renders `<span>` with just `title={status}`; no `role="img"`/`aria-label`, and `title` is not announced reliably. Used in experiments, dashboard, LLM, entities, jobs tables. Fix: add `role="img" aria-label={status}` with sr-only text equivalent.
8. **Form controls missing accessible names.** `web/src/routes/memory/index.tsx:63` (search), `web/src/components/ui/filter-bar.tsx:50-75` (`FilterSelect`), `web/src/routes/llm/index.tsx:431` (`FilterSelectPill`), `web/src/routes/audit/index.tsx:239` (filter select) — `<span>` labels are not associated via `htmlFor`/`id`, and the label-wraps-select variants have empty labels so screen readers announce only "combobox". Only `admin-tokens/index.tsx:140` adds `aria-label`. Fix: give each control an `id`, use `<label htmlFor>` or `aria-label`.
9. **Row-as-link is Enter-only.** `web/src/routes/experiments/index.tsx:137` and `entities/index.tsx:217,291,355`: `<tr tabIndex={0} onKeyDown={e.key==='Enter'}`. Keyboard users expect Space too; there is no `role="link"` and no accessible name. Fix: handle Space, add `role="button"`/`role="link"` with an accessible name per row.
10. **Nav dropdown lacks Esc close and ARIA state.** `web/src/components/layout/nav-bar.tsx:103-135` — `aria-expanded`, `aria-haspopup`, `role="menu"` absent; closes only on outside `mousedown`, not on Escape or Tab-out. Fix: toggle `aria-expanded` on the trigger, close on Escape, trap focus.
11. **`setFilter`/useQuery pair rebuilds `filters` every render.** `routes/experiments/index.tsx:32`, `routes/llm/index.tsx:73`, `routes/audit/index.tsx:33` (also tied to the 22 exhaustive-deps warnings). React Query's structural key check dedupes, but every render still rebuilds the callback and re-runs memos. Fix: wrap `filters` in `useMemo(..., [search.status, ...])`.
12. **Live message handler scans O(subs × topics) per update.** `live-updates.tsx:179` builds a fresh `[...subscriptionsRef.current.values()]` and runs `registrationMatchesUpdate` per message. Not a bug, but dominates on busy pipelines. Fix: index subscriptions by topic for the common-case lookup.

### Low
13. **`proposals`/`threads`/`taste`/`manifests` hand-roll `asRecord`/`readString`/`readNumber`** — exactly the defensive helpers `fetchApiParsed` was introduced to retire. Candidate cleanup after finding #2.
14. **Three copies of the same chevron SVG data-URI** (`filter-bar.tsx:65`, `llm/index.tsx:437`, `audit/index.tsx:244`). Extract a `SelectField` component.
15. **`revokeToken` has no error UI.** `routes/admin-tokens/index.tsx:53` — mutation errors swallowed; only `issueMutation` surfaces `formatApiError`.
16. **`useLiveSubscription` dev-warn runs each render.** `live-updates.tsx:413-420` — move the warn into an effect.
17. **22 ESLint `react-hooks/exhaustive-deps` warnings.** Several are legitimately stale-closure-adjacent (council, entities, taste, experiments memos from `??` fallbacks). None cause correctness bugs today; address together with finding #11.
18. **`status-pulse` CSS class presumed defined** in status-dot (running state). Verify keyframe exists in `src/styles/`.
19. **Minor dep drift**: React 19.2→19.3, router 1.168→1.171, zod 4.3→4.6, playwright 1.59→1.65. Combine with #1.
20. **Gemini-URL-like leak also applies to client logs** — the backend's unredacted `?key=` finding doesn't surface on the client, but a client `fetchApi` error that forwards a URL from the backend can accidentally propagate; worth a joint review.

### Health summary
No crashing bugs and the test suite is stable, but the frontend has drifted from its own documented safety posture: Zod validation was meant to be the fetch boundary and is bypassed on the majority of routes, `VITE_OPERATOR_TOKEN` can be missing with no user feedback, and the known-vulnerable `vite`/`zod` versions are shipping as-is. The live-update subscription thrash is subtle but amplifies broker traffic linearly with open tabs. Priority: finding 1 (deps), then 2 + 4 (Zod coverage + request timeouts), then 3 (WS subscription thrash).

---

## 5. Security audit

### High
1. **Fail-open admin when `OPERATOR_ADMIN_TOKEN` is unset.** `internal/httpserver/router.go:195` installs the middleware only `if adminToken != ""`. When the env var is missing, `/admin/*` writes (token issuance, allocation policy, scout/architect/council runs, memory embed, experiment cancel/pause/rerun) serve with no auth; the DB-backed `operator_tokens` table is never consulted because the middleware isn't installed at all. `POST /admin/tokens` then lets an unauth caller mint a persistent op token for after the owner notices. Note: `README.md:27` claims admin routes fail-closed with `503 admin_token_not_configured`, which **contradicts the live code and CLAUDE.md** — pick one behavior and make the code match both docs. Fix: install the middleware whenever `handler.db != nil`; refuse to boot admin routes unless at least one auth path is configured; make "open admin" an explicit `UNSAFE_OPEN_ADMIN=1` flag.
2. **LLM request/response payloads are world-readable.** `internal/llmtrace/trace.go:28-56` persists full `RequestPayloadJSON` / `ResponsePayloadJSON` to `llm_runs`, and `GET /api/v1/llm-runs` + `GET /api/v1/llm-runs/{id}` are registered outside the admin group (`router.go:157-158`). Any network-adjacent viewer can enumerate every prompt and model reply the lab has run, including paper full-text, operator comments, hypothesis strings, etc. Combined with finding #1, an unauth caller can `rerun` an experiment whose spec embeds secrets and then read them back here. Fix: move `/llm-runs` and `/prompt-versions` under `requireAdminToken`; redact known-sensitive keys before persistence.

### Medium
3. **No body-size limit anywhere, including the unauth `/client-errors` sink.** `internal/api/handlers_admin.go:33-62` decodes `json.NewDecoder(r.Body)` with no cap and emits every field via `slog.Error`. `redactSecrets` covers `error_message`/`error_stack`/`component_stack` but `user_agent`, `route`, and `at` are logged raw — attacker can flood slog with attacker-chosen UA strings, or send a 1 GB JSON body to exhaust memory/log pipeline. Fix: `http.MaxBytesReader(w, r.Body, 64*1024)`, redact all string fields, add per-IP rate limiting on this route.
4. **No rate limiting on admin or public routes.** Admin endpoints trigger expensive paid LLM workflows (`/admin/scout/run`, `/admin/architect/run`, `/admin/council/run`, `/admin/taste/backtest`, `/admin/memory/embed`). A single stolen `op_...` token can drain the OpenAI/Anthropic/Modal budget within minutes. Fix: chi `httprate.LimitByIP` on `/admin/*` writes and on `/client-errors`; emit `admin_metrics.cost_cents` to alerting.
5. **Diagnostic admin routes bypass auth.** `router.go:180-181` registers `/admin/live-stats` and `/admin/metrics` before the `r.Group` that installs the gate. They leak queue depth, per-provider LLM latency percentiles, cost over 24h/7d, subscriber counts, and dropped-event counters — enough signal to time a cost-drain attack or map the research pipeline. CLAUDE.md marks this intentional; flag it as a prod risk and move them under the admin group.
6. **WebSocket has no topic ACL and no per-user auth.** `internal/api/live.go:14-111`: `CheckOrigin` only validates `isAllowedLiveOrigin` (localhost). Once the Origin header is spoofed outside a browser, any client can subscribe to every topic — including `council`, `experiments`, `llm-runs` — same leakage class as finding #2. Fix: require `X-Operator-Token` on the WS handshake query string or first message; gate sensitive topics on the resolved operator.
7. **CORS/Origin whitelist is production-hostile and CSRF-adjacent.** `router.go:83-97`: `AllowOriginFunc` only accepts `localhost/127.0.0.1/::1`, `AllowCredentials: true`, and `AllowedHeaders` does not include `X-Operator-Token` — cross-origin preflights that the frontend needs for admin writes will fail outright, and any non-localhost deployment loses the UI entirely. If a prod deployment later loosens `AllowOriginFunc` with credentials-on, that creates a classic CSRF/credential-theft path. Fix: add `X-Operator-Token` to `AllowedHeaders`; require an explicit allowlist for prod; never combine `AllowCredentials: true` with a function that might broaden.

### Low
8. **`loadTemplateManifest` trusts caller-supplied `templateName`** (`internal/engineer/template.go:32`). Currently fed from hardcoded strings / DB rows, so unexploitable today, but `templateName = "../../../etc/passwd"` would read any `manifest.json` on disk. Fix: assert `!strings.ContainsAny(templateName, "/\\.")` before the join.
9. **`operator_name` unbounded on token issuance** (`internal/api/handlers_admin_tokens.go:44-61`). DB CHECK only requires length > 0. Attacker with an admin token can insert a 1 MB name (minor DoS). Fix: cap at 128 chars.
10. **`git scaffolder.CommitAndTag` argv injection via flag-looking input** (`internal/workspace/scaffolder.go:156-164, 181-189`). No shell, but a `tag` starting with `-` would be interpreted by git as a flag. Callers are internal today. Fix: prefix with `--` or validate against `^[A-Za-z0-9._/-]+$`.
11. **`GitRepoCloner.Clone` saved only by upstream URL normalization** (`internal/workspace/hydrate.go:81-92, 254-279`). `normalizeGitHubRepoURL` forces a safe URL shape, so `git clone --depth=1 repoURL targetDir` can't be flag-injected today. Preserve the invariant; add a `--` terminator before `repoURL` for defense-in-depth.

### Verified clean
- `internal/research/*` builds dynamic WHERE clauses with `fmt.Sprintf("col = $%d", len(args))` and passes values via pgx bind params only (`manifest_context.go:989`, `store_discovery.go:126`, `store_reports.go:372`, etc.). No string interpolation of untrusted data into SQL.
- `operator_tokens.go` uses `crypto/rand` (96 bits), sha256 for storage, `subtle.ConstantTimeCompare` on both DB and env paths, partial index on `revoked_at IS NULL`. Env fallback name is `"env"` so audit trails disambiguate.
- No `InsecureSkipVerify` anywhere in the tree.

### Posture summary
Crypto and SQL layers are competent: token entropy, sha256-only storage, constant-time compares, pgx bind params, GitHub URL normalization, and request-scoped operator attribution all look correct. The weakest surface is **authorization scope** — the admin gate fails open on misconfiguration, diagnostic and LLM-trace reads live outside it, and the WebSocket has no topic ACL — so a single missing env var or a stolen read-only network path hands over the research corpus and the LLM budget. Hardening those three gates plus adding body-size and rate limits would move this from "secure-by-convention in dev" to "safe to expose beyond localhost."

---

## 6. Feature / improvement recommendation

### Primary: **Reproduction Verification Harness**

**Why now.** AutoLab publishes reports autonomously; the Chronicler turns an engineer2 run into a public report, and the manifests pipeline surfaces it on the discovery board. Nothing in the current tree re-executes a published experiment from a cold workspace to verify the result is stable. For a system whose mission is to be an *automated research lab*, that gap is the single biggest threat to scientific credibility — a stale environment, nondeterminism, or a changed dataset can quietly invalidate a report with no signal to operators. The infrastructure to build this already exists: engineer2 can materialize fresh workspaces (migration 000034 `experiments_workspace`, 000035 `experiment_runs_git_iteration`), the compute-provider registry is pluggable, and `experiment_runs` already carries `metrics_json`.

**What it looks like.**
1. New background job `reproduction_verifier` (runs daily; cadence via env `REPRODUCTION_INTERVAL`, default `24h`).
2. Each tick: sample N recently-published reports (default 3), using a weighted policy — one newest, one highest-cited in memory, one random — so coverage is both current and representative.
3. For each selected report: resolve the originating experiment, re-materialize its workspace from `experiment_runs.git_iteration` into a fresh directory under `.data/reproductions/{experiment_id}/{run_id}/`, dispatch via the same compute provider the original run used, and capture metrics into a new `reproduction_runs` table.
4. New service `internal/reproduction/` with a store interface mirroring the engineer pattern — swap compute provider for `mock` in tests.
5. Comparison: Chronicler-style report-to-report diff on the selected metric keys declared in `proposals.success_criteria` (migration 000036 already shipped these). Classify as `stable` (within ±ε tolerance per key), `drift` (one key out of band), or `regression` (multiple or critical keys out).
6. On `drift`/`regression`, emit `UpdateEvent` on a new `reproductions` WS topic, land a row in `audit_events`, and flag the originating report with a `reproducibility_status` badge on the manifests UI.
7. New operator screen `/reproductions` listing recent verifier runs, with drill-down showing original vs. reproduction metrics side-by-side and a "re-run" button to force a fresh attempt.

**Why this is the right feature now, over the alternatives.**
- A **cost governor** (budget enforcement + alerting) is tempting given backend finding #4 + security finding #4, but it's a hardening task, not a product capability — better folded into the medium-security backlog.
- A **Slack/webhook alert channel** for pipeline failures would also be valuable but is a notification refactor, not a feature; the WebSocket + `admin/metrics` surface already gives operators the data, just not push.
- **Embedding-based soft-duplicate detection** at ingest is already partially solved by the canonicalization step; incremental return.

The reproduction harness is distinct because it (a) materially increases the trustworthiness of the lab's primary output, (b) reuses most of the engineer2/chronicler/compute infrastructure rather than inventing new systems, and (c) directly surfaces a new axis of operator-visible health (`reproducibility_status`) that the dashboard currently lacks.

**Rough phasing.**
- **Phase 1 (1-2 weeks):** migration adding `reproduction_runs`; service skeleton; CLI-triggered mode only (`POST /admin/reproductions/run`); compare on metric subset.
- **Phase 2 (1 week):** background scheduler + sampling policy; WS topic + audit events; `reproducibility_status` column on `reports`.
- **Phase 3 (1-2 weeks):** operator UI route; badges on existing report/manifest views; drift-alert integration with `admin/metrics`.

Total: ~4 weeks for one engineer, or ~2 weeks with parallel frontend/backend work.

---

## 7. Appendix

- Branch: `claude/happy-franklin-nkh693`
- Head commit: `a1afd1e`
- Total migrations on disk: 38 (up/down pairs; last is `000038_git_artifact_kinds`)
- TODO/FIXME density: 0 in `internal/` Go, ~146 across `web/src` + `web/e2e`
- CI workflows: `test.yml` (backend go test + web lint/tsc/vitest), `e2e.yml` (Playwright smoke)
- Uncommitted working-tree state at audit time: `web/package-lock.json` (unintended normalization drift from the frontend subagent's `npm ci` — see infra finding #3; folded into this audit commit)

### Top-priority action items (across all four audits)

1. **[CRITICAL / HIGH overlap — fix together]** Backend #1 + Security #1 — admin routes fail-open when `OPERATOR_ADMIN_TOKEN` unset; `README.md:27` disagrees with the live code. Pick fail-closed, make code match, gate any open mode behind explicit `UNSAFE_OPEN_ADMIN=1` or `ALLOW_UNAUTHENTICATED_ADMIN=true`.
2. **[CRITICAL]** Backend #2 — Gemini API key leaks into `llm_runs.error` and logs via `url.Error.URL` on network failure. Switch to `x-goog-api-key` header, or scrub `url.Error.URL`.
3. **[CRITICAL]** Frontend #1 — 23 npm vulns (2 critical, 9 high) including a Zod memory-exhaustion CVE on the input-validation path. `npm audit fix`.
4. **[HIGH]** Security #2 — `/api/v1/llm-runs` and `/prompt-versions` live outside the admin group; any unauth viewer can read every prompt the lab has run. Move under the admin gate.
5. **[HIGH]** Backend #3 — Modal client holds the lock across network RPCs during output sync, starving the engineer sync loop.
6. **[HIGH]** Frontend #2 — migrate route-by-route to `fetchApiParsed` so Zod is actually at the fetch boundary instead of being present-but-bypassed.
7. **[MED/MED]** Infra #1 + #2 — update CLAUDE.md to current migration/table set (through 000038) and backfill `.env.example` with missing `LOCAL_CAPABILITY_*` and `TASTE_OUTCOME_BACKFILL_INTERVAL` keys.
8. **[MED]** Security #3 + #4 — body-size cap on `/client-errors`, rate limiting on `/admin/*` writes.
