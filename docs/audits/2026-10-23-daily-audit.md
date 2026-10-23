# AutoLab Daily Audit — 2026-10-23

**Branch audited:** `claude/happy-franklin-jpbhzj` (HEAD `a1afd1e`, "Merge pull request #14 from Hrishnugg/codex/engineer-v2-slice4c-signal-lifecycle")
**Scope:** full repo. Five parallel subagents covered backend Go, frontend web, security/config, Postgres schema + migrations, and test/CI health.

## 1. Overall verdict

**Green with one High-severity security caveat.** Build and tests are clean, concurrency patterns are disciplined, there is zero `TODO`/`FIXME` debt in `internal/` or `web/src/`, and both CI workflows (`test.yml`, `e2e.yml`) run the full `fmt + lint + test + web-lint + web-test + Playwright` matrix on every PR. The dominant risk is operational: a single misconfiguration (`OPERATOR_ADMIN_TOKEN` unset) silently removes the admin auth gate. Everything else is quality polish or forward-looking hardening.

## 2. Backend (Go)

- `make lint`, `make test`: **PASS** across all 42 packages. Longest run `internal/providers` 14.8s.
- Zero `TODO|FIXME|HACK|XXX` across `internal/` and `cmd/` — unusual and healthy.
- Concurrency: fan-out goroutines in council, scout, strategic, discoverysources all use bounded `WaitGroup`s and ctx-driven cancellation. The only `recover()` in production code is the job-manager handler panic shield at `internal/jobs/manager.go:301`.
- No `context.TODO()` anywhere. ~20 deliberate `context.Background()` sites in `internal/engineer2/*` and `internal/app/app.go` for post-cancel bookkeeping — recommend switching to a shared `completionContext`-style helper (one already exists in `jobs/manager.go`).
- Only two unchecked type assertions outside tests, both safe-by-construction (`opencode/supervisor.go:222`, `providers/openai_analysis.go:70`).
- `deadcode -test ./...` flags four prunable funcs:
  - `internal/engineer/spec.go:115` `marshalRunSpecValidation`
  - `internal/jobs/manager.go:208` `Manager.List` (ctx-less wrapper)
  - `internal/providers/openai_analysis.go:1197` `looseObjectSchema`
  - `internal/taste/service.go:1381` `hashText`
- **Sprawl**: `internal/engineer/` and `internal/engineer2/` live side by side. Schedule a cleanup pass after the `engineer2` rollout lands so the old package can be deleted.
- **Suggested small fix**: install `chi/middleware.Recoverer` in `internal/httpserver/router.go` as defense-in-depth — the router currently does not install it, so an SDK panic would kill the server.

## 3. Frontend (web)

- `make web-lint` / `make web-test` failed only because `web/node_modules/` was not populated in this audit worktree — not a real regression (fix: `cd web && npm ci`).
- Zero `any` casts, zero `TODO`/`FIXME` across `web/src/`.
- `fetchApi` + `postApi` + `fetchApiParsed` (zod-validated) centralized in `web/src/lib/api-client.ts`. Only one raw `fetch` call survives: artifact preview text fetch at `routes/artifacts/$artifactId.tsx:46` (intentional non-JSON path).
- `fetchApiParsed` is used in only 9 route files + the `use-engineer-session` hook. ~15 list routes (dashboard, experiments, jobs, discovery, research, audit, council, llm, memory, entities, manifests, artifacts) still rely on hand-rolled TS interfaces — a growing contract-drift risk if the backend reshapes a field.
- Admin token: `X-Operator-Token` is attached once, in `requestApi`, scoped to `isAdminEndpoint` (admin writes + experiment cancel/pause/rerun). Correct.
- Live updates: `useLiveSubscription` wired on every freshness-sensitive screen except `engineer-sessions/index.tsx` and `engineer-sessions/$sessionId.tsx`, which poll on a 5s `refetchInterval`. Candidate for a subscription on `engineer-sessions` / `experiments` topics.
- ErrorBoundary: covered globally via `components/layout/root-layout.tsx:14`, resets on route change via `useRouterState`. No unprotected routes.
- **Bundle**: no route-level code splitting at all — `web/src/router.tsx` eagerly imports every page. Low-effort win: convert to `lazyRouteComponent` for every route, especially admin, deep-dive, and detail pages. No `React.lazy` found anywhere in `web/src/`.

## 4. Security

