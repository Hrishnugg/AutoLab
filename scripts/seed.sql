-- scripts/seed.sql
--
-- Dev-only seed: wipes operator-facing tables and populates representative
-- fixtures so every operator screen renders something meaningful.
--
-- Usage: make seed
-- Or:    psql "$DATABASE_URL" -f scripts/seed.sql
--
-- WARNING: this TRUNCATEs tables. Do not run against production.

BEGIN;

-- Nuke operator-visible tables in dependency-safe order (CASCADE handles FKs).
TRUNCATE
  llm_runs,
  workflow_runs,
  audit_events,
  reports,
  artifacts,
  experiment_runs,
  experiments,
  manifests,
  proposal_reviews,
  proposals,
  scout_findings,
  research_items,
  thread_allocations,
  thread_allocation_overrides,
  strategic_council_votes,
  strategic_council_sessions,
  discovery_direction_watches,
  discovery_tasks,
  discovery_batches,
  research_threads,
  taste_metric_snapshots,
  taste_score_versions,
  prompt_versions
RESTART IDENTITY CASCADE;

-- ── prompt_versions ────────────────────────────────────────────────────────
INSERT INTO prompt_versions (id, name, role, version, template, status)
VALUES
  ('11111111-1111-1111-1111-000000000001', 'scout-merge',     'scout',      'v2', 'You are a research scout...',     'active'),
  ('11111111-1111-1111-1111-000000000002', 'architect-plan',  'architect',  'v1', 'Design an experiment plan...',     'active'),
  ('11111111-1111-1111-1111-000000000003', 'reviewer-axis',   'reviewer',   'v1', 'Review along the specified axis...', 'active'),
  ('11111111-1111-1111-1111-000000000004', 'chronicler-sum',  'chronicler', 'v1', 'Summarize the thread...',         'active'),
  ('11111111-1111-1111-1111-000000000005', 'manifest-synth',  'manifest',   'v1', 'Synthesize the manifest...',      'active');

-- ── research_threads ───────────────────────────────────────────────────────
INSERT INTO research_threads (id, slug, title, goal, status, priority, domain, owner_kind, owner_ref)
VALUES
  ('22222222-2222-2222-2222-000000000001', 'moe-scaling',          'MoE Scaling Laws',                     'Reproduce Chinchilla scaling on Mixture-of-Experts',     'active', 80, 'ai_ml',     'architect', 'seed'),
  ('22222222-2222-2222-2222-000000000002', 'attention-routing',    'Attention-based Expert Routing',       'Replace hash-based gating with learned attention',       'active', 72, 'ai_ml',     'architect', 'seed'),
  ('22222222-2222-2222-2222-000000000003', 'vision-accessibility', 'Low-Vision Benchmarks for VLMs',       'Build cataract/macular benchmark suite',                 'active', 55, 'multimodal','architect', 'seed');

-- ── research_items ────────────────────────────────────────────────────────
INSERT INTO research_items (id, kind, source, external_id, title, summary, canonical_url, published_at, status, domain, canonical_key)
VALUES
  ('33333333-3333-3333-3333-000000000001', 'paper', 'arxiv',       '2604.11111', 'Scaling Laws for Modern MoE Architectures',    'Revisits Chinchilla laws on Mamba-2 and Griffin.',   'https://arxiv.org/abs/2604.11111', NOW()-INTERVAL '3 days', 'triaged',  'ai_ml',     'moe-scaling-laws'),
  ('33333333-3333-3333-3333-000000000002', 'paper', 'arxiv',       '2604.22222', 'Attention Routing in Sparse MoE',              'Learned cross-attention gating for expert selection.','https://arxiv.org/abs/2604.22222', NOW()-INTERVAL '2 days', 'threaded', 'ai_ml',     'attention-routing-moe'),
  ('33333333-3333-3333-3333-000000000003', 'paper', 'arxiv',       '2604.33333', 'Per-Scale Auxiliary Loss Scaling',             'Load balancing for sparse MoE above 32 experts.',    'https://arxiv.org/abs/2604.33333', NOW()-INTERVAL '1 day',  'triaged',  'ai_ml',     'auxiliary-loss-scaling'),
  ('33333333-3333-3333-3333-000000000004', 'paper', 'arxiv',       '2604.44444', 'Low-Vision Benchmarks for VLMs',               'Benchmarks accessible VLM performance.',             'https://arxiv.org/abs/2604.44444', NOW()-INTERVAL '4 days', 'triaged',  'multimodal','low-vision-vlm'),
  ('33333333-3333-3333-3333-000000000005', 'repo',  'github',      'acme/moe-eval',  'MoE Evaluation Harness',                      'Open-source MoE benchmark toolkit.',                 'https://github.com/acme/moe-eval',  NOW()-INTERVAL '6 days', 'ingested', 'ai_ml',     'moe-eval-harness'),
  ('33333333-3333-3333-3333-000000000006', 'paper', 'arxiv',       '2604.55555', 'Dynamic Expert Pruning',                       'Prune sparse experts at inference time.',            'https://arxiv.org/abs/2604.55555', NOW()-INTERVAL '5 days', 'threaded', 'ai_ml',     'dynamic-expert-pruning'),
  ('33333333-3333-3333-3333-000000000007', 'paper', 'arxiv',       '2604.66666', 'Gradient-Free Routing via Bandits',            'Bandit-based routing for MoE.',                      'https://arxiv.org/abs/2604.66666', NOW()-INTERVAL '2 days', 'triaged',  'ai_ml',     'bandit-routing-moe'),
  ('33333333-3333-3333-3333-000000000008', 'paper', 'arxiv',       '2604.77777', 'Token-Level Load Balancing Constraints',       'Hard constraints vs soft auxiliary losses.',         'https://arxiv.org/abs/2604.77777', NOW()-INTERVAL '1 day',  'triaged',  'ai_ml',     'token-load-balancing'),
  ('33333333-3333-3333-3333-000000000009', 'paper', 'arxiv',       '2604.88888', 'Sparse Upcycling for Dense Pretrained Models', 'Convert dense models to sparse MoE.',                'https://arxiv.org/abs/2604.88888', NOW()-INTERVAL '3 days', 'archived', 'ai_ml',     'sparse-upcycling'),
  ('33333333-3333-3333-3333-00000000000a', 'paper', 'huggingface', 'vlm-access',     'Accessible VLM Suite',                        'Low-vision VLM benchmark collection.',               'https://huggingface.co/vlm-access',  NOW()-INTERVAL '7 days', 'triaged',  'multimodal','accessible-vlm-suite');

