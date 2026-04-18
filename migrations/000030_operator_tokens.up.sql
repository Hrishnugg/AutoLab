-- Per-operator admin tokens. Replaces the single OPERATOR_ADMIN_TOKEN env
-- var as the primary auth path for /admin/* writes (the env var stays as
-- a bootstrap/break-glass fallback). See CLAUDE.md "Admin routes and
-- token gate" for the full flow.

CREATE TABLE operator_tokens (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  operator_name TEXT NOT NULL CHECK (char_length(operator_name) > 0),
  -- sha256(raw_token) as lowercase hex. We never store the raw token.
  token_hash TEXT NOT NULL UNIQUE,
  -- First 8 chars of the raw token, kept plaintext so operators can
  -- recognize which token is which in the list view. Not sensitive on
  -- its own (100% of the entropy is in the remaining 20+ chars).
  token_prefix TEXT NOT NULL CHECK (char_length(token_prefix) = 8),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  revoked_at TIMESTAMPTZ,
  last_used_at TIMESTAMPTZ
);

-- Partial index: the middleware's hot path hashes the presented token and
-- looks it up among active rows only. Revoked rows stay for audit but are
-- excluded from the lookup.
CREATE INDEX operator_tokens_active ON operator_tokens (token_hash) WHERE revoked_at IS NULL;
