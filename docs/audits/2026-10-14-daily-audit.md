# AutoLab Daily Audit — 2026-10-14

Scheduled, automated repo audit. Nobody is reading live. Five parallel subagents
covered: backend Go, frontend React, security, tests & CI, docs & architecture.

**Headline:** repo is **green** (`make ci` passes end-to-end), but the audit
surfaced **two credible production risks** that deserve attention before the
next load bump:

1. **`local_python` / `opencode` subprocess environment leak** — every spawned
   experiment inherits the control-plane's full process env, including every
   API key and the operator admin token. *(Security, Critical.)*
2. **Admin gate is open-by-default when `OPERATOR_ADMIN_TOKEN` is unset** —
   the middleware isn't attached at all in that case, directly contradicting
   `README.md:27`. *(Security, High.)*

Everything else is minor-to-major cleanup. Overall posture: healthy, actively
developed, but documentation has fallen a long way behind code (CLAUDE.md
still claims 29 migrations; repo has 38 and four unreported `internal/`
packages).

---

## 1. Build & test health

| Target        | Result | Notes                                                |
| ------------- | ------ | ---------------------------------------------------- |
| `make lint`   | PASS   | 0 warnings                                           |
| `make test`   | PASS   | 44 packages; slowest `internal/providers` ~15 s      |
| `make web-lint` | PASS | 0 errors, **22** `react-hooks/exhaustive-deps` warns |
| `make web-test` | PASS | 27 files / **91 tests** in ~14 s                     |
| `go build ./...` | PASS |                                                     |
| `tsc -b`      | PASS   |                                                      |
| `go mod tidy` | clean  |                                                      |

Nothing is red. `go test ./...` descends into `web/node_modules/flatted/.../flatted`
(no test files there) — harmless noise, worth excluding.

---

## 2. Findings — ranked

### Critical / High (security)

- **CRITICAL — Subprocess env leak in `local_python`.**
  `internal/providers/local_python.go:121` sets `cmd.Env = append(os.Environ(), …)`.
  The child Python process inherits `OPERATOR_ADMIN_TOKEN`, `OPENAI_API_KEY`,
  `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, `DEEPSEEK_API_KEY`, `KIMI_API_KEY`,
  `MODAL_TOKEN_ID`, `MODAL_TOKEN_SECRET`, `DATABASE_URL`, etc. Any
  LLM-generated template patch can exfiltrate the lot. Mitigation: allow-list
  env keys, merge `spec.Environment` on top.
- **HIGH — Opencode supervisor has the same leak.**
  `internal/opencode/supervisor.go:88-91`. Same fix.
- **HIGH — Admin middleware "open when token unset" (not just a fail-open string;
  the middleware isn't installed).**
  `internal/httpserver/router.go:194-197` wires `requireAdminToken` only when
  `adminToken != ""`. The 503 fail-closed path at `router.go:38-42` is only
  reachable when the middleware is installed. `README.md:27` promises the
  opposite behavior ("fail closed with 503"). Attach the middleware
  unconditionally and let the handler enforce the 503.
- **MEDIUM — SSRF via unvalidated `pdf_url` in research-item metadata.**
  `internal/fulltext/service.go:180-206` fetches whatever URL the metadata
  carries, with no scheme/host allow-list. Admin-gated today, but any ingest
  path that writes metadata without validating becomes a server-side request
  primitive. Restrict to `https://` + arxiv/github/HF hostnames.
- **MEDIUM — No binary allow-list for `local_python` run commands.**
  `internal/engineer/policy.go:50-52` only defaults an empty `Command`. A
  proposal that specifies `Command: ["/bin/sh","-c","…"]` runs on the host.
  No shell interpolation, so this is arbitrary-binary rather than shell
  injection, but still should be gated.
- **LOW — Git arg hygiene.**
  `internal/engineer/reviewed_launch.go:434-442` and
  `internal/engineer2/review_builder.go:60-65` pass `readySHA` positionally
  with no `--`. Not exploitable today (SHA comes from local git), but a cheap
  belt against future callers.

### Major (backend correctness)

- **Data race on `localPythonRun` state fields.**
  `internal/providers/local_python.go:157-203` reads `status`,
  `cancelRequested`, `failureSummary`, `costCents`, `waitErr` without `p.mu`;
  `CancelRun` / `waitForCompletion` write them under the lock. `go test -race`
  would flag this.