-- ── scout_findings (1 merged__all per item) ───────────────────────────────
INSERT INTO scout_findings (research_item_id, scout_key, scout_label, recommendation, relevance_score, novelty_score, urgency_score, confidence, rationale)
VALUES
  ('33333333-3333-3333-3333-000000000001', 'merged__all', 'merged',     'propose',   88.00, 72.00, 65.00, 88.00, 'Strong reproduction candidate.'),
  ('33333333-3333-3333-3333-000000000002', 'merged__all', 'merged',     'hydrate',   82.00, 78.00, 70.00, 82.00, 'Worth hydrating; novel gating.'),
  ('33333333-3333-3333-3333-000000000003', 'merged__all', 'merged',     'watch',     68.00, 58.00, 62.00, 71.00, 'Moderate signal; monitor.'),
  ('33333333-3333-3333-3333-000000000004', 'merged__all', 'merged',     'propose',   90.00, 85.00, 70.00, 90.00, 'Benchmark gap is real.'),
  ('33333333-3333-3333-3333-000000000005', 'merged__all', 'merged',     'watch',     60.00, 45.00, 50.00, 55.00, 'Toolkit, not novel research.'),
  ('33333333-3333-3333-3333-000000000006', 'merged__all', 'merged',     'propose',   79.00, 70.00, 68.00, 80.00, 'Inference speedup is operational.'),
  ('33333333-3333-3333-3333-000000000007', 'merged__all', 'merged',     'propose',   84.00, 78.00, 65.00, 86.00, 'Novel bandit framing.'),
  ('33333333-3333-3333-3333-000000000008', 'merged__all', 'merged',     'watch',     52.00, 30.00, 45.00, 55.00, 'Narrow ablation.'),
  ('33333333-3333-3333-3333-000000000009', 'merged__all', 'merged',     'archive',   42.00, 25.00, 30.00, 60.00, 'Superseded by newer work.'),
  ('33333333-3333-3333-3333-00000000000a', 'merged__all', 'merged',     'propose',   91.00, 82.00, 72.00, 92.00, 'Accessibility angle is distinctive.');

-- ── manifests ──────────────────────────────────────────────────────────────
INSERT INTO manifests (id, thread_id, scope, version, status, summary, storage_uri)
VALUES
  ('44444444-4444-4444-4444-000000000001', NULL,                                     'global', 1, 'published', 'Global manifest summarizing 10 linked records.',       'file://.data/manifests/global-v1.json'),
  ('44444444-4444-4444-4444-000000000002', '22222222-2222-2222-2222-000000000001',   'thread', 1, 'published', 'MoE Scaling thread: 4 linked records.',                 'file://.data/manifests/moe-scaling-v1.json'),
  ('44444444-4444-4444-4444-000000000003', '22222222-2222-2222-2222-000000000002',   'thread', 1, 'published', 'Attention Routing thread: 3 linked records.',           'file://.data/manifests/attention-routing-v1.json');

UPDATE research_threads SET current_manifest_id='44444444-4444-4444-4444-000000000002' WHERE id='22222222-2222-2222-2222-000000000001';
UPDATE research_threads SET current_manifest_id='44444444-4444-4444-4444-000000000003' WHERE id='22222222-2222-2222-2222-000000000002';

