# AutoLab Daily Audit Report — 2026-04-20

Daily full-repo audit, executed via four parallel subagents covering backend
Go, frontend React, tests/CI, and security/infrastructure. Reviewer:
automated Claude Code daily pass. Branch under review:
`claude/happy-franklin-5udDq` (HEAD `9909881`, clean tree).

---

## 1. Headline

Overall posture is healthy. The control plane, operator UI, provider pattern,
and WebSocket broker are in good shape. The highest-signal issues cluster in
three areas:

1. **Goroutine lifecycle and silent degradation** in the backend (unbounded
   spawning, missing context propagation, swallowed audit-event errors).
2. **Inconsistent zod validation at the fetch boundary** in the operator UI
   — only ~11 of ~35 routes use `fetchApiParsed`, contradicting the stated
   "zod as source of truth" policy in `CLAUDE.md`.
3. **Security posture depends on ambient env state** — admin routes fail
   open when `OPERATOR_ADMIN_TOKEN` is unset, DB creds are hardcoded in
   `docker-compose.yml`, and `/api/v1/client-errors` has no payload cap or
   rate limit.

Nothing in the tree is broken or blocking a release. The action items below
harden the codebase against the next round of growth.

---

## 2. Backend (Go) Findings

### Critical
- **Unchecked type assertions on optional services** —
  `internal/api/handlers.go:100-106`. `any(tasteBacktester).(taste.Comparator)`
  discards the `ok` flag. If the concrete type changes, the handler silently
  degrades to a nil comparator.
  *Fix:* check `ok` explicitly, log a degraded-mode warning, and fail fast at
  boot rather than at first request.

### High
- **Unbounded goroutine spawning in automation loop** —
  `internal/app/app.go:509-526`. Ticker-driven scheduling spawns goroutines
  per tick without backpressure; slow task scheduling lets goroutines pile up.
  *Fix:* track in-flight tasks with a semaphore or skip ticks while work is
  outstanding.
- **Missing context propagation on memory job dispatch** —
  `internal/jobs/manager.go:109-110`. `go m.executeMemory()` does not inherit
  the caller's context, so parent cancellation is ignored.
  *Fix:* pass a derived context with deadline to the goroutine.
- **Silent error swallowing on audit-event writes** —
  `internal/api/operator_control.go:337-350`. Audit failures are ignored
  inside success paths, so the audit trail can become incomplete without any
  operator signal.
  *Fix:* log the error at WARN and surface a structured metric; decide
  explicitly whether audit failure should fail the mutation.

### Medium
- **Cache invalidator goroutine lifecycle** — `StartOverviewCacheInvalidator`
  spawns a broker-listener goroutine with no visible shutdown hook; verify
  it's tied to `app` context and tracked by the shutdown WaitGroup.
- **Fragile error-string matching** — `internal/api/operator_control.go:159`
  uses `strings.Contains(err.Error(), "unsupported manifest scope")`. Promote
  to a sentinel error and use `errors.Is`.
- **Job handler registration race** — `internal/app/app.go:285-478` registers
  handlers sequentially then starts workers; ensure registration completes
  before `jobManager.Run()`.

### Low
- `List()` in `internal/jobs/manager.go:209` discards the error from
  `ListContext()`.
- WebSocket `SetReadDeadline` resets on every pong, offering no protection
  against a pong-spamming slow client (`internal/api/live.go:39-42`).
- `internal/storage/local.go:105-106` validates `..` after symlink resolution;
  consider rejecting symlinks outright or validating pre- and post-resolve.

---

## 3. Frontend (React) Findings

### High
- **Only 31% of routes validate API responses with zod.** `fetchApi<T>()` is
  used in `routes/dashboard/index.tsx`, `routes/research/index.tsx`,
  `routes/entities/index.tsx`, and most detail routes. `CLAUDE.md` calls out
  zod as the source of truth; the codebase is not yet there.
  *Fix:* define missing schemas (cover art, research-items, thread badge),
  convert `fetchApi<T>()` call sites to `fetchApiParsed(...)` in a sweep.
