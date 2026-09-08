# AutoLab Security / Infra / Ops Audit

Read-only audit of `/home/user/AutoLab` on 2026-09-08. Findings cite `file:line`
and are labelled **CRIT / HIGH / MED / LOW / INFO**.

---

## 1. Admin auth surface

The admin gate lives in `internal/httpserver/router.go` and
`internal/api/auth_validator.go`. Coverage of `/api/v1/admin/*` writes and the
three experiment lifecycle POSTs is complete inside the group at
`internal/httpserver/router.go:194-231`.

### 1.1 [CRIT] Legacy "admin routes stay open when `OPERATOR_ADMIN_TOKEN` unset"
`internal/httpserver/router.go:195` — the entire `requireAdminToken` middleware
is only installed when `adminToken != ""`. If the env var is unset in
production (typo, missing secret injection, first-boot config error), every
admin write (`ApproveProposal`, `RunEngineerDispatch`,
`PutThreadAllocationOverride`, `IssueAdminToken`, …) is publicly callable —
**including issuance of new operator tokens**, which then permanently backdoors
the DB path. The docstring calls this "backward compat with tests and
dev-without-env"; that fallback is unsafe for any non-dev deploy. It should
fail closed and require an explicit "unsafe dev mode" opt-in.

### 1.2 [HIGH] MCP handler mounted outside the admin gate
`internal/httpserver/router.go:109-111` — the MCP handler (default mount
`/api/v1/mcp/engineer`, enabled by default, `internal/config/config.go:540`) is
`router.Mount(...)`'d at the top-level router, **before** and outside the
`/api/v1` group and the `requireAdminToken` middleware. It exposes the write
signal tools `autolab_declare_ready_for_review`,
`autolab_declare_blocked`, `autolab_request_architect_revision`
(`internal/mcpserver/tools_signals.go:41-57`).

### 1.3 [HIGH] MCP session token has no cryptographic validation
`internal/mcpserver/session_helpers.go:14-35` parses `Authorization: Bearer
session:<session_id>:<opaque>`. Only the *presence* of the `<opaque>` segment
is checked; it is **never compared** to a stored secret. Anyone able to reach
the MCP mount who guesses/leaks a `session_id` UUID can call the signal tools.
UUID unpredictability is the sole defense.

### 1.4 [MED] Undocumented ungated diagnostic endpoints
`internal/httpserver/router.go:179-181` places
`POST /api/v1/client-errors`, `GET /admin/live-stats`, and
`GET /admin/metrics` **inside** the timeout group but **outside** the admin
gate. `/admin/live-stats` and `/admin/metrics` are labelled "diagnostic" in the
handler code (`internal/api/handlers_admin.go:139-156`) but leak operationally
sensitive data — LLM token spend, queue depth, per-provider latency, WS
subscriber count. `POST /client-errors` is anonymous and unbounded (see 6.1).

### 1.5 [LOW] `handler == nil` panic in `requireAdminToken` when env token is set
`internal/httpserver/router.go:38-45` — the guard "no auth path configured"
only triggers when *both* handler and envToken are empty. If envToken is set
but `handler` is nil (misconfiguration, tests reusing options), line 45's
`handler.ValidateOperatorToken(...)` panics. Not reachable in production
`app.New`, but the invariant is undocumented.

### 1.6 [INFO] Good practices
- Constant-time compare of both env token and DB hash
  (`internal/api/auth_validator.go:36`,
  `internal/research/operator_tokens.go:160`).
- Only sha256(raw) stored; raw returned once at issuance
  (`internal/research/operator_tokens.go:52-80`).
- 96 bits of entropy in `op_` + 24-hex tokens
  (`internal/research/operator_tokens.go:35`). Adequate but on the low end;
  consider bumping to 128 bits.
- Partial index on active hashes for cheap lookup
  (`migrations/000030_operator_tokens.up.sql:23`).

---

## 2. Secrets handling