| Severity | File | Finding |
|---|---|---|
| **High** | `internal/httpserver/router.go:194-197` | `if adminToken != "" { r.Use(requireAdminToken(...)) }` — if `OPERATOR_ADMIN_TOKEN` is unset the admin middleware is **never installed**, and every admin write + `/experiments/{id}/{cancel,pause,rerun}` becomes unauthenticated. CLAUDE.md documents the backward-compat intent for dev/tests, but there is no runtime guard against forgetting it in prod. Fail-closed when `ENVIRONMENT != "dev"` or at minimum log a loud startup WARN. |
| **Medium** | `internal/engineer/template.go:32` | `templateName` from `validation.Resolved.TemplateName` is joined into a filesystem path and only `filepath.Clean`-ed. A proposal emitting `../../some/dir` would read a `manifest.json` outside `experiments/templates/` and `copyDir` it into a workspace. Validate against `^[a-zA-Z0-9_-]+$` before use. |
| **Medium (op)** | `internal/api/live.go:134`, `internal/httpserver/router.go:84` | WebSocket origin check and CORS allowlist are hardcoded to `localhost | 127.0.0.1 | ::1`. No env-driven production allowlist. Not a vuln, but blocks any non-local deployment. |
| **Low** | `internal/engineer/service.go:1298` | `filename` joined into storage path; verify every `storage.Save` driver treats the key as opaque, or validate the component. |

Positives:
- All DB queries in `internal/research/` use `$N` bind parameters; no string-interpolated SQL.
- `subtle.ConstantTimeCompare` is used for both env-fallback and DB-token comparison paths.
- No real secrets in tracked files (`sk-proj-0ab3f9cc` in `internal/api/redact_test.go:22` is a redaction-test fixture).
- Dep surface current: `pgx/v5 v5.8.0`, `chi/v5 v5.2.5`, `gorilla/websocket v1.5.3`, `golang-jwt/jwt/v5 v5.3.0`, `golang.org/x/crypto v0.37.0`. `govulncheck` not installed; worth running out-of-band but no major-version lag visible.

## 5. Postgres / Migrations

- 38 sequential pairs on disk (`000001` → `000038`), every number has matching `.up.sql` and `.down.sql`. **CLAUDE.md is stale** — it says "currently 000001–000029" but the head is `000038_git_artifact_kinds`.
- `operator_tokens` table (`000030`) has all required columns plus a `last_used_at` and a partial index `operator_tokens_active ON (token_hash) WHERE revoked_at IS NULL`. Clean.
- FK + cascade shape is coherent; children CASCADE, optional back-pointers SET NULL, business-critical refs RESTRICT.
- `pgvector`: extension created in `000001`, `memory_chunks.embedding vector(1536)` + ivfflat index with cosine ops exist.

**Index gaps (all Medium, non-blocking):**

- `experiments.proposal_id` — `000026` dropped `idx_experiments_proposal_unique` and did not add a plain btree. `proposals → experiments` joins now seq-scan. Add `CREATE INDEX idx_experiments_proposal_id ON experiments (proposal_id, created_at DESC)`.
- `llm_runs` has only `(created_at DESC)`. The `/admin/metrics` endpoint aggregates by `model_provider` and joins `workflow_runs`. Add composite `(model_provider, created_at DESC)` and `(workflow_run_id)`.
- `audit_events` lacks `(target_kind, target_id, created_at DESC)` — operator UI drilldowns by target seq-scan.
- `pgvector` ivfflat was built without `WITH (lists = …)` — fine at seed scale, degrades past a few hundred-thousand rows. Document tuning + a `probes` recommendation.

Low: `idx_workflow_runs_kind_status_created_at` (000001) overlaps with `idx_workflow_runs_kind_status_scheduled_for` (000020) — extra write cost on `workflow_runs`.

## 6. Test coverage & CI

- Every service listed in CLAUDE.md has at least one `*_test.go`. Only completely untested top-level `internal/` package is `postgres/` (thin driver wrapper).
- Thin single-file coverage on several core services: scout, reviewer, strategic, chronicler, live, llmtrace, jobs, memory, config, confidence, httpserver, automation.
- Frontend has 27 test files. Gaps worth filling:
  - `routes/admin-tokens/index.tsx` — token management UI, no test.
  - `routes/engineer-sessions/$sessionId.tsx` — detail page untested (index is tested).
  - `lib/api-client.ts` — the fetch boundary, central and untested.
  - `lib/telemetry.ts` — ErrorBoundary telemetry sink, untested.
  - 13 of 15 schemas (`artifacts`, `audit`, `council`, `entities`, `experiments`, `jobs`, `llm`, `manifests`, `memory`, `operator-tokens`, `overview`, `proposals`, `research`, `search`, `taste`, `threads`) only exercised indirectly through route tests.
