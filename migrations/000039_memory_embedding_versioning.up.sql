ALTER TABLE memory_chunks
  ADD COLUMN IF NOT EXISTS embedding_provider TEXT NOT NULL DEFAULT 'legacy_hash',
  ADD COLUMN IF NOT EXISTS embedding_model TEXT NOT NULL DEFAULT 'fnv-token-hash',
  ADD COLUMN IF NOT EXISTS embedding_dimensions INT NOT NULL DEFAULT 1536 CHECK (embedding_dimensions > 0),
  ADD COLUMN IF NOT EXISTS embedding_version TEXT NOT NULL DEFAULT 'legacy-hash-v1',
  ADD COLUMN IF NOT EXISTS source_document_checksum TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS embedded_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

UPDATE memory_chunks mc
SET source_document_checksum = sd.checksum
FROM source_documents sd
WHERE mc.source_document_id = sd.id
  AND mc.source_document_checksum = '';

CREATE INDEX IF NOT EXISTS idx_memory_chunks_embedding_identity
  ON memory_chunks (
    source_document_id,
    embedding_provider,
    embedding_model,
    embedding_dimensions,
    embedding_version,
    source_document_checksum
  );

CREATE INDEX IF NOT EXISTS idx_memory_chunks_embedding_current_lookup
  ON memory_chunks (
    embedding_provider,
    embedding_model,
    embedding_dimensions,
    embedding_version
  );