- **Same race in Modal provider.** `internal/providers/modal.go:317-352`
  reads shared state after dropping the lock; writers hold it. Also discards
  its `context.Context`.
- **`context.WithTimeout` cancel leaked on success path.**
  `internal/providers/local_python.go:107-115` only calls `cancel()` on
  error. The timer and the context tree outlive the run until the 45-minute
  timeout fires. Move ownership of `cancel()` into the background goroutine.
- **In-memory jobs manager runs handlers under `context.Background()`.**
  `internal/jobs/manager.go:479`. SIGTERM/SIGINT does not propagate to in-flight
  jobs in the non-persisted fallback path. Also spawns one `go` per `Submit`
  without a worker pool.

### Major (frontend)

- **Zod coverage still partial.** 44 call sites skip `fetchApiParsed` vs 26 that
  use it. High-blast-radius routes: `/control-plane/overview`, `/experiments`,
  `/reports`, `/proposals/{id}` sub-fetches, `/manifests`, `/strategic-council/*`,
  `/allocations/*`, `/discovery/*`, `/scout/findings`, `/memory/search`,
  `/taste/*`. Backend contract drift lands as silent reads of unchecked
  `unknown`.
- **Engineer Sessions pages advertise live but don't subscribe.**
  `src/routes/engineer-sessions/index.tsx:46` renders `<LiveBadge compact />`
  and the detail page has no `useLiveSubscription`. Data comes from a flat
  5s poll in `src/lib/use-engineer-session.ts:20-38` even when idle/hidden.
- **No confirm + silent error on token revoke.**
  `src/routes/admin-tokens/index.tsx:206` calls `revokeMutation.mutate` with no
  confirmation dialog; `revokeMutation.isError` is never surfaced.
- **Jobs summary over-fetches.** `fetchJobSummary` pages up to 4000 rows
  (`src/routes/jobs/index.tsx:77-122`) just to compute 5 counters, while the
  same route separately drives the paginated table. Push these counts
  server-side.
- **Live-updates ref-in-cleanup.** `web/src/lib/live-updates.tsx:319,433` — the
  only two warnings that are a credible latent bug rather than hook-deps
  nagging.

### Major (CI / coverage)

- **`e2e.yml` disables engineer sessions.** `.github/workflows/e2e.yml:48`
  sets `ENGINEER_SESSIONS_ENABLED: "false"`, so Engineer v2 — the newest and
  most active surface — isn't exercised by the Playwright golden path. Needs
  a dedicated engineer2 e2e lane.

### Major (docs drift)

- CLAUDE.md:68 still claims **"migrations 000001–000029"**; repo has **38**.
  Missing: operator_tokens (000030), engineer_sessions (000031),
  engineer_iterations (000032), critic_reviews (000033),
  experiments_workspace (000034), experiment_runs_git_iteration (000035),
  proposals_success_criteria (000036), engineer_tool_calls (000037),
  git_artifact_kinds (000038).