- **Admin-token mutations lack user feedback** — `routes/admin-tokens/index.tsx`.
  Issuance and revocation `useMutation` calls have no `onError` / `onSuccess`;
  failures are silent.
  *Fix:* wire `formatApiError` + toast/inline banner.
- **Raw fetch bypassing API client** — artifact preview in
  `routes/artifacts/$artifactId.tsx:46` skips the telemetry / error-envelope
  layer.
- **A11y gaps in filter bar** — `components/ui/filter-bar.tsx:61-65`.
  `<select>` has no linked `<label>`; filter pills lack `aria-pressed`.

### Medium
- Job payload schemas use `z.record(z.string(), z.unknown())` in
  `lib/schemas/jobs.ts:32-40`, effectively bypassing validation for
  `input_payload` / `metrics`.
- Live-subscription topic names may not match TanStack Query key prefixes,
  which can let live updates miss some cached queries
  (`routes/dashboard/index.tsx:46-50`).
- Error boundary fallback missing `role="alert"` and focus management
  (`components/error-boundary.tsx:66-98`).
- Per-second `setInterval` re-renders on each `LiveDuration` instance
  (`routes/jobs/index.tsx:69-72`) — consider a shared clock context when
  many instances render on one view.

### Low
- Playwright suite has 1 spec / 6 tests. No coverage for admin-token flows,
  WebSocket reconnect, or failure states.
- `tsconfig.app.json` does not explicitly enable `strict: true`.
- WebSocket malformed-message handling in `lib/live-updates.tsx:263-265` is
  silent; add a counter for visibility.

---

## 4. Tests & CI Findings

### High
- **Admin-token handler tests missing.** `handlers_admin_tokens.go`
  (`IssueAdminToken`, `RevokeAdminToken`, `ListAdminTokens`) has no dedicated
  unit tests despite being a security boundary.
- **DB integration tests never gated in PR CI.** `.github/workflows/test.yml`
  does not set `AUTOLAB_RUN_DB_INTEGRATION=1`; the suite exists but is dark
  in CI.

### Medium
- `ControlPlaneOverview` cache is only tested at the `internal/cache/` unit
  layer, never through the HTTP handler. Add a handler-level integration test
  that exercises the 15s TTL and broker-driven invalidation together.
- `internal/api/auth_validator_test.go:11-37` covers only the env-fallback
  branch. The per-operator DB path (sha256 lookup + revocation) is untested.
- E2E suite lacks admin-token, allocation-override, and experiment
  pause/rerun scenarios.

### Low
- `internal/integration/build5_operator_control_plane_test.go` uses tight
  `time.Sleep` loops. Replace with channel waits or `eventually(...)`.
- `CLAUDE.md` states migrations go through `000029`; the tree actually
  contains `000030_operator_tokens.up.sql`. Update the doc.
- No cross-provider fallback tests (OpenAI → Anthropic happy path on 5xx).

---

## 5. Security & Infrastructure Findings

### High
- **Hardcoded dev DB credentials** in `docker-compose.yml:6-8`
  (`POSTGRES_USER=lab`, `POSTGRES_PASSWORD=lab`, host-exposed `:5432`).
  Acceptable as a dev default, but it should move to `.env.local` with a
  guard against accidentally shipping the compose file into prod.

### Medium
- **Admin routes fail open when `OPERATOR_ADMIN_TOKEN` is unset** —
  `internal/httpserver/router.go:183-185`. The middleware is only installed
  when the env var is non-empty. `CLAUDE.md` documents this as legacy
  behavior; recommend fail-closed default with an explicit
  `ALLOW_ANON_ADMIN=true` opt-in for tests.
- **`/api/v1/client-errors` has no size or rate limit** —
  `internal/api/handlers_admin.go:32-62` decodes straight from `r.Body`. Add
  `http.MaxBytesReader(w, r.Body, 1<<20)` and a per-IP rate-limit middleware.

### Low / Informational (verified secure)
- **SQL parameterization:** spot-checked across `internal/research/store*.go`
  — all queries use `pgx` bind params, no `fmt.Sprintf` into SQL.
- **Path traversal:** `internal/engineer/template.go:26-56` uses
  `filepath.Clean` on a fixed base — safe.
- **API-key logging:** providers do not log raw keys; `llmtrace` stores
  prompt/response payloads but not headers.
