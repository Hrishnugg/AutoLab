# Engineer + Critic Harness Design

> Design for the v2 Engineer agent (real code-authoring loop) and the new Critic agent (split out from Chronicler). Makes the Engineer an actual engineer instead of a dispatcher, enabling the lab to execute novel research rather than only running pre-existing templates.

---

## 1. Document Goal

This document specifies:

- what the Engineer becomes in v2, and why the v1 implementation is insufficient
- the new Critic role, split out from Chronicler
- the OpenCode-based harness architecture for the Engineer
- the workspace model (real folders, per-experiment git/venv, no docker in v1)
- the execution flow across engineer ↔ critic ↔ execution provider
- integration with the existing control plane (workflow_runs, llm_runs, audit, etc.)
- data model additions required
- known risks and explicit non-goals for v1

It is a handoff document for implementing the Engineer + Critic subsystems. It does not re-specify Scout, Architect, or Council behavior, which remain as described in the existing spec and implementation plan.

---

## 2. Context and Motivation

### 2.1 Current state

Today, the Engineer is a dispatcher, not an engineer.

The pipeline is: pick a dispatch candidate → validate run spec → copy a static template directory into a workspace → launch the pre-existing `main.py` on a provider → sync outputs → persist artifacts.

There is no LLM in the Engineer's inner loop. The "code" that runs is whatever was written into the template ahead of time. The Engineer cannot modify code, diagnose failures, iterate on an approach, or implement a novel technique described only in a paper. It can only re-run things whose code already exists as a template.

All four other agent roles (Scout, Architect, Reviewer/Council, Chronicler) are LLM-backed. The Engineer is the one role where agency is structurally load-bearing, and it is also the only role without agency today.

### 2.2 Why this blocks the whole thesis

The spec's premise is a lab that autonomously discovers, evaluates, implements, and builds on cutting-edge research. Without a code-authoring Engineer, "implements" reduces to "runs an existing reproduction template." That caps the lab's capability at paper reproductions that happen to fit an existing scaffold, and makes the self-improvement loop meaningless — there is nothing for the Engineer to actually modify.

The `patches/` directory and `patch_bundle` artifact already present in the workspace manifest anticipate this future. They are sitting empty because the Engineer never authors anything.

### 2.3 Why a Critic is necessary

Any agent that writes code in a loop needs review. Without review, the Engineer will declare success whenever its outputs look plausible, regardless of whether the science is sound. The Chronicler is a natural place to put this conceptually, but it is the wrong role operationally:

- Chronicler is a historian: narrative, synthesis, memory, manifest contribution. It operates on completed work, writes for humans, and runs periodically.
- Critic is a paired engineer: adversarial, tactical, actionable. It operates on in-progress work, writes for the Engineer, and runs within every experiment's outer loop.

These are different jobs with different prompts, different models, and different cadence. Folding them into one role compromises both.

---

## 3. What Changes, What Doesn't

### 3.1 Changes

- Engineer becomes a real agent with a code-authoring inner loop, powered by OpenCode.
- Critic is introduced as a new agent, separate from Chronicler, running in Go as structured-output LLM calls.
- Workspaces move from `.data/workspaces/<exp>/<run>/` on the control plane's local disk to a user-configured research root, with per-experiment git and venv.
- `patch_bundle` artifacts are replaced by git SHAs and `git format-patch` output.
- Provider selection is still a control-plane decision, but the Engineer runs locally and targets the provider via SDK calls (e.g. `modal run app.py`) rather than being shipped into a remote sandbox.
- Templates become scaffolds: reference material the Engineer may choose to use, not a required starting point.

### 3.2 Does not change (in v1)

- Scout, Architect, Council, and Chronicler continue to use the existing single-shot / structured-output pattern. No agentic refactor for those roles in this scope.
- Sequential control-plane orchestration remains. No flat coordination.
- Modal stays the default execution provider; local Python stays as fallback.
- The existing dual memory system (deep RAG + working memory manifest) is unchanged.
- Human approval gates for costly runs remain.
- No docker-based isolation in v1 (see §13).

---

## 4. Architecture Overview

