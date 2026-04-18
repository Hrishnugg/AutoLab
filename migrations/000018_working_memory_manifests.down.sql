-- Reverse of 000018_working_memory_manifests.up.sql.
-- Drops the proposal-scope manifest infrastructure and reverts workflow_kind
-- allowlist to the pre-000018 set. Data loss: proposal-scope manifests and
-- the proposal.current_manifest_id pointer are unrecoverable — snapshot
-- before rolling back.

-- Scope indexes added in 000018.
DROP INDEX IF EXISTS idx_manifests_proposal_scope_proposal_id_version;
DROP INDEX IF EXISTS idx_manifests_thread_scope_thread_id_version;
DROP INDEX IF EXISTS idx_manifests_global_scope_version;

-- proposals.current_manifest_id FK + column.
ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_current_manifest_id_fkey;
ALTER TABLE proposals DROP COLUMN IF EXISTS current_manifest_id;

-- manifests: revert scope check + drop proposal_id/payload columns.
ALTER TABLE manifests DROP CONSTRAINT IF EXISTS manifests_scope_check;
ALTER TABLE manifests DROP COLUMN IF EXISTS payload;
ALTER TABLE manifests DROP COLUMN IF EXISTS proposal_id;
ALTER TABLE manifests
  ADD CONSTRAINT manifests_scope_check
  CHECK (scope IN ('global', 'thread'));

-- workflow_runs workflow_kind allowlist: remove 000018's additions
-- (manifest_rebuild, manifest_refresh, taste_backtest were added here).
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
    'chronicler'
  ));

-- Restore the pre-000018 manifest uniqueness (single combined scope/thread/version).
CREATE UNIQUE INDEX IF NOT EXISTS idx_manifests_scope_thread_version_unique
  ON manifests (
    scope,
    COALESCE(thread_id, '00000000-0000-0000-0000-000000000000'::uuid),
    version
  );
