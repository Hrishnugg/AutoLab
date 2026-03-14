CREATE UNIQUE INDEX idx_proposal_reviews_identity_unique
  ON proposal_reviews (proposal_id, reviewer_role, model_provider, model_name);
