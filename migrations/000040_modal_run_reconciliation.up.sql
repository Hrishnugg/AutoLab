ALTER TABLE experiment_runs
  ADD COLUMN IF NOT EXISTS provider_observed_state TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS provider_observed_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS provider_exit_code INT,
  ADD COLUMN IF NOT EXISTS provider_reconcile_attempts INT NOT NULL DEFAULT 0 CHECK (provider_reconcile_attempts >= 0),
  ADD COLUMN IF NOT EXISTS provider_last_error TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS cost_source TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS cost_observed_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_experiment_runs_provider_active_sync
  ON experiment_runs (provider_name, provider_run_id, updated_at)
  WHERE provider_run_id IS NOT NULL
    AND provider_run_id <> ''
    AND status IN ('queued', 'starting', 'running');
