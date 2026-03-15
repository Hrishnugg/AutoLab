# AutoLab

AutoLab is a Go-first control plane for an automated AI/ML research lab.

The current repo contains:

- the original product spec
- the implementation plan
- the technical design
- the initial Go backend scaffold
- the first database migration set

## Quick start

1. Copy `.env.example` to `.env` or export the same variables.
2. Start Postgres with `make db-up`.
3. Open Adminer at `http://localhost:8082` if you want a DB UI.
4. Run the first migration with `make migrate`.
5. Start the app with `make run`.

### Background Discovery

The app now supports a built-in background discovery loop. When enabled, it will:

- poll Arxiv on `DISCOVERY_INTERVAL`
- ingest new papers into the inbox
- immediately run Scout triage over newly ingested items
- generate draft Architect proposals for items Scout escalates
- dispatch approved proposals into Engineer runs
- sync active experiment runs back into the database
- publish reports for completed experiments
- rebuild the global manifest when new reports land
- embed new paper/report text into retrieval memory

Relevant env vars:

- `ENABLE_BACKGROUND_JOBS`
- `DISCOVERY_INTERVAL`
- `DISCOVERY_RUN_ON_STARTUP`
- `SCOUT_RUN_LIMIT`
- `ARCHITECT_RUN_LIMIT`
- `ENGINEER_DISPATCH_LIMIT`
- `ENGINEER_SYNC_LIMIT`
- `MEMORY_EMBED_LIMIT`
- `DEFAULT_ANALYSIS_PROVIDER`
- `DEFAULT_COMPUTE_PROVIDER`

### Adminer

The local Compose stack includes Adminer for database inspection.

- URL: `http://localhost:8082`
- System: `PostgreSQL`
- Server: `postgres` from inside the Compose network, or `host.docker.internal` / `localhost` from an external client
- Username: `lab`
- Password: `lab`
- Database: `autolab`

## Docs

- [Product spec](./automated-research-lab-spec.md)
- [Implementation plan](./automated-research-lab-implementation-plan.md)
- [Technical design](./automated-research-lab-technical-design.md)

## Current API

- `GET /healthz`
- `GET /readyz`
- `GET /api/v1/research-items`
- `GET /api/v1/scout/findings`
- `GET /api/v1/threads`
- `GET /api/v1/proposals`
- `GET /api/v1/reports`
- `GET /api/v1/proposal-reviews`
- `GET /api/v1/experiments`
- `GET /api/v1/discovery`
- `GET /api/v1/memory/search`
- `GET /api/v1/manifests/current`
- `POST /api/v1/admin/ingest/arxiv`
- `POST /api/v1/admin/scout/run`
- `POST /api/v1/admin/architect/run`
- `POST /api/v1/admin/review/run`
- `POST /api/v1/admin/engineer/dispatch`
- `POST /api/v1/admin/engineer/sync`
- `POST /api/v1/admin/chronicler/run`
- `POST /api/v1/admin/manifests/rebuild`
- `POST /api/v1/admin/memory/embed`
- `POST /api/v1/admin/proposals/{id}/approve`
- `POST /api/v1/admin/research-items/{id}/hydrate-full-text`

The list endpoints are wired to Postgres. Use `POST /api/v1/admin/ingest/arxiv` to populate the research inbox from arXiv, then `POST /api/v1/admin/research-items/{id}/hydrate-full-text` to fetch and extract a paper PDF for a promising item. That hydration path now stores both:

- a raw `source_pdf` artifact on local disk
- a readable `full_text` source document in Postgres

Local artifacts are written under `ARTIFACTS_DIR`, which defaults to `.data/artifacts`.

Scout discovery is now split conceptually:

- source polling ingests raw papers into the inbox
- `POST /api/v1/admin/scout/run` runs parallel domain-specific Scout triage over `research_items(status='ingested')`
- `GET /api/v1/scout/findings` shows the resulting recommendations
- `POST /api/v1/admin/architect/run` converts `scout_recommendation='propose'` items into draft proposals and seed threads
- `POST /api/v1/admin/review/run` adds council-lite heuristic reviews and moves draft proposals to `under_review`
- `POST /api/v1/admin/proposals/{id}/approve` performs the first manual approval step and marks a proposal `approved`
- `POST /api/v1/admin/engineer/dispatch` creates experiments plus provider-backed run records from approved proposals
- `POST /api/v1/admin/engineer/sync` syncs active runs into metrics, eval-log artifacts, and discovery entries
- `POST /api/v1/admin/chronicler/run` converts succeeded experiments into published reports and report artifacts
- `POST /api/v1/admin/manifests/rebuild` rebuilds the current global manifest from reports and discovery entries
- `GET /api/v1/discovery` shows the discovery board stream, including Engineer results
- `POST /api/v1/admin/memory/embed` chunks and embeds stored paper/report text into `memory_chunks`
- `GET /api/v1/memory/search?q=...` retrieves semantically similar paper chunks plus matching reports

The planning layer now uses a provider-backed structured-analysis interface:

- Scout uses the configured analysis provider to score papers with canonical URL, PDF artifact, and full-text snippet context
- Architect uses the same provider contract to draft thread/proposal content
- Reviewer uses the provider contract to generate proposal-review judgments

The default local provider is `mock`, which keeps the system deterministic while preserving the interface needed for real document-capable model providers later.