-- ── proposals ──────────────────────────────────────────────────────────────
INSERT INTO proposals (id, thread_id, source_research_item_id, title, summary, hypothesis, status, current_manifest_id)
VALUES
  ('55555555-5555-5555-5555-000000000001', '22222222-2222-2222-2222-000000000001', '33333333-3333-3333-3333-000000000001', 'Reproduce MoE scaling on modern architectures',     'Replicate Chinchilla findings on Mamba-2.',   'Compute-optimal ratios differ at >32 experts.',                'approved',         '44444444-4444-4444-4444-000000000002'),
  ('55555555-5555-5555-5555-000000000002', '22222222-2222-2222-2222-000000000002', '33333333-3333-3333-3333-000000000002', 'Attention routing baseline for 8-expert MoE',       'Compare attention vs hash gating.',           'Attention routing improves quality at equal FLOPs.',           'under_review',     '44444444-4444-4444-4444-000000000003'),
  ('55555555-5555-5555-5555-000000000003', '22222222-2222-2222-2222-000000000001', '33333333-3333-3333-3333-000000000003', 'Per-scale auxiliary loss ablation',                 'Sweep aux-loss weight across scales.',        'Optimal aux-loss weight scales with expert count.',            'council_required', NULL),
  ('55555555-5555-5555-5555-000000000004', '22222222-2222-2222-2222-000000000003', '33333333-3333-3333-3333-000000000004', 'Low-vision VLM benchmark run',                      'Evaluate 3 VLMs on accessibility suite.',     'Current VLMs fail on cataract/macular simulations.',           'under_review',     NULL),
  ('55555555-5555-5555-5555-000000000005', '22222222-2222-2222-2222-000000000002', '33333333-3333-3333-3333-000000000007', 'Bandit-based expert routing',                       'Replace learned gating with contextual bandit.','Bandits match learned gating with less compute.',              'rejected',         NULL);

-- ── proposal_reviews (2 per active proposal) ──────────────────────────────
INSERT INTO proposal_reviews (proposal_id, reviewer_role, model_provider, model_name, primary_axis, scores, recommendation, reasoning)
VALUES
  ('55555555-5555-5555-5555-000000000001', 'reviewer', 'openai',    'gpt-5.4',        'feasibility',   '{"confidence": 0.85, "score": 0.78}'::jsonb, 'approve', '{"summary": "Strong plan, clear baseline."}'::jsonb),
  ('55555555-5555-5555-5555-000000000001', 'reviewer', 'anthropic', 'claude-opus-4',  'novelty',       '{"confidence": 0.72, "score": 0.65}'::jsonb, 'approve', '{"summary": "Incremental but useful."}'::jsonb),
  ('55555555-5555-5555-5555-000000000002', 'reviewer', 'openai',    'gpt-5.4',        'feasibility',   '{"confidence": 0.68, "score": 0.70}'::jsonb, 'revise',  '{"summary": "Baseline protocol needs tightening."}'::jsonb),
  ('55555555-5555-5555-5555-000000000002', 'reviewer', 'google',    'gemini-2.5-pro', 'strategic_fit', '{"confidence": 0.81, "score": 0.75}'::jsonb, 'approve', '{"summary": "Fits portfolio direction."}'::jsonb),
  ('55555555-5555-5555-5555-000000000003', 'reviewer', 'openai',    'gpt-5.4',        'novelty',       '{"confidence": 0.62, "score": 0.58}'::jsonb, 'revise',  '{"summary": "Needs a sharper extension angle."}'::jsonb),
  ('55555555-5555-5555-5555-000000000004', 'reviewer', 'anthropic', 'claude-opus-4',  'feasibility',   '{"confidence": 0.88, "score": 0.82}'::jsonb, 'approve', '{"summary": "Tractable eval."}'::jsonb);

-- ── experiments ────────────────────────────────────────────────────────────
INSERT INTO experiments (id, proposal_id, thread_id, name, objective, template_name, status, budget_cents)
VALUES
  ('66666666-6666-6666-6666-000000000001', '55555555-5555-5555-5555-000000000001', '22222222-2222-2222-2222-000000000001', 'moe-scaling-reproduce-v1', 'Reproduce 8-expert scaling law',     'pytorch-ddp', 'succeeded', 5000),
  ('66666666-6666-6666-6666-000000000002', '55555555-5555-5555-5555-000000000002', '22222222-2222-2222-2222-000000000002', 'attention-routing-v1',    'Attention gating baseline',           'pytorch-ddp', 'running',   4500),
  ('66666666-6666-6666-6666-000000000003', '55555555-5555-5555-5555-000000000001', '22222222-2222-2222-2222-000000000001', 'moe-scaling-extend-v1',   'Extend baseline to 16 experts',       'pytorch-ddp', 'queued',    4000),
  ('66666666-6666-6666-6666-000000000004', '55555555-5555-5555-5555-000000000004', '22222222-2222-2222-2222-000000000003', 'vlm-access-eval-v1',      'Run accessibility suite on 3 VLMs',   'pytorch-ddp', 'failed',    2000);

