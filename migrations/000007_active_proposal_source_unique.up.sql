CREATE UNIQUE INDEX idx_proposals_active_source_unique
  ON proposals (source_research_item_id)
  WHERE source_research_item_id IS NOT NULL
    AND status IN ('draft', 'under_review', 'approved', 'scheduled');
