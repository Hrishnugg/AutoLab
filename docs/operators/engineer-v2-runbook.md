# Engineer v2 Operator Runbook

Engineer v2 is the default authoring path for approved proposals. It creates a per-experiment workspace, runs an OpenCode session against that workspace, receives session-scoped MCP signals, asks the Critic to review ready snapshots, and launches Critic-approved workspaces through the existing compute provider path.

## Enablement

Required local services:

- Postgres with all migrations applied.
- The backend started with `make run`.
- The operator UI started with `make web-dev`.
- `opencode` installed on `PATH` and matching `OPENCODE_VERSION_PIN`.

Core environment:

- `ENGINEER_SESSIONS_ENABLED=true` enables the v2 dispatcher. This is the default.
- `ENGINEER_SESSIONS_ENABLED=false` is the rollback path to legacy v1 authoring.
- `AUTOLAB_RESEARCH_ROOT=$HOME/research/autolab` controls where workspaces are created.
- `AUTOLAB_MCP_ENABLED=true` mounts the Engineer MCP tools.
- `AUTOLAB_MCP_MOUNT_PATH=/api/v1/mcp/engineer` is the mount OpenCode receives in `opencode.json`.
- `OPENCODE_SERVER_PASSWORD` must be set for a real OpenCode server.
- `ENGINEER_PLAN_PROVIDER`, `ENGINEER_PLAN_MODEL`, `ENGINEER_BUILD_PROVIDER`, and `ENGINEER_BUILD_MODEL` select Engineer models.
- `CRITIC_PROVIDER` and `CRITIC_MODEL` select the Critic model.

Useful checks:

```bash
opencode --version
make db-up
make migrate
make run
make web-dev
```

## Smoke Test

Run the existing e2e smoke harness through Make:

```bash
make smoke-engineer2
```

The smoke target requires a reachable integration database, OpenCode on `PATH`, and OpenCode credentials configured. It defaults to `AUTOLAB_E2E_ENGINEER_MODEL=openai/gpt-5.4-mini`; override that env var for larger live tests.

## Reading Sessions

Primary operator surfaces:

- `/experiments/<experiment_id>` shows the compact Engineer authoring panel for a single experiment.
- `/engineer-sessions` shows the fleet-level session index.
- `/engineer-sessions/<session_id>` shows session detail, iteration timeline, Critic feedback, and recent tool calls.

Read APIs:

- `GET /api/v1/experiments/{id}/engineer-session`
- `GET /api/v1/engineer-sessions?status=&limit=`
- `GET /api/v1/engineer-sessions/{sessionId}`
- `GET /api/v1/engineer-sessions/{sessionId}/iterations`
- `GET /api/v1/engineer-iterations/{iterationId}/critic-reviews`
- `GET /api/v1/engineer-iterations/{iterationId}/tool-calls?limit=`

Workspace layout:

```text
$AUTOLAB_RESEARCH_ROOT/<thread_id>/<experiment_id>/
  AGENTS.md
  opencode.json
  scratchpad.md
  context/
  logs/
  outputs/
  .venv/
```

Inspect directly with:

```bash
cd "$AUTOLAB_RESEARCH_ROOT/<thread_id>/<experiment_id>"
git status
git log --oneline --decorate --graph --all
ls -la outputs
```

## MCP Auth Contract

The dispatcher writes a session-scoped bearer token into the workspace OpenCode config:

```text
Authorization: Bearer session:<engineer_session_id>:<opaque>
```

`tools/list` is callable without a valid session token. Session-bound tools require the token and are scoped to the current Engineer session's thread. The opaque secret is not persisted in the current implementation.

## Status And Failure Classes

Common session statuses:

- `running` - OpenCode is authoring or waiting for signals.
- `blocked` - Critic or Engineer requested a human gate.
- `budget_exceeded` - an Engineer authoring budget or disk quota fired.
- `timeout` - wall-clock limit fired.
- `killed` - operator/runtime cancellation path.
- `completed` - Critic-approved handoff or terminal conclusive path.

Important failure classes:

- `engineer_iteration_cap` - max iterations hit. Review the iteration timeline and Critic feedback.
- `engineer_budget_exceeded` - total turns or authoring cost cap hit. Raise budget only after checking whether the session was making progress.
- `engineer_timeout` - wall-clock timeout. Inspect logs and git history before rerunning.
- `engineer_disk_exhausted` - hard workspace disk quota hit. Remove large generated intermediates or raise quota.
- `critic_block` - Critic blocked the experiment. Human review required.
- `architect_escalation` - Critic says the proposal needs Architect/human revision.
- `provider_run_expired` - the full-run provider lost a sandbox during sync. Usually retryable.

## Stuck Session Triage

If a session is `running` with no new tool calls or iterations for 30 minutes:

1. Check backend logs for OpenCode stream errors, MCP auth errors, or supervisor termination.
2. Open `/engineer-sessions/<session_id>` and inspect the latest iteration, Critic panel, and tool calls.
3. Inspect the workspace git status and `scratchpad.md`.
4. If the Engineer is wedged, cancel the experiment or disable v2 temporarily with `ENGINEER_SESSIONS_ENABLED=false`.
5. Preserve the workspace unless it is known-corrupt; it is the durable debug record.

If the session is `blocked`:

1. Read the latest Critic review and flagged issues.
2. If the proposal is wrong, revise or regenerate the proposal.
3. If the implementation is wrong but the proposal is sound, re-dispatch after recording the operator decision.

## Human Feedback

Mid-session human feedback injection is not supported yet. The current operator path is:

1. Cancel or let the session terminate.
2. Revise the proposal or mark a follow-up.
3. Re-dispatch into a fresh Engineer session.

## Workspace Retention

Retention policy for v1:

- Keep the workspace root, git history, `AGENTS.md`, `scratchpad.md`, `context/`, `logs/`, and `outputs/`.
- Prune only regenerable `.venv` directories older than 30 days.
- Do not delete completed workspace roots from Make targets.
- Archive full workspaces to object storage later; that is not implemented in Slice 6B.

Disk helpers:

```bash
make engineer2-workspaces-size
make engineer2-workspaces-clean
```

`engineer2-workspaces-clean` deletes only old `.venv` directories.

## Health Checks

`GET /api/v1/admin/metrics` includes:

- `critic_revise_rate_24h`
- `critic_review_count_24h`

If `critic_review_count_24h >= 10` and the revise rate drops below `CRITIC_REVISE_RATE_ALERT`, the backend logs a warning. A very low revise rate can mean the Critic is rubber-stamping. Review the Critic prompt, model, and recent reviews before trusting autonomous handoffs.

`GET /api/v1/admin/live-stats` shows WebSocket subscriber and drop counters. Engineer panels should update through live invalidations and normal polling fallback.
