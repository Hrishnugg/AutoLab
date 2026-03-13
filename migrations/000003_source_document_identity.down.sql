DROP INDEX IF EXISTS idx_source_documents_unique_research_item_content_type;

CREATE UNIQUE INDEX idx_source_documents_unique_research_item_checksum
  ON source_documents (research_item_id, content_type, checksum);
