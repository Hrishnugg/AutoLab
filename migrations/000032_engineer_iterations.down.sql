DROP INDEX IF EXISTS idx_engineer_iterations_status_created_at;
DROP INDEX IF EXISTS idx_engineer_iterations_session_number;
DROP TRIGGER IF EXISTS trg_engineer_iterations_updated_at ON engineer_iterations;
DROP TABLE IF EXISTS engineer_iterations;
