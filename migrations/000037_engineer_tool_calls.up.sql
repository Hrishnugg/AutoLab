CREATE TABLE IF NOT EXISTS engineer_tool_calls (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  iteration_id UUID NOT NULL REFERENCES engineer_iterations(id) ON DELETE CASCADE,
  opencode_message_id TEXT NOT NULL,
  opencode_part_id TEXT NOT NULL,
  tool_name TEXT NOT NULL,
  tool_source TEXT NOT NULL DEFAULT 'builtin'
    CHECK (tool_source IN ('builtin', 'mcp_autolab', 'mcp_other')),
  status TEXT NOT NULL
    CHECK (status IN ('pending', 'running', 'completed', 'error')),
  input_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  output_truncated TEXT NOT NULL DEFAULT '',
  output_bytes_total BIGINT NOT NULL DEFAULT 0,
  error_message TEXT NOT NULL DEFAULT '',
  duration_ms INT NOT NULL DEFAULT 0,
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  finished_at TIMESTAMPTZ,
  UNIQUE (iteration_id, opencode_message_id, opencode_part_id)
);

CREATE INDEX IF NOT EXISTS idx_engineer_tool_calls_iteration_started
  ON engineer_tool_calls (iteration_id, started_at);

CREATE INDEX IF NOT EXISTS idx_engineer_tool_calls_tool_status
  ON engineer_tool_calls (tool_name, status);
