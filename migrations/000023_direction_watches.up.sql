CREATE TABLE discovery_direction_watches (
  direction_key TEXT PRIMARY KEY,
  topic_shard TEXT NOT NULL DEFAULT '',
  direction_summary TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'cooling_off', 'paused', 'dismissed')),
  lead_research_item_id UUID REFERENCES research_items(id) ON DELETE SET NULL,
  lead_source TEXT NOT NULL DEFAULT '',
  strongest_recommendation TEXT NOT NULL DEFAULT '',
  strongest_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  strongest_confidence NUMERIC(6,3) NOT NULL DEFAULT 0,
  predicted_horizon_days INT NOT NULL DEFAULT 0,
  merged_count INT NOT NULL DEFAULT 0,
  support_sources JSONB NOT NULL DEFAULT '[]'::jsonb,
  agenda_sources JSONB NOT NULL DEFAULT '[]'::jsonb,
  last_merged_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  last_scheduled_at TIMESTAMPTZ,
  next_scheduled_for TIMESTAMPTZ,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_discovery_direction_watches_updated_at
BEFORE UPDATE ON discovery_direction_watches
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_discovery_direction_watches_status_updated_at
  ON discovery_direction_watches (status, updated_at DESC);

CREATE INDEX idx_discovery_direction_watches_topic_shard_updated_at
  ON discovery_direction_watches (topic_shard, updated_at DESC);

CREATE INDEX idx_discovery_direction_watches_next_scheduled_for
  ON discovery_direction_watches (next_scheduled_for, updated_at DESC);