### 2.1 [HIGH] `VITE_OPERATOR_TOKEN` inlined into the JS bundle
`web/src/lib/api-client.ts:8` reads `import.meta.env.VITE_OPERATOR_TOKEN` at
build time — Vite replaces this with the literal string in the emitted bundle.
Any user who can load the built frontend can extract the admin token from the
JS with `view-source`. The e2e workflow's `dev-operator-token-e2e`
(`.github/workflows/e2e.yml`) reinforces the same pattern. In production this
is effectively a shared secret handed to every browser tab. Move admin auth
onto per-user login + HttpOnly-cookie session, or reverse-proxy admin routes
behind an identity gateway.

### 2.2 [MED] Gemini API key in URL query string
`internal/providers/gemini_analysis.go:391` — `endpoint := fmt.Sprintf(..., ...
%s/models/%s:generateContent?key=%s, ..., url.QueryEscape(p.apiKey))`. URL
query strings routinely land in access logs, proxy logs, referer headers, and
Modal/CDN telemetry. Prefer the `x-goog-api-key` header.

### 2.3 [LOW] LLM request payload persisted to `llm_runs.request_payload_json`
`internal/llmtrace/trace.go:28-54` writes the full cloned request map to the
DB. The Authorization/x-api-key headers are set outside the payload
(`internal/providers/openai_analysis.go:468,477`;
`internal/providers/anthropic_analysis.go:407,416`), so keys aren't in the
persisted payload. **But** the prompt itself is stored, and any secret an LLM
call decides to echo back into `structured_output` is written too
(`internal/llmtrace/trace.go:32-56`).

### 2.4 [LOW] Client-error redaction is best-effort regex
`internal/api/handlers_admin.go:70-93` scrubs `Bearer …`, `api_key=…`, and the
`dev-operator-token-…` fingerprint. Coverage is deliberately partial (see
`redact_test.go`); anything unusual (JWT without `Bearer`, provider-specific
secret prefixes like `sk-ant-…`, Modal token IDs) sails through into
`slog.Error` output.

### 2.5 [INFO] Good practices
- `.env` and `.env.local` in `.gitignore:2-3` (pattern matches
  `web/.env.local` too).
- No committed API keys found; env-only sourcing throughout
  `internal/config/config.go:604-650`.

---

## 3. Input validation

### 3.1 [HIGH] LLM output becomes shell command
`internal/engineer/select.go:19-35` decodes `Command []string` straight out of
the LLM-produced `ComputeEstimateJSON`. `internal/engineer/spec.go:82-85`
substitutes it verbatim into `RunSpec.Command`, which flows into
`exec.CommandContext(runCtx, command[0], command[1:]...)`
(`internal/providers/local_python.go:117`) and Modal's
`sandbox.Exec(ctx, replacePythonBinary(request.Command), ...)`
(`internal/providers/modal.go:273`). The only filter is `resolveCommandBinary`
which special-cases `python`/`python3` to the venv binary
(`internal/providers/local_python.go:292-297`); any other first token is
executed literally. A poisoned scout/architect can select `curl … | sh`
without a workspace-side barrier. Add an allowlist that pins `command[0]` to
`{python, python3}` (matching the resolve special case) and rejects otherwise.

### 3.2 [MED] No request body size limit
Nothing wraps `r.Body` in `http.MaxBytesReader`. `decodeJSONBody`
(`internal/api/handlers.go:172-187`) will happily read GBs; the same holds for
`RunEngineerDispatch`, `ApproveProposal`, etc. Combined with 3.4 below and 6.1
this is an easy resource exhaustion.

### 3.3 [MED] No `Content-Length`/`Content-Type` gate at the router edge
No enforcement of `application/json` on POST/PUT admin endpoints; a benign
proxy or CSRF-friendly form could POST arbitrary bodies. Combined with
`AllowCredentials: true` (below) and CORS restricted to localhost this is
low-exploitability today but is a defense-in-depth gap.

### 3.4 [LOW] `http.Server` has no `ReadTimeout`/`WriteTimeout`/`IdleTimeout`
`internal/app/app.go:670-678` sets only `ReadHeaderTimeout: 5s`. Slowloris on
the body is possible. Chi's per-route `middleware.Timeout(15m)` protects
handlers but not the raw connection.

