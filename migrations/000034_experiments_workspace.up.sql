ALTER TABLE experiments
  ADD COLUMN IF NOT EXISTS workspace_path TEXT,
  ADD COLUMN IF NOT EXISTS workspace_git_root TEXT;

CREATE INDEX IF NOT EXISTS idx_experiments_workspace_path
  ON experiments (workspace_path)
  WHERE workspace_path IS NOT NULL;
