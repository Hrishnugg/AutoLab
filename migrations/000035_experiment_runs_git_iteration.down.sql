DROP INDEX IF EXISTS idx_experiment_runs_git_sha;
DROP INDEX IF EXISTS idx_experiment_runs_experiment_iteration;

ALTER TABLE experiment_runs
  DROP COLUMN IF EXISTS iteration,
  DROP COLUMN IF EXISTS git_sha;
