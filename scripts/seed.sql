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
  experiment_runs,
  experiments,
  manifests,
  proposal_reviews,
  proposals,
  scout_findings,
  research_items,
  research_threads,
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
  -- Run 002 is seeded as 'succeeded' (not 'running') so engineer.Sync doesn't
  -- pick it up against the mock modal provider which has no sandbox for the
  -- fake 'modal-run-002' ID. To stress-test sync against real compute, set
  -- status back to 'running' and stand up a matching modal sandbox.
  ('77777777-7777-7777-7777-000000000002', '66666666-6666-6666-6666-000000000002', 'modal',         'modal-run-002', 'succeeded', 3200, NOW()-INTERVAL '30 minutes',NOW()-INTERVAL '5 minutes','',                                  '',                  '',           FALSE, ''),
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

COMMIT;

\echo 'Seed complete. Counts:'
SELECT 'research_items' AS table, COUNT(*) FROM research_items
UNION ALL SELECT 'scout_findings',   COUNT(*) FROM scout_findings
UNION ALL SELECT 'research_threads', COUNT(*) FROM research_threads
UNION ALL SELECT 'proposals',        COUNT(*) FROM proposals
UNION ALL SELECT 'proposal_reviews', COUNT(*) FROM proposal_reviews
UNION ALL SELECT 'experiments',      COUNT(*) FROM experiments
UNION ALL SELECT 'experiment_runs',  COUNT(*) FROM experiment_runs
UNION ALL SELECT 'manifests',        COUNT(*) FROM manifests
UNION ALL SELECT 'workflow_runs',    COUNT(*) FROM workflow_runs
UNION ALL SELECT 'llm_runs',         COUNT(*) FROM llm_runs
UNION ALL SELECT 'reports',          COUNT(*) FROM reports
UNION ALL SELECT 'audit_events',     COUNT(*) FROM audit_events
UNION ALL SELECT 'prompt_versions',  COUNT(*) FROM prompt_versions
ORDER BY 1;
