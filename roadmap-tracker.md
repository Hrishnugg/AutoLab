# AutoLab Roadmap Tracker

## Current State

The repository currently has:

- Go control-plane scaffold
- Postgres schema and migrations
- Docker + Adminer local stack
- Arxiv ingestion into `research_items`
- autonomous background discovery loop
- durable Scout discovery mesh with:
  - `discovery_batches`
  - `discovery_tasks`
  - `scout_evidence`
  - one-hop `source_scan`, paper/repo/model `corroborate`, `hydrate_paper`, and `merge_candidate` workers
  - delayed direction agendas keyed by `direction_key + topic_shard`
  - planner-built multi-source follow-up batches from strong merged directions
- PDF hydration into:
  - raw `source_pdf` artifacts
  - extracted `full_text` `source_documents`
- merged Scout read model with persisted `scout_findings`
- first-class `discovery_direction_watches` records for persistent direction planning state
- operator status overrides for direction watches, including manual `paused` and `dismissed` suppression of revisit work
- direction-detail read APIs for recent discovery-task history and queued/running/succeeded summaries
- persisted hybrid direction plans with generated candidate queries, execution policy, and task linkage
- richer revisit cadence policy using watch history and corroboration breadth
- direction-level Scout publishing into the discovery board
- first-pass `taste_scores`
- taste calibration and backtesting with:
  - historical OpenAlex backtest runs kept outside `research_items`
  - convergence detection over live high-scored directions
  - internal-consistency scoring from downstream reports and experiments
  - persisted calibration snapshots and backtest artifacts
- durable async planning jobs backed by `workflow_runs`
- role-specific GPT-5.4 reasoning policy for Scout, Architect, and Reviewer
- Architect draft proposal generation with thread creation/reuse
- reviewer pass with proposal reviews, direct resolution, and Council escalation when needed
- three-provider Council with OpenAI, Anthropic, and Gemini seats
- Council round-2 deliberation, veto handling, blocked-configuration fail-closed behavior, and `human_gate_required` proposals
- strategic five-seat Council with:
  - thread-level and portfolio-level review sessions
  - Anthropic, Gemini, Kimi, DeepSeek, and OpenAI seats
  - round-two escalation on veto, variance, or action conflict
  - human-gated lifecycle actions
- thread allocation read model with:
  - `portfolio_tier`
  - `queue_priority`
  - `dispatch_policy`
  - `target_budget_cents`
  - `max_parallel_experiments`
- portfolio policy storage and admin-updatable defaults
- working-memory manifests at:
  - `global`
  - `thread`
  - `proposal`
- event-driven manifest refresh jobs persisted through `workflow_runs`
- manifest-first context assembly for proposal- and thread-scoped planning
- Engineer V1.5 with:
  - pre-launch experiment/run persistence
  - per-run workspaces under `.data/workspaces`
  - file-based experiment templates
  - `local_python` execution for lightweight runs
  - Modal promotion path for heavier runs
  - run-spec validation with original vs resolved specs
  - launch recovery for stuck pre-provider runs
  - richer run artifacts (`workspace_manifest`, `run_summary`, `metrics_json`, `stdout_log`, `stderr_log`, `patch_bundle`)
  - cancel/pause/detail experiment APIs
- Chronicler report generation plus manifest refresh scheduling
- memory chunking plus retrieval across papers and reports
- provider-backed Scout/Architect/Reviewer/Council analysis contracts
- persisted `prompt_versions` and `llm_runs` traces for provider-backed planning calls
- active multi-source discovery sync for OpenAlex, Semantic Scholar, GitHub, Hugging Face, a benchmark-adjacent papers surface, official `releasefeeds`, and bounded `socialnews`
- mesh read APIs for discovery batches, discovery tasks, and scout evidence
- live-validated OpenAI + Modal smoke path across the full internal loop
- internal read APIs for inbox, scout findings, proposals, council votes/escalations, experiments, and manifests

## Progress Snapshot

- Practical V1 core-loop progress: about `97-98%`
- Practical V1 productization/hardening progress: about `84-90%`
- Final-vision progress: about `76-80%`