- CLAUDE.md:79 **misstates the admin-token behavior** (says "stays open for
  backward compat" when token unset). The real middleware fails closed when
  installed — but see the High finding above about not being installed in
  the first place. README.md is also wrong in the opposite direction.
  Both files should match the chosen fail-closed behavior after the fix.
- CLAUDE.md's **"Key Directories"** omits: `engineer2/`, `critic/`, `taste/`,
  `discoverymesh/`, `discoverysources/`, `fulltext/`, `mcpserver/`, `opencode/`,
  `workspace/`, `storage/`, `integration/`, `testdb/`, `automation/`,
  `ingest/`, `manifests/`, `postgres/`.
- Seed-table count in CLAUDE.md:70 ("13 operator-visible tables") disagrees
  with reality (23 — `scripts/seed.sql:14-38`, matches README.md:10).
- README.md still carries absolute `/Users/hrishihari/Projects/AutoLab/...`
  paths and a broken top-level `scout-mesh-vision.md` link (file now lives
  in `docs/archive/`).
- Operator runbooks missing for **Critic**, **Taste**, **DiscoveryMesh**,
  **MCPServer**. Only Engineer v2 has one.

### Minor

- 22 remaining `react-hooks/exhaustive-deps` warnings in web routes (cluster
  of logical-OR fallback object anti-patterns). Cheap `useMemo` fix.
- Test gaps: `internal/critic/prompt.go`, `internal/taste/{scheduler,trace}.go`,
  `internal/engineer2/{budget,post_run_supervisor,review_builder}.go`,
  `internal/ingest/service.go` — no dedicated `_test.go`.
- CI action-version drift: `test.yml` on v4/v5, `e2e.yml` on v5/v6.
- Integration tests under `internal/integration/` are env-gated on
  `AUTOLAB_RUN_DB_INTEGRATION=1` and no CI job sets it — effectively orphan.
- No `t.Skip` / `.skip(` masking failing tests. Clean.
- `make test` descends into `web/node_modules/.../flatted` — exclude.
- `internal/engineer2/session.go` is **1063 lines**; natural split points
  (Start/Kill, iteration lifecycle, pending-prompt dispatch, audit) are
  overdue.
- CLAUDE.md and AGENTS.md are now out of sync in opposite directions — AGENTS.md
  is further along on package list and env vars, CLAUDE.md further on the
  admin-token narrative. Decide which is canonical and mirror.
- AGENTS.md has a Codex / `.Codex/launch.json` typo that should read Claude /
  `.claude/launch.json`.
- `engineer-critic-harness-plan.md` (8349 lines) is shipped; belongs in
  `docs/archive/`.

---

## 3. Suggested feature of the day

### Scoped-env execution harness ("secrets gating")

The two most severe findings today — subprocess env leak in `local_python`
and `opencode` — share a root cause: the control plane runs **untrusted,
LLM-authored code with `cmd.Env = append(os.Environ(), …)`**. Every API key
the backend holds is one `os.environ["OPENAI_API_KEY"]` away from
exfiltration. Any proposal, any opencode agent step, any critic prompt that
pivots into exec is a credential leak.

The fix is a well-defined piece of work rather than a research project.
Proposed shape:

**New package `internal/execenv/`** with a single type:

```go
type Scope struct { allow map[string]struct{} }

func DefaultProposalScope() Scope          // PATH, HOME, LANG, PYTHONUNBUFFERED, HTTPS_PROXY, LD_LIBRARY_PATH, …
func DefaultOpencodeScope() Scope          // adds OPENCODE_SERVER_USERNAME/PASSWORD only
func (Scope) WithKeys(keys ...string) Scope
func (Scope) Project(base []string, overlay map[string]string) []string
```

`Project` reads `os.Environ()`, keeps only allow-listed keys, then layers
the caller-supplied overlay. Explicitly **drops**
`OPERATOR_ADMIN_TOKEN`, every `*_API_KEY`, `MODAL_TOKEN_*`, `DATABASE_URL`.

**Call sites to update** (two lines each):

- `internal/providers/local_python.go:121` → `cmd.Env = execenv.DefaultProposalScope().Project(nil, spec.EnvMap())`.
- `internal/opencode/supervisor.go:88-91` → `execenv.DefaultOpencodeScope().Project(nil, map[string]string{...OPENCODE creds...})`.
- `internal/engineer/policy.go` → extend `validateRunSpec` with a `Command[0]` allow-list.

**Tests** — one `execenv_test.go` with: default scope rejects every secret
key in `config.go`; overlay keys always win; nil overlay produces a
deterministic ordered slice; invariance test fed from `config.go`'s known
secret names.

**Docs** — a one-paragraph "secrets gating" subsection under
`CLAUDE.md`'s "Admin routes and token gate", explaining that experiments and
opencode cannot read the control plane's secrets.

**Why now, not later:**
- The Engineer v2 pipeline is actively landing (migrations 000031–000038 all
  in the last ~6 months). The surface is widening in production without a
  containment layer.
- `local_python` is the recommended compute provider for development
  (`.env.example` default `mock`, but CLAUDE.md lists local_python as a
  first-class provider).
- Cost is small — one package, two call sites, maybe one afternoon — and
  closes two of the top three audit findings.
- No existing feature or infrastructure depends on the leak, so this is a
  pure containment add, not a refactor.

**Stretch (optional):** add a `--network=none` wrapper (via `unshare` on
Linux) around `local_python` child processes, controlled by
`LOCAL_PYTHON_NETWORK` env var — gives the same containment property for
outbound HTTP as the env scope gives for secrets.

---

*Generated by the scheduled daily-audit routine. Subagents: backend Go,
frontend React, security, tests & CI, docs & architecture.*
