ALTER TABLE research_items DROP CONSTRAINT IF EXISTS research_items_source_check;

ALTER TABLE research_items
  ADD CONSTRAINT research_items_source_check
  CHECK (source IN ('arxiv', 'github', 'huggingface', 'semantic_scholar', 'openalex', 'websearch'));

ALTER TABLE prompt_versions DROP CONSTRAINT IF EXISTS prompt_versions_role_check;

ALTER TABLE prompt_versions
  ADD CONSTRAINT prompt_versions_role_check
  CHECK (role IN ('scout', 'architect', 'reviewer', 'council', 'chronicler', 'manifest'));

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

ALTER TABLE discovery_entries DROP CONSTRAINT IF EXISTS discovery_entries_source_workflow_check;

ALTER TABLE discovery_entries
  ADD CONSTRAINT discovery_entries_source_workflow_check
  CHECK (source_workflow IN ('scout', 'architect', 'council', 'engineer', 'chronicler', 'human'));
