# AutoLab Daily Audit — 2026-10-28

**Branch:** `claude/happy-franklin-cwceci` **·** **HEAD:** `a1afd1e` **·** **Reviewer:** automated routine

Four parallel subagents audited Go backend, React frontend, tests/CI/DB,
and security. The repo is in good static-analysis shape — `go vet`,
`gofmt`, `tsc`, ESLint, vitest, and the full Go test suite all pass — but
two security findings and a short list of correctness and UX issues
deserve near-term attention. Overall health is **green with two
action-required items.**

---

## 1. Executive Summary

| Dimension | Status | Key signal |
|---|---|---|
| Backend static checks | ✅ Clean | `go vet`, `gofmt -l`, `go build` all pass; **zero** TODO/FIXME/HACK/XXX comments. |
| Go tests | ✅ Pass | 42 packages, ~16 s wall; no failing or flaky tests. Coverage uneven. |
| Frontend tests | ✅ Pass | 27 vitest files / 91 cases; `tsc --noEmit` clean; 0 lint errors, 22 warnings. |
| CI | ✅ Healthy | `test.yml` + `e2e.yml` concurrency-guarded, no hardcoded production secrets. |
| Migrations | ✅ Clean | 38 symmetric up/down pairs, strictly sequential, no destructive drops. |
| Security | ⚠️ **Two HIGH findings** | Admin fail-open when env token empty; SSRF in PDF hydrator. |
| Dependencies | ⚠️ 15 npm advisories (1 critical, 9 high incl. runtime `zod`) |
| Documentation | ⚠️ `CLAUDE.md` 9 migrations behind reality (says 000030, tree is at 000038). |

---

## 2. Action-Required Findings

### HIGH-1 · Admin auth fails open when `OPERATOR_ADMIN_TOKEN` is empty
`internal/httpserver/router.go:194-231`. The `requireAdminToken`
middleware is only installed when the env var is non-empty. The shipped
`.env.example:20` leaves it blank and `HTTP_ADDR` defaults to `:8080`
(all interfaces), so a stock deployment exposes every `/api/v1/admin/*`
write — including token issuance — to anonymous callers. The DB-backed
per-operator path is also unreachable because the middleware that calls
`ValidateOperatorToken` is skipped entirely.

**Fix:** Fail-closed when neither env nor DB tokens are configured.
Keep an explicit opt-in flag for the test fallback and log a startup
`WARN` when the fallback is active.

### HIGH-2 · SSRF in full-text PDF hydrator
`internal/fulltext/service.go:180-206`. `downloadPDF(pdfURL)` reads the
URL from `research_items.metadata.pdf_url`, which is populated
unverified from OpenAlex, Semantic Scholar, PapersWithCode, HuggingFace,
and social-news feeds. The default `net/http.Client` follows redirects
with no scheme or host allow-list, so a crafted feed entry can target
`http://169.254.169.254/latest/meta-data/` or any intranet host, and
the response is persisted as an artifact.

**Fix:** scheme allow-list (`https` only), host or RFC1918/link-local
block, and a `CheckRedirect` that re-validates each hop.

### MEDIUM · Diagnostic endpoints leak operational metrics
`/api/v1/admin/live-stats` and `/api/v1/admin/metrics` are routed
outside the admin-token group (`internal/httpserver/router.go:180-181`)
and return per-provider latency percentiles, LLM token sums, and
experiment cost windows. Gate them behind the same middleware.

### MEDIUM · Unauthenticated `/api/v1/client-errors`
No auth, no rate limit; `redactSecrets` misses OpenAI `sk-...`, Modal
secrets, and Google query-string API keys. Add bucketed rate limiting
and extend the redact patterns.

### Dependency vulnerabilities
15 npm advisories — the one that matters most at runtime is **zod**
(memory-exhaustion on oversized collections) because it is used at
every `fetchApiParsed` boundary. Dev-only: `seroval` (critical),
`undici`, `vite`, `launch-editor`. **Action:** `npm audit fix`, verify
Vite / Vitest still build. Go deps: 52 modules behind; none known
critical, but `govulncheck` is not wired into CI.

---

## 3. Backend Observations

### Top correctness concerns
1. **Stringly-typed "no active run found" error matching** —
   `internal/engineer/service.go:504` and `:1551` emit the string;
   `internal/api/handlers_experiments.go:263` and `:308` match it with
   `strings.Contains`. Any refactor silently downgrades 409 → 500.
   Introduce `engineer.ErrNoActiveRun` and use `errors.Is`, mirroring
   the already-correct `providers.ErrProviderRunNotFound` pattern.