### 3.5 [INFO] SQL injection surface: clean
All admin/handler paths that build SQL do so via pgx bound parameters. The
three call sites that use `fmt.Sprintf` to compose fragments
(`internal/research/store_discovery.go:126`,
`internal/research/store_reports.go:372`,
`internal/research/manifest_context.go:989,1031`) only interpolate hardcoded
column-name or `$N::uuid` fragments — no user data is stringified into SQL.
`json.NewDecoder(...).DisallowUnknownFields()` is used consistently
(`internal/api/handlers.go:172-187`,
`internal/api/handlers_experiments.go:341`, etc.).

---

## 4. CORS & security headers

### 4.1 [MED] `X-Operator-Token` missing from `AllowedHeaders`
`internal/httpserver/router.go:94` — CORS `AllowedHeaders` is
`["Content-Type", "Authorization"]`. The frontend sends `X-Operator-Token`
(`web/src/lib/api-client.ts:81`). Dev works only because Vite proxies
same-origin (`web/vite.config.ts:15`). Any real cross-origin deployment breaks
admin writes on preflight. Either add the header or document that
same-origin is required.

### 4.2 [LOW] `AllowCredentials: true` with `AllowOriginFunc` restricted to
localhost is safe today (`internal/httpserver/router.go:83-97`) but doubles
the blast radius of any future origin-check regression.

### 4.3 [MED] No security-header middleware
No CSP, HSTS, `X-Content-Type-Options: nosniff`, `X-Frame-Options`, or
`Referrer-Policy` set anywhere. Combined with 11.1 (`Content-Type` echoed from
artifact metadata) this means a text/html artifact would be sniffable and
executable on the app origin.

---

## 5. WebSocket auth

### 5.1 [MED] Only origin-based check, no user/token gate
`internal/api/live.go:15-29` upgrades any request whose Origin resolves to
`localhost` / `127.0.0.1` / `::1`. There is no operator-token check on
`/api/v1/ws`. All 17 topics (proposals, experiments, jobs, control-plane, …)
are broadcast to any subscriber — internal pipeline transitions leak to anyone
who reaches the socket. This is aligned with WS being localhost-only in
practice, but if the origin allowlist ever widens the socket becomes
unauthenticated.

### 5.2 [LOW] No cap on concurrent subscribers
`internal/live/broker.go:158-181` — every dial allocates a 256-slot buffered
channel; nothing rate-limits or caps the subscriber count. `LiveStats` exposes
the count but does not enforce it.

### 5.3 [INFO] Good practices
- 64 KB read cap and 45 s pong deadline (`internal/api/live.go:38-42`).
- Origin check reused for upgrade and CheckOrigin (`internal/api/live.go:15-29`).

---

## 6. Rate limiting & abuse

### 6.1 [HIGH] `/api/v1/client-errors` is unauthenticated, unbounded, and logs to slog.Error
`internal/api/handlers_admin.go:33-63`. Anyone can POST arbitrary JSON; the
handler logs it as ERROR every time. No auth, no origin check, no rate limit,
no size cap, no sampling. A drive-by attacker can flood the log pipeline with
attacker-controlled (partially redacted) content, forcing rollovers,
inflating log bills, and drowning real signal.

### 6.2 [MED] No global rate limiting or Throttle middleware
Only `middleware.RequestID / RealIP / Recoverer` are installed
(`internal/httpserver/router.go:98-100`). `RunScout`, `RunArchitect`,
`RunEngineerDispatch`, and every LLM-triggering endpoint has no request-rate
or spend-rate ceiling; a leaked operator token = unbounded OpenAI/Anthropic
spend.

### 6.3 [MED] No LLM cost circuit breaker
`internal/research/metrics.go` reports token windows, but nothing consumes
those to *refuse* new work when a rolling budget is exceeded. The `critic
revise-rate alert` is log-only (`internal/api/handlers_admin.go:170-181`).

---

## 7. Compute provider sandboxing

### 7.1 [CRIT — if enabled] `local_python` executes on the host
`internal/providers/local_python.go:117-124` runs the LLM-selected command via
`exec.CommandContext` on the AutoLab host, with `Env = append(os.Environ(),
…, spec.Environment...)` (line 121-124). No chroot, no `syscall.Credential`,
no cgroup, no namespace. `os.Environ()` leaks *every* host env var —
`OPENAI_API_KEY`, `MODAL_TOKEN_SECRET`, `OPERATOR_ADMIN_TOKEN`,
`DATABASE_URL`, all of it — into the child process. A malicious
proposal/estimate that runs `env > /workspace/outputs/artifacts_manifest.json`
exfiltrates all secrets on the next artifact fetch. In combination with 3.1
this is a full pipeline → RCE → secret-exfil chain.

