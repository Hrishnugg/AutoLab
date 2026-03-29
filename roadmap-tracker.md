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
  - one-hop `source_scan`, `corroborate`, `hydrate_paper`, and `merge_candidate` workers
  - delayed revisit scans keyed by `direction_key + topic_shard`
- PDF hydration into:
  - raw `source_pdf` artifacts
  - extracted `full_text` `source_documents`
- merged Scout read model with persisted `scout_findings`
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
- active multi-source discovery sync for OpenAlex, GitHub, and Hugging Face, plus web-search scaffolding
- mesh read APIs for discovery batches, discovery tasks, and scout evidence
- live-validated OpenAI + Modal smoke path across the full internal loop
- internal read APIs for inbox, scout findings, proposals, council votes/escalations, experiments, and manifests

## Progress Snapshot

- Practical V1 core-loop progress: about `97-98%`
- Practical V1 productization/hardening progress: about `84-90%`
- Final-vision progress: about `66-70%`

Interpretation:

- the internal research loop is now real and has been exercised live
- the main remaining V1 work is product surface and ops hardening
- the largest remaining final-vision gaps are strategic Council authority, deeper taste maturity, and self-improvement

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
2. deepen Scout further from the bounded mesh into stronger autonomous query planning
3. wait for the Paper design pass, then implement the internal dashboard for inbox, findings, proposals, experiments, manifests, and LLM traces
4. harden the taste system further with richer version comparisons and better outcome sourcing

## Remaining Work For V1

### Discovery

- move from the bounded discovery mesh into richer query-planning and direction-watch behavior
- expand corroboration beyond papers into repo/model-first discovery
- deepen Scout publishing and operator visibility over task/evidence state

### Taste

- richer version comparison tooling
- stronger external outcome sourcing and derivative-signal enrichment
- dashboard/operator visibility for calibration results

### Planning

- proposal revision loop
- council expansion beyond proposal scope into broader resource and prioritization governance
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

- Scout swarms across Arxiv, web search, GitHub, Hugging Face, Semantic Scholar, and more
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

- strategic resource allocator
- council governance beyond proposal scope
- richer reviewer/council operator UX and visibility
- reviewer-to-council escalation is implemented; next is deeper authority and portfolio governance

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
2. deepen Scout autonomy and query planning on top of the new durable mesh
3. implement the dashboard once the Paper design is ready
4. deepen taste version comparisons and outcome sourcing
5. then add safe self-improvement