2. **Shutdown race in the engineer2 dispatcher** —
   `internal/engineer2/dispatcher.go:326-343`. `reserveExperiment`
   installs a placeholder with a no-op cancel and an unclosed `done`.
   If `Dispatcher.Stop` fires in the window between reserve and
   `runSupervisedSession`, Stop blocks on the unclosed `done` until
   its own context expires.
3. **`DiscoveryLoop.manifestRebuild` is a required-but-dead field** —
   `internal/automation/discovery.go:107` fails startup if it is nil,
   but `runCycle` never calls `Rebuild`. The test explicitly asserts
   `calls == 0`. Either remove the field or demote the gate to a
   startup sanity-check.
4. **In-memory jobs leak goroutines on shutdown** —
   `internal/jobs/manager.go:96-113`. Memory-mode handlers call
   `run(context.Background())` and keep running after
   `Manager.Run(ctx)` returns, then write back to `m.jobs` and the
   live broker post-shutdown.
5. **`fmt.Sprintf` with no verbs** —
   `internal/engineer2/post_run_supervisor.go:266`. Cosmetic.

### Architectural notes
- `internal/research` is a god package (24 files, ~20k LOC) mixing
  storage, aggregation, control-plane projection, and metrics. Carve
  `research/metrics`, `research/operator_control`, `research/discoverymesh`
  into siblings.
- Engineer v1 / v2 duality — `discovery.go:239-255` branches on
  mutually-exclusive dispatch fields; move to a registry/policy model.
- Live-broker Origin allow-list is hard-coded to loopback
  (`internal/api/live.go:134-146`). Any proxied prod deployment is
  broken until this moves to `config`.

---

## 4. Frontend Observations

### Top UX / correctness concerns
1. **`AdminTokensPage` is routed but orphaned from the nav**
   (`router.tsx:224`; `nav-bar.tsx:21-52` has no link). A critical
   control-plane screen is reachable only by typing the URL.
2. **Token revoke fires on single click with no confirm**
   (`routes/admin-tokens/index.tsx:206`). Can lock the issuing
   operator out mid-session. Also missing `revokeMutation.isError`
   surfacing.
3. **List pages fetch 2000–4000 rows per live invalidation.**
   `fetchJobCatalog` iterates 20 × limit:200
   (`routes/jobs/index.tsx:107-120`) and `fetchArtifactCatalog` 10 ×
   limit:200 (`routes/artifacts/index.tsx:28-45`). Need a `/summary`
   endpoint or `staleTime` throttling.
4. **`LiveDuration` creates one `setInterval` per running job row.**
   50 running jobs = 50 one-second timers.
5. **Row-as-button a11y inconsistent.** `entities/index.tsx:216-220`
   and `experiments/index.tsx:134-142` set `tabIndex={0}` and
   `onClick` but omit `role="button"` and only honour `Enter`, not
   `Space`.

### Data-fetch posture
- 16 route files still use bare `fetchApi` with hand-rolled generic
  types; 9 use `fetchApiParsed`. The zod-boundary migration is
  genuinely in-flight.
- Engineer-sessions screens poll via `refetchInterval: 5000` despite
  having live events available.

### Build
Clean, but a single 661 KB JS chunk (174 KB gzip) triggers Vite's
chunk-size warning. Easiest wins: route-level `lazy()` on heavy
screens (`council`, `discovery`, `jobs`, `llm`, `taste/deep-dive`) and
collapsing three Fontsource families to variable subsets.

### Dead code
`web/src/components/ui/page-header.tsx` — exported but never imported.
Pure dead code.

---

## 5. Tests, CI, and Database

### Backend coverage (worst)

| Package | Coverage | Src LOC |
|---|---|---|
| `internal/research` | **0.4%** | 16,905 |
| `internal/engineer2` | **4.0%** | 3,023 |
| `internal/jobs` | **7.8%** | 585 |
| `internal/critic` | **10.6%** | 193 |
| `internal/manifests` | 14.1% | 802 |
| `internal/api` | 14.9% | 4,827 |

Zero-test packages: `internal/postgres`, `internal/ingest`.

### CI
Two workflows, `test.yml` and `e2e.yml`, both tidy. Action-version
drift between them (v4 vs v5/v6). `make smoke-live-planning` and
`make test-db-integration` are not covered by any workflow. No
`govulncheck`, no CODEOWNERS, no PR template, no `dependabot.yml`.

### Migrations
000001–000038, all symmetric, no destructive drops. The dedupe
`DELETE` in `000003_source_document_identity.up.sql` is the only
up-migration that touches data and should be flagged as "one-way for
affected rows" in migration docs.

### Documentation drift
**`CLAUDE.md` is 9 migrations stale.** It calls the ceiling 000029+
with 000030 for operator_tokens; the real tree is at 000038.
Update the Database section so new contributors have the right
expectation.

---