### 7.2 [MED] Modal sandbox has better isolation but same command-trust surface
`internal/providers/modal.go:227-315` builds and execs the LLM-provided command
inside a Modal container. Better than local, but `Env` still comes from
`request.Environment` (LLM-controlled per 3.1), workspace upload includes
whatever the engineer wrote, and `BlockNetwork` is only set when
`NetworkPolicy == "restricted"` (line 259) — the default can be flipped via
`DefaultNetworkPolicy` (`internal/engineer/spec.go:88-92`).

### 7.3 [INFO] Good practices
- Artifact path escape check with `filepath.EvalSymlinks` + `filepath.Rel`
  (`internal/storage/local.go:93-106`) — solid path-traversal guard.

---

## 8. Migrations & seed

### 8.1 [MED] No `CREATE INDEX CONCURRENTLY`
0 of 38 migrations use `CONCURRENTLY` (grep). Every index/unique/partial index
is created inside the migration's implicit transaction and holds an
`ACCESS EXCLUSIVE` lock. `000030_operator_tokens.up.sql:23`,
`000029_operator_control_plane.up.sql:33-39`, and others will block writes on
a live production table. Migrate.sh style tooling should split index adds into
their own non-transactional migrations.

### 8.2 [LOW] Destructive DML inside a migration
`migrations/000003_source_document_identity.up.sql:3-7` runs a
`DELETE FROM source_documents` deduplication inside the migration. The
`.down.sql` cannot resurrect the deleted rows. Documented, not fatal, but
worth flagging.

### 8.3 [HIGH] `scripts/seed.sql` TRUNCATEs 26 tables with `CASCADE`
`scripts/seed.sql:11-35`. Only defense is the file-header WARNING comment.
`make seed` will happily blow away production if `DATABASE_URL` is pointed at
prod. Add a `SELECT current_database()` guard or refuse to run if
`APP_ENV != 'development'`.

### 8.4 [INFO] `.down.sql` present for every up migration; naming is sequential
and monotone (000001–000038). Good.

---

## 9. CI/CD posture

### 9.1 [MED] No dependency / vulnerability / secret scanning
`.github/workflows/` contains `test.yml` and `e2e.yml` only. No govulncheck,
no `go list -m -u`, no npm audit, no CodeQL, no dependabot config, no
secret-scan action. `run_secret_scanning` MCP is available but not wired.

### 9.2 [LOW] No coverage gate
`test.yml` runs `go test ./...` without `-coverprofile`; `web` runs
`vitest run` without `--coverage`. Threshold-based failure would catch
regressions.

### 9.3 [INFO] Good practices
- Explicit "no untrusted input in `run:`" comment banning workflow injection
  (`test.yml:6-11`, `e2e.yml:7-13`).
- `concurrency:` keys use only `github.ref`.
- `actions/checkout@v4`/`v5` pinned; Node 24 / Go 1.25.5 pinned.

---

## 10. Dependency health

### 10.1 [LOW] TypeScript pinned to `~6.0.2`
`web/package.json:40` — TypeScript 6 is a not-yet-released major relative to
the widely-shipping 5.x line. Either a preview build or a typo; verify intent.

### 10.2 [LOW] Web deps otherwise on current majors
React 19.2.4, Vite 8.0.4, Zod 4.3.6, TanStack Router 1.168.10. No known
critical CVEs; no lockfile audit performed here (no npm audit in CI).

### 10.3 [INFO] Go modules
`go.mod` is thin (10 direct dependencies). `pgx/v5 v5.8.0`, `chi/v5 v5.2.5`,
`gorilla/websocket v1.5.3`, `mcp-go v0.48.0`. `go 1.25.5` is aggressive; the
CI matrix pins the same version.

---

## 11. Operator UI security