```
Go control plane (host machine)
  │
  ├─ Dispatcher picks approved proposal
  ├─ Spawns Engineer session:
  │    └─ opencode process with:
  │         - workspace at <RESEARCH_ROOT>/<thread_id>/<experiment_id>/
  │         - AGENTS.md (proposal, criteria, provider, prior-experiment refs)
  │         - MCP server pointing back to control plane
  │         - scoped env (only secrets needed for chosen provider)
  │         - bash cwd pinned to workspace root
  │
  ├─ Engineer authors code locally in workspace
  │    └─ bash tool invokes `modal run app.py` OR `python main.py`
  │         execution happens in modal/local as dictated by code
  │         outputs land in workspace/outputs/ either way
  │
  ├─ Engineer signals ready_for_review (structured output)
  │    └─ control plane snapshots workspace (git commit + tag)
  │
  ├─ Critic LLM call (Go-native, fresh context):
  │    - reads git diff, code tree, AGENTS.md, run outputs
  │    - compares against architect-registered success criteria
  │    - returns { verdict, feedback, escalate? }
  │
  ├─ Verdict routes to:
  │    - launch_full:  proceed to full experiment run
  │    - revise:       inject feedback, resume opencode session
  │    - block:        human gate or architect revision request
  │    - conclusive:   hand off to Chronicler
  │
  └─ Chronicler writes report on completed experiment
```

Critic is not inside the Engineer's OpenCode session. Chronicler is not inside the Critic. Each role has isolated context.

---

## 5. The Engineer

### 5.1 Responsibilities

Given an approved proposal and supporting context, the Engineer:

- reads the proposal, paper (if any), reference repo (if any), and architect-registered success criteria
- writes the experiment code in an isolated workspace
- runs smoke tests locally or at reduced scale to validate the code works at all
- launches the full experiment on the configured execution provider
- reads outputs, diagnoses failures, iterates
- signals readiness for review at natural checkpoints
- escalates when blocked, including when a hypothesis is untestable as written

### 5.2 Harness: OpenCode

