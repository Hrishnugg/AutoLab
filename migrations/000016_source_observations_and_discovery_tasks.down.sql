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
    'taste_backtest'
  ));

DROP TRIGGER IF EXISTS trg_research_item_observations_updated_at ON research_item_observations;
DROP TABLE IF EXISTS research_item_observations;
DROP INDEX IF EXISTS idx_research_items_kind_canonical_key;

ALTER TABLE research_items
  DROP COLUMN IF EXISTS canonical_key;