### 11.1 [HIGH] Artifact content served with attacker-controllable Content-Type
`internal/api/operator_control.go:198-238` — `GetArtifactContent` writes
`w.Header().Set("Content-Type", item.ContentType)` from
`artifacts.content_type`, which is populated from LLM/pipeline output. No
`Content-Disposition: attachment`, no
`X-Content-Type-Options: nosniff`, no CSP.
`web/src/routes/artifacts/$artifactId.tsx:121-128` links to
`/api/v1/artifacts/{id}/content` with `target="_blank"`. If the app is served
same-origin (as in prod behind Vite preview / reverse proxy), a stored
`text/html` artifact loads as active content on the app origin and can steal
`VITE_OPERATOR_TOKEN` from the JS bundle (see 2.1). This is a full stored
XSS chain via the LLM output surface.

### 11.2 [LOW] Newly issued raw token rendered in DOM
`web/src/routes/admin-tokens/index.tsx:100` displays the raw token in a code
block. React auto-escapes; not an XSS. However it also isn't cleared from
memory or Query cache — a subsequent page navigation still holds it in the
`useState` closure until unmount. Consider clearing after copy.

### 11.3 [INFO] Good practices
- All external links use `rel="noopener noreferrer"`
  (`web/src/routes/artifacts/$artifactId.tsx:123-124`).
- No `dangerouslySetInnerHTML`, no `innerHTML`, no `eval` in `web/src`.
- Zod validation at fetch boundary (`fetchApiParsed` in
  `web/src/lib/api-client.ts:148-163`).

---

## 12. Top 5 recommendations (ranked)

1. **CRIT — Fail closed when `OPERATOR_ADMIN_TOKEN` is unset**
   (`internal/httpserver/router.go:194-197`). Require an explicit
   `AUTOLAB_UNAUTHENTICATED_DEV=true` opt-in for the current legacy behavior;
   default to 503 or install the middleware anyway and reject with 401.

2. **CRIT — Sanitize LLM-derived run commands and stop leaking host env**
   (`internal/engineer/spec.go:82-85` +
   `internal/providers/local_python.go:117-124`). Pin `command[0]` to
   `{python, python3}`, drop `os.Environ()` from the child env (build a
   minimal allowlist), and treat `local_python` as untrusted-code execution
   — sandbox it (bwrap/firejail/gVisor) or gate it behind an operator
   confirmation.

3. **HIGH — Stop shipping the admin token to browsers via `VITE_OPERATOR_TOKEN`**
   (`web/src/lib/api-client.ts:8`). Move admin auth to a login flow that
   issues HttpOnly-cookie sessions, or put the operator UI behind an identity
   proxy (Cloudflare Access / Tailscale Serve / OAuth2 Proxy).

4. **HIGH — Harden the artifact content endpoint against XSS**
   (`internal/api/operator_control.go:235`). Always emit
   `Content-Type: application/octet-stream` plus
   `Content-Disposition: attachment; filename="…"` and
   `X-Content-Type-Options: nosniff` for artifact bodies, or serve them from
   a separate sandbox origin. Add a global CSP middleware.

5. **HIGH — Gate the MCP handler and validate its session secret**
   (`internal/httpserver/router.go:109-111`,
   `internal/mcpserver/session_helpers.go:14-35`). Mount MCP inside the
   admin-token group (or behind a dedicated MCP token), and validate the
   `<opaque>` half of the Bearer against a stored per-session secret before
   allowing signal-tool calls.

### Runners-up (worth doing next)

- Wrap admin bodies in `http.MaxBytesReader(r.Body, 1<<20)` and enforce
  `application/json` on POST/PUT.
- Rate-limit `/client-errors`, `/admin/*`, and `/ws` (chi's `Throttle` +
  per-IP token bucket).
- Add govulncheck, npm audit, and dependabot to `.github/workflows/`.
- Guard `make seed` against non-dev DBs.
- Split index-creating migrations into `CONCURRENTLY` non-transactional
  variants for prod applies.
- Add `X-Operator-Token` to CORS `AllowedHeaders`
  (`internal/httpserver/router.go:94`).
- Move Gemini API key from URL to `x-goog-api-key` header
  (`internal/providers/gemini_analysis.go:391`).
