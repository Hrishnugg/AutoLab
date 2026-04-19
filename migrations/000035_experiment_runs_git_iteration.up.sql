ALTER TABLE experiment_runs
  ADD COLUMN IF NOT EXISTS git_sha TEXT,
  ADD COLUMN IF NOT EXISTS iteration INT CHECK (iteration IS NULL OR iteration >= 1);

CREATE UNIQUE INDEX IF NOT EXISTS idx_experiment_runs_experiment_iteration
  ON experiment_runs (experiment_id, iteration)
  WHERE iteration IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_experiment_runs_git_sha
  ON experiment_runs (git_sha)
  WHERE git_sha IS NOT NULL;
