# Daily Code Audit — 2026-11-10

**Scope:** Full repository (Go backend, React frontend, security/infra, roadmap).
**Branch audited:** `main` @ `a1afd1e` (merge of PR #14, engineer2 slice-4c signal lifecycle).
**Working tree:** clean.
**Tooling baseline:** `go vet ./...` clean. `gofmt -l .` clean. `npx tsc --noEmit` clean. `npm run lint` / `vitest` not run — `node_modules` missing in the audit sandbox.

Four parallel subagents produced the sections below; this file is the daily compilation.

---

## 1. Backend (Go) — `internal/`

### Bugs

- **`internal/providers/local_python.go:102-115`** — `cancel` from `context.WithTimeout` only fires on the error path (`_ = cancel` on L114 silences vet). Happy path leaks the derived context until `spec.Timeout` elapses. *Fix:* have `waitForCompletion` own the `cancel()` and defer it on exit.
- **`internal/engineer2/dispatcher.go:326-343`** — spawned goroutine uses `context.WithCancel(context.Background())` but never cancels on natural exit; `releaseExperiment` only clears the map entry. *Fix:* `defer cancel()` inside the goroutine after `defer close(done)`.
- **`internal/providers/local_python.go:211-217`** (`CancelRun`) — reads `run.status` without `p.mu`, while `waitForCompletion` writes under the lock. Data race. *Fix:* take `p.mu` before touching `run.status`/`run.cmd`.
- **`internal/automation/discovery.go:208`** — `d.lastWebSync` read/written from both the ticker loop and the admin-triggered `RunCycle` unsynchronized. *Fix:* guard with a mutex or use an atomic `time.Time`.
- **`internal/httpserver/router.go:38-53`** — the early-return guard only short-circuits on `envToken == "" && handler == nil`; passing `handler == nil` with a non-empty env token nil-derefs on L45 (`handler.ValidateOperatorToken`). *Fix:* short-circuit on `handler == nil` unconditionally.
- **`internal/api/handlers_experiments.go:263,308`** — error disambiguation via `strings.Contains(err.Error(), "no active run found")`. Brittle to upstream message edits. *Fix:* expose `engineer.ErrNoActiveRun` sentinel and use `errors.Is`.

### Resource / lifecycle

- **`internal/engineer/workspace.go:287-305`** (`copyDir`) — `defer sourceFile.Close()` / `defer targetFile.Close()` inside a `fs.WalkDir` callback defer to `copyDir`'s return, so FDs accumulate across every entry. *Fix:* close explicitly per iteration or extract a per-file helper.
- **`internal/providers/modal.go:459`** — `run.process.Wait(context.Background())` has no deadline; a stuck Modal sandbox leaks the waiter. *Fix:* use `spec.Timeout` or a shutdown-tied ctx.
- **`internal/engineer2/supervisor.go:127-141`** — producer goroutine does `case eventCh <- event / case <-ctx.Done()`; if the main loop returns early without cancelling `ctx`, the producer blocks on send until `stream.Close()` unblocks `stream.Next()`. *Fix:* select on a local stop channel closed in a defer before `stream.Close()`, or derive & cancel a local ctx.
- **`internal/jobs/manager.go:479`** — `executeMemory` handlers run with `context.Background()`, bypassing shutdown cancellation for legacy in-memory jobs. *Fix:* thread the manager's root ctx through `Submit`.
- **`internal/live/broker.go:198`** — `b.onDrop(id, sub.dropped)` called while holding `b.mu`. Only consumer today is a `slog.Warn` in `internal/app/app.go:168`, so benign, but any future re-entrant callback deadlocks. *Fix:* dispatch outside the lock, or document the invariant.

### Style / nit

- **`internal/jobs/manager.go:569`** (`cloneValue`) — JSON-roundtrip deep-copy loses struct identity (`Result` becomes `map[string]any`). Fine today because callers only re-serialize; flag if any caller type-asserts in the future.

### Clean

- No panics in handler paths, no SQL concatenation on user input across admin filter helpers (all `$N`-parameterized), no unbounded `io.ReadAll` on untrusted bodies.

---

## 2. Frontend (React) — `web/src/`

### Medium

- **`web/src/routes/jobs/index.tsx:77-123`** — `fetchJobSummary` pages up to 20 × 200 = 4000 rows every mount just to tally status counts for hero metrics. *Fix:* use the server-side aggregates already in `/api/v1/admin/metrics` (or a dedicated summary endpoint).
- **`web/src/lib/use-engineer-session.ts:36`** — `useEngineerSessionsList` sets `refetchInterval: 5_000` unconditionally, polling `/engineer-sessions` every 5s even when nothing is running. *Fix:* function form returning `false` when `data.sessions.every(s => s.status !== 'running')`, or route through `useLiveSubscription`.

### Low

- **`web/src/lib/use-cursor-query.ts:17-21`** — all cursor-paged lists (jobs, audit, manifests, llm) go through `fetchApi<CursorPage<TItem>>` with raw casts and no zod validation. *Fix:* add a `schema` parameter and use `fetchApiParsed` so contract drift surfaces as `contract_violation`.
- **`web/src/routes/dashboard/index.tsx:54-88`** and header queries in `routes/council/index.tsx`, `routes/proposals/index.tsx`, `routes/experiments/$experimentId.tsx:116,122` — still use raw `fetchApi<T>` with inline shape types instead of `fetchApiParsed` + `lib/schemas/*`. Not a bug today; worth migrating incrementally.
- **`web/src/router.tsx:224-228`** vs **`web/src/components/layout/nav-bar.tsx:21-52`** — `/admin/tokens` is wired but never linked in `NAV_GROUPS` or `ROUTE_CONTEXTS`. Operators can't discover the token-management UI from inside the app. *Fix:* add a Governance/Admin nav entry (or document that URL-only access is intentional).
- **`web/src/routes/jobs/index.tsx:66-75`** — `LiveDuration` ticks `setInterval` every 1s with no `document.visibilityState` gate; backgrounded tabs with many running jobs re-render each second. *Fix:* pause when hidden.
- **`web/src/lib/api-client.ts:97-108`** — in `requestApi`, the error branch declares `const body = await response.json()...` shadowing the outer `body` request parameter. *Fix:* rename to `errorBody`.

### Info

- **`web/src/routes/threads/`** has no index; `nav-bar.tsx:71` maps `/threads` → Entities. Intentional (`/entities` is the thread list). Flagged so future audits don't re-find it.

### Accessibility spot-checks

- Nav-bar menu has `aria-label` but no `Escape`-to-close and the trigger lacks `aria-expanded` / `aria-haspopup`.
- Admin-tokens token-reveal banner has no `aria-live`; SR users may miss the one-time secret.
- Jobs list rows have `role="button"`, `tabIndex={0}`, Enter/Space keydown handlers — good.

### Live/WebSocket layer (`web/src/lib/live-updates.tsx`)

Reviewed in full. Ref-based subscription ids, clean unregister on unmount, exponential backoff + jitter reconnect, hidden-tab queue flushed on `visibilitychange`, `online`/`offline` listeners cleaned up, `connectRef` avoids a stale-closure trap. `invalidateQueryKeys(activeQueryKeys)` on reconnect (L247-251) handles the initial-fetch-vs-live-event race. No reconnect or cleanup bugs found.

### Security spot-checks

No `dangerouslySetInnerHTML`, no `eval`, no `: any` / `as any` in `src/`, no `innerHTML`. `VITE_OPERATOR_TOKEN` is used only as a header and never printed in dev warnings or telemetry — `api-client.ts`, `telemetry.ts`, `error-boundary.tsx` clean.

---

## 3. Security & Infrastructure

### Critical

- None.

### High

- **Admin routes fail-open when `OPERATOR_ADMIN_TOKEN` is unset.** `internal/httpserver/router.go:195` installs `requireAdminToken` only when `adminToken != ""`; any deploy that forgets the env var exposes every `/admin/*` write and `{cancel,pause,rerun}`. *Fix:* install the middleware unconditionally in non-test builds, or require the env var in `config.Load`.
- **No rate limiting anywhere.** `internal/httpserver/router.go` has no limiter on `/api/v1/admin/*`, `/api/v1/ws`, `/api/v1/client-errors`, or search endpoints. 96-bit tokens are strong, but admin brute-force, log-flood via client-errors, and WS fan-out abuse are all unbounded. *Fix:* `httprate.LimitByIP` on admin + public POST routes.
- **Frontend ships the shared admin token in-bundle.** `web/src/lib/api-client.ts:8` reads `import.meta.env.VITE_OPERATOR_TOKEN` at build time; the compiled JS contains the operator token verbatim — anyone who views the SPA has admin writes. *Fix:* proxy admin writes through a server-side session, or require per-browser login that issues a short-lived token.

### Medium

- **`POST /api/v1/client-errors` decodes unbounded JSON.** `internal/api/handlers_admin.go:46` calls `json.NewDecoder(r.Body).Decode` with no `http.MaxBytesReader`. *Fix:* `http.MaxBytesReader(w, r.Body, 64<<10)`.
- **`GetArtifactContent` is not behind the admin-token gate.** `internal/httpserver/router.go:162` serves `/api/v1/artifacts/{id}/content` to anyone who can reach the API. *Fix:* move inside the admin group or add a read-ACL check.
- **No security response headers.** `internal/httpserver/router.go:83` CORS middleware does not emit `X-Content-Type-Options`, `X-Frame-Options`/CSP, `Referrer-Policy`, HSTS. *Fix:* add `middleware.SetHeader` entries.
- **CORS `AllowedHeaders` omits `X-Operator-Token`.** `internal/httpserver/router.go:94` lists only `Content-Type, Authorization`; a cross-origin browser preflight carrying the operator header will fail. *Fix:* add `"X-Operator-Token"`.
- **Migration 000038 down is destructive.** `migrations/000038_git_artifact_kinds.down.sql:3` issues `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')` with no backup step. *Fix:* document the data loss or stage into an archive table first.

### Low

- **Docker-compose binds Postgres (`lab`/`lab`) and Adminer to `0.0.0.0`.** `docker-compose.yml:9,22`. *Fix:* bind to `127.0.0.1:` to prevent LAN exposure during dev.
- **e2e workflow hard-codes `OPERATOR_ADMIN_TOKEN: dev-operator-token-e2e`.** `.github/workflows/e2e.yml:44` reuses the same value as `VITE_OPERATOR_TOKEN`. Harmless in CI but risks becoming a default. *Fix:* generate per-run with `openssl rand -hex`.
- **WebSocket at `/api/v1/ws` is only origin-gated.** `internal/api/live.go:134` restricts to localhost; acceptable only for local dev. *Fix:* require the operator token on upgrade for non-local deploys.
- **`.env.example:20`** ships `OPERATOR_ADMIN_TOKEN=` empty. Combined with the fail-open behavior above, copying this file is a trap. *Fix:* set a placeholder like `CHANGE_ME_OR_ADMIN_OPEN`.

### Clean

- SQL injection: clean across `internal/research/` and sibling store packages (const-literal + parameterized args, e.g. `engineer_contracts.go:537`).
- Auth validator: `internal/api/auth_validator.go:36` uses `subtle.ConstantTimeCompare` for the env fallback; `internal/research/operator_tokens.go:143` compares sha256 hashes constant-time and stores only hashes + 8-char prefix.
- Secrets hygiene: `.gitignore:2-3` excludes `.env` + `.env.local`; no hardcoded API keys under `internal/` or `web/` (only test strings in `internal/api/redact_test.go`).
- Migrations 000034–000037: matching down files, indexed FKs/lookups, CHECK / NOT NULL where appropriate.
- GitHub Actions: no `pull_request_target`, no untrusted-input expansion in `run:` blocks, no secrets exposed to forks.
- Dependencies: `go.mod` and `web/package.json` ranges look current for Nov 2026 (chi v5.2.5, pgx v5.8.0, gorilla/websocket v1.5.3, react 19.2.4, vite 8.0.4, tailwind 4.2.2, zod 4.3.6). No known CVEs.

---

## 4. Proposed Feature of the Day

### **Mid-session operator feedback injection for Engineer v2 ("Nudge this session")**

**Problem.** Today, when an Engineer v2 session drifts (wrong framing, wrong metric, stuck Critic loop), the only operator remedy documented in `docs/operators/engineer-v2-runbook.md` is: cancel the experiment, revise the proposal, and re-dispatch. That wastes the authoring budget already spent, discards the workspace's accumulated context, and makes operators reluctant to let v2 run autonomously. Engineer v2 is now default-on, so every drifted session hits this gap. Recent commits (Critic routing, sessions drilldown, failure diagnostics) have made drift visible without giving operators a way to act short of a hard kill.

**Rough shape.**
- `POST /api/v1/admin/engineer-sessions/{sessionId}/feedback` with `{message, kind: "nudge"|"gate_answer"|"redirect"}`, admin-token gated, audit-event logged.
- New table `engineer_session_feedback (id, session_id, operator_name, kind, message, injected_at, consumed_by_iteration_id, created_at)` — migration 000039.
- Supervisor integration: enqueue feedback on the live session; on the next iteration boundary the OpenCode turn receives an extra system/user message assembled from pending rows. Reuse the slice-4c signal lifecycle plumbing in `internal/engineer2/` + `internal/opencode/` rather than inventing a new channel.
- MCP read-only tool `read_operator_feedback` under `internal/mcpserver/` so the Engineer can re-read guidance mid-turn; follow the existing session-scoped bearer auth contract.
- Live broker: publish `engineer-session-feedback` events so `/engineer-sessions/$id` invalidates immediately.
- UI: feedback composer card on `web/src/routes/engineer-sessions/$paramId.tsx` (and compact panel on `/experiments/$id`) with textarea, kind selector, and a history timeline interleaved with iterations. Zod schema under `web/src/lib/schemas/`, telemetry via the usual `useLiveSubscription` path.
- Metrics: extend `/api/v1/admin/metrics` with `feedback_injected_24h` and median turns-to-consume so the Critic revise-rate dashboard tells a fuller story.

**Why now.** The signal lifecycle (slice 4c) and sessions drilldown just landed, and the brand-new runbook names this as the next operator gap ("mid-session human feedback injection is not supported yet"). The plumbing to inject a message at an iteration boundary is ~80% built — this is the shortest path from "we can see sessions" to "we can steer sessions."

**Risks / open questions.**
- Determinism & reproducibility: injected feedback mutates the session's effective prompt. Each iteration's record must list consumed feedback ids (`consumed_by_iteration_id`) so Chronicler reports stay honest.
- Scope creep: v1 should be fire-and-forget messages consumed at the next iteration boundary — no streaming, no back-and-forth, no mid-turn interruption of OpenCode. Draw the line before this becomes a live-coding IDE.
- Interaction with `blocked` / `architect_escalation`: does feedback unblock, or require an explicit `gate_answer` kind? Needs a short decision doc before implementation.

---

## Summary

- **Severity-1 code bugs:** 6 Go issues worth same-week fixes (3 context/race, 1 nil-deref gate, 1 FD accumulation, 1 brittle string-matched error). No panic paths or SQL-injection risks found.
- **Severity-1 security gaps:** admin-token fail-open when env var unset, no rate limiting, SPA ships the shared admin token in-bundle. All three are "known tradeoffs for dev" but should be tracked before any non-local deploy.
- **Frontend:** mostly clean. Two polling/scale issues on the Jobs & Engineer-Sessions screens; `/admin/tokens` is not nav-linked.
- **Feature proposal:** mid-session feedback injection for Engineer v2 — fills the top operator gap called out in this week's new runbook and reuses the slice-4c signal lifecycle.