- **Operator tokens table:** sha256 at rest, 8-char prefix for UX,
  constant-time compare, partial index on active rows — well-designed.
- **WebSocket origin:** hardcoded localhost-only in
  `internal/api/live.go:134-146`. Fine for dev; document before any
  cross-origin rollout.
- Dependency versions (Go, Node) are current; no obviously ancient packages.

---

## 6. Prioritized Action List

| Priority | Area | Action |
|---|---|---|
| P0 | Backend | Add a boot-time validator that fails fast when a required service interface-assertion returns `ok=false` (`handlers.go:100-106`). |
| P0 | Security | Flip admin middleware to fail-closed; introduce `ALLOW_ANON_ADMIN` opt-in for local/test. |
| P0 | CI | Enable DB integration suite in `test.yml` behind a service-container step. |
| P1 | Frontend | Sweep `fetchApi<T>()` → `fetchApiParsed(...)` across routes; add missing schemas. |
| P1 | Backend | Bound the automation-loop goroutines; propagate context to `executeMemory`. |
| P1 | Security | `MaxBytesReader` + rate limit on `/api/v1/client-errors`. |
| P1 | Tests | Add handler tests for the admin-token endpoints and the per-operator auth path. |
| P2 | Docs | Update `CLAUDE.md` migration count to `000030`. |
| P2 | Frontend | A11y pass on `filter-bar`, `error-boundary`; tighten `jobs` zod schemas. |
| P2 | Infra | Move dev DB creds out of `docker-compose.yml`. |

---

## 7. Feature / Improvement Proposal — Provider Fallback Orchestrator

### Problem

AutoLab selects a single analysis provider at boot via
`DEFAULT_ANALYSIS_PROVIDER`. If that provider is rate-limited, degraded, or
rolls out a breaking API change, the whole pipeline (Scout → Architect →
Reviewer → Council → Strategic) stalls until an operator edits env and
restarts. The compute side has a sentinel
(`providers.ErrProviderRunNotFound`) and a retry path, but the analysis side
has no equivalent resilience layer. Cross-provider fallback is also
untested per the tests audit.

### Proposal

Introduce an **`OrchestratedAnalysisProvider`** that wraps the existing
per-vendor `AnalysisProvider` implementations with:

1. **Declarative fallback chain** — `ANALYSIS_PROVIDER_CHAIN=openai,anthropic,gemini`.
2. **Circuit breaker per provider** — open after N consecutive failures or
   when p95 latency exceeds a threshold; half-open probes restore.
3. **Health endpoint** — `GET /api/v1/admin/providers/health` returns per-
   provider circuit state, recent success ratio, and last failure class.
   Surface on the operator dashboard.
4. **Prompt-version pinning** — when a fallback takes over, record the
   fallback provider against the prompt version in `llm_runs` so evaluations
   can attribute quality drift to provider swaps.
5. **A/B sampling mode** — optional `ANALYSIS_AB_SPLIT=openai:80,anthropic:20`
   to route a fraction of traffic for quality comparison while staying in the
   primary provider's envelope.

### Why this is the right next feature

- It directly addresses the pipeline's single largest single-point-of-failure
  that operator interventions cannot currently mitigate.
- It composes cleanly with existing interfaces: no new storage model, a new
  wrapper in `internal/providers/`, and additions to
  `internal/providers/analysis.go`.
- It uses the observability scaffolding that already exists
  (`/admin/metrics`, `live-stats`, `llmtrace`) — the incremental surface is
  small.
- The tests audit already flagged missing cross-provider fallback tests;
  this feature gives that test path real product value.

### Rough scope

- `internal/providers/orchestrator.go` (~300 LOC) + unit tests (~400 LOC).
- Config plumbing in `internal/config/` and `.env.example`.
- Dashboard card in `web/src/routes/dashboard/` and a schema in
  `web/src/lib/schemas/providers.ts`.
- One migration-free change; all state is in-memory per replica.

Target landing: within the next two engineering days, behind a
`ENABLE_PROVIDER_ORCHESTRATOR` feature flag.

---

*Report generated 2026-04-20. Next audit due 2026-04-21.*