-- ── experiment_runs ────────────────────────────────────────────────────────
INSERT INTO experiment_runs (id, experiment_id, provider_name, provider_run_id, status, cost_cents, started_at, finished_at, failure_summary, failure_class, failure_stage, retryable, recommended_operator_action)
VALUES
  ('77777777-7777-7777-7777-000000000001', '66666666-6666-6666-6666-000000000001', 'modal',         'modal-run-001', 'succeeded', 4850, NOW()-INTERVAL '3 hours',   NOW()-INTERVAL '1 hour', '',                                  '',                  '',           FALSE, ''),
  -- Run 002 stays in 'running' state with a fake modal sandbox id. The first
  -- engineer.Sync after `make seed` will see the provider return
  -- ErrProviderRunNotFound and mark the run failed with
  -- failure_class="provider_run_expired". This exercises the graceful
  -- lost-sandbox path (added in round 4) rather than erroring out.
  ('77777777-7777-7777-7777-000000000002', '66666666-6666-6666-6666-000000000002', 'modal',         'modal-run-002', 'running',   1200, NOW()-INTERVAL '30 minutes',NULL,                    '',                                  '',                  '',           FALSE, ''),
  ('77777777-7777-7777-7777-000000000003', '66666666-6666-6666-6666-000000000003', 'modal',         '',              'queued',    0,    NULL,                       NULL,                    '',                                  '',                  '',           FALSE, ''),
  ('77777777-7777-7777-7777-000000000004', '66666666-6666-6666-6666-000000000004', 'local_python',  'local-run-004', 'failed',    1950, NOW()-INTERVAL '2 hours',   NOW()-INTERVAL '90 minutes','OOM at 64-expert run',           'out_of_memory',     'execution',  TRUE,  'reduce_batch_size_and_retry');

-- ── workflow_runs ──────────────────────────────────────────────────────────
INSERT INTO workflow_runs (id, workflow_kind, target_kind, target_id, status, attempt, started_at, finished_at, failure_class, failure_stage, retryable, recommended_operator_action)
VALUES
  ('88888888-8888-8888-8888-000000000001', 'scout',             'system',     NULL,                                      'succeeded', 1, NOW()-INTERVAL '6 hours', NOW()-INTERVAL '350 minutes', '',                '',           FALSE, ''),
  ('88888888-8888-8888-8888-000000000002', 'architect',         'thread',     '22222222-2222-2222-2222-000000000001',    'succeeded', 1, NOW()-INTERVAL '5 hours', NOW()-INTERVAL '290 minutes', '',                '',           FALSE, ''),
  ('88888888-8888-8888-8888-000000000003', 'review',            'proposal',   '55555555-5555-5555-5555-000000000002',    'succeeded', 1, NOW()-INTERVAL '4 hours', NOW()-INTERVAL '230 minutes', '',                '',           FALSE, ''),
  ('88888888-8888-8888-8888-000000000004', 'council',           'proposal',   '55555555-5555-5555-5555-000000000003',    'running',   1, NOW()-INTERVAL '5 minutes', NULL,                       '',                '',           FALSE, ''),
  ('88888888-8888-8888-8888-000000000005', 'engineer_dispatch', 'experiment', '66666666-6666-6666-6666-000000000002',    'succeeded', 1, NOW()-INTERVAL '45 minutes', NOW()-INTERVAL '44 minutes','',              '',           FALSE, ''),
  ('88888888-8888-8888-8888-000000000006', 'engineer_sync',     'experiment', '66666666-6666-6666-6666-000000000002',    'succeeded', 2, NOW()-INTERVAL '2 minutes', NOW()-INTERVAL '2 minutes', '',                '',           FALSE, ''),
  ('88888888-8888-8888-8888-000000000007', 'strategic_council', 'thread',     '22222222-2222-2222-2222-000000000001',    'failed',    1, NOW()-INTERVAL '2 hours', NOW()-INTERVAL '1 hour',    'timeout',         'governance', TRUE,  'inspect_logs_and_retry'),
  ('88888888-8888-8888-8888-000000000008', 'chronicler',        'thread',     '22222222-2222-2222-2222-000000000001',    'queued',    0, NULL,                       NULL,                       '',                '',           FALSE, '');

