ALTER TABLE artifacts DROP CONSTRAINT IF EXISTS artifacts_artifact_kind_check;

DELETE FROM artifacts
WHERE artifact_kind IN ('git_log', 'git_format_patch');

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
