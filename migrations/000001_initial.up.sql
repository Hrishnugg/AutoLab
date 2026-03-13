CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS vector;

CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
  NEW.updated_at = NOW();
  RETURN NEW;
END;
$$;

CREATE TABLE research_items (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  kind TEXT NOT NULL CHECK (kind IN ('paper', 'repo', 'dataset', 'model', 'blog_post')),
  source TEXT NOT NULL CHECK (source IN ('arxiv', 'github', 'huggingface', 'semantic_scholar')),
  external_id TEXT NOT NULL,
  title TEXT NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  canonical_url TEXT NOT NULL,
  published_at TIMESTAMPTZ,
  status TEXT NOT NULL DEFAULT 'ingested' CHECK (status IN ('ingested', 'triaged', 'threaded', 'archived')),
  domain TEXT NOT NULL DEFAULT '',
  subdomain TEXT NOT NULL DEFAULT '',
  authors JSONB NOT NULL DEFAULT '[]'::jsonb,
  tags JSONB NOT NULL DEFAULT '[]'::jsonb,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (source, external_id)
);

CREATE TABLE source_documents (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  content_type TEXT NOT NULL CHECK (content_type IN ('abstract', 'full_text', 'readme', 'model_card', 'dataset_card')),
  storage_uri TEXT NOT NULL,
  checksum TEXT NOT NULL,
  token_count INT NOT NULL DEFAULT 0,
  extracted_text TEXT NOT NULL DEFAULT '',
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE memory_chunks (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  source_document_id UUID NOT NULL REFERENCES source_documents(id) ON DELETE CASCADE,
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  chunk_index INT NOT NULL,
  content TEXT NOT NULL,
  embedding vector(1536) NOT NULL,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE research_threads (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  slug TEXT NOT NULL UNIQUE,
  title TEXT NOT NULL,
  goal TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'stalled', 'completed', 'archived')),
  priority INT NOT NULL DEFAULT 0,
  domain TEXT NOT NULL DEFAULT '',
  owner_kind TEXT NOT NULL CHECK (owner_kind IN ('architect', 'council', 'human')),
  owner_ref TEXT NOT NULL DEFAULT '',
  current_manifest_id UUID,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE thread_items (
  thread_id UUID NOT NULL REFERENCES research_threads(id) ON DELETE CASCADE,
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  relationship TEXT NOT NULL CHECK (relationship IN ('seed', 'related_work', 'baseline', 'follow_up')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (thread_id, research_item_id, relationship)
);

CREATE TABLE taste_score_versions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name TEXT NOT NULL UNIQUE,
  description TEXT NOT NULL DEFAULT '',
  weights JSONB NOT NULL DEFAULT '{}'::jsonb,
  normalization JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'retired')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE prompt_versions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('scout', 'architect', 'reviewer', 'chronicler', 'manifest')),
  version TEXT NOT NULL,
  template TEXT NOT NULL,
  output_schema JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'retired')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (name, version)
);

