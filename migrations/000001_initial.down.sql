DROP TRIGGER IF EXISTS trg_budget_policies_updated_at ON budget_policies;
DROP TRIGGER IF EXISTS trg_provider_configs_updated_at ON provider_configs;
DROP TRIGGER IF EXISTS trg_reports_updated_at ON reports;
DROP TRIGGER IF EXISTS trg_experiment_runs_updated_at ON experiment_runs;
DROP TRIGGER IF EXISTS trg_experiments_updated_at ON experiments;
DROP TRIGGER IF EXISTS trg_proposals_updated_at ON proposals;
DROP TRIGGER IF EXISTS trg_research_threads_updated_at ON research_threads;
DROP TRIGGER IF EXISTS trg_research_items_updated_at ON research_items;

DROP TABLE IF EXISTS audit_events;
DROP TABLE IF EXISTS budget_policies;
DROP TABLE IF EXISTS provider_configs;
DROP TABLE IF EXISTS manifests;
DROP TABLE IF EXISTS reports;
DROP TABLE IF EXISTS discovery_entries;
DROP TABLE IF EXISTS artifacts;
DROP TABLE IF EXISTS experiment_runs;
DROP TABLE IF EXISTS experiments;
DROP TABLE IF EXISTS proposal_reviews;
DROP TABLE IF EXISTS proposals;
DROP TABLE IF EXISTS taste_scores;
DROP TABLE IF EXISTS llm_runs;
DROP TABLE IF EXISTS workflow_runs;
DROP TABLE IF EXISTS prompt_versions;
DROP TABLE IF EXISTS taste_score_versions;
DROP TABLE IF EXISTS thread_items;
DROP TABLE IF EXISTS research_threads;
DROP TABLE IF EXISTS memory_chunks;
DROP TABLE IF EXISTS source_documents;
DROP TABLE IF EXISTS research_items;

DROP FUNCTION IF EXISTS set_updated_at();

