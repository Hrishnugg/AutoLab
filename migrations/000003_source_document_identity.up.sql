DROP INDEX IF EXISTS idx_source_documents_unique_research_item_checksum;

DELETE FROM source_documents sd
USING source_documents newer
WHERE sd.research_item_id = newer.research_item_id
  AND sd.content_type = newer.content_type
  AND sd.created_at < newer.created_at;

CREATE UNIQUE INDEX idx_source_documents_unique_research_item_content_type
  ON source_documents (research_item_id, content_type);

