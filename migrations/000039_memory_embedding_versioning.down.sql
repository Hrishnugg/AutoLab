DROP INDEX IF EXISTS idx_memory_chunks_embedding_current_lookup;
DROP INDEX IF EXISTS idx_memory_chunks_embedding_identity;

ALTER TABLE memory_chunks
  DROP COLUMN IF EXISTS embedded_at,
  DROP COLUMN IF EXISTS source_document_checksum,
  DROP COLUMN IF EXISTS embedding_version,
  DROP COLUMN IF EXISTS embedding_dimensions,
  DROP COLUMN IF EXISTS embedding_model,
  DROP COLUMN IF EXISTS embedding_provider;
