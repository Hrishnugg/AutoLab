ALTER TABLE artifacts DROP CONSTRAINT IF EXISTS artifacts_owner_kind_check;
ALTER TABLE artifacts DROP CONSTRAINT IF EXISTS artifacts_artifact_kind_check;

ALTER TABLE artifacts
  ADD CONSTRAINT artifacts_owner_kind_check
  CHECK (owner_kind IN ('experiment_run', 'proposal', 'report', 'manifest', 'research_item'));

ALTER TABLE artifacts
  ADD CONSTRAINT artifacts_artifact_kind_check
  CHECK (artifact_kind IN ('checkpoint', 'eval_log', 'figure', 'report_md', 'report_json', 'manifest', 'source_pdf'));

CREATE UNIQUE INDEX idx_artifacts_owner_kind_owner_id_artifact_kind
  ON artifacts (owner_kind, owner_id, artifact_kind);