-- ── llm_runs ──────────────────────────────────────────────────────────────
INSERT INTO llm_runs (workflow_run_id, prompt_version_id, model_provider, model_name, input_tokens, output_tokens, latency_ms, status, created_at)
VALUES
  ('88888888-8888-8888-8888-000000000001', '11111111-1111-1111-1111-000000000001', 'openai',    'gpt-5.4',        2400,  980,  4500, 'succeeded', NOW()-INTERVAL '6 hours'),
  ('88888888-8888-8888-8888-000000000001', '11111111-1111-1111-1111-000000000001', 'openai',    'gpt-5.4',        2100,  720,  3800, 'succeeded', NOW()-INTERVAL '6 hours'),
  ('88888888-8888-8888-8888-000000000002', '11111111-1111-1111-1111-000000000002', 'openai',    'gpt-5.4',        5600, 1800,  8200, 'succeeded', NOW()-INTERVAL '5 hours'),
  ('88888888-8888-8888-8888-000000000002', '11111111-1111-1111-1111-000000000002', 'anthropic', 'claude-opus-4',  5400, 1650,  7800, 'succeeded', NOW()-INTERVAL '5 hours'),
  ('88888888-8888-8888-8888-000000000003', '11111111-1111-1111-1111-000000000003', 'openai',    'gpt-5.4',        4200, 1100,  5400, 'succeeded', NOW()-INTERVAL '4 hours'),
  ('88888888-8888-8888-8888-000000000003', '11111111-1111-1111-1111-000000000003', 'google',    'gemini-2.5-pro', 4100, 1050,  5100, 'succeeded', NOW()-INTERVAL '4 hours'),
  ('88888888-8888-8888-8888-000000000004', '11111111-1111-1111-1111-000000000003', 'openai',    'gpt-5.4',        3800,  950,  4700, 'succeeded', NOW()-INTERVAL '5 minutes'),
  ('88888888-8888-8888-8888-000000000007', '11111111-1111-1111-1111-000000000002', 'openai',    'gpt-5.4',           0,    0, 30000, 'failed',    NOW()-INTERVAL '2 hours'),
  ('88888888-8888-8888-8888-000000000007', '11111111-1111-1111-1111-000000000002', 'anthropic', 'claude-opus-4',  3200,    0, 25000, 'failed',    NOW()-INTERVAL '2 hours'),
  (NULL,                                   '11111111-1111-1111-1111-000000000004', 'openai',    'gpt-5.4',        1800,  640,  3200, 'succeeded', NOW()-INTERVAL '3 hours'),
  (NULL,                                   '11111111-1111-1111-1111-000000000004', 'openai',    'gpt-5.4',        1900,  680,  3400, 'succeeded', NOW()-INTERVAL '3 hours'),
  (NULL,                                   '11111111-1111-1111-1111-000000000005', 'openai',    'gpt-5.4',        2800, 1200,  5500, 'succeeded', NOW()-INTERVAL '2 hours'),
  (NULL,                                   '11111111-1111-1111-1111-000000000005', 'openai',    'gpt-5.4',        2750, 1150,  5300, 'succeeded', NOW()-INTERVAL '90 minutes'),
  (NULL,                                   '11111111-1111-1111-1111-000000000001', 'openai',    'gpt-5.4',        2200,  850,  3900, 'succeeded', NOW()-INTERVAL '1 hour'),
  (NULL,                                   '11111111-1111-1111-1111-000000000001', 'openai',    'gpt-5.4',        2300,  890,  4100, 'succeeded', NOW()-INTERVAL '30 minutes');

-- ── reports ────────────────────────────────────────────────────────────────
INSERT INTO reports (thread_id, proposal_id, experiment_id, title, summary, storage_uri, status)
VALUES
  ('22222222-2222-2222-2222-000000000001', '55555555-5555-5555-5555-000000000001', '66666666-6666-6666-6666-000000000001', 'MoE Scaling Reproduction — baseline confirmed',       'Baseline scaling law holds at 8 experts.',          'file://.data/reports/moe-scaling-v1.md',     'published'),
  ('22222222-2222-2222-2222-000000000002', '55555555-5555-5555-5555-000000000002', NULL,                                   'Attention routing v1 — in progress',                  'Early results suggest a 2x sample efficiency gain.', 'file://.data/reports/attention-routing-v0.md', 'draft');

-- ── audit_events ──────────────────────────────────────────────────────────
INSERT INTO audit_events (actor_kind, actor_ref, event_type, target_kind, target_id, payload, created_at)
VALUES
  ('workflow', 'scout',          'research_items.triaged',       'system',     NULL,                                    '{"count": 10}'::jsonb,                                                       NOW()-INTERVAL '6 hours'),
  ('workflow', 'architect',      'thread.plan_generated',        'thread',     '22222222-2222-2222-2222-000000000001',  '{"proposals_created": 2}'::jsonb,                                            NOW()-INTERVAL '5 hours'),
  ('workflow', 'reviewer',       'proposal.reviewed',            'proposal',   '55555555-5555-5555-5555-000000000002',  '{"recommendation": "revise", "axis": "feasibility"}'::jsonb,                 NOW()-INTERVAL '4 hours'),
  ('human',    'operator-ui',    'proposal.approved',            'proposal',   '55555555-5555-5555-5555-000000000001',  '{"summary": "baseline plan is clean"}'::jsonb,                               NOW()-INTERVAL '3 hours'),
  ('system',   'engineer',       'experiment.dispatched',        'experiment', '66666666-6666-6666-6666-000000000002',  '{"provider": "modal", "budget_cents": 4500}'::jsonb,                         NOW()-INTERVAL '45 minutes'),
  ('provider', 'modal',          'experiment.started',           'experiment', '66666666-6666-6666-6666-000000000002',  '{"sandbox_id": "modal-run-002"}'::jsonb,                                     NOW()-INTERVAL '30 minutes'),
  ('provider', 'local_python',   'experiment.failed',            'experiment', '66666666-6666-6666-6666-000000000004',  '{"reason": "out_of_memory", "stage": "execution"}'::jsonb,                   NOW()-INTERVAL '90 minutes'),
  ('human',    'operator-ui',    'allocation.override.applied',  'thread',     '22222222-2222-2222-2222-000000000001',  '{"effective_allocation": {"tier": "moonshot", "budget_cents": 4500}, "rationale": "push for Chinchilla repro"}'::jsonb, NOW()-INTERVAL '2 hours'),
  ('workflow', 'strategic',      'strategic_session.timed_out',  'thread',     '22222222-2222-2222-2222-000000000001',  '{"duration_s": 120, "reason": "provider_timeout"}'::jsonb,                   NOW()-INTERVAL '2 hours'),
  ('workflow', 'chronicler',     'report.drafted',               'thread',     '22222222-2222-2222-2222-000000000002',  '{"report_title": "Attention routing v1 \u2014 in progress"}'::jsonb,          NOW()-INTERVAL '1 hour');

