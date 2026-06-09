DROP INDEX IF EXISTS idx_experiment_runs_provider_active_sync;

ALTER TABLE experiment_runs
  DROP COLUMN IF EXISTS cost_observed_at,
  DROP COLUMN IF EXISTS cost_source,
  DROP COLUMN IF EXISTS provider_last_error,
  DROP COLUMN IF EXISTS provider_reconcile_attempts,
  DROP COLUMN IF EXISTS provider_exit_code,
  DROP COLUMN IF EXISTS provider_observed_at,
  DROP COLUMN IF EXISTS provider_observed_state;
