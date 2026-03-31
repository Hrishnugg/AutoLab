ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;

ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'scout',
    'architect',
    'architect_thread_plan',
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

ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_status_check;

ALTER TABLE proposals
  ADD CONSTRAINT proposals_status_check
  CHECK (status IN (
    'draft',
    'under_review',
    'revision_requested',
    'council_required',
    'human_gate_required',
    'approved',
    'rejected',
    'scheduled',
    'superseded',
    'cancelled'
  ));

CREATE TABLE thread_program_plans (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_id UUID NOT NULL REFERENCES research_threads(id) ON DELETE CASCADE,
  revision INT NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  objectives JSONB NOT NULL DEFAULT '[]'::jsonb,
  milestones JSONB NOT NULL DEFAULT '[]'::jsonb,
  continue_criteria JSONB NOT NULL DEFAULT '[]'::jsonb,
  stop_criteria JSONB NOT NULL DEFAULT '[]'::jsonb,
  trigger_kind TEXT NOT NULL DEFAULT 'manual' CHECK (
    trigger_kind IN ('manual', 'background', 'thread_created', 'revision_requested', 'experiment_transition', 'report_published', 'human_override')
  ),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'superseded')),
  llm_run_id UUID REFERENCES llm_runs(id) ON DELETE SET NULL,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (thread_id, revision)
);

CREATE TRIGGER trg_thread_program_plans_updated_at
BEFORE UPDATE ON thread_program_plans
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE UNIQUE INDEX idx_thread_program_plans_single_active
  ON thread_program_plans (thread_id)
  WHERE status = 'active';

CREATE INDEX idx_thread_program_plans_thread_created_at
  ON thread_program_plans (thread_id, created_at DESC);

ALTER TABLE proposals
  ADD COLUMN parent_proposal_id UUID REFERENCES proposals(id) ON DELETE SET NULL,
  ADD COLUMN supersedes_proposal_id UUID REFERENCES proposals(id) ON DELETE SET NULL,
  ADD COLUMN backlog_item_id UUID,
  ADD COLUMN revision_number INT NOT NULL DEFAULT 1,
  ADD COLUMN revision_reason TEXT NOT NULL DEFAULT '';

ALTER TABLE experiments
  ADD COLUMN backlog_item_id UUID,
  ADD COLUMN parent_experiment_id UUID REFERENCES experiments(id) ON DELETE SET NULL,
  ADD COLUMN experiment_kind TEXT NOT NULL DEFAULT 'primary' CHECK (
    experiment_kind IN ('primary', 'ablation', 'follow_up', 'rerun')
  );

ALTER TABLE reports
  ADD COLUMN recommended_next_steps JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE thread_backlog_items (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_id UUID NOT NULL REFERENCES research_threads(id) ON DELETE CASCADE,
  plan_id UUID NOT NULL REFERENCES thread_program_plans(id) ON DELETE CASCADE,
  parent_backlog_item_id UUID REFERENCES thread_backlog_items(id) ON DELETE SET NULL,
  kind TEXT NOT NULL CHECK (kind IN ('proposal', 'ablation', 'follow_up', 'milestone', 'investigation', 'rerun')),
  title TEXT NOT NULL,
  objective TEXT NOT NULL DEFAULT '',
  rationale TEXT NOT NULL DEFAULT '',
  priority INT NOT NULL DEFAULT 50,
  status TEXT NOT NULL DEFAULT 'planned' CHECK (status IN ('planned', 'ready', 'blocked', 'in_progress', 'done', 'cancelled')),
  depends_on JSONB NOT NULL DEFAULT '[]'::jsonb,
  proposal_id UUID REFERENCES proposals(id) ON DELETE SET NULL,
  experiment_id UUID REFERENCES experiments(id) ON DELETE SET NULL,
  source_proposal_id UUID REFERENCES proposals(id) ON DELETE SET NULL,
  source_experiment_id UUID REFERENCES experiments(id) ON DELETE SET NULL,
  source_report_id UUID REFERENCES reports(id) ON DELETE SET NULL,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_thread_backlog_items_updated_at
BEFORE UPDATE ON thread_backlog_items
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_thread_backlog_items_thread_status_priority
  ON thread_backlog_items (thread_id, status, priority DESC, created_at DESC);

CREATE INDEX idx_thread_backlog_items_plan_priority
  ON thread_backlog_items (plan_id, priority DESC, created_at DESC);

ALTER TABLE proposals
  ADD CONSTRAINT proposals_backlog_item_id_fkey
  FOREIGN KEY (backlog_item_id) REFERENCES thread_backlog_items(id) ON DELETE SET NULL;

ALTER TABLE experiments
  ADD CONSTRAINT experiments_backlog_item_id_fkey
  FOREIGN KEY (backlog_item_id) REFERENCES thread_backlog_items(id) ON DELETE SET NULL;

CREATE INDEX idx_proposals_parent_proposal_id
  ON proposals (parent_proposal_id);

CREATE INDEX idx_proposals_supersedes_proposal_id
  ON proposals (supersedes_proposal_id);

CREATE INDEX idx_proposals_backlog_item_id
  ON proposals (backlog_item_id);

CREATE INDEX idx_experiments_parent_experiment_id
  ON experiments (parent_experiment_id);

CREATE INDEX idx_experiments_backlog_item_id
  ON experiments (backlog_item_id);

DROP INDEX IF EXISTS idx_experiments_proposal_unique;