-- ── taste_score_versions (for taste_metric_snapshots FK) ──────────────────
INSERT INTO taste_score_versions (id, name, description, status)
VALUES
  ('aaaaaaaa-aaaa-aaaa-aaaa-000000000001', 'scout-v2', 'Seeded dev version of the scout taste model.', 'active');

-- ── taste_metric_snapshots ────────────────────────────────────────────────
INSERT INTO taste_metric_snapshots (id, version_id, metric_kind, window_label, payload)
VALUES
  ('bbbbbbbb-bbbb-bbbb-bbbb-000000000001', 'aaaaaaaa-aaaa-aaaa-aaaa-000000000001', 'portfolio', 'latest',
   '{"version_id": "aaaaaaaa-aaaa-aaaa-aaaa-000000000001", "top_threads": [{"thread_id": "22222222-2222-2222-2222-000000000001", "thread_slug": "moe-scaling", "thread_title": "MoE Scaling Laws", "quality_score": 0.72, "allocation_hint": {"summary": "Keep moonshot tier; budget holding.", "suggested_portfolio_tier": "moonshot", "recommended_queue_priority": 80, "recommended_target_budget_cents": 4500}}], "summary": {"seat_calibration_mae": 0.12, "overall_quality": 0.68}}'::jsonb),
  ('bbbbbbbb-bbbb-bbbb-bbbb-000000000002', 'aaaaaaaa-aaaa-aaaa-aaaa-000000000001', 'rollup', 'latest',
   '{"thread_id": "22222222-2222-2222-2222-000000000001", "quality_score": 0.72, "calibration_confidence": 0.65, "outcome_momentum": 0.48, "evidence_breadth": 0.55}'::jsonb);

-- ── discovery_batches (for discovery_tasks FK) ────────────────────────────
INSERT INTO discovery_batches (id, trigger_kind, status, root_filters, summary)
VALUES
  ('cccccccc-cccc-cccc-cccc-000000000001', 'background', 'succeeded',
   '{"topic_shards": ["ai_ml"], "sources": ["arxiv", "github", "huggingface"]}'::jsonb,
   '{"items_ingested": 10, "items_triaged": 10, "items_archived": 1}'::jsonb);

-- ── discovery_direction_watches ───────────────────────────────────────────
INSERT INTO discovery_direction_watches (direction_key, topic_shard, direction_summary, status, lead_research_item_id, lead_source, strongest_recommendation, strongest_score, strongest_confidence, predicted_horizon_days, merged_count, support_sources)
VALUES
  ('attention-routing-moe',  'ai_ml',     'Attention-based expert routing replacing hash-based gating in MoE architectures.', 'active',       '33333333-3333-3333-3333-000000000002', 'arxiv', 'propose', 0.88, 0.82, 14, 6, '["arxiv", "github"]'::jsonb),
  ('auxiliary-loss-scaling', 'ai_ml',     'Per-scale auxiliary loss tuning for load balancing in sparse MoE above 32 experts.', 'active',      '33333333-3333-3333-3333-000000000003', 'arxiv', 'hydrate', 0.82, 0.78, 21, 4, '["arxiv"]'::jsonb),
  ('vision-accessibility',   'multimodal','Low-vision benchmarks for VLMs; cataract/macular simulation gaps.',                  'cooling_off', '33333333-3333-3333-3333-000000000004', 'arxiv', 'watch',  0.71, 0.68, 30, 3, '["arxiv", "huggingface"]'::jsonb);