- CI: `test.yml` runs backend + frontend on push to `main` and every PR; `e2e.yml` spins up Postgres, applies migrations, seeds, builds the stack, runs Playwright. 35-min timeout. Nothing disabled.
- Playwright: a single `web/e2e/golden-path.spec.ts` guards the whole operator surface. Add specs for admin-token issuance/revoke, approvals, and queue cancel/pause flows.
- All `t.Skip` sites are env-gated harnesses (`AUTOLAB_RUN_DB_INTEGRATION=1`, `AUTOLAB_RUN_ENGINEER_E2E=1`, opencode-binary presence). No quarantined flakes.

## 7. Housekeeping

- `go.sum` picked up transitive hash entries during the backend audit; the audit is observation-only, so the change was reverted and not committed.
- CLAUDE.md needs a one-line refresh: migration head is `000038`, not `000029`.

## 8. Prioritized follow-ups (ordered by impact / effort)

1. **High — Admin auth fail-closed.** Replace the `if adminToken != "" { r.Use(...) }` guard with a config-driven policy that refuses to start outside dev when the token is unset.
2. **Medium — Template name validation.** Reject `templateName` with `..`, `/`, or leading `.` before `filepath.Join`.
3. **Medium — Index tuning migration (`000039`).** Add the three missing indexes (`experiments.proposal_id`, `llm_runs(model_provider,created_at)`, `audit_events(target_kind,target_id,created_at)`).
4. **Medium — Production CORS/WebSocket origin allowlist.** Env-driven list of permitted hosts rather than hardcoded localhost.
5. **Low — chi `middleware.Recoverer`.** Install at the router root as defense-in-depth.
6. **Low — Route-level code splitting.** Convert `web/src/router.tsx` to `lazyRouteComponent` for every page.
7. **Low — Expand `fetchApiParsed` coverage to the 15 list routes.** Removes the hand-rolled TS interface drift risk.
8. **Low — Prune the four orphan Go funcs.** Dead code found by `deadcode -test ./...`.
9. **Low — Playwright breadth.** Add specs for admin-token issuance, approvals, cancel/pause.
10. **Housekeeping — refresh CLAUDE.md** migration count (29 → 38) and prune the legacy `internal/engineer/` package once `engineer2` is fully promoted.

---

# Proposed Major Improvement — "Production Readiness Hardening (Phase 1)"

### Motivation
Today AutoLab is excellent as a local operator cockpit but has three structural blockers that make a non-localhost deployment either unsafe or outright non-functional:

1. The admin auth gate is **implicit** — a missing env var silently opens every write endpoint, including experiment cancel/pause/rerun.
2. The WebSocket origin check and CORS allowlist are **hardcoded** to `localhost | 127.0.0.1 | ::1`, so the operator UI will not connect from any non-local hostname.
3. Several queries behind the operator dashboard (control-plane metrics, audit drilldowns, proposal→experiment joins) are seq-scanning because of index gaps introduced across migrations `000026` and later.

Each is small on its own, but together they're the delta between "runs on a laptop" and "ships to any shared environment, including staging." No net-new product surface is required.

### Proposed scope (single PR, ~1-2 days)

**Backend**
- New config field `cfg.Environment` (`dev`|`staging`|`prod`, default `dev`). Non-dev + unset `OPERATOR_ADMIN_TOKEN` panics on boot.
- `cfg.AllowedOrigins []string` (comma-separated env, default empty). When set, replaces the hardcoded localhost check in both `internal/api/live.go` (`isAllowedLiveOrigin`) and `internal/httpserver/router.go` (`AllowOriginFunc`); when unset, retains the current localhost default for dev.
- `templateName` validator in `internal/engineer/template.go` (`^[a-zA-Z0-9_-]+$`).
- Install `chi/middleware.Recoverer` at the router root.
- Migration `000039_operator_indexes.{up,down}.sql` adding the three missing indexes.

**Frontend**
- No functional change; env-driven `VITE_API_ORIGIN` for prod builds (already supported — just document).

**Docs**
- `docs/operators/deployment.md` covering `ENVIRONMENT`, `OPERATOR_ADMIN_TOKEN`, `ALLOWED_ORIGINS`, migration cadence, and the "admin-open fallback is dev-only" rule.
- Refresh CLAUDE.md migration count and admin-section wording.

### Why now
- All the primitives (per-operator tokens, structured error envelope, control-plane cache) already exist; this phase only closes the deployment-blocker gaps around them.
- The highest-severity finding in today's audit (admin auth) is cheap to fix and buys the trust needed to let anyone outside the author run the stack.
- The index work removes real latency from the dashboard the moment data volume grows.

### Deliberately out of scope (phase 2 candidates)
- Full OIDC / SSO for admin — the per-operator-token system already attributes audit events to a human; SSO is the next concentric ring.
- Multi-tenant isolation — not needed for a single operator team.
- Horizontal scaling — the broker is per-process; address only when needed.

---

*Prepared by the daily audit routine using five parallel review subagents (backend, frontend, security, schema, tests/CI).*
