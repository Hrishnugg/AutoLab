ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;

ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'scout',
    'architect',
    'review',
    'council',
    'engineer_dispatch',
    'engineer_sync',
    'chronicler',
    'manifest_rebuild',
    'manifest_refresh',
    'discovery_sync',
    'web_discovery',
    'taste_backtest',
    'taste_convergence',
    'taste_internal_consistency',
    'scout_source_scan',
    'scout_corroborate',
    'scout_hydrate',
    'scout_merge',
    'strategic_council'
  ));

CREATE TABLE strategic_council_sessions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  session_kind TEXT NOT NULL CHECK (session_kind IN ('thread_review', 'portfolio_review')),
  scope_kind TEXT NOT NULL CHECK (scope_kind IN ('thread', 'portfolio')),
  scope_ref UUID,
  trigger_kind TEXT NOT NULL DEFAULT 'manual' CHECK (trigger_kind IN ('manual', 'background', 'thread_created', 'report_published', 'experiment_transition', 'human_override')),
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'under_review', 'resolved', 'human_gate_required', 'blocked_configuration', 'dismissed', 'failed')),
  current_round INT NOT NULL DEFAULT 0,
  summary TEXT NOT NULL DEFAULT '',
  evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
  final_recommendation TEXT NOT NULL DEFAULT '',
  resolved_by TEXT NOT NULL DEFAULT '',
  auto_applied_actions JSONB NOT NULL DEFAULT '{}'::jsonb,
  human_gate_actions JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  finished_at TIMESTAMPTZ
);

CREATE TRIGGER trg_strategic_council_sessions_updated_at
BEFORE UPDATE ON strategic_council_sessions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_strategic_council_sessions_status_created_at
  ON strategic_council_sessions (status, created_at DESC);

CREATE INDEX idx_strategic_council_sessions_scope_created_at
  ON strategic_council_sessions (scope_kind, scope_ref, created_at DESC);

CREATE TABLE strategic_council_votes (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  session_id UUID NOT NULL REFERENCES strategic_council_sessions(id) ON DELETE CASCADE,
  round INT NOT NULL DEFAULT 1,
  seat_role TEXT NOT NULL,
  model_provider TEXT NOT NULL,
  model_name TEXT NOT NULL DEFAULT '',
  primary_axis TEXT NOT NULL DEFAULT '',
  axis_scores JSONB NOT NULL DEFAULT '{}'::jsonb,
  recommendation TEXT NOT NULL DEFAULT '',
  confidence NUMERIC(6,3) NOT NULL DEFAULT 0,
  reasoning JSONB NOT NULL DEFAULT '{}'::jsonb,
  hard_veto BOOLEAN NOT NULL DEFAULT FALSE,
  cross_axis_tensions JSONB NOT NULL DEFAULT '[]'::jsonb,
  action_proposal JSONB NOT NULL DEFAULT '{}'::jsonb,
  llm_run_id UUID REFERENCES llm_runs(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_strategic_council_votes_updated_at
BEFORE UPDATE ON strategic_council_votes
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE UNIQUE INDEX idx_strategic_council_votes_unique
  ON strategic_council_votes (session_id, round, seat_role, model_provider, model_name);

CREATE INDEX idx_strategic_council_votes_session_round
  ON strategic_council_votes (session_id, round, created_at DESC);

CREATE TABLE thread_allocations (
  thread_id UUID PRIMARY KEY REFERENCES research_threads(id) ON DELETE CASCADE,
  portfolio_tier TEXT NOT NULL DEFAULT 'core' CHECK (portfolio_tier IN ('moonshot', 'core', 'micro')),
  queue_priority INT NOT NULL DEFAULT 50,
  dispatch_policy TEXT NOT NULL DEFAULT 'eligible' CHECK (dispatch_policy IN ('eligible', 'hold')),
  target_budget_cents BIGINT NOT NULL DEFAULT 0,
  max_parallel_experiments INT NOT NULL DEFAULT 1,
  decision_source_session_id UUID REFERENCES strategic_council_sessions(id) ON DELETE SET NULL,
  rationale TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_thread_allocations_updated_at
BEFORE UPDATE ON thread_allocations
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_thread_allocations_dispatch_priority
  ON thread_allocations (dispatch_policy, queue_priority DESC, portfolio_tier);

CREATE TABLE portfolio_policies (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  version INT NOT NULL,
  active BOOLEAN NOT NULL DEFAULT TRUE,
  moonshot_target_pct INT NOT NULL DEFAULT 15,
  core_target_pct INT NOT NULL DEFAULT 65,
  micro_target_pct INT NOT NULL DEFAULT 20,
  min_active_moonshots INT NOT NULL DEFAULT 1,
  tier_defaults JSONB NOT NULL DEFAULT '{}'::jsonb,
  rationale TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_portfolio_policies_updated_at
BEFORE UPDATE ON portfolio_policies
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE UNIQUE INDEX idx_portfolio_policies_single_active
  ON portfolio_policies (active)
  WHERE active;

CREATE INDEX idx_portfolio_policies_created_at
  ON portfolio_policies (created_at DESC);

INSERT INTO portfolio_policies (
  version,
  active,
  moonshot_target_pct,
  core_target_pct,
  micro_target_pct,
  min_active_moonshots,
  tier_defaults,
  rationale
) VALUES (
  1,
  TRUE,
  15,
  65,
  20,
  1,
  jsonb_build_object(
    'moonshot', jsonb_build_object('queue_priority', 90, 'dispatch_policy', 'eligible', 'target_budget_cents', 2000, 'max_parallel_experiments', 1),
    'core', jsonb_build_object('queue_priority', 70, 'dispatch_policy', 'eligible', 'target_budget_cents', 1200, 'max_parallel_experiments', 1),
    'micro', jsonb_build_object('queue_priority', 40, 'dispatch_policy', 'eligible', 'target_budget_cents', 500, 'max_parallel_experiments', 1)
  ),
  'Default strategic allocation policy'
)
ON CONFLICT DO NOTHING;
