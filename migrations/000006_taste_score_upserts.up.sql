CREATE UNIQUE INDEX idx_taste_scores_target_version
  ON taste_scores (target_kind, target_id, version_id);