-- ── discovery_tasks ──────────────────────────────────────────────────────
INSERT INTO discovery_tasks (id, batch_id, task_kind, status, source, topic_shard, query, target_kind, direction_key, finished_at)
VALUES
  ('dddddddd-dddd-dddd-dddd-000000000001', 'cccccccc-cccc-cccc-cccc-000000000001', 'source_scan',      'succeeded', 'arxiv',       'ai_ml',     'expert routing attention mechanism',     'research_item', 'attention-routing-moe',  NOW()-INTERVAL '4 minutes'),
  ('dddddddd-dddd-dddd-dddd-000000000002', 'cccccccc-cccc-cccc-cccc-000000000001', 'corroborate',      'succeeded', 'openalex',    'ai_ml',     'load balancing auxiliary loss MoE',      'research_item', 'auxiliary-loss-scaling', NOW()-INTERVAL '6 minutes'),
  ('dddddddd-dddd-dddd-dddd-000000000003', 'cccccccc-cccc-cccc-cccc-000000000001', 'hydrate_paper',    'succeeded', 'arxiv',       'ai_ml',     '',                                       'research_item', 'attention-routing-moe',  NOW()-INTERVAL '12 minutes'),
  ('dddddddd-dddd-dddd-dddd-000000000004', 'cccccccc-cccc-cccc-cccc-000000000001', 'source_scan',      'failed',    'github',      'ml_systems','low vision VLM benchmark',               'research_item', 'vision-accessibility',   NOW()-INTERVAL '28 minutes'),
  ('dddddddd-dddd-dddd-dddd-000000000005', 'cccccccc-cccc-cccc-cccc-000000000001', 'merge_candidate',  'queued',    'huggingface', 'ai_ml',     '',                                       'research_item', 'attention-routing-moe',  NULL);

-- ── strategic_council_sessions ───────────────────────────────────────────
INSERT INTO strategic_council_sessions (id, session_kind, scope_kind, scope_ref, trigger_kind, status, current_round, summary, final_recommendation, resolved_by, evidence, auto_applied_actions, human_gate_actions, finished_at)
VALUES
  ('eeeeeeee-eeee-eeee-eeee-000000000001', 'thread_review', 'thread', '22222222-2222-2222-2222-000000000001', 'background', 'resolved', 1,
   'Thread shows strong progress with validated attention routing baseline. Maintaining moonshot tier.',
   'maintain', 'strategic_council_runner',
   '{"recommendation_counts": {"approve": 4, "revise": 1, "reject": 0}, "average_score": 0.78, "average_confidence": 0.82, "seat_providers": ["openai", "anthropic", "google", "deepseek", "moonshot"], "round_count": 1}'::jsonb,
   '{"dispatch_policy": "eligible", "lifecycle_action": ""}'::jsonb,
   '{"dispatch_policy": "eligible", "lifecycle_action": ""}'::jsonb,
   NOW()-INTERVAL '2 hours');

-- ── strategic_council_votes (5 seats) ────────────────────────────────────
INSERT INTO strategic_council_votes (session_id, round, seat_role, model_provider, model_name, primary_axis, recommendation, confidence, axis_scores, reasoning)
VALUES
  ('eeeeeeee-eeee-eeee-eeee-000000000001', 1, 'Resource Efficiency',  'openai',    'gpt-5.4',         'resource_efficiency', 'approve', 0.88, '{"resource_efficiency": 0.82, "strategic_alignment": 0.74}'::jsonb, '{"summary": "Baseline cost profile is well within moonshot envelope."}'::jsonb),
  ('eeeeeeee-eeee-eeee-eeee-000000000001', 1, 'Scientific Rigor',     'anthropic', 'claude-opus-4',   'scientific_rigor',    'approve', 0.82, '{"scientific_rigor": 0.80, "novelty_impact": 0.68}'::jsonb,        '{"summary": "Reproduction plan is tight; baseline is clean."}'::jsonb),
  ('eeeeeeee-eeee-eeee-eeee-000000000001', 1, 'Strategic Alignment',  'google',    'gemini-2.5-pro',  'strategic_alignment', 'revise',  0.71, '{"strategic_alignment": 0.62, "implementation_risk": 0.55}'::jsonb,'{"summary": "Consider sharpening the extension angle before escalation."}'::jsonb),
  ('eeeeeeee-eeee-eeee-eeee-000000000001', 1, 'Novelty Impact',       'deepseek',  'deepseek-v3',     'novelty_impact',      'approve', 0.79, '{"novelty_impact": 0.76, "scientific_rigor": 0.72}'::jsonb,        '{"summary": "Novel gating angle gives meaningful differentiation."}'::jsonb),
  ('eeeeeeee-eeee-eeee-eeee-000000000001', 1, 'Implementation Risk',  'moonshot',  'kimi-k2',         'implementation_risk', 'approve', 0.85, '{"implementation_risk": 0.78, "resource_efficiency": 0.73}'::jsonb,'{"summary": "Execution plan is tractable on current infra."}'::jsonb);

