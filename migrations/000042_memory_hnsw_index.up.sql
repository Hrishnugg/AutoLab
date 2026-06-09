-- ivfflat needs `lists` tuning and periodic reindexing as the table grows;
-- HNSW gives better recall with no tuning for this table's scale.
DROP INDEX IF EXISTS idx_memory_chunks_embedding;
CREATE INDEX idx_memory_chunks_embedding
  ON memory_chunks USING hnsw (embedding vector_cosine_ops);
