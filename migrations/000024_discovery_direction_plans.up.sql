CREATE TABLE discovery_direction_plans (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  direction_key TEXT NOT NULL REFERENCES discovery_direction_watches(direction_key) ON DELETE CASCADE,
  topic_shard TEXT NOT NULL DEFAULT '',
  plan_mode TEXT NOT NULL DEFAULT 'hybrid',
  planner_summary TEXT NOT NULL DEFAULT '',
  planner_status TEXT NOT NULL DEFAULT 'planned',
  prompt_version_id UUID REFERENCES prompt_versions(id) ON DELETE SET NULL,
  llm_run_id UUID REFERENCES llm_runs(id) ON DELETE SET NULL,
  baseline_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb,
  generated_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb,
  selected_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_discovery_direction_plans_updated_at
BEFORE UPDATE ON discovery_direction_plans
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_discovery_direction_plans_direction_key_created_at
  ON discovery_direction_plans (direction_key, created_at DESC, updated_at DESC);

CREATE INDEX idx_discovery_direction_plans_topic_shard_created_at
  ON discovery_direction_plans (topic_shard, created_at DESC, updated_at DESC);

CREATE UNIQUE INDEX idx_discovery_direction_plans_llm_run_id
  ON discovery_direction_plans (llm_run_id)
  WHERE llm_run_id IS NOT NULL;

CREATE TABLE discovery_direction_plan_candidates (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  plan_id UUID NOT NULL REFERENCES discovery_direction_plans(id) ON DELETE CASCADE,
  source TEXT NOT NULL DEFAULT '',
  query TEXT NOT NULL DEFAULT '',
  candidate_origin TEXT NOT NULL CHECK (candidate_origin IN ('baseline', 'generated')),
  novelty_class TEXT NOT NULL DEFAULT '' CHECK (novelty_class IN (
    '',
    'coverage_gap',
    'benchmark_check',
    'release_monitor',
    'implementation_followup',
    'corroboration_followup',
    'community_signal'
  )),
  signal_family TEXT NOT NULL DEFAULT 'core' CHECK (signal_family IN ('core', 'release_feed', 'social_news')),
  rationale TEXT NOT NULL DEFAULT '',
  model_confidence NUMERIC(6,3) NOT NULL DEFAULT 0,
  rank INT NOT NULL DEFAULT 0,
  execution_mode TEXT NOT NULL DEFAULT 'suppressed' CHECK (execution_mode IN ('auto', 'shadow', 'suppressed')),
  suppression_reason TEXT NOT NULL DEFAULT '',
  linked_discovery_task_id UUID REFERENCES discovery_tasks(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_discovery_direction_plan_candidates_updated_at
BEFORE UPDATE ON discovery_direction_plan_candidates
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_discovery_direction_plan_candidates_plan_rank
  ON discovery_direction_plan_candidates (plan_id, rank, created_at, updated_at);

CREATE INDEX idx_discovery_direction_plan_candidates_linked_task
  ON discovery_direction_plan_candidates (linked_discovery_task_id)
  WHERE linked_discovery_task_id IS NOT NULL;
