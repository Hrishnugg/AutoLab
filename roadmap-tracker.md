# AutoLab Roadmap Tracker

## Current State

The repository currently has:

- Go control-plane scaffold
- Postgres schema and migrations
- Docker + Adminer local stack
- Arxiv ingestion into `research_items`
- autonomous background discovery loop
- PDF hydration into:
  - raw `source_pdf` artifacts
  - extracted `full_text` `source_documents`
- first Scout layer with persisted `scout_findings`
- first-pass `taste_scores`
- Architect draft proposal generation with thread creation/reuse
- reviewer pass with proposal reviews and manual approval endpoint
- Engineer V1.5 with:
  - pre-launch experiment/run persistence
  - per-run workspaces under `.data/workspaces`
  - file-based experiment templates
  - `local_python` execution for lightweight runs
  - Modal promotion path for heavier runs
  - run-spec validation with original vs resolved specs
  - richer run artifacts (`workspace_manifest`, `run_summary`, `metrics_json`, `stdout_log`, `stderr_log`, `patch_bundle`)
  - cancel/pause/detail experiment APIs
- Chronicler report generation plus global manifest rebuild
- memory chunking plus retrieval across papers and reports
- provider-backed Scout/Architect/Reviewer analysis contracts
- persisted `prompt_versions` and `llm_runs` traces for provider-backed planning calls
- internal read APIs for inbox, scout findings, proposals, experiments, and manifests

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

1. replace the mock analysis provider with a real document-capable provider in the active Scout/Architect/Reviewer flow
2. expand Scout beyond inbox triage into multi-source subagent discovery
3. harden Modal with a real production integration and remote artifact sync
4. build internal dashboard views for inbox, findings, proposals, runs, manifests, and LLM traces
5. generate richer working-memory manifests from retrieval context
6. improve run cost accounting and operator controls beyond basic cancel/pause

## Remaining Work For V1

### Discovery

- multi-source ingestion beyond Arxiv
- Scout-driven hydration recommendations
- LLM-backed Scout subagents working in parallel by topic/source

### Taste

- first-class `taste_scores`
- score versioning and calibration
- retrospective and backtesting jobs

### Planning

- proposal revision loop
- richer reviewer/council UX
- approval queue UI
- prompt/version management UI for provider-backed planning

### Execution

- richer experiment templates and template catalog growth
- production Modal integration and remote artifact ingestion
- stronger run logs and cost accounting
- more advanced operator controls

### Memory

- deeper retrieval ranking over papers and reports
- working memory manifest generation

### Reporting

- weekly digests
- thread summaries

### Product/Operations

- richer UI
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

- full multi-model Council
- disagreement rounds
- veto logic
- resource allocator
- reviewer-to-council escalation triggers for disagreement, risk, cost, or low-confidence proposals

### Research Engine

- richer multi-agent decomposition
- thread ownership and long-running research programs
- ablation planning and experiment portfolio management

### Taste

- convergence detection
- predictive backtesting
- internal consistency metrics
- researcher-prior tuning

### Self-Improvement

- benchmark suite for the lab itself
- staged rollout of prompt/policy changes
- rollback and regression detection

### Platform

- internal dashboard maturity
- collaborative/supervised modes
- external platform evaluation

## Execution Order

The fastest path remains:

1. finish autonomous discovery loop
2. build approval flow
3. harden Engineer execution and remote promotion
4. build retrieval + richer memory
5. then add Council/taste maturity
6. then add safe self-improvement
