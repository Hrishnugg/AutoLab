DROP INDEX IF EXISTS idx_memory_chunks_embedding;
CREATE INDEX idx_memory_chunks_embedding
  ON memory_chunks USING ivfflat (embedding vector_cosine_ops);