CREATE TABLE workflow_runs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_kind TEXT NOT NULL CHECK (workflow_kind IN (
    'ingest',
    'scout',
    'architect',
    'review',
    'engineer_dispatch',
    'engineer_sync',
    'chronicler',
    'manifest_rebuild',
    'taste_backtest'
  )),
  target_kind TEXT NOT NULL,
  target_id UUID,
  status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
  attempt INT NOT NULL DEFAULT 0,
  input_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  output_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  error TEXT,
  started_at TIMESTAMPTZ,
  finished_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE llm_runs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  prompt_version_id UUID REFERENCES prompt_versions(id) ON DELETE SET NULL,
  model_provider TEXT NOT NULL,
  model_name TEXT NOT NULL,
  input_tokens INT NOT NULL DEFAULT 0,
  output_tokens INT NOT NULL DEFAULT 0,
  latency_ms INT NOT NULL DEFAULT 0,
  request_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  response_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  structured_output JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL CHECK (status IN ('succeeded', 'failed', 'timed_out')),
  error TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE taste_scores (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  target_kind TEXT NOT NULL CHECK (target_kind IN ('research_item', 'proposal')),
  target_id UUID NOT NULL,
  version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  novelty_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  bridging_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  tractability_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  impact_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  community_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  strategic_fit_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  final_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  confidence NUMERIC(5,2) NOT NULL DEFAULT 0,
  explanation JSONB NOT NULL DEFAULT '{}'::jsonb,
  signals JSONB NOT NULL DEFAULT '{}'::jsonb,
  scored_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE proposals (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_id UUID NOT NULL REFERENCES research_threads(id) ON DELETE RESTRICT,
  source_research_item_id UUID REFERENCES research_items(id) ON DELETE SET NULL,
  title TEXT NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  hypothesis TEXT NOT NULL DEFAULT '',
  execution_plan JSONB NOT NULL DEFAULT '{}'::jsonb,
  baselines JSONB NOT NULL DEFAULT '[]'::jsonb,
  evaluation_plan JSONB NOT NULL DEFAULT '{}'::jsonb,
  compute_estimate JSONB NOT NULL DEFAULT '{}'::jsonb,
  risk_assessment JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'under_review', 'approved', 'rejected', 'scheduled', 'superseded', 'cancelled')),
  created_by TEXT NOT NULL DEFAULT 'system',
  approved_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE proposal_reviews (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  proposal_id UUID NOT NULL REFERENCES proposals(id) ON DELETE CASCADE,
  reviewer_role TEXT NOT NULL,
  model_provider TEXT NOT NULL,
  model_name TEXT NOT NULL,
  primary_axis TEXT NOT NULL,
  scores JSONB NOT NULL DEFAULT '{}'::jsonb,
  recommendation TEXT NOT NULL CHECK (recommendation IN ('approve', 'revise', 'reject', 'veto')),
  reasoning JSONB NOT NULL DEFAULT '{}'::jsonb,
  disagreement_flags JSONB NOT NULL DEFAULT '{}'::jsonb,
  llm_run_id UUID REFERENCES llm_runs(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE experiments (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  proposal_id UUID NOT NULL REFERENCES proposals(id) ON DELETE RESTRICT,
  thread_id UUID NOT NULL REFERENCES research_threads(id) ON DELETE RESTRICT,
  name TEXT NOT NULL,
  objective TEXT NOT NULL DEFAULT '',
  template_name TEXT NOT NULL,
  spec JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'queued', 'running', 'succeeded', 'failed', 'cancelled', 'paused')),
  budget_cents BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE experiment_runs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  experiment_id UUID NOT NULL REFERENCES experiments(id) ON DELETE CASCADE,
  provider_name TEXT NOT NULL,
  provider_run_id TEXT,
  status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'starting', 'running', 'succeeded', 'failed', 'cancelled', 'timed_out')),
  code_ref TEXT NOT NULL DEFAULT '',
  dataset_refs JSONB NOT NULL DEFAULT '[]'::jsonb,
  environment_ref TEXT NOT NULL DEFAULT '',
  seed INT NOT NULL DEFAULT 0,
  config JSONB NOT NULL DEFAULT '{}'::jsonb,
  metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
  cost_cents BIGINT NOT NULL DEFAULT 0,
  started_at TIMESTAMPTZ,
  finished_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (provider_name, provider_run_id)
);

