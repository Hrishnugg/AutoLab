-- Reverse of 000012_engineer_workspaces_and_artifacts.up.sql.
-- Drops the added experiment_runs columns and reverts the artifacts kind
-- check constraint to its prior (pre-000012) allowlist. Data loss: the
-- workspace_uri / parent_run_id / failure_summary / provider_metadata
-- columns are unrecoverable from this down migration — operators should
-- snapshot the table before rolling back.

ALTER TABLE experiment_runs
  DROP COLUMN IF EXISTS provider_metadata,
  DROP COLUMN IF EXISTS failure_summary,
  DROP COLUMN IF EXISTS parent_run_id,
  DROP COLUMN IF EXISTS workspace_uri;

ALTER TABLE artifacts DROP CONSTRAINT IF EXISTS artifacts_artifact_kind_check;

-- Restore the pre-000012 artifact_kind allowlist (from 000002's spec:
-- checkpoint / eval_log / figure / report_md / report_json / manifest).
ALTER TABLE artifacts
  ADD CONSTRAINT artifacts_artifact_kind_check
  CHECK (artifact_kind IN (
    'checkpoint',
    'eval_log',
    'figure',
    'report_md',
    'report_json',
    'manifest'
  ));