## 6. Positive Observations

- Backend has **zero** TODO/FIXME/HACK/XXX comments across the entire
  Go source tree.
- Per-operator token design is sound: `crypto/rand` entropy, sha256
  storage, raw returned only once at issuance, constant-time compare.
- Dynamic SQL (operator-control aggregations, manifest/audit queries)
  consistently uses pgx positional parameters — no concatenation.
- `normalizeGitHubRepoURL` rejects anything that isn't
  `https://github.com/<owner>/<repo>` before `git clone`.
- WebSocket upgrader and CORS both reject non-localhost `Origin` by
  default.
- `redactSecrets` runs on `/client-errors` payloads before `slog`.
- `LiveUpdatesProvider` has 500 ms coalescing, visibility and offline
  awareness, exponential-backoff reconnect with jitter.
- CI workflows are concurrency-guarded with no production secrets.

---

## 7. Prioritized Next Steps

1. **Fail-closed admin middleware** (HIGH-1).
2. **PDF SSRF allow-list + redirect guard** (HIGH-2).
3. `npm audit fix`, especially the `zod` runtime upgrade.
4. Gate `/admin/live-stats` and `/admin/metrics` behind the admin
   middleware; rate-limit `/client-errors`; broaden `redactSecrets`.
5. Introduce `engineer.ErrNoActiveRun`; migrate the two API handlers
   off `strings.Contains`.
6. Collapse engineer2 reserve+supervise into one critical section (or
   install a real cancel on reserve).
7. Backfill tests for `internal/research` and `internal/api` handlers.
8. Add `AdminTokens` to `NAV_GROUPS` and add a confirm step on revoke.
9. Add route-level `lazy()` imports to split the 661 KB bundle.
10. Update CLAUDE.md's Database section to cover migrations 000030–
    000038.
11. Align action-versions between `test.yml` and `e2e.yml`.
12. Wire `govulncheck ./...` and `make test-db-integration` into CI.

---

## 8. Potential Major Feature — Experiment Reproducibility & Provenance Bundles

### The gap
AutoLab is a research lab that runs LLM-authored experiments on Modal
and local_python compute, logs them via `llmtrace`, stores artifacts
and reports, and tracks `cost_cents` and token usage. What it does
*not* yet produce is a self-contained, portable, verifiable record of
each experiment that an outside reviewer could re-run or that the
operator could ship to a collaborator or publication appendix. Today
reproducibility is implicit: it lives in a scatter of rows across
`experiments`, `experiment_runs`, `llm_runs`, `prompt_versions`,
`artifacts`, and `workspaces/{experiment-id}/{run-id}/`.

### The feature
A **Provenance Bundle** stage, added to the Chronicler pipeline, that
emits a signed, versioned, portable tarball for every reviewed
experiment run. The bundle contains:

- Frozen proposal, review verdicts, council decisions.
- Exact prompt versions and provider models used, with full
  `llm_runs` traces (prompt → response → tokens → cost).
- Resolved commit SHA(s) of the workspace repo(s), lockfiles, and
  container image digest (Modal) or Python env hash (local_python).
- RNG seed, dataset manifest hashes, memory-chunk hashes consulted.
- Result artifacts (metrics JSON, logs, plots), with sha256 for each.
- A generated `verifier.sh` that re-launches the experiment on Modal
  from the frozen inputs and compares results against the recorded
  artifact hashes.
- A manifest signed with an operator-held key; verification public
  key published via `/api/v1/admin/provenance/pubkey`.

### Why this is the right major feature now
- **Fits the mission.** An "automated ML research lab" without a
  one-click reproducibility artifact is a stage short.
- **Uses primitives already in the repo.** `llmtrace`,
  `prompt_versions`, `artifacts`, `workspaces/`, `cost_cents`, and
  the Chronicler stage already carry every input the bundle needs.
  No new store or long-running service required.
- **Addresses an audit gap sideways.** Signed, append-only bundles
  create an operator-visible audit trail per experiment that
  complements the `audit_events` table and short-circuits whole
  classes of "did this experiment really happen?" questions.
- **Operator-visible deliverable.** Surfaces as a Reports/Experiment
  detail-page button ("Download provenance bundle") and a public
  verifier CLI (`lab verify ./bundle.tar.gz`) — a tangible shipping
  milestone, not a refactor.
- **Reasonable scope.** First slice is bundle emit + verifier script,
  no signing; second slice adds signing, pubkey endpoint, and the UI
  download button; third slice adds `lab verify`. Each slice is one
  reviewed PR.

### Non-goals
Not a workflow-replay orchestrator; the verifier re-runs through the
existing Modal path. Not a chain-of-custody beyond a single operator
tenant.

---

*End of 2026-10-28 audit.*
