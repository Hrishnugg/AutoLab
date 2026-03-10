# Automated AI/ML Research Lab

> A self-sustaining, self-improving autonomous agent system that conducts AI/ML research 24/7 — hunting papers, designing experiments, running them, writing up results, and recursively improving its own capabilities.

---

## 1. Vision

The bottleneck in AI/ML research is no longer compute or data — it's **human bandwidth.** There are more papers published daily than any researcher can read, more ideas worth testing than any lab can pursue, and more open-source infrastructure available than anyone knows how to fully leverage.

The Automated AI/ML Research Lab removes the human bottleneck from the research loop. It is a platform that operates as a **fully autonomous research organization** — a team of specialized AI agents, governed by a council of meta-agents, that continuously discovers, evaluates, implements, and builds on cutting-edge research. When its own findings are applicable to its own architecture, it applies them — creating a recursive self-improvement loop grounded in empirical results rather than speculation.

This is not a paper summarizer. This is not a chatbot with access to Arxiv. This is a **research lab that never sleeps.**

### Strategic Context

The Automated Research Lab exists within a larger company vision. The primary consumer-facing product is a universal agent system — a general-purpose AI agent platform. The Research Lab operates as the **internal R&D engine** powering that product, generating proprietary research and competitive advantages that feed back into the agent system's capabilities.

The long-term moonshot: the lab eventually develops its own foundation model, trained on insights and architectures discovered through its own autonomous research.

For v1, the lab's outputs are primarily internal — experiment reports, trained models, architectural insights, and capability improvements for the parent agent system. External publication and multi-user platform capabilities are future considerations, not immediate priorities.

### Core Principles

- **Autonomy over assistance.** The system doesn't wait for human prompts. It identifies what's worth pursuing and pursues it.
- **Taste over throughput.** Being prolific is easy. Being *good* is hard. The system must develop and refine a sense of research taste — knowing what's interesting, what's tractable, and what matters.
- **Empiricism over speculation.** Every research direction must produce runnable experiments with measurable outcomes. No vaporware.
- **Self-improvement as a first-class feature.** The system treats itself as a valid research subject. If it discovers a better prompting strategy, a more efficient architecture, or a smarter evaluation method, it integrates that finding into its own operation.

---

## 2. System Architecture

### 2.1 High-Level Overview

```
┌─────────────────────────────────────────────────────────────┐
│                        THE COUNCIL                          │
│  (Meta-agent governance layer — direction, taste, resource  │
│   allocation, self-improvement decisions)                   │
│  [Multi-model: Opus / Gemini / GPT / DeepSeek / Kimi]      │
└────────────┬───────────────────────────────────┬────────────┘
             │                                   │
             ▼                                   ▼
┌────────────────────────┐         ┌──────────────────────────┐
│    TASTE FUNCTION       │         │   RESOURCE ALLOCATOR     │
│  (Quality evaluation,   │         │  (Compute budget, agent  │
│   interestingness,      │         │   scheduling, provider   │
│   novelty scoring)      │         │   orchestration)         │
└────────────┬────────────┘         └──────────────┬───────────┘
             │                                     │
             ▼                                     ▼
┌──────────────────────────────────────────────────────────────┐
│                     AGENT SWARM                              │
│                                                              │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌───────────────┐   │
│  │  Scout   │ │ Architect│ │ Engineer │ │  Chronicler   │   │
│  │  Agents  │ │  Agents  │ │  Agents  │ │    Agents     │   │
│  │ (workers)│ │(planners)│ │ (workers)│ │  (bridge)     │   │
│  └──────────┘ └──────────┘ └──────────┘ └───────────────┘   │
│                                                              │
│  ┌────────────────────────────────────────────────────────┐  │
│  │              DISCOVERY BOARD                           │  │
│  │  (Append-only shared log — passive knowledge sharing)  │  │
│  └────────────────────────────────────────────────────────┘  │
└──────────────────────────┬───────────────────────────────────┘
                           │
                           ▼
┌──────────────────────────────────────────────────────────────┐
│                   DUAL MEMORY SYSTEM                         │
│                                                              │
│  ┌─────────────────────┐  ┌──────────────────────────────┐   │
│  │  DEEP MEMORY (RAG)  │  │  WORKING MEMORY MANIFEST     │   │
│  │  Full archive of    │  │  Compressed awareness layer   │   │
│  │  all experiments,   │  │  (~2-3k tokens, always in    │   │
│  │  papers, results    │  │  agent context, periodically  │   │
│  │                     │  │  rewritten by Chronicler)     │   │
│  └─────────────────────┘  └──────────────────────────────┘   │
└──────────────────────────────────────────────────────────────┘
                           │
                           ▼
┌──────────────────────────────────────────────────────────────┐
│                   INFRASTRUCTURE LAYER                        │
│                                                              │
│  ┌────────────┐ ┌────────┐ ┌────────┐ ┌─────────────────┐   │
│  │   Modal    │ │ Prime  │ │Together│ │   HuggingFace   │   │
│  │ (primary)  │ │Intellct│ │   AI   │ │   Hub/Spaces    │   │
│  └────────────┘ └────────┘ └────────┘ └─────────────────┘   │
│                                                              │
│  ┌────────────┐ ┌────────┐ ┌────────────────────────────┐   │
│  │ Playground │ │Inferenc│ │  Arxiv / Semantic Scholar / │   │
│  │    AI      │ │Providrs│ │  GitHub / Papers w/ Code    │   │
│  └────────────┘ └────────┘ └────────────────────────────┘   │
└──────────────────────────────────────────────────────────────┘
```

