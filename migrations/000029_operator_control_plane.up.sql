ALTER TABLE workflow_runs
  ADD COLUMN IF NOT EXISTS failure_class TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS failure_stage TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS retryable BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS recommended_operator_action TEXT NOT NULL DEFAULT '';

ALTER TABLE experiment_runs
  ADD COLUMN IF NOT EXISTS failure_class TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS failure_stage TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS retryable BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS recommended_operator_action TEXT NOT NULL DEFAULT '';

CREATE TABLE thread_allocation_overrides (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_id UUID NOT NULL UNIQUE REFERENCES research_threads(id) ON DELETE CASCADE,
  portfolio_tier TEXT NOT NULL CHECK (portfolio_tier IN ('moonshot', 'core', 'micro')),
  queue_priority INT NOT NULL DEFAULT 0,
  dispatch_policy TEXT NOT NULL CHECK (dispatch_policy IN ('eligible', 'hold')),
  target_budget_cents BIGINT NOT NULL DEFAULT 0,
  max_parallel_experiments INT NOT NULL DEFAULT 1,
  rationale TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  updated_by TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_thread_allocation_overrides_updated_at
BEFORE UPDATE ON thread_allocation_overrides
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_workflow_runs_failure_class_created_at
  ON workflow_runs (failure_class, created_at DESC)
  WHERE failure_class <> '';

CREATE INDEX idx_experiment_runs_failure_class_updated_at
  ON experiment_runs (failure_class, updated_at DESC)
  WHERE failure_class <> '';

CREATE OR REPLACE VIEW effective_thread_allocations AS
SELECT
  COALESCE(override.thread_id, strategic.thread_id) AS thread_id,
  COALESCE(override.portfolio_tier, strategic.portfolio_tier) AS portfolio_tier,
  COALESCE(override.queue_priority, strategic.queue_priority) AS queue_priority,
  COALESCE(override.dispatch_policy, strategic.dispatch_policy) AS dispatch_policy,
  COALESCE(override.target_budget_cents, strategic.target_budget_cents) AS target_budget_cents,
  COALESCE(override.max_parallel_experiments, strategic.max_parallel_experiments) AS max_parallel_experiments,
  CASE
    WHEN override.thread_id IS NOT NULL THEN NULL::uuid
    ELSE strategic.decision_source_session_id
  END AS decision_source_session_id,
  CASE
    WHEN override.thread_id IS NOT NULL THEN override.rationale
    ELSE strategic.rationale
  END AS rationale,
  COALESCE(override.created_at, strategic.created_at) AS created_at,
  COALESCE(override.updated_at, strategic.updated_at) AS updated_at,
  CASE
    WHEN override.thread_id IS NOT NULL THEN 'manual_override'
    ELSE 'strategic'
  END AS source_kind,
  override.id AS override_id,
  override.created_by AS override_created_by,
  override.updated_by AS override_updated_by,
  override.created_at AS override_created_at,
  override.updated_at AS override_updated_at
FROM thread_allocations strategic
FULL OUTER JOIN thread_allocation_overrides override
  ON override.thread_id = strategic.thread_id;
