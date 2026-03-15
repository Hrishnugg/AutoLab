CREATE UNIQUE INDEX idx_reports_active_experiment_unique
  ON reports (experiment_id)
  WHERE experiment_id IS NOT NULL
    AND status IN ('draft', 'published');