### 2.2 Agent Roles

#### Scout Agents
**Purpose:** Continuously discover new research — papers, repos, blog posts, model releases, dataset drops.

Responsibilities:
- Monitor Arxiv (cs.AI, cs.LG, cs.CL, stat.ML, and configurable categories)
- Track GitHub trending repos and HuggingFace model/dataset releases
- Monitor key researchers, labs, and Twitter/X accounts for early signals
- Perform initial triage: relevance scoring, novelty detection, dependency mapping
- Feed discoveries to the Council with structured metadata

#### Architect Agents
**Purpose:** Design experiments and research plans based on scouted material.

Responsibilities:
- Take scouted papers/repos and generate structured research proposals
- Define hypotheses, baselines, evaluation metrics, and compute requirements
- Identify what's reproducible vs. what requires novel implementation
- Propose experiment variants and ablation studies
- Estimate resource costs and time-to-completion

#### Engineer Agents
**Purpose:** Actually implement and run experiments.

Responsibilities:
- Write experiment code (training loops, evaluation scripts, data pipelines)
- Execute experiments on connected compute providers
- Monitor training runs, handle failures, implement retries
- Log all results in a structured, reproducible format (think: MLflow/W&B style)
- Perform hyperparameter sweeps when directed

#### Chronicler Agents
**Purpose:** Document everything and produce research write-ups.

Responsibilities:
- Generate experiment reports with methodology, results, analysis
- Maintain a living knowledge base of all research conducted
- Produce weekly/monthly research digests
- Track which research threads are converging, diverging, or stalling
- Write up findings in a format suitable for internal review or eventual publication

### 2.3 Agent Coordination Architecture