CREATE TABLE artifacts (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_kind TEXT NOT NULL CHECK (owner_kind IN ('experiment_run', 'proposal', 'report', 'manifest')),
  owner_id UUID NOT NULL,
  artifact_kind TEXT NOT NULL CHECK (artifact_kind IN ('checkpoint', 'eval_log', 'figure', 'report_md', 'report_json', 'manifest')),
  storage_uri TEXT NOT NULL,
  content_type TEXT NOT NULL,
  checksum TEXT NOT NULL,
  size_bytes BIGINT NOT NULL DEFAULT 0,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE discovery_entries (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_id UUID REFERENCES research_threads(id) ON DELETE SET NULL,
  proposal_id UUID REFERENCES proposals(id) ON DELETE SET NULL,
  experiment_run_id UUID REFERENCES experiment_runs(id) ON DELETE SET NULL,
  source_workflow TEXT NOT NULL CHECK (source_workflow IN ('scout', 'architect', 'engineer', 'chronicler', 'human')),
  entry_type TEXT NOT NULL CHECK (entry_type IN ('insight', 'dead_end', 'warning', 'anomaly', 'optimization', 'result')),
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE reports (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_id UUID NOT NULL REFERENCES research_threads(id) ON DELETE RESTRICT,
  proposal_id UUID REFERENCES proposals(id) ON DELETE SET NULL,
  experiment_id UUID REFERENCES experiments(id) ON DELETE SET NULL,
  title TEXT NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  conclusions JSONB NOT NULL DEFAULT '{}'::jsonb,
  open_questions JSONB NOT NULL DEFAULT '[]'::jsonb,
  storage_uri TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'superseded')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE manifests (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  thread_id UUID REFERENCES research_threads(id) ON DELETE SET NULL,
  scope TEXT NOT NULL CHECK (scope IN ('global', 'thread')),
  version INT NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'rolled_back')),
  summary TEXT NOT NULL DEFAULT '',
  storage_uri TEXT NOT NULL,
  source_refs JSONB NOT NULL DEFAULT '[]'::jsonb,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE research_threads
  ADD CONSTRAINT research_threads_current_manifest_id_fkey
  FOREIGN KEY (current_manifest_id) REFERENCES manifests(id) ON DELETE SET NULL;

CREATE TABLE provider_configs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  provider_name TEXT NOT NULL UNIQUE,
  kind TEXT NOT NULL CHECK (kind IN ('compute', 'llm')),
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  config JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE budget_policies (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  scope TEXT NOT NULL CHECK (scope IN ('global', 'thread', 'proposal')),
  scope_ref UUID,
  max_run_cost_cents BIGINT,
  max_thread_cost_cents BIGINT,
  requires_human_approval BOOLEAN NOT NULL DEFAULT TRUE,
  kill_switch_threshold JSONB NOT NULL DEFAULT '{}'::jsonb,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE audit_events (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  actor_kind TEXT NOT NULL CHECK (actor_kind IN ('system', 'workflow', 'human', 'provider')),
  actor_ref TEXT NOT NULL DEFAULT '',
  event_type TEXT NOT NULL,
  target_kind TEXT NOT NULL,
  target_id UUID,
  payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_research_items_status_domain_published
  ON research_items (status, domain, published_at DESC);
CREATE INDEX idx_source_documents_research_item_id
  ON source_documents (research_item_id);
CREATE INDEX idx_memory_chunks_research_item_id
  ON memory_chunks (research_item_id);
CREATE INDEX idx_memory_chunks_embedding
  ON memory_chunks USING ivfflat (embedding vector_cosine_ops);
CREATE INDEX idx_thread_items_research_item_id
  ON thread_items (research_item_id);
CREATE INDEX idx_taste_scores_target
  ON taste_scores (target_kind, target_id, scored_at DESC);
CREATE INDEX idx_workflow_runs_kind_status_created_at
  ON workflow_runs (workflow_kind, status, created_at DESC);
CREATE INDEX idx_llm_runs_created_at
  ON llm_runs (created_at DESC);
CREATE INDEX idx_proposals_status_created_at
  ON proposals (status, created_at DESC);
CREATE INDEX idx_proposal_reviews_proposal_id
  ON proposal_reviews (proposal_id, created_at DESC);
CREATE INDEX idx_experiments_status_created_at
  ON experiments (status, created_at DESC);
CREATE INDEX idx_experiment_runs_experiment_id
  ON experiment_runs (experiment_id, created_at DESC);
CREATE INDEX idx_discovery_entries_thread_id
  ON discovery_entries (thread_id, created_at DESC);
CREATE INDEX idx_reports_thread_id
  ON reports (thread_id, created_at DESC);
CREATE UNIQUE INDEX idx_manifests_global_scope_version
  ON manifests (scope, version)
  WHERE thread_id IS NULL;
CREATE UNIQUE INDEX idx_manifests_thread_scope_thread_id_version
  ON manifests (scope, thread_id, version)
  WHERE thread_id IS NOT NULL;
CREATE INDEX idx_audit_events_event_type_created_at
  ON audit_events (event_type, created_at DESC);

CREATE TRIGGER trg_research_items_updated_at
BEFORE UPDATE ON research_items
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_research_threads_updated_at
BEFORE UPDATE ON research_threads
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_proposals_updated_at
BEFORE UPDATE ON proposals
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_experiments_updated_at
BEFORE UPDATE ON experiments
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_experiment_runs_updated_at
BEFORE UPDATE ON experiment_runs
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_reports_updated_at
BEFORE UPDATE ON reports
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_provider_configs_updated_at
BEFORE UPDATE ON provider_configs
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_budget_policies_updated_at
BEFORE UPDATE ON budget_policies
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

