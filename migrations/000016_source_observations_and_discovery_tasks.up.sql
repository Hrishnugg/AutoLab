ALTER TABLE research_items
  ADD COLUMN canonical_key TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX idx_research_items_kind_canonical_key
  ON research_items (kind, canonical_key)
  WHERE canonical_key <> '';

CREATE TABLE research_item_observations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  source TEXT NOT NULL CHECK (source IN ('arxiv', 'github', 'huggingface', 'semantic_scholar', 'openalex', 'websearch')),
  external_id TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('paper', 'repo', 'dataset', 'model', 'blog_post')),
  canonical_key TEXT NOT NULL DEFAULT '',
  query TEXT NOT NULL DEFAULT '',
  topic_shard TEXT NOT NULL DEFAULT '',
  run_mode TEXT NOT NULL DEFAULT 'api' CHECK (run_mode IN ('api', 'interactive_web')),
  auth_profile TEXT NOT NULL DEFAULT '',
  allowlist_profile TEXT NOT NULL DEFAULT '',
  rank_within_source INT NOT NULL DEFAULT 0,
  title TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL DEFAULT '',
  canonical_url TEXT NOT NULL DEFAULT '',
  published_at TIMESTAMPTZ,
  authors JSONB NOT NULL DEFAULT '[]'::jsonb,
  tags JSONB NOT NULL DEFAULT '[]'::jsonb,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (source, external_id, topic_shard)
);

CREATE INDEX idx_research_item_observations_research_item_id
  ON research_item_observations (research_item_id, updated_at DESC);

CREATE INDEX idx_research_item_observations_source_external_id
  ON research_item_observations (source, external_id);

CREATE INDEX idx_research_item_observations_kind_canonical_key
  ON research_item_observations (kind, canonical_key)
  WHERE canonical_key <> '';

CREATE INDEX idx_research_item_observations_source_topic_shard
  ON research_item_observations (source, topic_shard, updated_at DESC);

CREATE TRIGGER trg_research_item_observations_updated_at
BEFORE UPDATE ON research_item_observations
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;

ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'discovery_sync',
    'web_discovery',
    'scout',
    'architect',
    'review',
    'council',
    'engineer_dispatch',
    'engineer_sync',
    'chronicler',
    'manifest_rebuild',
    'taste_backtest'
  ));
