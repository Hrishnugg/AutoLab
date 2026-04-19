DROP INDEX IF EXISTS idx_experiments_workspace_path;

ALTER TABLE experiments
  DROP COLUMN IF EXISTS workspace_git_root,
  DROP COLUMN IF EXISTS workspace_path;
