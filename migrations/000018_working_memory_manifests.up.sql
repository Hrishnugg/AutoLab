ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;

ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'discovery_sync',
    'web_discovery',
    'scout',
    'architect',
    'review',
    'council',
    'engineer_dispatch',
    'engineer_sync',
    'chronicler',
    'manifest_rebuild',
    'manifest_refresh',
    'taste_backtest'
  ));

ALTER TABLE manifests DROP CONSTRAINT IF EXISTS manifests_scope_check;

ALTER TABLE manifests
  ADD COLUMN proposal_id UUID REFERENCES proposals(id) ON DELETE CASCADE,
  ADD COLUMN payload JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE manifests
  ADD CONSTRAINT manifests_scope_check
  CHECK (scope IN ('global', 'thread', 'proposal'));

ALTER TABLE proposals
  ADD COLUMN current_manifest_id UUID;

ALTER TABLE proposals
  ADD CONSTRAINT proposals_current_manifest_id_fkey
  FOREIGN KEY (current_manifest_id) REFERENCES manifests(id) ON DELETE SET NULL;

DROP INDEX IF EXISTS idx_manifests_scope_thread_version_unique;
DROP INDEX IF EXISTS idx_manifests_global_scope_version;
DROP INDEX IF EXISTS idx_manifests_thread_scope_thread_id_version;

CREATE UNIQUE INDEX idx_manifests_global_scope_version
  ON manifests (scope, version)
  WHERE scope = 'global';

CREATE UNIQUE INDEX idx_manifests_thread_scope_thread_id_version
  ON manifests (thread_id, version)
  WHERE scope = 'thread' AND thread_id IS NOT NULL;

CREATE UNIQUE INDEX idx_manifests_proposal_scope_proposal_id_version
  ON manifests (proposal_id, version)
  WHERE scope = 'proposal' AND proposal_id IS NOT NULL;