-- ── thread_allocations (auto-applied by the strategic session) ───────────
INSERT INTO thread_allocations (thread_id, portfolio_tier, queue_priority, dispatch_policy, target_budget_cents, max_parallel_experiments, decision_source_session_id, rationale)
VALUES
  ('22222222-2222-2222-2222-000000000001', 'moonshot', 82, 'eligible', 4500, 3, 'eeeeeeee-eeee-eeee-eeee-000000000001', 'Moonshot tier; attention routing baseline validated.'),
  ('22222222-2222-2222-2222-000000000002', 'core',     68, 'eligible', 3000, 2, NULL, 'Core tier; active exploration.'),
  ('22222222-2222-2222-2222-000000000003', 'micro',    35, 'hold',     1500, 1, NULL, 'Micro tier; on hold pending accessibility suite expansion.');

-- ── thread_allocation_overrides (visible `Clear` in the /council UI) ─────
INSERT INTO thread_allocation_overrides (thread_id, portfolio_tier, queue_priority, dispatch_policy, target_budget_cents, max_parallel_experiments, rationale, created_by, updated_by)
VALUES
  ('22222222-2222-2222-2222-000000000001', 'moonshot', 82, 'eligible', 4500, 3, 'Operator override: push for Chinchilla repro before end of quarter.', 'operator-ui', 'operator-ui');

-- ── artifacts ────────────────────────────────────────────────────────────
INSERT INTO artifacts (owner_kind, owner_id, artifact_kind, storage_uri, content_type, checksum, size_bytes, metadata)
VALUES
  ('research_item',  '33333333-3333-3333-3333-000000000001', 'source_pdf',         'file://.data/artifacts/seed/chinchilla-moe.pdf',    'application/pdf',  'sha256:aa11',  1_248_000, '{"pages": 24}'::jsonb),
  ('research_item',  '33333333-3333-3333-3333-000000000004', 'source_pdf',         'file://.data/artifacts/seed/low-vision-vlm.pdf',    'application/pdf',  'sha256:aa22',    950_000, '{"pages": 18}'::jsonb),
  ('experiment_run', '77777777-7777-7777-7777-000000000001', 'workspace_manifest', 'file://.data/artifacts/seed/moe-run-001.json',       'application/json', 'sha256:bb11',     14_322, '{"run_id": "77777777-7777-7777-7777-000000000001"}'::jsonb),
  ('experiment_run', '77777777-7777-7777-7777-000000000004', 'workspace_manifest', 'file://.data/artifacts/seed/vlm-run-004.json',       'application/json', 'sha256:bb22',     12_118, '{"run_id": "77777777-7777-7777-7777-000000000004"}'::jsonb),
  ('manifest',       '44444444-4444-4444-4444-000000000001', 'manifest',           'file://.data/artifacts/seed/global-manifest-v1.md', 'text/markdown',    'sha256:cc11',     42_900, '{"scope": "global"}'::jsonb);

COMMIT;

\echo 'Seed complete. Counts:'
SELECT 'research_items' AS table, COUNT(*) FROM research_items
UNION ALL SELECT 'scout_findings',              COUNT(*) FROM scout_findings
UNION ALL SELECT 'research_threads',            COUNT(*) FROM research_threads
UNION ALL SELECT 'proposals',                   COUNT(*) FROM proposals
UNION ALL SELECT 'proposal_reviews',            COUNT(*) FROM proposal_reviews
UNION ALL SELECT 'experiments',                 COUNT(*) FROM experiments
UNION ALL SELECT 'experiment_runs',             COUNT(*) FROM experiment_runs
UNION ALL SELECT 'manifests',                   COUNT(*) FROM manifests
UNION ALL SELECT 'workflow_runs',               COUNT(*) FROM workflow_runs
UNION ALL SELECT 'llm_runs',                    COUNT(*) FROM llm_runs
UNION ALL SELECT 'reports',                     COUNT(*) FROM reports
UNION ALL SELECT 'audit_events',                COUNT(*) FROM audit_events
UNION ALL SELECT 'prompt_versions',             COUNT(*) FROM prompt_versions
UNION ALL SELECT 'artifacts',                   COUNT(*) FROM artifacts
UNION ALL SELECT 'discovery_batches',           COUNT(*) FROM discovery_batches
UNION ALL SELECT 'discovery_tasks',             COUNT(*) FROM discovery_tasks
UNION ALL SELECT 'discovery_direction_watches', COUNT(*) FROM discovery_direction_watches
UNION ALL SELECT 'strategic_council_sessions',  COUNT(*) FROM strategic_council_sessions
UNION ALL SELECT 'strategic_council_votes',     COUNT(*) FROM strategic_council_votes
UNION ALL SELECT 'thread_allocations',          COUNT(*) FROM thread_allocations
UNION ALL SELECT 'thread_allocation_overrides', COUNT(*) FROM thread_allocation_overrides
UNION ALL SELECT 'taste_score_versions',        COUNT(*) FROM taste_score_versions
UNION ALL SELECT 'taste_metric_snapshots',      COUNT(*) FROM taste_metric_snapshots
ORDER BY 1;