Interpretation:

- the internal research loop is now real and has been exercised live
- the main remaining V1 work is product surface and ops hardening
- the largest remaining final-vision gaps are deeper Scout autonomy, Architect program ownership, taste maturity, and self-improvement

## V1 Goal

V1 is complete when the system can run a usable internal research loop:

1. ingest research items from multiple sources
2. triage them with Scout workers
3. escalate promising items into Architect proposals
4. approve promising proposals
5. run experiments through Engineer
6. generate reports and manifest updates through Chronicler
7. retain durable memory and retrieval across papers, runs, and reports

## Immediate Next Steps

### Next Up

1. improve run cost accounting, remote artifact sync, and operator controls
2. expand Architect into long-lived thread/program ownership
3. improve operator UX and control surfaces around the new discovery planning layer
4. wait for the Paper design pass, then implement the internal dashboard for inbox, findings, proposals, experiments, manifests, allocations, and LLM traces
5. harden the taste system further with richer version comparisons and better outcome sourcing

## Remaining Work For V1

### Discovery

- expand corroboration beyond papers into repo/model-first discovery
- deepen Scout publishing and operator visibility over task/evidence state
- refine the new generative planner with richer evaluation, source policy, and earlier-signal coverage

### Taste

- richer version comparison tooling
- stronger external outcome sourcing and derivative-signal enrichment
- dashboard/operator visibility for calibration results

### Planning

- proposal revision loop
- richer strategic allocator controls and operator UX
- richer reviewer/council UX
- approval queue UI and operator overrides where desired
- prompt/version management UI for provider-backed planning

### Execution

- richer experiment templates and template catalog growth
- stronger remote artifact ingestion and sync from Modal
- stronger run logs and cost accounting
- more advanced operator controls

### Memory

- deeper retrieval ranking over papers and reports
- broader manifest consumption across more agent roles
- citation and retrieval-tail quality improvements

### Reporting

- weekly digests
- thread summaries

### Product/Operations

- dashboard implementation once the Paper design is ready
- integration tests
- deploy scripts
- observability and audit coverage across workflows

## Final Vision

The final system goes beyond V1 into a continuously running autonomous research lab:

- Scout swarms across Arxiv, web search, GitHub, Hugging Face, Semantic Scholar, official release feeds, bounded social/news search, and more
- Architect sub-planners owning long-lived research threads
- Engineer workers running experiments across multiple compute providers
- Chroniclers continuously summarizing and updating memory
- multi-model Council governing direction, quality, and resource allocation
- calibrated taste engine with backtesting, convergence detection, and disagreement tracking
- portfolio allocation across moonshots, core research, and micro-experiments
- bounded self-improvement of prompts, routing, taste weights, and infrastructure policies
- eventually multi-user productization and externalization if desired

## Final Vision Remaining

### Governance

- richer strategic allocator policies and dashboard/operator UX
- stronger long-range planning authority above thread review
- reviewer-to-council escalation and strategic allocation are implemented; next is deeper authority and portfolio governance UX

### Research Engine

- richer multi-agent decomposition
- thread ownership and long-running research programs
- ablation planning and experiment portfolio management

### Taste

- broader outcome sourcing and derivative linking
- richer version comparison and operator controls
- researcher-prior tuning
- portfolio-aware taste and allocation policies

### Self-Improvement

- benchmark suite for the lab itself
- staged rollout of prompt/policy changes
- rollback and regression detection

### Platform

- internal dashboard maturity
- collaborative/supervised modes
- external platform evaluation

## Execution Order

The fastest path from here is:

1. improve operator controls, cost accounting, and remote artifact handling
2. expand Architect into long-running research program ownership
3. deepen operator visibility and control surfaces on top of the new Scout planning layer
4. implement the dashboard once the Paper design is ready
5. deepen taste version comparisons and outcome sourcing
6. then add safe self-improvement

For the fuller ranked build sequence from the current repo toward the spec's final vision, see [final-vision-convergence-plan.md](/Users/hrishihari/Projects/AutoLab/final-vision-convergence-plan.md).