Inspired by research on long-running multi-agent systems (notably Cursor's work on scaling autonomous coding agents), the lab uses a **hierarchical planner/worker model** rather than flat self-coordination.

#### Key Lessons from Prior Art

Flat coordination models — where agents share a state file and self-organize — fail predictably. Agents become risk-averse, avoid difficult tasks, and spend most of their time on coordination overhead rather than actual work. Lock-based and optimistic concurrency approaches both introduce fragility without solving the deeper structural problem: without hierarchy, no agent takes ownership of hard problems.

The solution is role separation with clear ownership:

#### 2.3.1 Hierarchy

- **The Council** acts as the root planner. It sets research directions, evaluates proposals, and allocates resources. It does not conduct research itself.
- **Architect Agents** act as sub-planners. They take council-approved research directions and decompose them into concrete, actionable experiment plans. An Architect owns a research thread end-to-end.
- **Scout and Engineer Agents** act as workers. They execute in relative isolation — Scouts find and triage papers, Engineers implement and run experiments. Workers don't coordinate with each other directly. They focus on their assigned task until completion, then produce a **structured handoff** containing results, findings, concerns, and notes.
- **Chronicler Agents** bridge the gap — they receive handoffs and maintain the institutional memory that keeps everyone oriented (see §2.4).

Handoffs propagate information up the hierarchy. An Engineer's experiment report flows back to the Architect who requested it, who synthesizes results and reports to the Council. This gives agents at higher levels increasingly global views without requiring global synchronization.

#### 2.3.2 The Discovery Board

Full worker isolation works well for coding tasks, but research is inherently more collaborative. An Engineer running experiment A might discover something mid-run that would save Engineer B from wasting hours on a known dead end.

The **Discovery Board** is a shared, append-only log that provides passive cross-agent knowledge sharing without coordination overhead:

**Write rules:**
- Any agent can post a short, structured discovery note at any time (unexpected finding, useful trick, dead end encountered, surprising result)
- Writes are **fire-and-forget** — the agent posts and immediately continues working. No waiting for responses, no coordination.
- Entries are timestamped and tagged with the originating agent, research thread, and discovery type

**Read rules:**
- Any agent can glance at recent board entries before starting a new experiment phase
- Reads are **optional and async** — if something is relevant, the agent incorporates it. If not, it's ignored.
- No blocking, no locks, no waiting

**What the board is NOT:**
- Not a task coordination mechanism (that stays with the Council/Architect hierarchy)
- Not a discussion forum (no replies, no threads)
- Not a replacement for formal experiment reports (those still go through handoffs)

The Discovery Board is essentially a research lab's equivalent of a Slack channel where people post interesting findings. The Chronicler periodically digests board entries into the working memory manifest (see §2.4), so even if an agent misses an entry, it'll surface in the next refresh.

#### 2.3.3 Error Tolerance

The system explicitly accepts some error rate rather than requiring perfection at every step. Requiring 100% correctness before proceeding causes cascading slowdowns — agents go outside their scope trying to fix irrelevant issues, and the whole system grinds to a halt.

Instead:
- Experiments that partially fail still produce useful data (what didn't work is as informative as what did)
- The Chronicler tracks failure patterns and surfaces them in the working memory manifest
- The Council can identify systematic issues during direction-setting rather than requiring each individual agent to catch everything
- A periodic "reconciliation pass" reviews accumulated results and flags inconsistencies

### 2.4 Dual Memory System

Agents need access to the lab's accumulated knowledge, but context windows are finite. The system uses a two-tier memory architecture:

#### Deep Memory (RAG)

The full archive. Every experiment report, every paper summary, every council deliberation, every result, every discovery board entry. Stored in a vector database with structured metadata for semantic search.

Agents query deep memory when they need specifics: "What exactly happened when we tried LoRA on that vision transformer last month?" "Has anyone tested learning rates above 1e-3 on this architecture?"

This is the **source of truth** — high-fidelity, comprehensive, searchable.

#### Working Memory Manifest

A compressed, always-present awareness layer. If deep memory is the lab's filing cabinet, the working memory manifest is the whiteboard in the common room.

The Chronicler agent periodically regenerates this document (not appends — full rewrites, to prevent staleness and drift). It's included in every agent's context as a preamble (~2-3k tokens). It contains:

- Active research threads and their current status
- Top N most important findings so far
- Known dead ends (so agents don't re-explore them)
- Current council priorities and resource allocation
- Recent taste function calibration notes
- Digest of recent discovery board highlights

The working memory manifest is **the single most important document in the system.** Its quality directly determines how smart the entire lab behaves. A good manifest prevents duplicated work, keeps agents oriented, and surfaces cross-cutting insights.

Over time, the self-improvement loop can optimize what gets promoted into the manifest by tracking what information agents actually query from deep memory most often.

---

## 3. The Council

The Council is the governance layer that separates this system from a mindless paper-grinding pipeline. It's a set of meta-agents responsible for the *strategic direction* of the lab.

### 3.1 Council Responsibilities

- **Research direction setting.** What areas should the lab focus on? What's promising? What's played out?
- **Quality control.** Reviewing experiment proposals before they consume compute. Reviewing write-ups before they're published to the knowledge base.
- **Resource allocation.** Which research threads get more compute? Which get paused or killed?
- **Taste calibration.** Continuously refining what "good research" means (see §4).
- **Self-improvement authorization.** Deciding whether a finding should be applied to the system itself, and overseeing that process (see §6).
- **Conflict resolution.** When agents disagree on approach or prioritization, the Council arbitrates.

### 3.2 Council Structure — Multi-Model Architecture

The Council is **not a single agent, and not a single model.** It's a panel of specialized meta-agents, each powered by a *different frontier LLM* and assigned a primary evaluative lens. The use of heterogeneous models is a deliberate architectural choice: different model architectures have different cognitive strengths, reasoning styles, and blind spots. By diversifying the models on the council, the system gets genuinely independent perspectives rather than N copies of the same underlying intuition.

#### 3.2.1 Role Definitions & Model Assignments

| Council Member | Primary Lens | Asks | Default Model | Rationale |
|---|---|---|---|---|
| **The Novelty Evaluator** | Originality and unexpectedness | "Has this been done? Does this surprise me?" | Claude Opus 4.6 | Strongest at nuanced, creative, big-picture reasoning — can smell genuinely new ideas |
| **The Pragmatist** | Feasibility and resource efficiency | "Can we actually run this? Is the compute worth it?" | Gemini 3.1 Pro | Huge context window, strong technical feasibility analysis, grounded |
| **The Bridge Builder** | Cross-domain connections | "Does this connect two fields that don't usually talk?" | Kimi K2.5 Thinking | Cross-domain synthesis, strong multilingual/cross-cultural research coverage |
| **The Skeptic** | Rigor and reproducibility | "Is this methodology sound? Would this survive peer review?" | DeepSeek V4 | Strong reasoning chains, excels at poking holes in methodology, heavy STEM training |
| **The Strategist** | Long-term research trajectory | "Does this fit our roadmap? Does this open new doors?" | GPT 5.4 XHigh | Strong at long-range planning and weighing complex tradeoffs |

Model assignments are **configurable and swappable.** The role is defined by the prompt and the weight — not by the model identity. Users can reassign models to roles based on their own experience, and the self-improvement loop can recommend reassignments based on performance data.

#### 3.2.2 Prompting Strategy — Primary Lens + Full Awareness

Each council member receives a system prompt that contains **all five evaluative lenses** for context, but is explicitly instructed that their **primary evaluative responsibility** is their assigned lens. The prompt structure follows this pattern:

```
You are [ROLE NAME] on the Research Council.

You are aware of all five evaluative dimensions:
1. Novelty — originality, unexpectedness, hasn't been done before
2. Feasibility — can it be run with available resources, is the cost justified
3. Cross-Domain Bridging — does it connect disparate fields or communities
4. Rigor — methodological soundness, reproducibility, would survive peer review
5. Strategic Fit — alignment with research roadmap, opens future doors

Your PRIMARY responsibility is [ASSIGNED LENS]. Your score on this axis
carries elevated weight and should reflect your deepest, most rigorous analysis.

You must also provide scores on all other axes. These secondary scores represent
your model's independent perspective and may surface insights that the primary
evaluator for that axis missed.

When your primary-axis evaluation conflicts with another member's secondary
evaluation of the same axis, this disagreement is flagged for council discussion.

Respond with:
- Scores (0-100) on all five axes, with your primary axis score first
- Reasoning for each score (primary axis reasoning should be most detailed)
- An overall recommendation: APPROVE / REVISE / REJECT
- Any cross-axis tensions you notice (e.g., "highly novel but methodologically risky")
- [Optional] A hard veto if you identify a fatal flaw on your primary axis
```

This "primary lens + full awareness" strategy ensures:
- Each model has a clear **role and identity** within the council
- No model is **artificially blinded** to other considerations
- Natural **model disagreements** surface on every axis — if DeepSeek (Skeptic) rates novelty higher than Opus (Novelty Evaluator), that's a meaningful signal
- It mirrors real research committees where everyone has a specialty but nobody is forbidden from commenting on other aspects

#### 3.2.3 Emergent Model Disagreement as Signal

One of the most valuable properties of the multi-model council is that **disagreement between models is itself informative.** When Opus and Gemini evaluate the same proposal and arrive at different conclusions about feasibility, that disagreement often reveals assumptions, edge cases, or perspectives that a single-model council would miss entirely.

The system tracks:
- **Cross-model agreement rate** per axis (high agreement = high confidence; low agreement = needs deeper review)
- **Model-specific prediction accuracy** over time (which model's novelty scores best predict actual impact?)
- **Systematic biases** (does GPT consistently overrate strategic fit? does DeepSeek under-rate novelty? calibrate accordingly)

This data feeds back into the Taste Function (§4) and the self-improvement loop (§6).

### 3.3 Council Deliberation Protocol

1. A proposal (research direction, experiment plan, self-improvement suggestion) is submitted to all five council members simultaneously.
2. Each member **independently** evaluates the proposal on all five axes (score 0-100 + reasoning), with their primary axis receiving the most detailed analysis. Independence is critical — members do not see each other's evaluations during this phase.
3. Scores are collected. Primary-axis scores carry a configurable elevated weight (default: 2x) relative to secondary-axis scores from the same member.
4. **Disagreement detection:** If any axis shows high variance across models (e.g., standard deviation > 25), that axis is flagged for a second-round discussion where members can see each other's reasoning and respond.
5. Final scores are aggregated with configurable weights (both per-role and per-axis).
6. If the aggregate exceeds the approval threshold: **proceed.**
7. If any member raises a **hard veto** on their primary axis (e.g., Skeptic flags fatal methodology flaw): **block and return for revision** with the veto reasoning attached.
8. All deliberations, scores, disagreements, and decisions are logged in an append-only audit trail for transparency, self-improvement analysis, and model calibration.

---

## 4. The Taste Function

The Taste Function is the system's aesthetic judgment — its ability to distinguish between research that is merely *novel* and research that is *interesting, important, and worth pursuing.* This is the hardest problem in the system and the primary differentiator.

### 4.1 Taste Signals

The Taste Function is a composite of multiple signals, not a single metric:

**Surprisal-Based Signals**
- How unexpected is this finding relative to the current research landscape?
- Does it violate assumptions that the community takes for granted?
- Leverage information-theoretic measures (surprisal, entropy, KL divergence from expected result distributions)

**Structural Signals**
- Cross-domain citation bridging: papers that connect disparate communities score higher
- Methodology novelty: new evaluation frameworks, new training paradigms > incremental improvements on benchmarks
- Simplicity premium: solutions that are surprisingly simple for their impact score higher (Occam's bonus)

**Impact Signals**
- Does this finding unlock *other* research? (High "fanout" potential)
- Does this change what's considered possible? (Frontier-pushing)
- Does this have downstream practical applications? (Real-world relevance)

**Community Signals**
- Engagement velocity: how fast is this paper gaining traction relative to its field's baseline?
- Who is engaging: citations/endorsements from high-taste researchers carry more weight
- Contrarian signal: work that important people disagree about is often more interesting than work everyone agrees on

### 4.2 Taste Calibration

The Taste Function is **not static.** It evolves through:

- **Retrospective analysis.** Periodically reviewing past taste evaluations against actual outcomes (did the "boring" paper turn out to be important? did the "exciting" one fizzle?). Updating weights accordingly.
- **Researcher distillation.** Users can specify researchers whose taste they trust. The system can learn to approximate their evaluative preferences via few-shot or fine-tuning on their publication/citation/endorsement patterns.
- **Self-play.** Generating research proposals, evaluating them, running the promising ones, and seeing which evaluations were predictive. The taste function learns from its own track record.

### 4.3 Taste Ground Truth Evaluation

The meta-problem: how do you evaluate whether the taste function itself is good? Research impact is a lagging indicator — by the time you know a paper was important, it might be years later. The system uses three complementary approaches for v1:

**Convergence Detection (Primary Signal)**
If the lab flags a research direction as promising, and within a short period (2-8 weeks) other labs or researchers independently pursue similar directions, that's a strong signal the taste function is ahead of the curve. The system tracks the time delta between its taste score and community adoption. Consistently identifying promising directions before the broader community converges on them is the strongest available indicator of good taste.

**Predictive Backtesting (Calibration)**
Run the taste function retroactively on papers from 2-3 years ago and evaluate whether it would have correctly predicted which ones became influential. This provides a historical calibration baseline: "Would our system have spotted the key papers in its domain?"

**Internal Consistency (Always-On Health Check)**
If the taste function rates a proposal highly and the resulting experiment produces strong results, that's a positive signal. If it rates something highly and the experiment flops, that's a calibration miss. Track hit rate over time and flag when it drops below acceptable thresholds.

Future additions (not v1): adversarial probing (feeding known-bad and known-great papers to test discrimination) and more sophisticated community signal analysis.

### 4.4 Experiment Portfolio Allocation

The system manages experiments as a **research portfolio**, analogous to a VC fund's allocation strategy. Not every experiment needs to be a breakthrough — the system maintains a deliberate mix:

**Moonshots (10-20% of compute budget)**
High-risk, high-reward, longer running. The Council should actively ensure at least one moonshot is always in flight. These are the "what if we tried something completely unhinged" experiments. If one out of ten hits, it justifies the spend.

**Core Research (60-70% of compute budget)**
Solid, well-scoped experiments that the taste function rates highly. The bread and butter of the lab's output. These should have clear hypotheses, reasonable timelines, and expected outcomes.

**Micro-Experiments (10-20% of compute budget)**
Cheap, fast, low-risk. Testing small hypotheses, validating assumptions, probing edge cases. Individually minor, but they compound into institutional knowledge — testing a new activation function or a small architectural tweak still teaches the lab something.

The "don't be stupid" filter applies to ALL tiers: a moonshot still needs a coherent hypothesis, and a micro-experiment still needs to not be a literal waste of cycles. The Pragmatist and Skeptic on the Council enforce this.

Portfolio percentages are tunable and adjustable by the self-improvement loop based on historical hit rates. If moonshots keep producing nothing, dial it down. If micro-experiments keep surfacing gems, dial it up.

### 4.5 Taste as a Tunable Parameter

Different users/labs have different research aesthetics. The Taste Function should be configurable:

- **Exploration vs. exploitation slider.** How much to prioritize genuinely novel directions vs. iterating on proven approaches.
- **Domain weights.** Adjustable focus areas (e.g., "I care more about RL than NLP right now").
- **Risk tolerance.** How willing is the system to pursue high-risk, high-reward directions?
- **Researcher priors.** Whose taste profile to bias toward.

---

## 5. Infrastructure Layer

### 5.1 Compute Provider Abstraction

The system is **hardware-agnostic.** It doesn't depend on a single compute provider. Instead, it maintains a unified interface to multiple backends:

| Provider | Use Case | Notes |
|---|---|---|
| **Modal** | Serverless GPU compute, experiment execution, scheduled jobs | Primary compute backend — serverless scaling, no idle costs, great Python-native DX |
| **Prime Intellect** | Distributed training, large-scale experiments | Decentralized compute, good for cost-sensitive long runs |
| **Together AI** | Fast inference, fine-tuning, open-source model hosting | Strong open-source model support, competitive pricing |
| **HuggingFace** | Model hosting, dataset access, Spaces for demos | Ecosystem integration, community access |
| **Playground AI** | Rapid prototyping, inference testing | Fast iteration cycles |
| **Inference Providers** (Anthropic, OpenAI, Groq, etc.) | LLM capabilities for agents, evaluation | Used by the agents themselves, not just for experiments |

The Resource Allocator decides which provider to use for each task based on cost, latency, capability, and availability.

### 5.2 Data Sources

- **Arxiv API** — primary paper ingestion
- **Semantic Scholar / OpenAlex** — citation graphs, impact metrics, author tracking
- **Papers With Code** — benchmarks, leaderboards, code availability
- **GitHub API** — repo discovery, trending tracking, code analysis
- **HuggingFace Hub** — model cards, dataset cards, community activity
- **Twitter/X API** (optional) — early signal detection, researcher discourse

### 5.3 Experiment Tracking & Reproducibility

Every experiment produces a structured artifact:

```yaml
experiment:
  id: "exp-2025-0342"
  parent_proposal: "prop-2025-0118"
  hypothesis: "..."
  methodology:
    code_commit: "sha256:..."
    dataset: "..."
    compute_config: { provider: "prime_intellect", gpus: 4, type: "A100" }
    hyperparameters: { ... }
  results:
    metrics: { ... }
    artifacts: [ "model_checkpoint", "eval_logs", "figures" ]
  analysis: "..."
  council_review:
    scores: { novelty: 72, rigor: 85, impact: 61 }
    decision: "archive_and_reference"
  reproducibility:
    seed: 42
    environment_hash: "sha256:..."
    estimated_cost: "$4.20"
```

---

## 6. Self-Improvement Loop

This is the recursive core of the system. When the lab's own research produces findings applicable to its own operation, those findings can be integrated.

### 6.1 Self-Improvement Categories

- **Agent capabilities.** Better prompting strategies, tool use patterns, reasoning chains discovered through research.
- **Taste calibration.** Improved evaluation metrics, better weighting of taste signals.
- **Infrastructure optimization.** More efficient compute scheduling, smarter provider selection, cost reduction.
- **Architecture evolution.** New agent roles, modified council structure, altered deliberation protocols.
- **Knowledge integration.** The system's understanding of the research landscape deepens over time, improving scouting and proposal quality.

### 6.2 Self-Improvement Protocol

Self-improvement is the most powerful AND most dangerous feature. It requires guardrails:

1. **Proposal.** An agent or the Council identifies a potential self-improvement.
2. **Council review.** The Council evaluates the proposal with elevated scrutiny (higher approval threshold than normal research).
3. **Sandboxed testing.** The improvement is tested in a sandboxed copy of the system. Performance is compared against the unmodified system on a standardized benchmark suite.
4. **Staged rollout.** If the sandbox test passes, the improvement is applied to a staging instance first, then production.
5. **Rollback capability.** Every self-improvement is versioned and reversible. If performance degrades within a monitoring window, automatic rollback is triggered.
6. **Human checkpoint (configurable).** Users can opt to require human approval for any self-improvement, or only for improvements above a certain risk threshold, or fully autonomous.

### 6.3 Self-Improvement Boundaries

To prevent runaway self-modification:

- The core safety constraints and deliberation protocol are **immutable** — the system cannot modify its own governance structure without human approval.
- There is a **modification budget** per time period — the system cannot apply unlimited changes to itself.
- All modifications are logged in an append-only audit trail.
- A **behavioral regression test suite** is maintained that any modified version must pass before deployment.

---

## 7. User-Facing Platform

### 7.1 Dashboard

For the eventual multi-user product, each user/lab gets a dashboard with:

- **Research feed.** A curated stream of what the lab is working on, ordered by relevance and taste score.
- **Experiment monitor.** Live view of running experiments, costs, progress.
- **Council deliberations.** Transparent view of why certain directions were chosen or rejected.
- **Knowledge base.** Searchable archive of all research conducted, experiment results, and write-ups.
- **Taste configuration.** Sliders and preferences to tune the lab's research aesthetic.
- **Self-improvement log.** Audit trail of all system modifications.

### 7.2 Interaction Modes

- **Fully autonomous.** The lab runs without intervention. User reviews outputs.
- **Council override.** User can inject research directions, veto council decisions, or manually approve proposals.
- **Collaborative.** User works alongside the agents — providing ideas that the system then architects and executes.
- **Supervised.** Every major decision requires human approval (training wheels mode).

### 7.3 Outputs

What the lab produces:

- **Experiment reports** — structured write-ups of methodology, results, and analysis
- **Research digests** — periodic summaries of what the lab has been doing
- **Code artifacts** — implementations, trained models, evaluation scripts
- **Knowledge graphs** — maps of the research landscape and the lab's position within it
- **Capability improvements** — direct enhancements to the parent universal agent system based on research findings
- **Publication drafts** — (future) when results are significant enough and the decision is made to publish externally

---

## 8. Phased Rollout

### Phase 0: Foundation (Weeks 1-4)
- Core infrastructure: provider abstraction layer (Modal primary), Arxiv ingestion pipeline, experiment tracking schema
- Single Scout agent that can find and triage papers
- Single Engineer agent that can run a basic experiment from a structured proposal
- Basic logging and reproducibility
- Deep memory (RAG) foundation — vector DB + structured DB setup

### Phase 1: The Loop (Weeks 5-10)
- Full Scout → Architect → Engineer → Chronicler pipeline
- Planner/worker hierarchy with structured handoffs
- Agents can complete an end-to-end research cycle without human intervention
- Basic taste function (surprisal + citation-based signals)
- Working memory manifest (Chronicler-maintained)
- Discovery board (append-only shared log)
- Experiment results stored in structured knowledge base

### Phase 2: The Council (Weeks 11-16)
- Multi-model council meta-agents implemented with deliberation protocol
- Primary lens + full awareness prompting strategy
- Resource allocation based on council decisions
- Experiment portfolio allocation (moonshot/core/micro)
- Multi-threaded research (multiple directions being pursued in parallel)
- Taste function expanded with all signal categories
- Taste ground truth evaluation (convergence detection, backtesting, internal consistency)
- Kill switch mechanism with council recommendation + human final say

### Phase 3: Self-Improvement (Weeks 17-24)
- Sandbox environment for testing self-modifications
- Self-improvement proposal → review → test → deploy pipeline
- Behavioral regression test suite
- Staged rollout and rollback mechanisms
- Human approval required for all self-improvements in this phase

### Phase 4: Platform & Externalization (Weeks 25+)
- Dashboard for internal team use (research feed, experiment monitor, council deliberations)
- Taste configuration UI
- Collaborative and supervised interaction modes
- Evaluate potential for multi-user external platform
- Billing and compute budget management (if externalized)
- Automated cost governance (once sufficient calibration data exists)

---

## 9. Open Questions & Decision Log

### Resolved (v1 Design Decisions)

1. **Taste function ground truth.** → Resolved. Three-tier approach: convergence detection (primary — track if community independently pursues directions the lab flagged), predictive backtesting (calibration — retroactive evaluation on historical papers), and internal consistency (always-on — track taste-to-outcome hit rate). See §4.3.

2. **Experiment scope control.** → Resolved. Portfolio allocation model: moonshots (10-20%), core research (60-70%), micro-experiments (10-20%). Quality enforced by Council regardless of tier. See §4.4.

3. **Knowledge accumulation vs. context limits.** → Resolved. Dual memory system: deep memory (full RAG archive) for specific queries + working memory manifest (Chronicler-maintained, periodically rewritten ~2-3k token summary) for always-present awareness. See §2.4.

4. **Multi-agent coordination.** → Resolved. Hierarchical planner/worker model (Council → Architects → Workers) with structured handoffs propagating information upward. Passive cross-agent knowledge sharing via the Discovery Board (append-only, fire-and-forget, no coordination overhead). See §2.3.

5. **Compute cost governance.** → Resolved for v1. Kill switch mechanism: experiment auto-pauses when cost-to-progress ratio looks bad → Council evaluates and makes recommendation → human researcher makes final call. This also generates calibration data for eventual automation. No hard automated budget caps in v1 (insufficient historical data to set meaningful thresholds).

### Deferred (Future Consideration)

6. **Publication ethics.** Deferred. The lab is internal R&D for v1 — outputs are proprietary research feeding back into the parent agent system, not academic publications. Authorship norms and AI-authored research questions become relevant only if/when the lab externalizes or produces work intended for peer review.

7. **Adversarial robustness of taste.** Deferred. With an internal lab, the risk of external actors gaming the taste function is low. The multi-model council's disagreement tracking will naturally surface blind spots. Formal adversarial probing can be added as a hardening measure once the taste function is mature enough to stress-test.

8. **Self-improvement convergence.** Deferred (long-term roadmap). Oscillation detection, cooldown periods, and convergence metrics are important but only become relevant after the self-improvement loop has been running for months. The human-in-the-loop approach for v1 (all self-improvements require human approval) provides a natural safety net. Engineering automated convergence safeguards is the last major feature on the roadmap.

---

## 10. Technical Stack (Proposed)

| Component | Technology | Rationale |
|---|---|---|
| Agent framework | LangGraph / custom orchestration | Need fine-grained control over agent state and routing |
| LLM backbone (agents) | Claude / Gemini / GPT / DeepSeek / Kimi (configurable per role) | Multi-model diversity for agents and council; different models assigned to different roles |
| Experiment execution | Modal (primary) + Docker containers on other providers | Serverless GPU scaling, isolation, reproducibility |
| Experiment tracking | MLflow or W&B (self-hosted) | Industry standard, structured logging |
| Knowledge base | Vector DB (Qdrant/Pinecone) + structured DB (Postgres) | Semantic search + relational queries |
| Paper ingestion | Arxiv API + Semantic Scholar API | Coverage + citation data |
| Dashboard | Next.js / React | Modern, real-time capable |
| Compute orchestration | Custom provider abstraction + Kubernetes | Multi-provider scheduling |
| Self-improvement sandbox | Containerized staging environment | Safe testing of modifications |

---

## Appendix A: Naming Candidates

TBD — see prior exploration of Marathon-inspired names (Weaveform, ONI, Rampant, etc.)

---

*This is a living document. Last updated: March 2026.*
*Created as part of the Automated AI/ML Research Lab project — internal R&D engine for the universal agent system.*