The Engineer is driven by [OpenCode](https://opencode.ai) (sst/opencode), not a bespoke harness.

Why OpenCode:

- Client/server architecture with SDK and non-interactive `run` mode, designed to be driven programmatically. The TUI is one client; we use the SDK.
- Provider-agnostic (Claude, OpenAI, Gemini, local) — matches the existing "configurable LLM backbone per role" pattern.
- MCP support: the control plane exposes an MCP server to give the Engineer access to memory, prior experiments, proposal context, and critic feedback on-demand.
- `AGENTS.md` convention for per-workspace instructions.
- `plan` mode + `build` mode separation: initial plan can be cheap-rejected by the Critic before any code is written.
- Actively maintained with a large community behind it; we are not reinventing the coding-agent wheel.

Critical implementation rules:

- **Pin the OpenCode version.** Vendor it or pin an exact release. Treat upgrades as infra changes with their own regression suite.
- **Drive via SDK, not TUI.** Subscribe to the event stream; do not parse terminal output.
- **Never run OpenCode as a fire-and-forget process.** The control plane supervises the session lifecycle; it can pause, resume, or kill at any time.

### 5.3 Tools Exposed via MCP

The control plane runs an MCP server that exposes tools to the Engineer:

- `search_memory(query)` — hits the deep memory RAG store
- `get_prior_experiments(thread_id, limit)` — lists prior experiments in the same thread with status and summary
- `fetch_prior_experiment(experiment_id)` — returns code tree + key outputs from a prior experiment; used for porting utilities, evaluating prior approaches
- `fetch_proposal_context()` — returns the current proposal, architect-registered success criteria, and referenced paper/repo URLs
- `get_critic_feedback(iteration)` — returns the most recent critic verdict and feedback body
- `request_architect_revision(reason)` — escalates a hypothesis-level problem back up to the Architect. Terminates the Engineer session cleanly.
- `declare_ready_for_review(summary)` — signals end of an authoring iteration. Triggers workspace snapshot and Critic invocation.
- `declare_blocked(reason)` — terminal. Session ends, human gate.

Tools NOT exposed to the Engineer via MCP (these belong to control plane logic, not agent decisions):
- modifying proposals
- modifying other experiments
- writing to the memory store directly
- spending compute budget on anything other than the current experiment

OpenCode's built-in tools (file read/write/edit, bash, search) are allowed, constrained to the workspace root.

### 5.4 AGENTS.md Contract

Each workspace is seeded with a generated `AGENTS.md` containing:

- proposal title and full text
- hypothesis statement
- architect-registered success criteria (pre-registered, before the Engineer writes a line)
- execution provider (e.g. `modal`, `local_python`) and rationale
- references to available context files (e.g. `context/paper.pdf`, `context/reference_repo/`)
- prior experiment pointer if this is a successor (via `parent_experiment_id`)
- budget constraints (compute + authoring budget)
- hard rules (no network beyond allowlist, no filesystem access outside workspace, etc.)

The AGENTS.md is committed to the experiment's git repo at workspace initialization.

### 5.5 Inner Loop

One Engineer session owns one experiment. A session runs across multiple iterations:

```
iteration N:
  engineer reads: proposal, criteria, prior iteration summary, critic feedback (if N>1),
                  current code tree
  engineer acts: author/modify code, run smoke test or full experiment, inspect outputs
  engineer outputs: either declare_ready_for_review or declare_blocked
  
  on ready_for_review:
    control plane snapshots workspace (git commit + tag `iter-N-ready`)
    control plane invokes Critic (see §6)
    critic verdict routes to:
      launch_full   → control plane dispatches full experiment; critic re-runs post-execution
      revise        → inject feedback, begin iteration N+1
      block         → human gate
      conclusive    → hand off to Chronicler
```

Context compression between iterations: iteration N+1 starts with a compressed handoff, NOT the raw turn history of iteration N. The durable handoff should be Critic-authored or control-plane-composed from the Critic verdict plus current workspace state; the Engineer's `scratchpad.md` remains useful, but it is advisory memory rather than the sole source of truth for the next iteration. This prevents context explosion while reducing the chance that the Engineer quietly rewrites its own failure narrative across iterations.

### 5.6 Budgets and Kill Switches

Layered budgets, each with a hard kill:

- **tokens per turn:** per-call model token cap (standard)
- **turns per iteration:** ~30 for v1, configurable
- **iterations per experiment:** default 4 for v1, configurable per deployment; hitting the cap routes to human gate
- **dollars per experiment:** authoring-side USD cap, separate from compute budget
- **wall-clock per session:** e.g. 2 hours, prevents zombie sessions
- **disk per workspace:** 10 GB soft, 20 GB hard kill

Kill enforcement is the control plane's job. OpenCode's internal limits are advisory — the supervisor SIGKILLs at boundary. Persist the cause (`budget_exceeded`, `timeout`, `disk_quota`, etc.) in `workflow_runs.error` and surface it in the operator UI.

---

## 6. The Critic

### 6.1 Responsibilities

On each `ready_for_review` signal from the Engineer, the Critic:

- reads the full workspace state at the snapshot SHA (code tree, AGENTS.md, run outputs)
- reads the git diff since the previous iteration
- compares code and outputs against the architect-registered success criteria
- identifies correctness bugs, methodological flaws, missing evaluations, reward-hacking patterns
- returns a structured verdict

The Critic is not a reviewer in the Council sense. It is a paired engineer that reviews code-in-progress, not a peer-reviewer that evaluates completed findings.

### 6.2 Model Placement

**The Critic runs in Go as a separate structured-output LLM call, with fresh context on each invocation.** It is not an OpenCode subagent. It does not share the Engineer's session.

Why separate context: if the Critic lives inside the Engineer's session, review becomes dialogue. The Engineer can implicitly argue with it, explain things away, influence its judgment. A fresh-context Critic reading the diff from outside is meaningfully more robust. Same reason human code review works better when the reviewer wasn't pairing on the change.

Why Go-native: consistency with the existing Scout/Architect/Reviewer/Chronicler pattern. Persists to `llm_runs` the same way, participates in the existing observability story, no new infra path.

### 6.3 Verdicts

The Critic's structured output is one of:

- `launch_full`: code looks correct, smoke ran fine, proceed to the full experiment on the configured provider. Critic will re-engage after the full run to read real results.
- `revise`: specific, actionable feedback. Engineer resumes with this feedback in the next iteration's context. Feedback must cite file:line references where possible.
- `block`: code or approach has a fundamental problem the Engineer cannot resolve in-session. Escalates to human gate.
- `escalate_to_architect`: the *hypothesis* is the problem, not the code. The proposal itself needs revision. Routes to the Architect revision loop (when that exists) or human gate (v1).
- `conclusive`: after a full run, results are clear and the experiment is done. Hands off to Chronicler.

### 6.4 Pre-registered Success Criteria

The Architect must declare success criteria *before* the Engineer starts. These go into AGENTS.md and are what the Critic measures against.

Without pre-registration, the Engineer can quietly redefine success as "whatever my code happened to produce," and the Critic has no fixed target. Pre-registration is the primary defense against reward hacking.

Success criteria should be concrete: specific metrics, specific thresholds, specific comparisons, specific outputs expected. "Improve accuracy" is not a success criterion. "Achieve ≥72% top-1 on CIFAR-10 validation with the proposed architecture, beating the baseline from the referenced paper" is.

This introduces a lightweight new responsibility on the Architect: structured success criteria as part of the proposal. The Architect's current structured output schema expands to include a `success_criteria` field.

For persistence, v1 stores success criteria in a stable JSON shape:

```json
{
  "human_readable": ["..."],
  "criteria": [
    {
      "name": "...",
      "threshold": 0,
      "direction": "at_least",
      "unit": "...",
      "baseline": 0,
      "negative_result_is_valid": false,
      "notes": "..."
    }
  ]
}
```

If a provider only yields human-readable criteria, `criteria` is an empty array and `human_readable` remains the source of truth.

---

## 7. Chronicler Changes

Chronicler's role narrows with the introduction of the Critic, but does not shrink to nothing:

- Chronicler continues to produce per-experiment reports after a `conclusive` verdict.
- Chronicler continues to generate discovery-board entries from experiment outcomes.
- Chronicler continues to trigger manifest rebuilds.
- Chronicler does **not** review in-progress experiments or issue revision feedback. That is the Critic's job.
- Chronicler is the right home for per-thread summaries, weekly digests, and council-deliberation summaries — all currently listed as missing in the feature-parity audit. Those remain future work but are natural Chronicler extensions.

---

## 8. Workspace Model

### 8.1 Layout on Disk

Workspaces live under a user-configured research root, not in the control plane's internal data directory:

```
<AUTOLAB_RESEARCH_ROOT>/
  <thread_id>/
    <experiment_id>/
      .git/              ← per-experiment git repo
      .venv/             ← per-experiment venv, uv-managed
      AGENTS.md          ← generated at session start
      main.py            ← engineer-authored
      modal_app.py       ← engineer-authored (if provider is modal)
      requirements.txt   ← engineer-authored
      outputs/           ← metrics, artifacts, model checkpoints
      logs/              ← stdout/stderr/training logs
      context/           ← fetched papers, reference repos (read-only for engineer)
      scratchpad.md      ← iteration summaries, written by engineer
```

- `<thread_id>` and `<experiment_id>` are stable UUIDs or short IDs, NOT slugs. Slugs are a display concern; they can be renamed in Postgres without moving anything on disk.
- Operators can open the workspace in an IDE, inspect git history, and run commands manually to debug. Transparency is a feature.
- One experiment = one workspace = one git repo. Multiple runs of the same experiment snapshot the same workspace at different SHAs.

### 8.2 Per-Experiment Git

Each experiment gets its own `git init` at workspace creation. Reasons:

- A single global repo across 1,000+ experiments becomes slow and noisy.
- `git log` per experiment is a clean linear history of "iteration 1 ready → iteration 2 ready → full run tag → iteration 3 ready".
- Every launch is tagged with its SHA; reproducing any past run is `git checkout <sha>; python main.py`.
- Replaces the `patch_bundle` artifact: `git format-patch` produces the same diff on demand.

Runs are linked to git SHAs in the data model (see §11). The `source_template_hash` field on the workspace manifest is deprecated in favor of git SHA.

### 8.3 Per-Experiment Venv

Each experiment gets its own `.venv/`, managed by `uv`:

- No shared Python environment, no dependency hell between experiments.
- `uv` with a shared pip cache keeps install time and disk usage manageable.
- The venv is created at session start from `requirements.txt` (seeded from the scaffold or template if one was used).
- Reproducibility: `uv pip freeze > requirements.lock` at launch SHA, committed.
- The workspace's git history, AGENTS.md, outputs, and logs are the durable record. The `.venv/` is intentionally regenerable and may be garbage-collected earlier than the rest of the workspace under a retention policy.

### 8.4 Thread Continuity via `parent_experiment_id`

Experiments within the same thread often want to share eval harnesses, data loaders, plotting utilities, etc. Naively isolating workspaces per experiment drops this continuity.

We do NOT solve this by sharing a directory (coordination nightmare, race conditions, mutation-at-a-distance). Instead:

- Every experiment has an optional `parent_experiment_id` pointer.
- The Engineer is given a `fetch_prior_experiment(id)` MCP tool.
- When spawning a successor, the Architect sets the parent pointer. AGENTS.md calls out: "this is a successor to experiment X; you may reference or port code from it."
- The Engineer can read the prior workspace as reference and copy forward whatever it wants. Explicit, traceable, no hidden coupling.

### 8.5 User-Configurable Research Root

`AUTOLAB_RESEARCH_ROOT` is a config value. Default: `~/research/autolab/`. The user can point it wherever they want — a specific repo, an external SSD, a shared team directory.

This is intentional. The research directory belongs to the user, not to AutoLab's internal data layout. Backups, IDE access, manual debugging, sharing with collaborators — all work the same way they work for any folder on your computer.

---

## 9. Execution Flow (End-to-End)

```
1. Proposal approved with success criteria (Architect-registered)
2. Dispatch candidate picked by control plane
3. Experiment row created in Postgres; workspace dir created on disk
4. Git init; venv init; AGENTS.md written; context files hydrated
5. Engineer session starts (opencode via SDK)
6. Iteration 1:
   a. Engineer reads AGENTS.md, context, and (if successor) parent experiment
   b. Engineer authors code
   c. Engineer runs smoke test via bash: `python main.py --smoke` or `modal run app.py --smoke`
   d. Engineer inspects outputs
   e. Engineer writes scratchpad, declares ready_for_review
7. Control plane tags `iter-1-ready` SHA
8. Critic invoked with git diff + outputs
   - if revise: inject feedback, go to iteration 2 (step 6 with new context)
   - if launch_full: proceed to step 9
   - if block/escalate: exit session
9. Full run dispatched on the configured provider (code already written by Engineer)
10. Run completes; outputs synced back to workspace
11. Critic re-invoked on full-run outputs
    - if revise: go to iteration N+1 with post-run feedback
    - if conclusive: proceed to step 12
    - if block/escalate: exit session
12. Chronicler writes report; discovery entry created; manifest rebuild triggered
13. Experiment closed; session torn down; workspace retained for future reference
```

Iteration cap: 4. Any experiment hitting 4 iterations without `conclusive` or `launch_full` goes to human gate.

---

## 10. Provider Selection and Degradation

### 10.1 Policy Lives in the Control Plane

The control plane picks the execution provider before the Engineer session starts, based on:

- user preference (e.g. "local-only")
- provider health
- proposal compute estimate
- cost constraints

The chosen provider is baked into AGENTS.md. The Engineer writes code for that target — `modal_app.py` with `@app.function()` decorators and invoked via `modal run`, or plain `main.py` invoked via `python main.py` for local.

### 10.2 Engineer Handles Transient Failures

When the Engineer runs `modal run app.py` and Modal returns a flaky error, the Engineer sees the real error in bash output and decides whether to retry, refactor, or escalate. This is the normal developer experience and does not require control-plane intervention.

### 10.3 Hard Failures Escalate

If Modal is fundamentally broken for the experiment (auth failure, quota exceeded, sandbox unavailable for chosen GPU class, etc.), the Engineer calls `declare_blocked` with a reason. The control plane evaluates:

- is it a provider-wide outage? → re-dispatch the session with the next provider on the fallback list, same workspace
- is it experiment-specific? → human gate
- is it a user-preference conflict? → surface clearly in the operator UI

This keeps degradation policy in one place (control plane) while letting the Engineer handle inevitable cloud-API flakiness.

### 10.4 Local-Only Preference

When the user sets a local-only preference:

- AGENTS.md says "write code for local execution; do not use Modal SDK."
- Engineer writes plain Python, invokes via bash.
- All execution is on the control plane host (inside whatever isolation we have — see §13).
- Compute budgets still apply but are harder to enforce precisely; use wall-clock and disk quota as proxies.

---

## 11. Data Model Changes

### 11.1 New fields on existing tables

**`experiments`:**
- `parent_experiment_id UUID NULL FK experiments(id)` — thread continuity pointer
- `workspace_path TEXT NULL` — absolute path on disk
- `workspace_git_root TEXT NULL` — where `git init` was run (usually same as workspace_path)

**`experiment_runs`:**
- `git_sha TEXT NULL` — snapshot SHA at launch time
- `iteration INT` — which engineer iteration this run belongs to

**`proposals`:**
- `success_criteria_json JSONB` — structured pre-registered criteria, written by Architect

### 11.2 New tables

**`engineer_sessions`** — one row per Engineer session (one per experiment):
- `id UUID PK`
- `experiment_id UUID FK`
- `opencode_version TEXT`
- `status TEXT` — `running | completed | blocked | budget_exceeded | timeout | killed`
- `started_at`, `ended_at`
- `iteration_count INT`
- `total_tokens_in BIGINT`, `total_tokens_out BIGINT`
- `total_cost_cents BIGINT`
- `terminal_reason TEXT NULL`

**`engineer_iterations`** — one row per engineer iteration:
- `id UUID PK`
- `session_id UUID FK`
- `iteration_number INT`
- `status TEXT` — `authoring | ready_for_review | reviewed | resumed | terminal`
- `ready_git_sha TEXT NULL`
- `scratchpad TEXT NULL`
- `started_at`, `ready_at`, `ended_at`

**`critic_reviews`** — one row per Critic invocation:
- `id UUID PK`
- `iteration_id UUID FK engineer_iterations(id)`
- `reviewed_git_sha TEXT`
- `verdict TEXT` — `launch_full | revise | block | escalate_to_architect | conclusive`
- `feedback_json JSONB`
- `llm_run_id UUID FK llm_runs(id)`
- `created_at`

### 11.3 Workflow kinds

New `workflow_runs.workflow_kind` values:
- `engineer_session` — spans the full engineer session
- `engineer_iteration` — per iteration, nested under session
- `critic_review` — per critic invocation

LLM calls from OpenCode sessions persist to `llm_runs` with `workflow_run_id` pointing at the relevant `engineer_iteration`. This keeps the existing `/llm` observability surface working without new UI.

---

## 12. Integration with Existing Systems

- **`workflow_runs`:** new kinds above. Existing retry, cancellation, and failure-classification logic applies unchanged.
- **`llm_runs`:** every Engineer turn and every Critic call persists here. Prompt version tracking applies — version the Engineer's system prompt, the Critic's system prompt, and the AGENTS.md template.
- **`audit_events`:** session start, iteration start, ready_for_review, critic verdict, session termination all emit audit events. `actor_kind = workflow`, `actor_ref = engineer|critic`.
- **`artifacts`:** `patch_bundle` is replaced by `git_log` + `git_format_patch` artifacts per run. Existing artifact kinds (`workspace_manifest`, `eval_log`, `stdout_log`, `stderr_log`) are retained.
- **`/experiments/$id` operator UI:** gains an "Engineer Sessions" panel showing iteration timeline, critic verdicts, cost breakdown, and a "View Workspace" link for operators on the host.
- **`/llm` operator UI:** no schema change needed; new workflow kinds appear as filter options.
- **Existing `engineer_dispatch` and `engineer_sync` workflows:** retained for backward compatibility and the local-python smoke path. The new flow is a superset: session → iterations → dispatch → sync.

---

## 13. Safety and Isolation (without Docker)

V1 does not containerize workspaces. Isolation is best-effort containment for a confused agent, not a hard security sandbox for malicious code. The accepted v1 risk is that host-level filesystem or process blast radius is reduced, not eliminated.

Isolation is achieved via:

- **OpenCode file-root enforcement.** File tools are constrained to the workspace root. Symlinks and `../` traversal are rejected. This is a config setting on the OpenCode session; verify behavior before trusting it.
- **Bash cwd pinning.** Every bash invocation runs with `cwd = <workspace>`. Cannot accidentally touch the control plane repo or home dir.
- **Scoped environment variables.** The control plane decides which secrets to pass per session. Modal session gets `MODAL_TOKEN`; local-only session does not. Never pass the full shell env.
- **Process supervision.** Engineer's OpenCode process is supervised by the control plane. If control plane dies, OpenCode processes are SIGKILLed. No orphan agents chewing tokens overnight.
- **Disk quota enforcement.** Soft + hard disk limits per workspace. ML experiments can write 50 GB model checkpoints fast; catch this before it fills the SSD.
- **Network allowlist (best-effort).** Outgoing network from the session is restricted to a known list (modal.com, huggingface.co, github.com, pypi.org, arxiv.org, etc.). Best-effort because without a container we can't fully enforce, but egress policy at the OS level gets us most of the way.

These controls are operational guardrails, not guarantees. Until there is a real container or VM boundary, the docs should not imply otherwise.

Docker is deferred. Revisit when any of these become true:
- AutoLab becomes hosted/multi-tenant
- >20 concurrent Engineer sessions on one host
- "Community-contributed experiment scaffolds" ship as a feature (untrusted scaffold code)
- Network-level firewalling becomes a hard requirement

None of those are v1 concerns.

---

## 14. Observability

No observability surfaces are allowed to regress. OpenCode is NOT a black box.

- Every LLM call inside OpenCode persists to `llm_runs` via the event stream SDK, linked to the parent `engineer_iteration`.
- Every tool call (file read/write, bash exec, MCP tool call) is logged with inputs and truncated outputs to a `engineer_tool_calls` table or equivalent.
- Cost accounting (tokens × model price) rolls up through iteration → session → experiment.
- The operator UI surfaces session state, iteration timeline, critic verdicts, and cost per session in the `/experiments/$id` detail screen.
- Failure taxonomy extends with new classes: `engineer_timeout`, `engineer_budget_exceeded`, `critic_block`, `architect_escalation`.

---

## 15. Known Risks and Mitigations

| Risk | Mitigation |
|---|---|
| Engineer reward-hacks the Critic | Pre-registered success criteria (Architect writes them before Engineer starts), Critic reads from fresh context, Critic measures code against criteria not just outputs |
| Context explosion across iterations | Iteration N+1 starts with a Critic-authored or control-plane-composed handoff summary plus current code tree, NOT raw turn history |
| Token/dollar budget blow-up | Layered budgets with hard kills enforced by control plane supervisor; OpenCode's internal limits are advisory |
| Engineer stuck on a bug that's actually a bad hypothesis | Critic has `escalate_to_architect` verdict; v1 routes this to human gate until Architect revision loop exists |
| OpenCode version churn breaks the contract | Pin version, vendor if necessary, treat upgrades as versioned infra changes with regression suite |
| Observability bifurcation (LLM calls hidden inside OpenCode) | SDK event stream subscription is mandatory; persist to `llm_runs` for every turn |
| Workspace disk fills the host SSD | Per-workspace disk quota with hard kill; periodic cleanup of old experiment workspaces (retention policy TBD) |
| Engineer writes to control plane filesystem by accident | OpenCode file-root enforcement + bash cwd pinning; verify on first implementation |
| Confused agent still has host-level blast radius | Accepted v1 risk; reduce with cwd/file-root/env/quota controls, document honestly, and defer hard containment to docker/VM isolation |
| Secrets leak into logs/artifacts/commits | Scoped env vars (only pass what's needed); scrub known secret patterns in artifact persistence |
| Critic becomes expensive rubber-stamping | Track critic revise-rate as a metric; if < some threshold across experiments, the critic has collapsed — investigate |

---

## 16. V1 Scope

In scope:
- Engineer agent powered by OpenCode, driven via SDK
- Critic agent as Go-native structured-output LLM call
- MCP server for Engineer tools
- Workspaces as real folders under user-configured research root
- Per-experiment git and venv (uv)
- `parent_experiment_id` soft continuity
- Default 4-iteration cap with human gate
- Paper reproduction and paper extension experiments
- Layered budgets and kill switches
- Full observability through existing `llm_runs`/`workflow_runs` paths
- New data model tables: `engineer_sessions`, `engineer_iterations`, `critic_reviews`
- Pre-registered success criteria from Architect

Explicitly out of scope for v1:
- Novel-approach experiments (Engineer proposes and tries something not from a paper). Requires mature Architect revision loop first.
- Docker-based isolation
- Multi-tenant concerns
- Engineer autonomously choosing execution provider
- Chronicler per-thread digests and periodic summaries (existing gap; not blocked by this work)
- Fully automated Architect revision loop (v1 routes `escalate_to_architect` to human gate)
- Self-improvement of the Engineer's own prompts / tools

---

## 17. Deferred

- **Architect revision loop.** Tightly coupled with this work. When Critic escalates or an experiment fails in a way that implicates the hypothesis, Architect should revise and spawn a successor experiment. V1 uses human gate as stand-in.
- **Parallel Engineer sessions.** V1 runs sequentially. Concurrency becomes important when the pipeline is saturated.
- **Cross-experiment refactor.** When the Engineer notices the same utility copy-pasted across 5 experiments, promoting it to a thread-level shared module is a natural future operation. Not v1.
- **Multi-provider engineer execution.** V1 commits to one provider per session. Switching providers mid-session is deferred.
- **Self-improvement of the Engineer loop.** Covered by the spec's self-improvement guardrails — only prompts, scoring weights, routing heuristics may be auto-modified. The Engineer harness code itself is off-limits to auto-modification in the foreseeable future.

---

## 18. Open Questions

- How does the Critic distinguish "code is wrong" from "code is right but the paper's method doesn't reproduce"? The second case is a valid and publishable negative result. Success criteria need to handle "reproduction failed, and here's why" as a valid `conclusive` outcome, not a `revise`.
- What retention policy for completed experiment workspaces? The likely v1 answer is "retain repo + outputs, GC `.venv/` sooner," but the exact thresholds still need to be chosen.
- Should the Engineer's system prompt be versioned and A/B tested across experiments? Probably yes eventually, out of scope for v1.
- How does a human operator inject feedback mid-session? Need a clean interrupt path. Design TBD.
- If OpenCode adds native multi-agent / subagent support that surpasses our Go-side Critic architecturally, is it worth reconsidering? Likely no — the fresh-context argument for the Critic is architecturally load-bearing, not incidental.

---

## 19. Implementation Phases

Suggested order. Each phase ships before the next starts.

### Phase 0: Data model and scaffolding
- New tables: `engineer_sessions`, `engineer_iterations`, `critic_reviews`
- New fields on `experiments`, `experiment_runs`, `proposals`
- New workflow kinds wired into `workflow_runs`
- Migrations, seed updates, operator UI skeleton panels (empty data)

### Phase 1: Workspace model
- `AUTOLAB_RESEARCH_ROOT` config + directory creation
- Per-experiment git init
- Per-experiment venv via `uv`
- AGENTS.md generator (reads from proposal + criteria)
- `parent_experiment_id` plumbing

### Phase 2: Critic
- Go-native critic service with fresh-context invocation
- Prompt version + structured output schema
- Reads workspace snapshot at git SHA, returns verdict
- Persists to `critic_reviews` + `llm_runs`
- Pre-registered success criteria flow from Architect

### Phase 3: Engineer harness (thin)
- OpenCode SDK integration
- Session lifecycle: spawn, supervise, teardown
- Event stream → `llm_runs` persistence
- File-root and bash-cwd constraints verified
- Budget enforcement at session level
- MCP server with read-only tools (search_memory, get_prior_experiments, fetch_proposal_context)

### Phase 4: Outer loop
- `ready_for_review` → snapshot → Critic → verdict routing
- Iteration resumption with compressed scratchpad context
- Hard iteration cap + human gate on overflow
- End-to-end test: approved proposal → Engineer → Critic → launch → Chronicler

### Phase 5: Polish
- Operator UI: Engineer Sessions panel on `/experiments/$id`, iteration timeline, cost breakdown, "View Workspace" link
- Failure taxonomy extensions
- Disk quota + network allowlist enforcement
- Documentation for operators: how to read an Engineer session, how to debug a stuck one, how to inject feedback

### Phase 6: Hardening and dogfooding
- Run on real approved proposals end-to-end
- Track Critic revise-rate as a health metric
- Measure time-to-conclusive, cost-per-experiment
- Iterate on Engineer and Critic prompts based on observed behavior

---

*Living document. Last updated: April 2026. Supersedes the v1 Engineer-as-dispatcher architecture described in the implementation plan.*
