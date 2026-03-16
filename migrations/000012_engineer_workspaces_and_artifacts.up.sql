ALTER TABLE artifacts DROP CONSTRAINT IF EXISTS artifacts_artifact_kind_check;

ALTER TABLE artifacts
  ADD CONSTRAINT artifacts_artifact_kind_check
  CHECK (artifact_kind IN (
    'checkpoint',
    'eval_log',
    'figure',
    'report_md',
    'report_json',
    'manifest',
    'source_pdf',
    'workspace_manifest',
    'run_summary',
    'metrics_json',
    'stdout_log',
    'stderr_log',
    'patch_bundle'
  ));

ALTER TABLE experiment_runs
  ADD COLUMN IF NOT EXISTS workspace_uri TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS parent_run_id UUID REFERENCES experiment_runs(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS failure_summary TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS provider_metadata JSONB NOT NULL DEFAULT '{}'::jsonb;
