# Engineer + Critic Harness Implementation Plan

**Goal:** Replace the v1 dispatcher-only Engineer with a code-authoring OpenCode-driven agent, introduce a Go-native Critic that adversarially reviews iterations, and carry the surrounding data model, workspace, supervision, and operator-UI work needed for the whole loop to function end-to-end.

**Source of truth:** `engineer-critic-harness-design.md` is authoritative. When this plan and the design doc diverge, follow the design doc and update this plan before implementing.

**How to read this plan:** Phase 0 and persisted contracts are authoritative. Later-phase inline code blocks are implementation sketches and acceptance-test anchors, not a mandate to copy every field name or helper verbatim if the repo's real seams differ. Preserve the contract, keep the acceptance criteria honest, and update the plan when implementation reality forces a local choice.

**Architecture:** Control plane spawns one long-lived `opencode serve` daemon per host. Per experiment, it creates a workspace under `AUTOLAB_RESEARCH_ROOT/<thread>/<experiment>/` (git + uv venv), starts an OpenCode session pinned to that directory, exposes an MCP server via `mark3labs/mcp-go` mounted on the existing Chi router, and consumes the SSE event stream to persist every turn and tool call. On `declare_ready_for_review`, the control plane git-commits a snapshot tag and invokes a fresh-context Go Critic (`internal/critic/`) that returns a structured verdict routing to `launch_full | revise | block | escalate_to_architect | conclusive`; the Critic verdict and summary are the durable iteration-to-iteration handoff, while the Engineer scratchpad remains supplementary.

**Tech Stack:** Go 1.25.5, PostgreSQL 17 + pgvector, pgx/v5, Chi v5, OpenCode v1.4.11 (pinned), `github.com/sst/opencode-sdk-go@v0.19.2` (with hand-rolled HTTP fallback for `/v2` surfaces), `github.com/mark3labs/mcp-go@v0.48.0`, `uv` for Python venv, React 19 + TanStack Router/Query, Zod.

**Research sources consulted (April 2026):**
- Current engineer dispatcher/sync flow (`internal/engineer/service.go`), template manifest model, provider fallback logic.
- Go-native LLM service pattern (`internal/chronicler/`, `internal/architect/`, `internal/scout/`, `internal/reviewer/`), `AnalysisProvider` interface, `llmtrace.Persist()`, prompt versioning.
- Migration conventions (30 existing migrations), idempotent `ALTER TABLE DROP/ADD CONSTRAINT` pattern, TEXT+CHECK enums, partial indexes.
- Control-plane wiring in `internal/app/app.go:62–592`, automation loop in `internal/automation/discovery.go`, job manager in `internal/jobs/manager.go`, live broker in `internal/live/broker.go`, Chi router in `internal/httpserver/router.go`.
- Compute provider interface (`internal/providers/compute.go`), `ErrProviderRunNotFound`, `PreflightError`, Modal + local-python subprocess patterns.
- Frontend patterns: `web/src/router.tsx`, `web/src/routes/experiments/$experimentId.tsx`, `web/src/lib/api-client.ts`, `web/src/lib/live-updates.tsx`, glass-UI tokens in `web/src/styles/globals.css`.
- OpenCode architecture: client/server daemon, SSE `/event`, `message.updated` carries tokens/cost on assistant role, `message.part.updated` carries tool calls, `permission.asked`/`replied` are approval gates. AGENTS.md + `opencode.json` for per-workspace config. Plan vs build agents, `format: {type: "json_schema", schema}` for structured output per turn.
- MCP hosting: `mark3labs/mcp-go` via `NewStreamableHTTPServer` mountable on Chi.

---

## Table of Contents

- Phase 0 — Data model and scaffolding (Tasks 0.1 – 0.15)
- Phase 1 — Workspace model (Tasks 1.1 – 1.8)
- Phase 2 — Critic service (Tasks 2.1 – 2.5)
- Phase 3 — Engineer harness (Tasks 3.1 – 3.12)
- Phase 4 — Outer loop (Tasks 4.1 – 4.7)
- Phase 5 — Operator UI (Tasks 5.1 – 5.6)
- Phase 6 — Hardening and dogfooding (Tasks 6.1 – 6.6)
- Self-review

---

## Global Conventions

- **Commits:** conventional-commit style, matching recent history (e.g., `feat: add engineer_sessions table`). One commit per task (after all task steps pass).
- **Tests:** add `_test.go` next to source file. Use existing mock analysis provider for LLM-backed services. Use `testing.TempDir()` for any filesystem work. Never mock the DB — use the real pgxpool against the dev database (see `make db-up && make migrate` for setup).
- **Logging:** `*slog.Logger` injected via constructor, structured JSON output, never `fmt.Printf`.
- **Errors:** wrap with `fmt.Errorf("operation: %w", err)`. HTTP handlers use `writeError(w, status, code, message)` from `internal/api/errors.go`.
- **DO NOT** modify `internal/engineer/service.go` Dispatch/Sync signatures — they must stay binary-compatible for the existing local-python smoke path.
- **Frontend file naming:** kebab-case files under `web/src/`; component names PascalCase.
- **Before each task:** run `git status` to confirm clean tree or confirm you're resuming a known WIP.
- **Iteration handoff:** when the plan mentions compressed scratchpad context, treat the Critic-authored or control-plane-composed review summary as the durable next-iteration input. The Engineer's `scratchpad.md` is useful operator/debug context, not the sole persisted memory.

---

## Phase 0 — Data model and scaffolding

Rationale: every later phase writes to tables that don't exist yet. Phase 0 ships the DDL, stores, seed updates, and config keys in one coherent wave so the rest of the plan can freely reference them.

### Task 0.1: Migration 000031 — workflow_kinds + prompt_roles extension + `engineer_sessions` table

**Files:**
- Create: `migrations/000031_engineer_sessions.up.sql`
- Create: `migrations/000031_engineer_sessions.down.sql`

- [ ] **Step 1: Write the up migration**

File `migrations/000031_engineer_sessions.up.sql`:
```sql
-- Extend workflow_kinds enum with engineer+critic values.
ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;
ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'scout',
    'architect',
    'architect_thread_plan',
    'review',
    'council',
    'engineer_dispatch',
    'engineer_sync',
    'engineer_session',
    'engineer_iteration',
    'critic_review',
    'chronicler',
    'manifest_rebuild',
    'manifest_refresh',
    'discovery_sync',
    'web_discovery',
    'taste_backtest',
    'taste_convergence',
    'taste_internal_consistency',
    'taste_compare',
    'taste_outcome_backfill',
    'taste_rollup_refresh',
    'scout_source_scan',
    'scout_corroborate',
    'scout_hydrate',
    'scout_merge',
    'strategic_council'
  ));

-- Extend prompt_roles for Engineer/Critic prompt version tracking.
ALTER TABLE prompt_versions DROP CONSTRAINT IF EXISTS prompt_versions_role_check;
ALTER TABLE prompt_versions
  ADD CONSTRAINT prompt_versions_role_check
  CHECK (role IN (
    'scout',
    'architect',
    'reviewer',
    'council',
    'strategic_council',
    'engineer',
    'critic',
    'chronicler',
    'manifest'
  ));

-- engineer_sessions: one row per Engineer OpenCode session (one per experiment).
CREATE TABLE IF NOT EXISTS engineer_sessions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  experiment_id UUID NOT NULL UNIQUE REFERENCES experiments(id) ON DELETE CASCADE,
  opencode_version TEXT NOT NULL,
  opencode_session_id TEXT,
  status TEXT NOT NULL DEFAULT 'running'
    CHECK (status IN ('running','completed','blocked','budget_exceeded','timeout','killed')),
  terminal_reason TEXT NOT NULL DEFAULT '',
  iteration_count INT NOT NULL DEFAULT 0,
  total_tokens_in BIGINT NOT NULL DEFAULT 0,
  total_tokens_out BIGINT NOT NULL DEFAULT 0,
  total_cost_cents BIGINT NOT NULL DEFAULT 0,
  disk_bytes_peak BIGINT NOT NULL DEFAULT 0,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  ended_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_engineer_sessions_updated_at
BEFORE UPDATE ON engineer_sessions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS idx_engineer_sessions_status_created_at
  ON engineer_sessions (status, created_at DESC);
```

- [ ] **Step 2: Write the down migration**

File `migrations/000031_engineer_sessions.down.sql`:
```sql
DROP INDEX IF EXISTS idx_engineer_sessions_status_created_at;
DROP TRIGGER IF EXISTS trg_engineer_sessions_updated_at ON engineer_sessions;
DROP TABLE IF EXISTS engineer_sessions;

ALTER TABLE prompt_versions DROP CONSTRAINT IF EXISTS prompt_versions_role_check;
ALTER TABLE prompt_versions
  ADD CONSTRAINT prompt_versions_role_check
  CHECK (role IN (
    'scout','architect','reviewer','council','strategic_council','chronicler','manifest'
  ));

ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;
ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest','scout','architect','architect_thread_plan','review','council',
    'engineer_dispatch','engineer_sync','chronicler','manifest_rebuild',
    'manifest_refresh','discovery_sync','web_discovery','taste_backtest',
    'taste_convergence','taste_internal_consistency','taste_compare',
    'taste_outcome_backfill','taste_rollup_refresh','scout_source_scan',
    'scout_corroborate','scout_hydrate','scout_merge','strategic_council'
  ));
```

- [ ] **Step 3: Run migration against dev DB**

```bash
make db-up
make migrate
```

Expected output: final line contains `migrations: 31/u ...` or equivalent success indicator. Then confirm:

```bash
psql postgres://lab:lab@localhost:5432/autolab -c "\d engineer_sessions"
```
Expected: table definition shows all 14 columns, the CHECK constraint on `status`, and the unique constraint on `experiment_id`.

- [ ] **Step 4: Run down/up cycle to verify reversibility**

```bash
psql postgres://lab:lab@localhost:5432/autolab -f migrations/000031_engineer_sessions.down.sql
psql postgres://lab:lab@localhost:5432/autolab -c "SELECT 1 FROM pg_tables WHERE tablename='engineer_sessions'"
```
Expected: `(0 rows)`. Then re-run:
```bash
psql postgres://lab:lab@localhost:5432/autolab -f migrations/000031_engineer_sessions.up.sql
```
Expected: clean apply, no errors.

- [ ] **Step 5: Commit**

```bash
git add migrations/000031_engineer_sessions.up.sql migrations/000031_engineer_sessions.down.sql
git commit -m "feat(db): add engineer_sessions table and extend workflow/prompt enums"
```

---

### Task 0.2: Migration 000032 — `engineer_iterations` table

**Files:**
- Create: `migrations/000032_engineer_iterations.up.sql`
- Create: `migrations/000032_engineer_iterations.down.sql`

- [ ] **Step 1: Write the up migration**

File `migrations/000032_engineer_iterations.up.sql`:
```sql
CREATE TABLE IF NOT EXISTS engineer_iterations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  session_id UUID NOT NULL REFERENCES engineer_sessions(id) ON DELETE CASCADE,
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  iteration_number INT NOT NULL CHECK (iteration_number >= 1),
  status TEXT NOT NULL DEFAULT 'authoring'
    CHECK (status IN ('authoring','ready_for_review','reviewed','resumed','terminal')),
  mode TEXT NOT NULL DEFAULT 'plan' CHECK (mode IN ('plan','build')),
  ready_git_sha TEXT,
  ready_git_tag TEXT,
  scratchpad TEXT NOT NULL DEFAULT '',
  critic_verdict TEXT,
  tokens_in BIGINT NOT NULL DEFAULT 0,
  tokens_out BIGINT NOT NULL DEFAULT 0,
  cost_cents BIGINT NOT NULL DEFAULT 0,
  turn_count INT NOT NULL DEFAULT 0,
  tool_call_count INT NOT NULL DEFAULT 0,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  ready_at TIMESTAMPTZ,
  ended_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (session_id, iteration_number)
);

CREATE TRIGGER trg_engineer_iterations_updated_at
BEFORE UPDATE ON engineer_iterations
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS idx_engineer_iterations_session_number
  ON engineer_iterations (session_id, iteration_number DESC);

CREATE INDEX IF NOT EXISTS idx_engineer_iterations_status_created_at
  ON engineer_iterations (status, created_at DESC);
```

- [ ] **Step 2: Write the down migration**

File `migrations/000032_engineer_iterations.down.sql`:
```sql
DROP INDEX IF EXISTS idx_engineer_iterations_status_created_at;
DROP INDEX IF EXISTS idx_engineer_iterations_session_number;
DROP TRIGGER IF EXISTS trg_engineer_iterations_updated_at ON engineer_iterations;
DROP TABLE IF EXISTS engineer_iterations;
```

- [ ] **Step 3: Apply and verify**

```bash
make migrate
psql postgres://lab:lab@localhost:5432/autolab -c "\d engineer_iterations"
```
Expected: 21 columns, FK on `session_id` cascades, unique on `(session_id, iteration_number)`.

- [ ] **Step 4: Commit**

```bash
git add migrations/000032_engineer_iterations.up.sql migrations/000032_engineer_iterations.down.sql
git commit -m "feat(db): add engineer_iterations table"
```

---

### Task 0.3: Migration 000033 — `critic_reviews` table

**Files:**
- Create: `migrations/000033_critic_reviews.up.sql`
- Create: `migrations/000033_critic_reviews.down.sql`

- [ ] **Step 1: Write the up migration**

File `migrations/000033_critic_reviews.up.sql`:
```sql
CREATE TABLE IF NOT EXISTS critic_reviews (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  iteration_id UUID NOT NULL REFERENCES engineer_iterations(id) ON DELETE CASCADE,
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  reviewed_git_sha TEXT NOT NULL,
  review_stage TEXT NOT NULL DEFAULT 'pre_launch'
    CHECK (review_stage IN ('pre_launch','post_run')),
  verdict TEXT NOT NULL
    CHECK (verdict IN ('launch_full','revise','block','escalate_to_architect','conclusive')),
  feedback_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  confidence NUMERIC(5,4) NOT NULL DEFAULT 0
    CHECK (confidence >= 0 AND confidence <= 1),
  flagged_issues JSONB NOT NULL DEFAULT '[]'::jsonb,
  llm_run_id UUID REFERENCES llm_runs(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_critic_reviews_iteration_created_at
  ON critic_reviews (iteration_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_critic_reviews_verdict_created_at
  ON critic_reviews (verdict, created_at DESC);
```

- [ ] **Step 2: Write the down migration**

File `migrations/000033_critic_reviews.down.sql`:
```sql
DROP INDEX IF EXISTS idx_critic_reviews_verdict_created_at;
DROP INDEX IF EXISTS idx_critic_reviews_iteration_created_at;
DROP TABLE IF EXISTS critic_reviews;
```

- [ ] **Step 3: Apply and verify**

```bash
make migrate
psql postgres://lab:lab@localhost:5432/autolab -c "\d critic_reviews"
```
Expected: 10 columns, verdict CHECK constraint present.

- [ ] **Step 4: Commit**

```bash
git add migrations/000033_critic_reviews.up.sql migrations/000033_critic_reviews.down.sql
git commit -m "feat(db): add critic_reviews table"
```

---

### Task 0.4: Migration 000034 — `experiments.workspace_path` + `experiments.workspace_git_root`

**Files:**
- Create: `migrations/000034_experiments_workspace.up.sql`
- Create: `migrations/000034_experiments_workspace.down.sql`

- [ ] **Step 1: Write the up migration**

File `migrations/000034_experiments_workspace.up.sql`:
```sql
ALTER TABLE experiments
  ADD COLUMN IF NOT EXISTS workspace_path TEXT,
  ADD COLUMN IF NOT EXISTS workspace_git_root TEXT;

CREATE INDEX IF NOT EXISTS idx_experiments_workspace_path
  ON experiments (workspace_path)
  WHERE workspace_path IS NOT NULL;
```

- [ ] **Step 2: Write the down migration**

File `migrations/000034_experiments_workspace.down.sql`:
```sql
DROP INDEX IF EXISTS idx_experiments_workspace_path;
ALTER TABLE experiments
  DROP COLUMN IF EXISTS workspace_git_root,
  DROP COLUMN IF EXISTS workspace_path;
```

- [ ] **Step 3: Apply and verify**

```bash
make migrate
psql postgres://lab:lab@localhost:5432/autolab -c "\d experiments" | grep -E "workspace_(path|git_root)"
```
Expected: both columns present.

- [ ] **Step 4: Commit**

```bash
git add migrations/000034_experiments_workspace.up.sql migrations/000034_experiments_workspace.down.sql
git commit -m "feat(db): add experiments.workspace_path and workspace_git_root"
```

---

### Task 0.5: Migration 000035 — `experiment_runs.git_sha` + `experiment_runs.iteration`

**Files:**
- Create: `migrations/000035_experiment_runs_git_iteration.up.sql`
- Create: `migrations/000035_experiment_runs_git_iteration.down.sql`

- [ ] **Step 1: Write the up migration**

File `migrations/000035_experiment_runs_git_iteration.up.sql`:
```sql
ALTER TABLE experiment_runs
  ADD COLUMN IF NOT EXISTS git_sha TEXT,
  ADD COLUMN IF NOT EXISTS iteration INT CHECK (iteration IS NULL OR iteration >= 1);

CREATE UNIQUE INDEX IF NOT EXISTS idx_experiment_runs_experiment_iteration
  ON experiment_runs (experiment_id, iteration)
  WHERE iteration IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_experiment_runs_git_sha
  ON experiment_runs (git_sha)
  WHERE git_sha IS NOT NULL;
```

- [ ] **Step 2: Write the down migration**

File `migrations/000035_experiment_runs_git_iteration.down.sql`:
```sql
DROP INDEX IF EXISTS idx_experiment_runs_git_sha;
DROP INDEX IF EXISTS idx_experiment_runs_experiment_iteration;
ALTER TABLE experiment_runs
  DROP COLUMN IF EXISTS iteration,
  DROP COLUMN IF EXISTS git_sha;
```

- [ ] **Step 3: Apply and verify**

```bash
make migrate
psql postgres://lab:lab@localhost:5432/autolab -c "\d experiment_runs" | grep -E "git_sha|iteration"
```
Expected: both columns present, partial unique index visible in `\di`.

- [ ] **Step 4: Commit**

```bash
git add migrations/000035_experiment_runs_git_iteration.up.sql migrations/000035_experiment_runs_git_iteration.down.sql
git commit -m "feat(db): add experiment_runs.git_sha and iteration"
```

---

### Task 0.6: Migration 000036 — `proposals.success_criteria_json`

**Files:**
- Create: `migrations/000036_proposals_success_criteria.up.sql`
- Create: `migrations/000036_proposals_success_criteria.down.sql`

- [ ] **Step 1: Write the up migration**

File `migrations/000036_proposals_success_criteria.up.sql`:
```sql
ALTER TABLE proposals
  ADD COLUMN IF NOT EXISTS success_criteria_json JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE INDEX IF NOT EXISTS idx_proposals_success_criteria_present
  ON proposals (id)
  WHERE success_criteria_json IS NOT NULL
    AND success_criteria_json <> '{}'::jsonb;
```

- [ ] **Step 2: Write the down migration**

File `migrations/000036_proposals_success_criteria.down.sql`:
```sql
DROP INDEX IF EXISTS idx_proposals_success_criteria_present;
ALTER TABLE proposals
  DROP COLUMN IF EXISTS success_criteria_json;
```

- [ ] **Step 3: Apply and verify**

```bash
make migrate
psql postgres://lab:lab@localhost:5432/autolab -c "\d proposals" | grep success_criteria
```
Expected: `success_criteria_json | jsonb`.

- [ ] **Step 4: Commit**

```bash
git add migrations/000036_proposals_success_criteria.up.sql migrations/000036_proposals_success_criteria.down.sql
git commit -m "feat(db): add proposals.success_criteria_json"
```

---

### Task 0.7: Migration 000037 — `engineer_tool_calls` table (OpenCode event ingest)

**Files:**
- Create: `migrations/000037_engineer_tool_calls.up.sql`
- Create: `migrations/000037_engineer_tool_calls.down.sql`

Rationale (from design §14): "Every tool call (file read/write, bash exec, MCP tool call) is logged with inputs and truncated outputs to a `engineer_tool_calls` table or equivalent." This is derived from `message.part.updated` events where `part.type == "tool"` and `state.status == "completed"` or `"error"`.

- [ ] **Step 1: Write the up migration**

File `migrations/000037_engineer_tool_calls.up.sql`:
```sql
CREATE TABLE IF NOT EXISTS engineer_tool_calls (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  iteration_id UUID NOT NULL REFERENCES engineer_iterations(id) ON DELETE CASCADE,
  opencode_message_id TEXT NOT NULL,
  opencode_part_id TEXT NOT NULL,
  tool_name TEXT NOT NULL,
  tool_source TEXT NOT NULL DEFAULT 'builtin'
    CHECK (tool_source IN ('builtin','mcp_autolab','mcp_other')),
  status TEXT NOT NULL
    CHECK (status IN ('pending','running','completed','error')),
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
```

- [ ] **Step 2: Write the down migration**

File `migrations/000037_engineer_tool_calls.down.sql`:
```sql
DROP INDEX IF EXISTS idx_engineer_tool_calls_tool_status;
DROP INDEX IF EXISTS idx_engineer_tool_calls_iteration_started;
DROP TABLE IF EXISTS engineer_tool_calls;
```

- [ ] **Step 3: Apply and verify**

```bash
make migrate
psql postgres://lab:lab@localhost:5432/autolab -c "\d engineer_tool_calls"
```
Expected: 14 columns, unique constraint on `(iteration_id, opencode_message_id, opencode_part_id)`.

- [ ] **Step 4: Commit**

```bash
git add migrations/000037_engineer_tool_calls.up.sql migrations/000037_engineer_tool_calls.down.sql
git commit -m "feat(db): add engineer_tool_calls table for OpenCode tool events"
```

---

### Task 0.8: Store — `engineer_sessions`

**Files:**
- Create: `internal/research/store_engineer_sessions.go`
- Create: `internal/research/store_engineer_sessions_test.go`

- [ ] **Step 1: Write the failing test**

File `internal/research/store_engineer_sessions_test.go`:
```go
package research

import (
	"context"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestEngineerSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)

	exp := testdb.SeedExperiment(t, store)

	sess, err := store.CreateEngineerSession(ctx, CreateEngineerSessionParams{
		ExperimentID:    exp.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("CreateEngineerSession: %v", err)
	}
	if sess.Status != "running" {
		t.Fatalf("expected status=running, got %q", sess.Status)
	}

	got, ok, err := store.GetEngineerSessionByExperiment(ctx, exp.ID)
	if err != nil || !ok {
		t.Fatalf("GetEngineerSessionByExperiment: ok=%v err=%v", ok, err)
	}
	if got.ID != sess.ID {
		t.Fatalf("id mismatch: %q vs %q", got.ID, sess.ID)
	}

	if err := store.IncrementEngineerSessionIteration(ctx, sess.ID); err != nil {
		t.Fatalf("IncrementEngineerSessionIteration: %v", err)
	}
	if err := store.AddEngineerSessionUsage(ctx, sess.ID, 1234, 567, 42); err != nil {
		t.Fatalf("AddEngineerSessionUsage: %v", err)
	}
	if err := store.TerminateEngineerSession(ctx, sess.ID, "completed", "critic_conclusive"); err != nil {
		t.Fatalf("TerminateEngineerSession: %v", err)
	}

	got, _, _ = store.GetEngineerSessionByExperiment(ctx, exp.ID)
	if got.Status != "completed" || got.IterationCount != 1 || got.TotalCostCents != 42 || got.EndedAt == nil {
		t.Fatalf("unexpected terminal state: %+v", got)
	}
}
```

- [ ] **Step 2: Run test to confirm it fails (Create* not yet implemented)**

```bash
go test ./internal/research/ -run TestEngineerSessionLifecycle -v
```
Expected: FAIL with `store.CreateEngineerSession undefined`.

- [ ] **Step 3: Write minimal implementation**

File `internal/research/store_engineer_sessions.go`:
```go
package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type EngineerSession struct {
	ID                string
	ExperimentID      string
	OpencodeVersion   string
	OpencodeSessionID *string
	Status            string
	TerminalReason    string
	IterationCount    int
	TotalTokensIn     int64
	TotalTokensOut    int64
	TotalCostCents    int64
	DiskBytesPeak     int64
	MetadataJSON      json.RawMessage
	StartedAt         time.Time
	EndedAt           *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type CreateEngineerSessionParams struct {
	ExperimentID      string
	OpencodeVersion   string
	OpencodeSessionID *string
	MetadataJSON      json.RawMessage
}

func (s *Store) CreateEngineerSession(ctx context.Context, p CreateEngineerSessionParams) (EngineerSession, error) {
	if s.db == nil {
		return EngineerSession{}, fmt.Errorf("database not configured")
	}
	metadata := coalesceJSON(p.MetadataJSON, json.RawMessage(`{}`))
	var sess EngineerSession
	err := s.db.QueryRow(ctx, `
		INSERT INTO engineer_sessions (experiment_id, opencode_version, opencode_session_id, metadata)
		VALUES ($1::uuid, $2, $3, $4)
		RETURNING
			id::text, experiment_id::text, opencode_version, opencode_session_id,
			status, terminal_reason, iteration_count,
			total_tokens_in, total_tokens_out, total_cost_cents, disk_bytes_peak,
			metadata, started_at, ended_at, created_at, updated_at
	`, p.ExperimentID, p.OpencodeVersion, nullableStringPtr(p.OpencodeSessionID), metadata).Scan(
		&sess.ID, &sess.ExperimentID, &sess.OpencodeVersion, &sess.OpencodeSessionID,
		&sess.Status, &sess.TerminalReason, &sess.IterationCount,
		&sess.TotalTokensIn, &sess.TotalTokensOut, &sess.TotalCostCents, &sess.DiskBytesPeak,
		&sess.MetadataJSON, &sess.StartedAt, &sess.EndedAt, &sess.CreatedAt, &sess.UpdatedAt,
	)
	if err != nil {
		return EngineerSession{}, fmt.Errorf("create engineer session: %w", err)
	}
	s.publishLiveUpdate("engineer_session_created",
		[]string{"experiments", "control-plane"},
		Ref{Kind: "experiment", ID: sess.ExperimentID},
		Ref{Kind: "engineer_session", ID: sess.ID})
	return sess, nil
}

func (s *Store) GetEngineerSession(ctx context.Context, id string) (EngineerSession, bool, error) {
	return s.queryEngineerSession(ctx, `WHERE id = $1::uuid`, id)
}

func (s *Store) GetEngineerSessionByExperiment(ctx context.Context, experimentID string) (EngineerSession, bool, error) {
	return s.queryEngineerSession(ctx, `WHERE experiment_id = $1::uuid`, experimentID)
}

func (s *Store) queryEngineerSession(ctx context.Context, whereClause string, arg string) (EngineerSession, bool, error) {
	if s.db == nil {
		return EngineerSession{}, false, fmt.Errorf("database not configured")
	}
	var sess EngineerSession
	query := `
		SELECT id::text, experiment_id::text, opencode_version, opencode_session_id,
		       status, terminal_reason, iteration_count,
		       total_tokens_in, total_tokens_out, total_cost_cents, disk_bytes_peak,
		       metadata, started_at, ended_at, created_at, updated_at
		FROM engineer_sessions ` + whereClause
	err := s.db.QueryRow(ctx, query, arg).Scan(
		&sess.ID, &sess.ExperimentID, &sess.OpencodeVersion, &sess.OpencodeSessionID,
		&sess.Status, &sess.TerminalReason, &sess.IterationCount,
		&sess.TotalTokensIn, &sess.TotalTokensOut, &sess.TotalCostCents, &sess.DiskBytesPeak,
		&sess.MetadataJSON, &sess.StartedAt, &sess.EndedAt, &sess.CreatedAt, &sess.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return EngineerSession{}, false, nil
	}
	if err != nil {
		return EngineerSession{}, false, fmt.Errorf("query engineer session: %w", err)
	}
	return sess, true, nil
}

func (s *Store) IncrementEngineerSessionIteration(ctx context.Context, id string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx,
		`UPDATE engineer_sessions SET iteration_count = iteration_count + 1, updated_at = NOW() WHERE id = $1::uuid`,
		id)
	if err != nil {
		return fmt.Errorf("increment iteration: %w", err)
	}
	return nil
}

func (s *Store) AddEngineerSessionUsage(ctx context.Context, id string, tokensIn, tokensOut, costCents int64) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET total_tokens_in = total_tokens_in + $2,
		    total_tokens_out = total_tokens_out + $3,
		    total_cost_cents = total_cost_cents + $4,
		    updated_at = NOW()
		WHERE id = $1::uuid
	`, id, tokensIn, tokensOut, costCents)
	if err != nil {
		return fmt.Errorf("add engineer session usage: %w", err)
	}
	return nil
}

func (s *Store) UpdateEngineerSessionDiskPeak(ctx context.Context, id string, diskBytes int64) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET disk_bytes_peak = GREATEST(disk_bytes_peak, $2),
		    updated_at = NOW()
		WHERE id = $1::uuid
	`, id, diskBytes)
	return err
}

func (s *Store) SetEngineerSessionOpencodeID(ctx context.Context, id, opencodeSessionID string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx,
		`UPDATE engineer_sessions SET opencode_session_id = $2, updated_at = NOW() WHERE id = $1::uuid`,
		id, opencodeSessionID)
	return err
}

func (s *Store) TerminateEngineerSession(ctx context.Context, id, status, terminalReason string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET status = $2, terminal_reason = $3, ended_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid
	`, id, status, terminalReason)
	if err != nil {
		return fmt.Errorf("terminate engineer session: %w", err)
	}
	s.publishLiveUpdate("engineer_session_terminated",
		[]string{"experiments", "control-plane"},
		Ref{Kind: "engineer_session", ID: id})
	return nil
}
```

Note: `publishLiveUpdate`, `coalesceJSON`, and `nullableStringPtr` are existing helpers in `internal/research/store.go`. `Ref` is defined in `internal/live/`. If the signatures don't exactly match, grep for current usage (e.g. in `store_experiments.go`) and mirror it. `testdb.NewStore` and `testdb.SeedExperiment` are helpers defined in Task 0.12 — if running tests in isolation before Task 0.12 lands, fall back to the existing `research.NewStore(postgresPool)` pattern used in `internal/research/store_status_test.go`.

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/research/ -run TestEngineerSessionLifecycle -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/research/store_engineer_sessions.go internal/research/store_engineer_sessions_test.go
git commit -m "feat(research): add engineer_sessions store methods"
```

---

### Task 0.9: Store — `engineer_iterations`

**Files:**
- Create: `internal/research/store_engineer_iterations.go`
- Create: `internal/research/store_engineer_iterations_test.go`

- [ ] **Step 1: Write the failing test**

File `internal/research/store_engineer_iterations_test.go`:
```go
package research

import (
	"context"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestEngineerIterationLifecycle(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)
	sess, _ := store.CreateEngineerSession(ctx, CreateEngineerSessionParams{
		ExperimentID: exp.ID, OpencodeVersion: "v1.4.11",
	})

	it, err := store.CreateEngineerIteration(ctx, CreateEngineerIterationParams{
		SessionID: sess.ID, IterationNumber: 1, Mode: "plan",
	})
	if err != nil {
		t.Fatalf("CreateEngineerIteration: %v", err)
	}
	if it.Status != "authoring" {
		t.Fatalf("expected authoring, got %q", it.Status)
	}

	if err := store.MarkEngineerIterationReady(ctx, MarkEngineerIterationReadyParams{
		IterationID: it.ID,
		GitSHA:      "abc1234",
		GitTag:      "iter-1-ready",
		Scratchpad:  "tried approach A, smoke passed",
	}); err != nil {
		t.Fatalf("MarkEngineerIterationReady: %v", err)
	}

	list, err := store.ListEngineerIterationsBySession(ctx, sess.ID)
	if err != nil {
		t.Fatalf("ListEngineerIterationsBySession: %v", err)
	}
	if len(list) != 1 || list[0].Status != "ready_for_review" || list[0].ReadyGitSHA == nil || *list[0].ReadyGitSHA != "abc1234" {
		t.Fatalf("unexpected iteration list: %+v", list)
	}
}
```

- [ ] **Step 2: Run test to see it fail**

```bash
go test ./internal/research/ -run TestEngineerIterationLifecycle -v
```
Expected: FAIL with undefined methods.

- [ ] **Step 3: Write the implementation**

File `internal/research/store_engineer_iterations.go`:
```go
package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type EngineerIteration struct {
	ID              string
	SessionID       string
	WorkflowRunID   *string
	IterationNumber int
	Status          string
	Mode            string
	ReadyGitSHA     *string
	ReadyGitTag     *string
	Scratchpad      string
	CriticVerdict   *string
	TokensIn        int64
	TokensOut       int64
	CostCents       int64
	TurnCount       int
	ToolCallCount   int
	MetadataJSON    json.RawMessage
	StartedAt       time.Time
	ReadyAt         *time.Time
	EndedAt         *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type CreateEngineerIterationParams struct {
	SessionID       string
	WorkflowRunID   *string
	IterationNumber int
	Mode            string
	MetadataJSON    json.RawMessage
}

type MarkEngineerIterationReadyParams struct {
	IterationID string
	GitSHA      string
	GitTag      string
	Scratchpad  string
	TokensIn    int64
	TokensOut   int64
	CostCents   int64
	TurnCount   int
}

func (s *Store) CreateEngineerIteration(ctx context.Context, p CreateEngineerIterationParams) (EngineerIteration, error) {
	if s.db == nil {
		return EngineerIteration{}, fmt.Errorf("database not configured")
	}
	mode := p.Mode
	if mode == "" {
		mode = "plan"
	}
	metadata := coalesceJSON(p.MetadataJSON, json.RawMessage(`{}`))
	var it EngineerIteration
	err := s.db.QueryRow(ctx, `
		INSERT INTO engineer_iterations (session_id, workflow_run_id, iteration_number, mode, metadata)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING
			id::text, session_id::text, workflow_run_id, iteration_number,
			status, mode, ready_git_sha, ready_git_tag, scratchpad, critic_verdict,
			tokens_in, tokens_out, cost_cents, turn_count, tool_call_count,
			metadata, started_at, ready_at, ended_at, created_at, updated_at
	`, p.SessionID, nullableStringPtr(p.WorkflowRunID), p.IterationNumber, mode, metadata).Scan(
		&it.ID, &it.SessionID, &it.WorkflowRunID, &it.IterationNumber,
		&it.Status, &it.Mode, &it.ReadyGitSHA, &it.ReadyGitTag, &it.Scratchpad, &it.CriticVerdict,
		&it.TokensIn, &it.TokensOut, &it.CostCents, &it.TurnCount, &it.ToolCallCount,
		&it.MetadataJSON, &it.StartedAt, &it.ReadyAt, &it.EndedAt, &it.CreatedAt, &it.UpdatedAt,
	)
	if err != nil {
		return EngineerIteration{}, fmt.Errorf("create engineer iteration: %w", err)
	}
	s.publishLiveUpdate("engineer_iteration_created",
		[]string{"experiments", "control-plane"},
		Ref{Kind: "engineer_iteration", ID: it.ID},
		Ref{Kind: "engineer_session", ID: it.SessionID})
	return it, nil
}

func (s *Store) MarkEngineerIterationReady(ctx context.Context, p MarkEngineerIterationReadyParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET status = 'ready_for_review',
		    ready_git_sha = $2, ready_git_tag = $3,
		    scratchpad = $4,
		    tokens_in = $5, tokens_out = $6, cost_cents = $7, turn_count = $8,
		    ready_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid
	`, p.IterationID, p.GitSHA, p.GitTag, p.Scratchpad, p.TokensIn, p.TokensOut, p.CostCents, p.TurnCount)
	if err != nil {
		return fmt.Errorf("mark engineer iteration ready: %w", err)
	}
	s.publishLiveUpdate("engineer_iteration_ready",
		[]string{"experiments", "control-plane"},
		Ref{Kind: "engineer_iteration", ID: p.IterationID})
	return nil
}

func (s *Store) SetEngineerIterationCriticVerdict(ctx context.Context, iterationID, verdict string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET critic_verdict = $2, status = 'reviewed', updated_at = NOW()
		WHERE id = $1::uuid
	`, iterationID, verdict)
	return err
}

func (s *Store) MarkEngineerIterationTerminal(ctx context.Context, iterationID, mode string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET status = $2, ended_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid
	`, iterationID, mode)
	return err
}

func (s *Store) IncrementEngineerIterationToolCalls(ctx context.Context, iterationID string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx,
		`UPDATE engineer_iterations SET tool_call_count = tool_call_count + 1, updated_at = NOW() WHERE id = $1::uuid`,
		iterationID)
	return err
}

func (s *Store) ListEngineerIterationsBySession(ctx context.Context, sessionID string) ([]EngineerIteration, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, session_id::text, workflow_run_id, iteration_number,
		       status, mode, ready_git_sha, ready_git_tag, scratchpad, critic_verdict,
		       tokens_in, tokens_out, cost_cents, turn_count, tool_call_count,
		       metadata, started_at, ready_at, ended_at, created_at, updated_at
		FROM engineer_iterations WHERE session_id = $1::uuid
		ORDER BY iteration_number ASC
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list engineer iterations: %w", err)
	}
	defer rows.Close()
	var out []EngineerIteration
	for rows.Next() {
		var it EngineerIteration
		if err := rows.Scan(
			&it.ID, &it.SessionID, &it.WorkflowRunID, &it.IterationNumber,
			&it.Status, &it.Mode, &it.ReadyGitSHA, &it.ReadyGitTag, &it.Scratchpad, &it.CriticVerdict,
			&it.TokensIn, &it.TokensOut, &it.CostCents, &it.TurnCount, &it.ToolCallCount,
			&it.MetadataJSON, &it.StartedAt, &it.ReadyAt, &it.EndedAt, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan engineer iteration: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) GetEngineerIteration(ctx context.Context, id string) (EngineerIteration, bool, error) {
	if s.db == nil {
		return EngineerIteration{}, false, fmt.Errorf("database not configured")
	}
	var it EngineerIteration
	err := s.db.QueryRow(ctx, `
		SELECT id::text, session_id::text, workflow_run_id, iteration_number,
		       status, mode, ready_git_sha, ready_git_tag, scratchpad, critic_verdict,
		       tokens_in, tokens_out, cost_cents, turn_count, tool_call_count,
		       metadata, started_at, ready_at, ended_at, created_at, updated_at
		FROM engineer_iterations WHERE id = $1::uuid
	`, id).Scan(
		&it.ID, &it.SessionID, &it.WorkflowRunID, &it.IterationNumber,
		&it.Status, &it.Mode, &it.ReadyGitSHA, &it.ReadyGitTag, &it.Scratchpad, &it.CriticVerdict,
		&it.TokensIn, &it.TokensOut, &it.CostCents, &it.TurnCount, &it.ToolCallCount,
		&it.MetadataJSON, &it.StartedAt, &it.ReadyAt, &it.EndedAt, &it.CreatedAt, &it.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return EngineerIteration{}, false, nil
	}
	if err != nil {
		return EngineerIteration{}, false, fmt.Errorf("query engineer iteration: %w", err)
	}
	return it, true, nil
}
```

- [ ] **Step 4: Run test**

```bash
go test ./internal/research/ -run TestEngineerIterationLifecycle -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/research/store_engineer_iterations.go internal/research/store_engineer_iterations_test.go
git commit -m "feat(research): add engineer_iterations store methods"
```

---

### Task 0.10: Store — `critic_reviews` + `engineer_tool_calls`

**Files:**
- Create: `internal/research/store_critic_reviews.go`
- Create: `internal/research/store_critic_reviews_test.go`
- Create: `internal/research/store_engineer_tool_calls.go`
- Create: `internal/research/store_engineer_tool_calls_test.go`

- [ ] **Step 1: Write failing tests**

File `internal/research/store_critic_reviews_test.go`:
```go
package research

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestCreateCriticReview(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)
	sess, _ := store.CreateEngineerSession(ctx, CreateEngineerSessionParams{ExperimentID: exp.ID, OpencodeVersion: "v1.4.11"})
	it, _ := store.CreateEngineerIteration(ctx, CreateEngineerIterationParams{SessionID: sess.ID, IterationNumber: 1, Mode: "build"})

	review, err := store.CreateCriticReview(ctx, CreateCriticReviewParams{
		IterationID:    it.ID,
		ReviewedGitSHA: "sha-1",
		ReviewStage:    "pre_launch",
		Verdict:        "revise",
		FeedbackJSON:   json.RawMessage(`{"summary":"forgot to seed"}`),
		Confidence:     0.73,
		FlaggedIssues:  json.RawMessage(`[{"file":"main.py","line":10,"severity":"major"}]`),
	})
	if err != nil {
		t.Fatalf("CreateCriticReview: %v", err)
	}
	if review.Verdict != "revise" {
		t.Fatalf("unexpected verdict %q", review.Verdict)
	}

	list, err := store.ListCriticReviewsByIteration(ctx, it.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListCriticReviewsByIteration: len=%d err=%v", len(list), err)
	}
}
```

File `internal/research/store_engineer_tool_calls_test.go`:
```go
package research

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestRecordToolCall(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)
	sess, _ := store.CreateEngineerSession(ctx, CreateEngineerSessionParams{ExperimentID: exp.ID, OpencodeVersion: "v1.4.11"})
	it, _ := store.CreateEngineerIteration(ctx, CreateEngineerIterationParams{SessionID: sess.ID, IterationNumber: 1, Mode: "build"})

	err := store.RecordEngineerToolCall(ctx, RecordEngineerToolCallParams{
		IterationID:        it.ID,
		OpencodeMessageID:  "msg-1",
		OpencodePartID:     "part-1",
		ToolName:           "bash",
		ToolSource:         "builtin",
		Status:             "completed",
		InputJSON:          json.RawMessage(`{"command":"ls"}`),
		OutputTruncated:    "README.md\n",
		OutputBytesTotal:   11,
		DurationMS:         42,
	})
	if err != nil {
		t.Fatalf("RecordEngineerToolCall: %v", err)
	}

	// Upsert idempotency: repeat call should not error.
	err = store.RecordEngineerToolCall(ctx, RecordEngineerToolCallParams{
		IterationID: it.ID, OpencodeMessageID: "msg-1", OpencodePartID: "part-1",
		ToolName: "bash", ToolSource: "builtin", Status: "completed",
		InputJSON: json.RawMessage(`{"command":"ls"}`), OutputTruncated: "README.md\n",
		OutputBytesTotal: 11, DurationMS: 42,
	})
	if err != nil {
		t.Fatalf("duplicate RecordEngineerToolCall: %v", err)
	}
}
```

- [ ] **Step 2: Run tests to see them fail**

```bash
go test ./internal/research/ -run "TestCreateCriticReview|TestRecordToolCall" -v
```
Expected: FAIL — undefined.

- [ ] **Step 3: Implement `store_critic_reviews.go`**

File `internal/research/store_critic_reviews.go`:
```go
package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type CriticReview struct {
	ID             string
	IterationID    string
	WorkflowRunID  *string
	ReviewedGitSHA string
	ReviewStage    string
	Verdict        string
	FeedbackJSON   json.RawMessage
	Confidence     float64
	FlaggedIssues  json.RawMessage
	LLMRunID       *string
	CreatedAt      time.Time
}

type CreateCriticReviewParams struct {
	IterationID    string
	WorkflowRunID  *string
	ReviewedGitSHA string
	ReviewStage    string
	Verdict        string
	FeedbackJSON   json.RawMessage
	Confidence     float64
	FlaggedIssues  json.RawMessage
	LLMRunID       *string
}

func (s *Store) CreateCriticReview(ctx context.Context, p CreateCriticReviewParams) (CriticReview, error) {
	if s.db == nil {
		return CriticReview{}, fmt.Errorf("database not configured")
	}
	feedback := coalesceJSON(p.FeedbackJSON, json.RawMessage(`{}`))
	flagged := coalesceJSON(p.FlaggedIssues, json.RawMessage(`[]`))
	stage := p.ReviewStage
	if stage == "" {
		stage = "pre_launch"
	}
	var cr CriticReview
	err := s.db.QueryRow(ctx, `
		INSERT INTO critic_reviews (
			iteration_id, workflow_run_id, reviewed_git_sha, review_stage,
			verdict, feedback_json, confidence, flagged_issues, llm_run_id
		) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING
			id::text, iteration_id::text, workflow_run_id, reviewed_git_sha, review_stage,
			verdict, feedback_json, confidence, flagged_issues, llm_run_id, created_at
	`,
		p.IterationID, nullableStringPtr(p.WorkflowRunID), p.ReviewedGitSHA, stage,
		p.Verdict, feedback, p.Confidence, flagged, nullableStringPtr(p.LLMRunID)).Scan(
		&cr.ID, &cr.IterationID, &cr.WorkflowRunID, &cr.ReviewedGitSHA, &cr.ReviewStage,
		&cr.Verdict, &cr.FeedbackJSON, &cr.Confidence, &cr.FlaggedIssues, &cr.LLMRunID, &cr.CreatedAt,
	)
	if err != nil {
		return CriticReview{}, fmt.Errorf("create critic review: %w", err)
	}
	s.publishLiveUpdate("critic_review_created",
		[]string{"experiments", "llm", "control-plane"},
		Ref{Kind: "critic_review", ID: cr.ID},
		Ref{Kind: "engineer_iteration", ID: cr.IterationID})
	return cr, nil
}

func (s *Store) ListCriticReviewsByIteration(ctx context.Context, iterationID string) ([]CriticReview, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, iteration_id::text, workflow_run_id, reviewed_git_sha, review_stage,
		       verdict, feedback_json, confidence, flagged_issues, llm_run_id, created_at
		FROM critic_reviews WHERE iteration_id = $1::uuid
		ORDER BY created_at ASC
	`, iterationID)
	if err != nil {
		return nil, fmt.Errorf("list critic reviews: %w", err)
	}
	defer rows.Close()
	var out []CriticReview
	for rows.Next() {
		var cr CriticReview
		if err := rows.Scan(&cr.ID, &cr.IterationID, &cr.WorkflowRunID, &cr.ReviewedGitSHA,
			&cr.ReviewStage, &cr.Verdict, &cr.FeedbackJSON, &cr.Confidence, &cr.FlaggedIssues,
			&cr.LLMRunID, &cr.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan critic review: %w", err)
		}
		out = append(out, cr)
	}
	return out, rows.Err()
}

func (s *Store) LatestCriticReviewForIteration(ctx context.Context, iterationID string) (CriticReview, bool, error) {
	if s.db == nil {
		return CriticReview{}, false, fmt.Errorf("database not configured")
	}
	var cr CriticReview
	err := s.db.QueryRow(ctx, `
		SELECT id::text, iteration_id::text, workflow_run_id, reviewed_git_sha, review_stage,
		       verdict, feedback_json, confidence, flagged_issues, llm_run_id, created_at
		FROM critic_reviews WHERE iteration_id = $1::uuid
		ORDER BY created_at DESC LIMIT 1
	`, iterationID).Scan(&cr.ID, &cr.IterationID, &cr.WorkflowRunID, &cr.ReviewedGitSHA,
		&cr.ReviewStage, &cr.Verdict, &cr.FeedbackJSON, &cr.Confidence, &cr.FlaggedIssues,
		&cr.LLMRunID, &cr.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CriticReview{}, false, nil
	}
	if err != nil {
		return CriticReview{}, false, fmt.Errorf("latest critic review: %w", err)
	}
	return cr, true, nil
}
```

- [ ] **Step 4: Implement `store_engineer_tool_calls.go`**

File `internal/research/store_engineer_tool_calls.go`:
```go
package research

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type EngineerToolCall struct {
	ID                string
	IterationID       string
	OpencodeMessageID string
	OpencodePartID    string
	ToolName          string
	ToolSource        string
	Status            string
	InputJSON         json.RawMessage
	OutputTruncated   string
	OutputBytesTotal  int64
	ErrorMessage      string
	DurationMS        int
	StartedAt         time.Time
	FinishedAt        *time.Time
}

type RecordEngineerToolCallParams struct {
	IterationID       string
	OpencodeMessageID string
	OpencodePartID    string
	ToolName          string
	ToolSource        string
	Status            string
	InputJSON         json.RawMessage
	OutputTruncated   string
	OutputBytesTotal  int64
	ErrorMessage      string
	DurationMS        int
}

func (s *Store) RecordEngineerToolCall(ctx context.Context, p RecordEngineerToolCallParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	input := coalesceJSON(p.InputJSON, json.RawMessage(`{}`))
	source := p.ToolSource
	if source == "" {
		source = "builtin"
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO engineer_tool_calls (
			iteration_id, opencode_message_id, opencode_part_id, tool_name, tool_source,
			status, input_json, output_truncated, output_bytes_total, error_message,
			duration_ms, finished_at
		) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
		          CASE WHEN $6 IN ('completed','error') THEN NOW() ELSE NULL END)
		ON CONFLICT (iteration_id, opencode_message_id, opencode_part_id)
		DO UPDATE SET
			status = EXCLUDED.status,
			output_truncated = EXCLUDED.output_truncated,
			output_bytes_total = EXCLUDED.output_bytes_total,
			error_message = EXCLUDED.error_message,
			duration_ms = EXCLUDED.duration_ms,
			finished_at = EXCLUDED.finished_at
	`, p.IterationID, p.OpencodeMessageID, p.OpencodePartID, p.ToolName, source,
		p.Status, input, p.OutputTruncated, p.OutputBytesTotal, p.ErrorMessage, p.DurationMS)
	if err != nil {
		return fmt.Errorf("record engineer tool call: %w", err)
	}
	return nil
}

func (s *Store) ListEngineerToolCallsByIteration(ctx context.Context, iterationID string, limit int) ([]EngineerToolCall, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, iteration_id::text, opencode_message_id, opencode_part_id,
		       tool_name, tool_source, status, input_json, output_truncated,
		       output_bytes_total, error_message, duration_ms, started_at, finished_at
		FROM engineer_tool_calls
		WHERE iteration_id = $1::uuid
		ORDER BY started_at ASC
		LIMIT $2
	`, iterationID, limit)
	if err != nil {
		return nil, fmt.Errorf("list engineer tool calls: %w", err)
	}
	defer rows.Close()
	var out []EngineerToolCall
	for rows.Next() {
		var tc EngineerToolCall
		if err := rows.Scan(&tc.ID, &tc.IterationID, &tc.OpencodeMessageID, &tc.OpencodePartID,
			&tc.ToolName, &tc.ToolSource, &tc.Status, &tc.InputJSON, &tc.OutputTruncated,
			&tc.OutputBytesTotal, &tc.ErrorMessage, &tc.DurationMS, &tc.StartedAt, &tc.FinishedAt); err != nil {
			return nil, fmt.Errorf("scan engineer tool call: %w", err)
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}
```

- [ ] **Step 5: Run tests**

```bash
go test ./internal/research/ -run "TestCreateCriticReview|TestRecordToolCall" -v
```
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/research/store_critic_reviews.go internal/research/store_critic_reviews_test.go \
        internal/research/store_engineer_tool_calls.go internal/research/store_engineer_tool_calls_test.go
git commit -m "feat(research): add critic_reviews and engineer_tool_calls store methods"
```

---

### Task 0.11: Extend `store_experiments.go` and `store_proposals.go` with the new columns

**Files:**
- Modify: `internal/research/store_experiments.go` (existing)
- Modify: `internal/research/store_proposals.go` (existing)
- Modify: `internal/research/workflow_runs.go` (existing, if experiment_runs Create lives there)

- [ ] **Step 1: Find existing Experiment struct and Create/Update methods**

```bash
grep -n "type Experiment struct" internal/research/store_experiments.go
grep -n "workspace_uri" internal/research/store_experiments.go
```

Locate the Experiment struct definition and the `EnsureExperiment` / `CreateExperiment` / `GetExperiment` functions. Add fields:
```go
WorkspacePath    *string
WorkspaceGitRoot *string
```

Update scanner blocks (there will be 2–3 places scanning `experiments` columns) to include `workspace_path, workspace_git_root` in SELECT/RETURNING and `&exp.WorkspacePath, &exp.WorkspaceGitRoot` in Scan().

Add a new setter:
```go
func (s *Store) SetExperimentWorkspace(ctx context.Context, experimentID, workspacePath, workspaceGitRoot string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE experiments
		SET workspace_path = $2, workspace_git_root = $3, updated_at = NOW()
		WHERE id = $1::uuid
	`, experimentID, workspacePath, workspaceGitRoot)
	return err
}
```

- [ ] **Step 2: Extend ExperimentRun struct and ApplyExperimentRunSync**

In `internal/research/` find where ExperimentRun is defined (likely `store_experiments.go`). Add:
```go
GitSHA    *string
Iteration *int
```

Update relevant scanner and RETURNING clauses. Add:
```go
func (s *Store) SetExperimentRunIterationAndSHA(ctx context.Context, runID, gitSHA string, iteration int) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE experiment_runs
		SET git_sha = $2, iteration = $3, updated_at = NOW()
		WHERE id = $1::uuid
	`, runID, gitSHA, iteration)
	return err
}
```

- [ ] **Step 3: Extend Proposal struct with SuccessCriteriaJSON**

In `internal/research/store_proposals.go`, add field:
```go
SuccessCriteriaJSON json.RawMessage
```
Update scanner. Add setter:
```go
func (s *Store) SetProposalSuccessCriteria(ctx context.Context, proposalID string, criteria json.RawMessage) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE proposals
		SET success_criteria_json = $2, updated_at = NOW()
		WHERE id = $1::uuid
	`, proposalID, coalesceJSON(criteria, json.RawMessage(`{}`)))
	return err
}
```

- [ ] **Step 4: Write a targeted test**

File `internal/research/store_new_columns_test.go`:
```go
package research

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestSetExperimentWorkspaceAndGitSHA(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)

	if err := store.SetExperimentWorkspace(ctx, exp.ID, "/tmp/autolab/exp-1", "/tmp/autolab/exp-1"); err != nil {
		t.Fatalf("SetExperimentWorkspace: %v", err)
	}
	got, _, _ := store.GetExperiment(ctx, exp.ID)
	if got.WorkspacePath == nil || *got.WorkspacePath != "/tmp/autolab/exp-1" {
		t.Fatalf("workspace_path mismatch: %+v", got.WorkspacePath)
	}
}

func TestSetProposalSuccessCriteria(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	prop := testdb.SeedProposal(t, store)

	crit := json.RawMessage(`{"metrics":["accuracy"],"thresholds":{"accuracy":0.72}}`)
	if err := store.SetProposalSuccessCriteria(ctx, prop.ID, crit); err != nil {
		t.Fatalf("SetProposalSuccessCriteria: %v", err)
	}
	got, _, _ := store.GetProposal(ctx, prop.ID)
	if len(got.SuccessCriteriaJSON) == 0 {
		t.Fatalf("expected criteria to be set")
	}
}
```

- [ ] **Step 5: Run tests**

```bash
go test ./internal/research/ -run "TestSetExperimentWorkspaceAndGitSHA|TestSetProposalSuccessCriteria" -v
```
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/research/store_experiments.go internal/research/store_proposals.go \
        internal/research/workflow_runs.go internal/research/store_new_columns_test.go
git commit -m "feat(research): extend experiments/experiment_runs/proposals with engineer columns"
```

---

### Task 0.12: Testdb helper package

**Files:**
- Create: `internal/testdb/testdb.go`
- Create: `internal/testdb/fixtures.go`

Rationale: Phase 0 tests need a shared helper that produces a clean `*research.Store` pointing at the dev DB (or skips on CI where the DB is missing). Mirrors the pattern already used by `internal/research/store_status_test.go`.

- [ ] **Step 1: Implement testdb helper**

File `internal/testdb/testdb.go`:
```go
package testdb

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func NewStore(t *testing.T) *research.Store {
	t.Helper()
	dsn := os.Getenv("AUTOLAB_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://lab:lab@localhost:5432/autolab?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("skipping DB test, cannot connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return research.NewStore(pool)
}
```

File `internal/testdb/fixtures.go`:
```go
package testdb

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func SeedProposal(t *testing.T, store *research.Store) research.Proposal {
	t.Helper()
	ctx := context.Background()

	thread, err := store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		Title: fmt.Sprintf("test thread %s", t.Name()),
		Goal:  "test goal",
	})
	if err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	prop, err := store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:            thread.ID,
		Title:               "Seed proposal " + t.Name(),
		Hypothesis:          "h1",
		ExecutionPlanJSON:   json.RawMessage(`{}`),
		EvaluationPlanJSON:  json.RawMessage(`{}`),
		RiskAssessmentJSON:  json.RawMessage(`{}`),
		ComputeEstimateJSON: json.RawMessage(`{}`),
		BaselinesJSON:       json.RawMessage(`[]`),
		CreatedBy:           "test",
	})
	if err != nil {
		t.Fatalf("seed proposal: %v", err)
	}
	return prop
}

func SeedExperiment(t *testing.T, store *research.Store) research.Experiment {
	t.Helper()
	prop := SeedProposal(t, store)
	ctx := context.Background()
	exp, _, err := store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:   prop.ID,
		ThreadID:     prop.ThreadID,
		Name:         "exp-" + t.Name(),
		TemplateName: "paper_reproduction_v1",
		SpecJSON:     json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("seed experiment: %v", err)
	}
	return exp
}
```

Note: exact constructor signatures (`CreateProposalParams`, `EnsureExperimentParams`) will differ slightly from the code above. Grep the store to confirm, then mirror the real signatures. Do NOT invent fields — fail the build and fix it.

- [ ] **Step 2: Verify helper builds**

```bash
go build ./internal/testdb/
```
Expected: no errors.

- [ ] **Step 3: Re-run all Phase 0 store tests to confirm they resolve**

```bash
go test ./internal/research/ -run "TestEngineerSessionLifecycle|TestEngineerIterationLifecycle|TestCreateCriticReview|TestRecordToolCall|TestSetExperimentWorkspaceAndGitSHA|TestSetProposalSuccessCriteria" -v
```
Expected: all PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/testdb/
git commit -m "test(testdb): add engineer/critic test fixtures helper"
```

---

### Task 0.13: Seed data for engineer_sessions, engineer_iterations, critic_reviews

**Files:**
- Modify: `scripts/seed.sql` (append TRUNCATE entries + INSERTs)

- [ ] **Step 1: Read current seed.sql head to understand TRUNCATE list**

```bash
head -60 scripts/seed.sql
```
Note which tables are TRUNCATE'd at the top.

- [ ] **Step 2: Extend TRUNCATE list**

Find the `TRUNCATE` block at the top of `scripts/seed.sql` and append (keeping existing entries):
```sql
TRUNCATE engineer_tool_calls, critic_reviews, engineer_iterations, engineer_sessions,
         llm_runs, workflow_runs, audit_events, reports, artifacts,
         experiment_runs, experiments, manifests, proposal_reviews,
         proposals, scout_findings, research_items, thread_allocations /* ...rest of existing list... */
RESTART IDENTITY CASCADE;
```

The three engineer tables must come before `experiments` because they FK into it.

- [ ] **Step 3: Append fixture inserts at the bottom of seed.sql**

Append (before final `COMMIT;`):
```sql
-- Engineer + Critic fixtures
-- Experiment 1: active session, currently on iteration 2
INSERT INTO engineer_sessions (id, experiment_id, opencode_version, opencode_session_id, status, iteration_count, total_tokens_in, total_tokens_out, total_cost_cents, started_at, metadata) VALUES
  ('66666666-6666-6666-6666-000000000001',
   '99999999-9999-9999-9999-000000000001',
   'v1.4.11',
   'op-sess-abc',
   'running',
   2,
   48210,
   12480,
   128,
   NOW() - INTERVAL '2 hours',
   '{"workspace_path":"/tmp/autolab-seed/exp-1"}'::jsonb);

INSERT INTO engineer_iterations (id, session_id, iteration_number, status, mode, ready_git_sha, ready_git_tag, scratchpad, critic_verdict, tokens_in, tokens_out, cost_cents, turn_count, tool_call_count, ready_at, started_at) VALUES
  ('77777777-7777-7777-7777-000000000001',
   '66666666-6666-6666-6666-000000000001',
   1,
   'reviewed',
   'build',
   'fa1afe1',
   'iter-1-ready',
   'Wrote main.py with baseline. Smoke passed on CPU.',
   'revise',
   24000,
   6000,
   60,
   12,
   18,
   NOW() - INTERVAL '1 hour 30 minutes',
   NOW() - INTERVAL '2 hours'),
  ('77777777-7777-7777-7777-000000000002',
   '66666666-6666-6666-6666-000000000001',
   2,
   'authoring',
   'build',
   NULL, NULL,
   '',
   NULL,
   24210,
   6480,
   68,
   9,
   14,
   NULL,
   NOW() - INTERVAL '30 minutes');

INSERT INTO critic_reviews (id, iteration_id, reviewed_git_sha, review_stage, verdict, feedback_json, confidence, flagged_issues, created_at) VALUES
  ('88888888-8888-8888-8888-000000000001',
   '77777777-7777-7777-7777-000000000001',
   'fa1afe1',
   'pre_launch',
   'revise',
   '{"summary":"Baseline is correct but the evaluation loop runs on train split. Switch to validation split before launching full.","missing_metrics":["val_accuracy"]}'::jsonb,
   0.8400,
   '[{"file":"main.py","line":142,"severity":"major","message":"eval uses train_loader instead of val_loader"}]'::jsonb,
   NOW() - INTERVAL '1 hour 25 minutes');

INSERT INTO engineer_tool_calls (iteration_id, opencode_message_id, opencode_part_id, tool_name, tool_source, status, input_json, output_truncated, output_bytes_total, duration_ms, started_at) VALUES
  ('77777777-7777-7777-7777-000000000001', 'op-msg-1', 'op-part-1', 'bash', 'builtin', 'completed',
   '{"command":"python main.py --smoke"}'::jsonb, 'loss 0.81 acc 0.42\n', 19, 2400, NOW() - INTERVAL '1 hour 50 minutes'),
  ('77777777-7777-7777-7777-000000000001', 'op-msg-2', 'op-part-1', 'autolab_search_memory', 'mcp_autolab', 'completed',
   '{"query":"learning rate schedulers"}'::jsonb, '3 results: cosine, step, polynomial...', 44, 180, NOW() - INTERVAL '1 hour 45 minutes');
```

Also extend the fixture experiments section (already present near the top) with one row matching `99999999-9999-9999-9999-000000000001` if not already there. Look for the existing `INSERT INTO experiments` block and add:
```sql
INSERT INTO experiments (id, proposal_id, thread_id, name, objective, template_name, status, workspace_path, workspace_git_root, created_at)
SELECT '99999999-9999-9999-9999-000000000001',
       '55555555-5555-5555-5555-000000000001',
       '22222222-2222-2222-2222-000000000001',
       'Engineer v2 smoke — CIFAR baseline',
       'Test engineer harness end-to-end',
       'paper_reproduction_v1',
       'running',
       '/tmp/autolab-seed/exp-1',
       '/tmp/autolab-seed/exp-1',
       NOW() - INTERVAL '2 hours'
WHERE NOT EXISTS (SELECT 1 FROM experiments WHERE id = '99999999-9999-9999-9999-000000000001');
```

Update the proposal at `55555555-5555-5555-5555-000000000001` to set `success_criteria_json`:
```sql
UPDATE proposals
SET success_criteria_json = '{"metrics":[{"name":"val_accuracy","threshold":0.72,"direction":"gte"}],"baseline":"paper-reported accuracy = 0.715","negative_result_is_valid":true}'::jsonb
WHERE id = '55555555-5555-5555-5555-000000000001';
```

- [ ] **Step 3: Run seed and verify**

```bash
make seed
psql postgres://lab:lab@localhost:5432/autolab -c "SELECT id, status, iteration_count FROM engineer_sessions"
psql postgres://lab:lab@localhost:5432/autolab -c "SELECT iteration_number, status, critic_verdict FROM engineer_iterations ORDER BY iteration_number"
```
Expected: one session with `iteration_count=2`, two iterations (iter 1 reviewed with verdict revise, iter 2 authoring).

- [ ] **Step 4: Commit**

```bash
git add scripts/seed.sql
git commit -m "feat(seed): add engineer_sessions/iterations/critic_reviews fixtures"
```

---

### Task 0.14: Config additions for Engineer + Critic

**Files:**
- Modify: `internal/config/config.go`
- Modify: `.env.example`

- [ ] **Step 1: Read existing config for conventions**

```bash
grep -n "EngineerDispatchLimit\|OPERATOR_ADMIN_TOKEN" internal/config/config.go | head -20
grep -n "parsePositiveInt\|parseOptionalDuration\|envOrDefault" internal/config/config.go | head -10
```

- [ ] **Step 2: Add struct fields to `Config`**

In the `Config` struct in `internal/config/config.go`, add (alphabetical within their logical group):
```go
// Engineer v2 / Critic harness
AutoLabResearchRoot         string
AutoLabMCPEnabled           bool
AutoLabMCPMountPath         string
OpencodeBinary              string
OpencodeVersionPin          string
OpencodeServerPort          int
OpencodeServerHost          string
OpencodeServerUsername      string
OpencodeServerPassword      string
EngineerSessionsEnabled     bool
EngineerSessionTimeout      time.Duration
EngineerIterationCap        int
EngineerTurnsPerIteration   int
EngineerTokensPerTurn       int
EngineerTokensPerIteration  int
EngineerDollarsPerExperimentCents int64
EngineerDiskSoftQuotaMB     int64
EngineerDiskHardQuotaMB     int64
EngineerPlanProvider        string
EngineerPlanModel           string
EngineerBuildProvider       string
EngineerBuildModel          string
CriticProvider              string
CriticModel                 string
CriticReviseRateAlert       float64
```

- [ ] **Step 3: Parse values in `Load()`**

Near the end of `Load()` before constructing the returned `Config`:
```go
autoLabResearchRoot := envOrDefault("AUTOLAB_RESEARCH_ROOT", os.ExpandEnv("$HOME/research/autolab"))
opencodeBinary := envOrDefault("OPENCODE_BINARY", "opencode")
opencodeVersionPin := envOrDefault("OPENCODE_VERSION_PIN", "v1.4.11")
opencodeServerHost := envOrDefault("OPENCODE_SERVER_HOST", "127.0.0.1")

opencodeServerPort, err := parseNonNegativeInt("OPENCODE_SERVER_PORT", 4096)
if err != nil {
    return Config{}, err
}

opencodeServerUsername := envOrDefault("OPENCODE_SERVER_USERNAME", "autolab")
opencodeServerPassword := strings.TrimSpace(os.Getenv("OPENCODE_SERVER_PASSWORD"))

engineerSessionsEnabled := parseBoolDefault("ENGINEER_SESSIONS_ENABLED", false)

engineerSessionTimeout, err := parseOptionalDurationDefault("ENGINEER_SESSION_TIMEOUT", 2*time.Hour)
if err != nil {
    return Config{}, err
}
engineerIterationCap, err := parsePositiveInt("ENGINEER_ITERATION_CAP", 4)
if err != nil {
    return Config{}, err
}
engineerTurnsPerIteration, err := parsePositiveInt("ENGINEER_TURNS_PER_ITERATION", 30)
if err != nil {
    return Config{}, err
}
engineerTokensPerTurn, err := parsePositiveInt("ENGINEER_TOKENS_PER_TURN", 20000)
if err != nil {
    return Config{}, err
}
engineerTokensPerIteration, err := parsePositiveInt("ENGINEER_TOKENS_PER_ITERATION", 120000)
if err != nil {
    return Config{}, err
}
engineerDollarsPerExp, err := parseInt64("ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS", 2500)
if err != nil {
    return Config{}, err
}
engineerDiskSoft, err := parseInt64("ENGINEER_DISK_SOFT_QUOTA_MB", 10240)
if err != nil {
    return Config{}, err
}
engineerDiskHard, err := parseInt64("ENGINEER_DISK_HARD_QUOTA_MB", 20480)
if err != nil {
    return Config{}, err
}
engineerPlanProvider := envOrDefault("ENGINEER_PLAN_PROVIDER", "anthropic")
engineerPlanModel := envOrDefault("ENGINEER_PLAN_MODEL", "claude-haiku-4-5-20251001")
engineerBuildProvider := envOrDefault("ENGINEER_BUILD_PROVIDER", "anthropic")
engineerBuildModel := envOrDefault("ENGINEER_BUILD_MODEL", "claude-sonnet-4-6")
criticProvider := envOrDefault("CRITIC_PROVIDER", "anthropic")
criticModel := envOrDefault("CRITIC_MODEL", "claude-sonnet-4-6")
autoLabMCPEnabled := parseBoolDefault("AUTOLAB_MCP_ENABLED", true)
autoLabMCPMountPath := envOrDefault("AUTOLAB_MCP_MOUNT_PATH", "/api/v1/mcp/engineer")

criticReviseRateAlert, err := parseOptionalFloat64Default("CRITIC_REVISE_RATE_ALERT", 0.3)
if err != nil {
    return Config{}, err
}
```

If `parseBoolDefault`, `parseInt64`, `parseOptionalFloat64Default`, or `parseOptionalDurationDefault` don't exist, add them alongside existing parsers in the same file, mirroring `parsePositiveInt` / `parseOptionalDuration` signatures.

- [ ] **Step 4: Append fields to the returned `Config{}` literal**

```go
return Config{
    // ... existing fields ...
    AutoLabResearchRoot:               autoLabResearchRoot,
    AutoLabMCPEnabled:                 autoLabMCPEnabled,
    AutoLabMCPMountPath:               autoLabMCPMountPath,
    OpencodeBinary:                    opencodeBinary,
    OpencodeVersionPin:                opencodeVersionPin,
    OpencodeServerPort:                opencodeServerPort,
    OpencodeServerHost:                opencodeServerHost,
    OpencodeServerUsername:            opencodeServerUsername,
    OpencodeServerPassword:            opencodeServerPassword,
    EngineerSessionsEnabled:           engineerSessionsEnabled,
    EngineerSessionTimeout:            engineerSessionTimeout,
    EngineerIterationCap:              engineerIterationCap,
    EngineerTurnsPerIteration:         engineerTurnsPerIteration,
    EngineerTokensPerTurn:             engineerTokensPerTurn,
    EngineerTokensPerIteration:        engineerTokensPerIteration,
    EngineerDollarsPerExperimentCents: engineerDollarsPerExp,
    EngineerDiskSoftQuotaMB:           engineerDiskSoft,
    EngineerDiskHardQuotaMB:           engineerDiskHard,
    EngineerPlanProvider:              engineerPlanProvider,
    EngineerPlanModel:                 engineerPlanModel,
    EngineerBuildProvider:             engineerBuildProvider,
    EngineerBuildModel:                engineerBuildModel,
    CriticProvider:                    criticProvider,
    CriticModel:                       criticModel,
    CriticReviseRateAlert:             criticReviseRateAlert,
}, nil
```

- [ ] **Step 5: Append to `.env.example`**

```bash
cat >> .env.example <<'EOF'

# Engineer v2 / Critic harness
AUTOLAB_RESEARCH_ROOT=$HOME/research/autolab
AUTOLAB_MCP_ENABLED=true
AUTOLAB_MCP_MOUNT_PATH=/api/v1/mcp/engineer
OPENCODE_BINARY=opencode
OPENCODE_VERSION_PIN=v1.4.11
OPENCODE_SERVER_HOST=127.0.0.1
OPENCODE_SERVER_PORT=4096
OPENCODE_SERVER_USERNAME=autolab
OPENCODE_SERVER_PASSWORD=
ENGINEER_SESSIONS_ENABLED=false
ENGINEER_SESSION_TIMEOUT=2h
ENGINEER_ITERATION_CAP=4
ENGINEER_TURNS_PER_ITERATION=30
ENGINEER_TOKENS_PER_TURN=20000
ENGINEER_TOKENS_PER_ITERATION=120000
ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS=2500
ENGINEER_DISK_SOFT_QUOTA_MB=10240
ENGINEER_DISK_HARD_QUOTA_MB=20480
ENGINEER_PLAN_PROVIDER=anthropic
ENGINEER_PLAN_MODEL=claude-haiku-4-5-20251001
ENGINEER_BUILD_PROVIDER=anthropic
ENGINEER_BUILD_MODEL=claude-sonnet-4-6
CRITIC_PROVIDER=anthropic
CRITIC_MODEL=claude-sonnet-4-6
CRITIC_REVISE_RATE_ALERT=0.3
EOF
```

- [ ] **Step 6: Verify build**

```bash
go build ./...
```
Expected: clean build.

- [ ] **Step 7: Commit**

```bash
git add internal/config/config.go .env.example
git commit -m "feat(config): add engineer v2 and critic env vars"
```

---

### Task 0.15: Migration 000038 — artifact kinds for `git_log` + `git_format_patch`

**Files:**
- Create: `migrations/000038_artifact_git_metadata.up.sql`
- Create: `migrations/000038_artifact_git_metadata.down.sql`

Rationale (from design §12): Engineer v2 replaces `patch_bundle` as the active diff artifact with git-native outputs. Keep `patch_bundle` in the enum for historical compatibility, but new Engineer v2 code should write `git_log` and `git_format_patch`.

- [ ] **Step 1: Write the up migration**

File `migrations/000038_artifact_git_metadata.up.sql`:
```sql
ALTER TABLE artifacts DROP CONSTRAINT IF EXISTS artifacts_artifact_kind_check;

ALTER TABLE artifacts
  ADD CONSTRAINT artifacts_artifact_kind_check
  CHECK (artifact_kind IN (
    'checkpoint',
    'eval_log',
    'figure',
    'report_md',
    'report_json',
    'manifest',
    'source_pdf',
    'workspace_manifest',
    'run_summary',
    'metrics_json',
    'stdout_log',
    'stderr_log',
    'patch_bundle',
    'git_log',
    'git_format_patch'
  ));
```

- [ ] **Step 2: Write the down migration**

File `migrations/000038_artifact_git_metadata.down.sql`:
```sql
ALTER TABLE artifacts DROP CONSTRAINT IF EXISTS artifacts_artifact_kind_check;

ALTER TABLE artifacts
  ADD CONSTRAINT artifacts_artifact_kind_check
  CHECK (artifact_kind IN (
    'checkpoint',
    'eval_log',
    'figure',
    'report_md',
    'report_json',
    'manifest',
    'source_pdf',
    'workspace_manifest',
    'run_summary',
    'metrics_json',
    'stdout_log',
    'stderr_log',
    'patch_bundle'
  ));
```

- [ ] **Step 3: Apply and verify**

```bash
make migrate
psql postgres://lab:lab@localhost:5432/autolab -c "\d artifacts"
```
Expected: `artifact_kind` CHECK includes both `git_log` and `git_format_patch`.

- [ ] **Step 4: Commit**

```bash
git add migrations/000038_artifact_git_metadata.up.sql migrations/000038_artifact_git_metadata.down.sql
git commit -m "feat(db): add git artifact kinds for engineer v2"
```

---

## Phase 1 — Workspace model

Rationale: before any OpenCode session can start, we need a function that deterministically produces a populated workspace on disk (git + venv + AGENTS.md + opencode.json + context files) under the user-configured research root. This phase delivers that scaffolder as a standalone package with no runtime dependency on OpenCode itself.

### Task 1.1: Workspace package scaffold

**Files:**
- Create: `internal/workspace/workspace.go`
- Create: `internal/workspace/paths.go`
- Create: `internal/workspace/paths_test.go`

- [ ] **Step 1: Write failing test**

File `internal/workspace/paths_test.go`:
```go
package workspace

import (
	"path/filepath"
	"testing"
)

func TestLayoutForExperiment(t *testing.T) {
	l := LayoutForExperiment("/research/autolab", "thread-abc", "exp-xyz")
	if l.Root != "/research/autolab/thread-abc/exp-xyz" {
		t.Fatalf("unexpected root %q", l.Root)
	}
	if l.GitRoot != l.Root {
		t.Fatalf("git root should equal workspace root")
	}
	if l.Outputs != filepath.Join(l.Root, "outputs") {
		t.Fatalf("outputs dir mismatch")
	}
	if l.Context != filepath.Join(l.Root, "context") {
		t.Fatalf("context dir mismatch")
	}
	if l.AgentsFile != filepath.Join(l.Root, "AGENTS.md") {
		t.Fatalf("AGENTS.md mismatch")
	}
	if l.OpencodeFile != filepath.Join(l.Root, "opencode.json") {
		t.Fatalf("opencode.json mismatch")
	}
}
```

- [ ] **Step 2: Run test to see it fail**

```bash
go test ./internal/workspace/ -run TestLayoutForExperiment -v
```
Expected: FAIL — package or function undefined.

- [ ] **Step 3: Implement `paths.go`**

File `internal/workspace/paths.go`:
```go
package workspace

import (
	"path/filepath"
)

type Layout struct {
	Root         string
	GitRoot      string
	Venv         string
	AgentsFile   string
	OpencodeFile string
	Outputs      string
	Logs         string
	Context      string
	Scratchpad   string
}

func LayoutForExperiment(researchRoot, threadID, experimentID string) Layout {
	root := filepath.Join(researchRoot, threadID, experimentID)
	return Layout{
		Root:         root,
		GitRoot:      root,
		Venv:         filepath.Join(root, ".venv"),
		AgentsFile:   filepath.Join(root, "AGENTS.md"),
		OpencodeFile: filepath.Join(root, "opencode.json"),
		Outputs:      filepath.Join(root, "outputs"),
		Logs:         filepath.Join(root, "logs"),
		Context:      filepath.Join(root, "context"),
		Scratchpad:   filepath.Join(root, "scratchpad.md"),
	}
}
```

- [ ] **Step 4: Create `workspace.go` (empty stub for now)**

File `internal/workspace/workspace.go`:
```go
// Package workspace materializes per-experiment workspaces on disk for the
// Engineer v2 harness. Each experiment gets its own directory under
// AUTOLAB_RESEARCH_ROOT with git init, a uv-managed venv, an AGENTS.md,
// and an opencode.json.
package workspace
```

- [ ] **Step 5: Run test**

```bash
go test ./internal/workspace/ -run TestLayoutForExperiment -v
```
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/workspace/
git commit -m "feat(workspace): add layout struct for experiment workspaces"
```

---

### Task 1.2: Workspace scaffolder — creates dirs + git init

**Files:**
- Modify: `internal/workspace/workspace.go`
- Create: `internal/workspace/workspace_test.go`

- [ ] **Step 1: Write failing test**

File `internal/workspace/workspace_test.go`:
```go
package workspace

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestMaterializeCreatesDirsAndGit(t *testing.T) {
	root := t.TempDir()
	s := NewScaffolder(slog.Default(), ScaffolderConfig{ResearchRoot: root, UvBinary: lookupUVOrSkip(t)})

	ctx := context.Background()
	layout, err := s.Materialize(ctx, MaterializeRequest{
		ThreadID:     "t1",
		ExperimentID: "e1",
		AgentsMD:     "# AGENTS\ntest content",
		OpencodeJSON: []byte(`{"$schema":"https://opencode.ai/config.json"}`),
	})
	if err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	if _, err := os.Stat(filepath.Join(layout.Root, ".git", "HEAD")); err != nil {
		t.Fatalf("expected .git/HEAD, got %v", err)
	}
	for _, d := range []string{layout.Outputs, layout.Logs, layout.Context} {
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("expected dir %q: %v", d, err)
		}
	}
	if contents, _ := os.ReadFile(layout.AgentsFile); string(contents) != "# AGENTS\ntest content" {
		t.Fatalf("AGENTS.md content mismatch")
	}
}

func lookupUVOrSkip(t *testing.T) string {
	t.Helper()
	if uv, err := exec.LookPath("uv"); err == nil {
		return uv
	}
	t.Skip("uv binary not installed")
	return ""
}
```

(Add `import "os/exec"` to the test file.)

- [ ] **Step 2: Run test to see it fail**

```bash
go test ./internal/workspace/ -run TestMaterializeCreatesDirsAndGit -v
```
Expected: FAIL — `NewScaffolder` undefined.

- [ ] **Step 3: Implement scaffolder**

Replace `internal/workspace/workspace.go` with:
```go
package workspace

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
)

type ScaffolderConfig struct {
	ResearchRoot string
	UvBinary     string
	GitBinary    string
}

type Scaffolder struct {
	logger *slog.Logger
	cfg    ScaffolderConfig
}

func NewScaffolder(logger *slog.Logger, cfg ScaffolderConfig) *Scaffolder {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.GitBinary == "" {
		cfg.GitBinary = "git"
	}
	if cfg.UvBinary == "" {
		cfg.UvBinary = "uv"
	}
	return &Scaffolder{logger: logger, cfg: cfg}
}

type MaterializeRequest struct {
	ThreadID       string
	ExperimentID   string
	AgentsMD       string
	OpencodeJSON   []byte
	Requirements   string // seeded contents for requirements.txt; empty = skip
	ContextFiles   map[string][]byte
	InitialCommit  string // commit message; default "initial workspace"
}

func (s *Scaffolder) Materialize(ctx context.Context, req MaterializeRequest) (Layout, error) {
	if req.ThreadID == "" || req.ExperimentID == "" {
		return Layout{}, fmt.Errorf("thread and experiment ids required")
	}
	layout := LayoutForExperiment(s.cfg.ResearchRoot, req.ThreadID, req.ExperimentID)

	for _, d := range []string{layout.Root, layout.Outputs, layout.Logs, layout.Context} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return Layout{}, fmt.Errorf("mkdir %s: %w", d, err)
		}
	}

	if err := os.WriteFile(layout.AgentsFile, []byte(req.AgentsMD), 0o644); err != nil {
		return Layout{}, fmt.Errorf("write AGENTS.md: %w", err)
	}
	if len(req.OpencodeJSON) > 0 {
		if err := os.WriteFile(layout.OpencodeFile, req.OpencodeJSON, 0o644); err != nil {
			return Layout{}, fmt.Errorf("write opencode.json: %w", err)
		}
	}
	if req.Requirements != "" {
		if err := os.WriteFile(filepath.Join(layout.Root, "requirements.txt"), []byte(req.Requirements), 0o644); err != nil {
			return Layout{}, fmt.Errorf("write requirements.txt: %w", err)
		}
	}
	for name, body := range req.ContextFiles {
		path := filepath.Join(layout.Context, filepath.Clean(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return Layout{}, fmt.Errorf("mkdir context: %w", err)
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			return Layout{}, fmt.Errorf("write context %s: %w", name, err)
		}
	}
	if err := os.WriteFile(layout.Scratchpad, []byte("# Scratchpad\n"), 0o644); err != nil {
		return Layout{}, fmt.Errorf("write scratchpad: %w", err)
	}

	if err := s.gitInit(ctx, layout.Root); err != nil {
		return Layout{}, err
	}
	commitMsg := req.InitialCommit
	if commitMsg == "" {
		commitMsg = "initial workspace"
	}
	if err := s.gitCommit(ctx, layout.Root, commitMsg); err != nil {
		return Layout{}, err
	}
	return layout, nil
}

func (s *Scaffolder) gitInit(ctx context.Context, dir string) error {
	cmds := [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "AutoLab Engineer"},
		{"config", "user.email", "engineer@autolab.local"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, s.cfg.GitBinary, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %v: %w: %s", args, err, string(out))
		}
	}
	return nil
}

func (s *Scaffolder) gitCommit(ctx context.Context, dir, msg string) error {
	add := exec.CommandContext(ctx, s.cfg.GitBinary, "add", "-A")
	add.Dir = dir
	if out, err := add.CombinedOutput(); err != nil {
		return fmt.Errorf("git add: %w: %s", err, string(out))
	}
	commit := exec.CommandContext(ctx, s.cfg.GitBinary, "commit", "-q", "-m", msg, "--allow-empty")
	commit.Dir = dir
	if out, err := commit.CombinedOutput(); err != nil {
		return fmt.Errorf("git commit: %w: %s", err, string(out))
	}
	return nil
}

// CommitAndTag stages everything and creates a commit + lightweight tag.
// Returns the resulting SHA.
func (s *Scaffolder) CommitAndTag(ctx context.Context, dir, msg, tag string) (string, error) {
	if err := s.gitCommit(ctx, dir, msg); err != nil {
		return "", err
	}
	if tag != "" {
		t := exec.CommandContext(ctx, s.cfg.GitBinary, "tag", "-f", tag)
		t.Dir = dir
		if out, err := t.CombinedOutput(); err != nil {
			return "", fmt.Errorf("git tag: %w: %s", err, string(out))
		}
	}
	return s.HeadSHA(ctx, dir)
}

func (s *Scaffolder) HeadSHA(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, s.cfg.GitBinary, "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return string(trimTrailingNewline(out)), nil
}

func trimTrailingNewline(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
```

- [ ] **Step 4: Run test**

```bash
go test ./internal/workspace/ -run TestMaterializeCreatesDirsAndGit -v
```
Expected: PASS (skipped if `uv` not installed — that's fine).

- [ ] **Step 5: Commit**

```bash
git add internal/workspace/workspace.go internal/workspace/workspace_test.go
git commit -m "feat(workspace): scaffolder creates dirs, files, git init, initial commit"
```

---

### Task 1.3: Workspace scaffolder — uv venv setup

**Files:**
- Modify: `internal/workspace/workspace.go`
- Modify: `internal/workspace/workspace_test.go`

- [ ] **Step 1: Add failing test**

Append to `internal/workspace/workspace_test.go`:
```go
func TestEnsureVenvCreatesVenv(t *testing.T) {
	root := t.TempDir()
	uv := lookupUVOrSkip(t)
	s := NewScaffolder(slog.Default(), ScaffolderConfig{ResearchRoot: root, UvBinary: uv})
	ctx := context.Background()
	layout, err := s.Materialize(ctx, MaterializeRequest{
		ThreadID:     "t1",
		ExperimentID: "e2",
		AgentsMD:     "# A",
		Requirements: "numpy\n",
	})
	if err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	if err := s.EnsureVenv(ctx, layout); err != nil {
		t.Fatalf("EnsureVenv: %v", err)
	}
	if _, err := os.Stat(filepath.Join(layout.Venv, "bin", "python")); err != nil {
		if _, err2 := os.Stat(filepath.Join(layout.Venv, "Scripts", "python.exe")); err2 != nil {
			t.Fatalf("expected python in venv, got %v / %v", err, err2)
		}
	}
}
```

- [ ] **Step 2: Run to see it fail**

```bash
go test ./internal/workspace/ -run TestEnsureVenvCreatesVenv -v
```

- [ ] **Step 3: Implement `EnsureVenv`**

Append to `internal/workspace/workspace.go`:
```go
// EnsureVenv creates a uv-managed venv under layout.Venv and installs
// anything in layout.Root/requirements.txt (if present). Idempotent.
func (s *Scaffolder) EnsureVenv(ctx context.Context, layout Layout) error {
	if s.cfg.UvBinary == "" {
		return fmt.Errorf("uv binary not configured")
	}
	if _, err := os.Stat(layout.Venv); err == nil {
		// already present
		return s.maybeInstallRequirements(ctx, layout)
	}
	create := exec.CommandContext(ctx, s.cfg.UvBinary, "venv", layout.Venv)
	create.Dir = layout.Root
	if out, err := create.CombinedOutput(); err != nil {
		return fmt.Errorf("uv venv: %w: %s", err, string(out))
	}
	return s.maybeInstallRequirements(ctx, layout)
}

func (s *Scaffolder) maybeInstallRequirements(ctx context.Context, layout Layout) error {
	req := filepath.Join(layout.Root, "requirements.txt")
	if _, err := os.Stat(req); err != nil {
		return nil
	}
	install := exec.CommandContext(ctx, s.cfg.UvBinary, "pip", "install", "--python", layout.Venv, "-r", req)
	install.Dir = layout.Root
	if out, err := install.CombinedOutput(); err != nil {
		return fmt.Errorf("uv pip install: %w: %s", err, string(out))
	}
	return nil
}
```

- [ ] **Step 4: Run test**

```bash
go test ./internal/workspace/ -run TestEnsureVenvCreatesVenv -v
```
Expected: PASS (skipped if uv missing).

- [ ] **Step 5: Commit**

```bash
git add internal/workspace/workspace.go internal/workspace/workspace_test.go
git commit -m "feat(workspace): uv venv creation and requirements install"
```

---

### Task 1.4: AGENTS.md generator

**Files:**
- Create: `internal/workspace/agents_md.go`
- Create: `internal/workspace/agents_md_test.go`

- [ ] **Step 1: Write failing test**

File `internal/workspace/agents_md_test.go`:
```go
package workspace

import (
	"strings"
	"testing"
)

func TestGenerateAgentsMD(t *testing.T) {
	md := GenerateAgentsMD(AgentsMDInput{
		ProposalTitle:     "Ablate attention layers",
		Hypothesis:        "Removing layer 4 attention improves speed at minimal accuracy cost.",
		SuccessCriteria:   `{"metrics":[{"name":"val_accuracy","threshold":0.72}]}`,
		ExecutionProvider: "modal",
		WorkspaceRoot:     "/research/autolab/t1/e1",
		IterationCap:      4,
		DollarsCap:        25.0,
		ParentExperimentID: "exp-prev-abc",
		ReferencedFiles:   []string{"context/paper.pdf", "context/reference_repo/"},
	})
	for _, want := range []string{
		"Ablate attention layers",
		"val_accuracy",
		"modal",
		"/research/autolab/t1/e1",
		"exp-prev-abc",
		"context/paper.pdf",
		"declare_ready_for_review",
		"iteration cap: 4",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("AGENTS.md missing %q\n--- OUTPUT ---\n%s", want, md)
		}
	}
}
```

- [ ] **Step 2: Run to see it fail**

```bash
go test ./internal/workspace/ -run TestGenerateAgentsMD -v
```

- [ ] **Step 3: Implement generator**

File `internal/workspace/agents_md.go`:
```go
package workspace

import (
	"fmt"
	"strings"
)

type AgentsMDInput struct {
	ProposalTitle      string
	ProposalBody       string
	Hypothesis         string
	SuccessCriteria    string // JSON-encoded
	ExecutionProvider  string
	WorkspaceRoot      string
	IterationCap       int
	TurnsPerIteration  int
	DollarsCap         float64
	DiskQuotaMB        int64
	ParentExperimentID string
	ReferencedFiles    []string
}

func GenerateAgentsMD(in AgentsMDInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", nonEmpty(in.ProposalTitle, "Engineer Session"))
	b.WriteString("> Auto-generated by AutoLab at workspace init. This file is the source of truth for what you are asked to do. Do not edit it.\n\n")

	b.WriteString("## Hypothesis\n\n")
	if in.Hypothesis == "" {
		b.WriteString("_(no hypothesis recorded)_\n\n")
	} else {
		b.WriteString(in.Hypothesis)
		b.WriteString("\n\n")
	}

	if in.ProposalBody != "" {
		b.WriteString("## Proposal\n\n")
		b.WriteString(in.ProposalBody)
		b.WriteString("\n\n")
	}

	b.WriteString("## Pre-registered success criteria\n\n")
	b.WriteString("These are what the Critic will measure your work against. You cannot redefine success.\n\n")
	b.WriteString("```json\n")
	b.WriteString(nonEmpty(in.SuccessCriteria, "{}"))
	b.WriteString("\n```\n\n")

	b.WriteString("## Execution target\n\n")
	fmt.Fprintf(&b, "- Provider: `%s`\n", nonEmpty(in.ExecutionProvider, "modal"))
	fmt.Fprintf(&b, "- Workspace root: `%s`\n\n", in.WorkspaceRoot)
	if in.ExecutionProvider == "modal" {
		b.WriteString("- Write a `modal_app.py` with `@app.function()` decorators and invoke it via `modal run modal_app.py` from the workspace root.\n")
	} else {
		b.WriteString("- Write a plain `main.py` invoked via `python main.py`. Do not use the Modal SDK.\n")
	}
	b.WriteString("\n")

	b.WriteString("## Budgets\n\n")
	fmt.Fprintf(&b, "- iteration cap: %d\n", intOrDefault(in.IterationCap, 4))
	fmt.Fprintf(&b, "- turns per iteration: %d\n", intOrDefault(in.TurnsPerIteration, 30))
	fmt.Fprintf(&b, "- dollars per experiment: $%.2f\n", in.DollarsCap)
	fmt.Fprintf(&b, "- disk soft quota: %d MB\n\n", int64OrDefault(in.DiskQuotaMB, 10240))

	if in.ParentExperimentID != "" {
		b.WriteString("## Parent experiment\n\n")
		fmt.Fprintf(&b, "This is a successor to experiment `%s`. You may fetch it via the `autolab_fetch_prior_experiment` MCP tool and port utilities forward, but you are responsible for understanding what you reuse.\n\n", in.ParentExperimentID)
	}

	if len(in.ReferencedFiles) > 0 {
		b.WriteString("## Available context files\n\n")
		for _, f := range in.ReferencedFiles {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Hard rules\n\n")
	b.WriteString("- You may ONLY read and write inside this workspace directory. Attempts to access paths outside will be denied.\n")
	b.WriteString("- You may use bash, but you cannot `cd` out of the workspace.\n")
	b.WriteString("- No network access beyond modal.com, huggingface.co, github.com, pypi.org, arxiv.org (best-effort).\n")
	b.WriteString("- Do not invent new tools. The MCP server gives you `autolab_search_memory`, `autolab_get_prior_experiments`, `autolab_fetch_prior_experiment`, `autolab_fetch_proposal_context`, `autolab_get_critic_feedback`, `autolab_declare_ready_for_review`, `autolab_declare_blocked`, `autolab_request_architect_revision`.\n\n")

	b.WriteString("## Signalling end of iteration\n\n")
	b.WriteString("When you believe your code is ready to be reviewed (either plan or full run), call `autolab_declare_ready_for_review` with a structured summary. The control plane will snapshot the workspace, invoke the Critic, and return a verdict. Do not continue editing after this call until you receive feedback or a `launch_full` decision.\n\n")

	b.WriteString("If you are stuck on something outside your control (bad hypothesis, missing data, irrecoverable error), call `autolab_declare_blocked` with a reason. If the *hypothesis itself* is untestable as written, prefer `autolab_request_architect_revision`.\n\n")

	b.WriteString("## Iteration scratchpad\n\n")
	b.WriteString("At the end of each iteration, write a compressed summary of what you did, what worked, and what to try next into `scratchpad.md`. This is what the next iteration will start with, not your full turn history.\n")

	return b.String()
}

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func intOrDefault(v, d int) int {
	if v <= 0 {
		return d
	}
	return v
}

func int64OrDefault(v, d int64) int64 {
	if v <= 0 {
		return d
	}
	return v
}
```

- [ ] **Step 4: Run test**

```bash
go test ./internal/workspace/ -run TestGenerateAgentsMD -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/workspace/agents_md.go internal/workspace/agents_md_test.go
git commit -m "feat(workspace): AGENTS.md generator"
```

---

### Task 1.5: opencode.json generator

**Files:**
- Create: `internal/workspace/opencode_config.go`
- Create: `internal/workspace/opencode_config_test.go`

- [ ] **Step 1: Write failing test**

File `internal/workspace/opencode_config_test.go`:
```go
package workspace

import (
	"encoding/json"
	"testing"
)

func TestBuildOpencodeConfig(t *testing.T) {
	body, err := BuildOpencodeConfig(OpencodeConfigInput{
		MCPBaseURL:       "http://127.0.0.1:8080/api/v1/mcp/engineer",
		MCPAuthTokenEnv:  "AUTOLAB_MCP_TOKEN",
		PlanProvider:     "anthropic",
		PlanModel:        "claude-haiku-4-5-20251001",
		BuildProvider:    "anthropic",
		BuildModel:       "claude-sonnet-4-6",
		DenyExternalDir:  true,
		DenyNetworkTools: true,
	})
	if err != nil {
		t.Fatalf("BuildOpencodeConfig: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("output not valid JSON: %v", err)
	}
	mcp, ok := parsed["mcp"].(map[string]any)
	if !ok {
		t.Fatalf("mcp block missing")
	}
	if _, ok := mcp["autolab"]; !ok {
		t.Fatalf("mcp.autolab missing")
	}
	perm, ok := parsed["permission"].(map[string]any)
	if !ok {
		t.Fatalf("permission block missing")
	}
	if perm["webfetch"] != "deny" || perm["websearch"] != "deny" {
		t.Fatalf("expected webfetch/websearch deny, got %+v", perm)
	}
	if perm["external_directory"] != "deny" {
		t.Fatalf("expected external_directory deny, got %+v", perm["external_directory"])
	}
}
```

- [ ] **Step 2: Run to see it fail**

```bash
go test ./internal/workspace/ -run TestBuildOpencodeConfig -v
```

- [ ] **Step 3: Implement**

File `internal/workspace/opencode_config.go`:
```go
package workspace

import "encoding/json"

type OpencodeConfigInput struct {
	MCPBaseURL       string
	MCPAuthTokenEnv  string // name of env var holding bearer token, e.g. "AUTOLAB_MCP_TOKEN"
	PlanProvider     string
	PlanModel        string
	BuildProvider    string
	BuildModel       string
	DenyExternalDir  bool
	DenyNetworkTools bool
}

func BuildOpencodeConfig(in OpencodeConfigInput) ([]byte, error) {
	permission := map[string]any{
		"*":    "allow",
		"bash": map[string]any{"cd *": "deny", "*": "allow"},
	}
	if in.DenyNetworkTools {
		permission["webfetch"] = "deny"
		permission["websearch"] = "deny"
	}
	if in.DenyExternalDir {
		permission["external_directory"] = "deny"
	}

	cfg := map[string]any{
		"$schema":    "https://opencode.ai/config.json",
		"permission": permission,
		"mcp": map[string]any{
			"autolab": map[string]any{
				"type":    "remote",
				"url":     in.MCPBaseURL,
				"enabled": true,
				"headers": map[string]any{
					"Authorization": "Bearer {env:" + in.MCPAuthTokenEnv + "}",
				},
			},
		},
		"model": in.BuildProvider + "/" + in.BuildModel,
		"agent": map[string]any{
			"build": map[string]any{
				"model": in.BuildProvider + "/" + in.BuildModel,
			},
			"plan": map[string]any{
				"model": in.PlanProvider + "/" + in.PlanModel,
			},
		},
	}

	return json.MarshalIndent(cfg, "", "  ")
}
```

- [ ] **Step 4: Run test**

```bash
go test ./internal/workspace/ -run TestBuildOpencodeConfig -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/workspace/opencode_config.go internal/workspace/opencode_config_test.go
git commit -m "feat(workspace): opencode.json config builder"
```

---

### Task 1.6: Context-file hydrator (fetch referenced paper/repo into workspace)

**Files:**
- Create: `internal/workspace/hydrate.go`
- Create: `internal/workspace/hydrate_test.go`

Rationale: the Engineer should have the paper PDF and any referenced repo already in `context/` when the session starts (per design §5.4). We source these from the existing `research_items` + `artifacts` rows.

- [ ] **Step 1: Write failing test**

File `internal/workspace/hydrate_test.go`:
```go
package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestHydrateContextWritesFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"paper.pdf":                []byte("%PDF-1.4 fake"),
		"reference_repo/README.md": []byte("# ref repo"),
	}
	if err := HydrateContext(dir, files); err != nil {
		t.Fatalf("HydrateContext: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "paper.pdf"))
	if !bytes.Equal(got, files["paper.pdf"]) {
		t.Fatalf("paper.pdf content mismatch")
	}
	got, _ = os.ReadFile(filepath.Join(dir, "reference_repo", "README.md"))
	if !bytes.Equal(got, files["reference_repo/README.md"]) {
		t.Fatalf("nested file content mismatch")
	}
}

func TestHydrateRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	err := HydrateContext(dir, map[string][]byte{"../escape": []byte("bad")})
	if err == nil {
		t.Fatalf("expected traversal error")
	}
}
```

- [ ] **Step 2: Implement**

File `internal/workspace/hydrate.go`:
```go
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// HydrateContext writes a set of name→bytes into contextDir, rejecting any
// name that would escape contextDir via ".." or absolute paths.
func HydrateContext(contextDir string, files map[string][]byte) error {
	if err := os.MkdirAll(contextDir, 0o755); err != nil {
		return fmt.Errorf("mkdir context dir: %w", err)
	}
	absContext, err := filepath.Abs(contextDir)
	if err != nil {
		return fmt.Errorf("abs context: %w", err)
	}
	for name, body := range files {
		if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "~") {
			return fmt.Errorf("reject absolute context path %q", name)
		}
		clean := filepath.Clean(name)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return fmt.Errorf("reject traversal context path %q", name)
		}
		target := filepath.Join(absContext, clean)
		rel, err := filepath.Rel(absContext, target)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("reject escape path %q", name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("mkdir for %q: %w", name, err)
		}
		if err := os.WriteFile(target, body, 0o644); err != nil {
			return fmt.Errorf("write %q: %w", name, err)
		}
	}
	return nil
}
```

- [ ] **Step 3: Run tests**

```bash
go test ./internal/workspace/ -run "TestHydrate.*" -v
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/workspace/hydrate.go internal/workspace/hydrate_test.go
git commit -m "feat(workspace): safe context-file hydrator"
```

---

### Task 1.7: Disk quota monitor

**Files:**
- Create: `internal/workspace/diskquota.go`
- Create: `internal/workspace/diskquota_test.go`

- [ ] **Step 1: Write failing test**

File `internal/workspace/diskquota_test.go`:
```go
package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirSizeBytes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), make([]byte, 1024), 0o644); err != nil {
		t.Fatalf(err.Error())
	}
	sub := filepath.Join(dir, "sub")
	_ = os.MkdirAll(sub, 0o755)
	if err := os.WriteFile(filepath.Join(sub, "b.bin"), make([]byte, 2048), 0o644); err != nil {
		t.Fatalf(err.Error())
	}
	size, err := DirSizeBytes(dir)
	if err != nil {
		t.Fatalf("DirSizeBytes: %v", err)
	}
	if size < 3072 {
		t.Fatalf("expected >=3072 bytes, got %d", size)
	}
}
```

- [ ] **Step 2: Implement**

File `internal/workspace/diskquota.go`:
```go
package workspace

import (
	"io/fs"
	"path/filepath"
)

func DirSizeBytes(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}
```

- [ ] **Step 3: Run test**

```bash
go test ./internal/workspace/ -run TestDirSizeBytes -v
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/workspace/diskquota.go internal/workspace/diskquota_test.go
git commit -m "feat(workspace): disk-size helper for quota monitoring"
```

---

### Task 1.8: Workspace integration test (end-to-end materialize)

**Files:**
- Create: `internal/workspace/integration_test.go`

- [ ] **Step 1: Write the test**

File `internal/workspace/integration_test.go`:
```go
package workspace

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceFullMaterializeAndSnapshot(t *testing.T) {
	if _, err := os.Stat("/"); err != nil {
		t.Skipf("fs unavailable: %v", err)
	}
	root := t.TempDir()
	s := NewScaffolder(slog.Default(), ScaffolderConfig{ResearchRoot: root})

	ctx := context.Background()
	cfg, _ := BuildOpencodeConfig(OpencodeConfigInput{
		MCPBaseURL: "http://127.0.0.1:8080/api/v1/mcp/engineer", MCPAuthTokenEnv: "AUTOLAB_MCP_TOKEN",
		PlanProvider: "anthropic", PlanModel: "claude-haiku-4-5-20251001",
		BuildProvider: "anthropic", BuildModel: "claude-sonnet-4-6",
		DenyExternalDir: true, DenyNetworkTools: true,
	})
	layout, err := s.Materialize(ctx, MaterializeRequest{
		ThreadID:     "t-int",
		ExperimentID: "e-int",
		AgentsMD: GenerateAgentsMD(AgentsMDInput{
			ProposalTitle: "Integration test", Hypothesis: "H", SuccessCriteria: "{}",
			ExecutionProvider: "local_python", WorkspaceRoot: filepath.Join(root, "t-int", "e-int"),
			IterationCap: 4, DollarsCap: 25.0,
		}),
		OpencodeJSON: cfg,
	})
	if err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	// modify a file and snapshot
	if err := os.WriteFile(filepath.Join(layout.Root, "main.py"), []byte("print('hi')\n"), 0o644); err != nil {
		t.Fatalf("write main.py: %v", err)
	}
	sha, err := s.CommitAndTag(ctx, layout.Root, "iter-1-ready", "iter-1-ready")
	if err != nil {
		t.Fatalf("CommitAndTag: %v", err)
	}
	if len(sha) < 7 {
		t.Fatalf("unexpected sha %q", sha)
	}
}
```

- [ ] **Step 2: Run**

```bash
go test ./internal/workspace/ -run TestWorkspaceFullMaterializeAndSnapshot -v
```
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add internal/workspace/integration_test.go
git commit -m "test(workspace): end-to-end materialize + snapshot"
```

---

## Phase 2 — Critic service (Go-native, fresh context)

Rationale: Critic must exist before Engineer, so that when the Engineer signals `ready_for_review` we have a verdict pipeline to return to. Critic reuses the existing `providers.AnalysisProvider` pattern — new provider method, new prompt version, new `internal/critic/` package.

### Task 2.1: Provider method `ReviewCritique` added to `AnalysisProvider` interface

**Files:**
- Modify: `internal/providers/analysis.go`
- Modify: `internal/providers/mock_analysis.go`
- Modify: `internal/providers/openai_analysis.go`
- Modify: `internal/providers/anthropic_analysis.go`
- Modify: `internal/providers/gemini_analysis.go`
- Modify: `internal/providers/deepseek_analysis.go`
- Modify: `internal/providers/kimi_analysis.go`

- [ ] **Step 1: Extend `AnalysisProvider` interface**

In `internal/providers/analysis.go`, add to the interface:
```go
ReviewCritique(context.Context, CritiqueRequest) (CritiqueResult, error)
```

And add the new types near the bottom of the file (before the final helpers):
```go
type CritiqueRequest struct {
	IterationID       string
	ExperimentID      string
	ProposalID        string
	ThreadID          string
	ReviewStage       string // "pre_launch" | "post_run"
	ProposalTitle     string
	Hypothesis        string
	SuccessCriteria   json.RawMessage
	AGENTSMDBody      string
	GitDiff           string
	CurrentFileTree   string // output of `git ls-files` truncated
	KeyFiles          map[string]string // filename → contents (sampled)
	OutputsSummary    string // condensed outputs/metrics/logs
	PriorVerdictJSON  json.RawMessage // feedback from the previous iteration, if any
	WorkingContext    string // from manifests.ContextBuilder, optional
}

type CritiqueResult struct {
	Verdict        string   // launch_full | revise | block | escalate_to_architect | conclusive
	Confidence     float64  // 0..1 post-normalization
	Summary        string
	FlaggedIssues  []CritiqueIssue
	SuggestedNextSteps []string
	Call           *AnalysisCall
}

type CritiqueIssue struct {
	File      string  `json:"file,omitempty"`
	Line      int     `json:"line,omitempty"`
	Severity  string  `json:"severity"` // critical | major | minor
	Category  string  `json:"category"` // correctness | methodology | evaluation | reward_hack | other
	Message   string  `json:"message"`
}
```

If `json` isn't already imported, add it.

- [ ] **Step 2: Add Anthropic impl and stub only the remaining non-default providers**

For `internal/providers/anthropic_analysis.go`, add a real `ReviewCritique` implementation that mirrors the same prompt contract, schema, and result mapping used in the OpenAI implementation below. Use the Anthropic provider's existing structured-output helper patterns already present in that file. Do **not** leave Anthropic stubbed in this plan: `CRITIC_PROVIDER` defaults to Anthropic here, and the rollout must not ship with a default Critic path pointing at a stub.

For each of `gemini_analysis.go`, `deepseek_analysis.go`, and `kimi_analysis.go`, add:
```go
func (p *XProvider) ReviewCritique(ctx context.Context, req providers.CritiqueRequest) (providers.CritiqueResult, error) {
	return providers.CritiqueResult{}, fmt.Errorf("%s provider: ReviewCritique not yet implemented", p.Name())
}
```
(Replace `XProvider` and package as appropriate; if these files are in package `providers`, drop the `providers.` prefix.)

These stubs are deliberate — Anthropic + OpenAI + Mock get real impls in v1; the remaining providers return an explicit error rather than silently wrong behavior.

- [ ] **Step 3: Add mock impl**

In `internal/providers/mock_analysis.go`, add:
```go
func (m *MockAnalysisProvider) ReviewCritique(_ context.Context, req CritiqueRequest) (CritiqueResult, error) {
	return CritiqueResult{
		Verdict:    m.criticDefaultVerdict(),
		Confidence: 0.8,
		Summary:    "mock critic: looks fine",
		FlaggedIssues: nil,
		Call: &AnalysisCall{
			ModelProvider: "mock",
			ModelName:     "mock-critic",
			Status:        "succeeded",
			StructuredOutput: map[string]any{
				"verdict": m.criticDefaultVerdict(),
			},
		},
	}, nil
}

func (m *MockAnalysisProvider) criticDefaultVerdict() string {
	if m.criticVerdictOverride != "" {
		return m.criticVerdictOverride
	}
	return "launch_full"
}
```

Add a field + setter on `MockAnalysisProvider`:
```go
criticVerdictOverride string
// ...
func (m *MockAnalysisProvider) SetCriticVerdict(v string) { m.criticVerdictOverride = v }
```

- [ ] **Step 4: Add the OpenAI impl**

In `internal/providers/openai_analysis.go`, add:
```go
func (p *OpenAIProvider) ReviewCritique(ctx context.Context, req CritiqueRequest) (CritiqueResult, error) {
	system := strings.TrimSpace(`
You are a paired engineer reviewing an in-progress research experiment for correctness, methodology, and fidelity to pre-registered success criteria. You are NOT the author. You read the diff, outputs, and success criteria from the outside.

Return a structured verdict:
- "launch_full": code looks correct, smoke passed, proceed to the full experiment run.
- "revise": specific, actionable feedback. Cite file:line where possible. The engineer will resume with this feedback.
- "block": the code or approach has a fundamental problem the engineer cannot fix in-session. Escalate to human.
- "escalate_to_architect": the *hypothesis* is the problem, not the code. The proposal needs revision.
- "conclusive": after a full run, results are clear and the experiment is done.

A failed reproduction is a valid "conclusive" outcome. Do not force a "revise" when the paper's method legitimately does not reproduce.

Be specific. Prefer concrete file:line citations over vague concerns. Never invent issues to justify a revise verdict.
`)

	userBuilder := strings.Builder{}
	fmt.Fprintf(&userBuilder, "Review stage: %s\n\n", req.ReviewStage)
	fmt.Fprintf(&userBuilder, "## Proposal\n%s\n\n## Hypothesis\n%s\n\n", req.ProposalTitle, req.Hypothesis)
	if len(req.SuccessCriteria) > 0 {
		fmt.Fprintf(&userBuilder, "## Success criteria\n```json\n%s\n```\n\n", string(req.SuccessCriteria))
	}
	if req.AGENTSMDBody != "" {
		fmt.Fprintf(&userBuilder, "## AGENTS.md (as given to engineer)\n%s\n\n", req.AGENTSMDBody)
	}
	if req.CurrentFileTree != "" {
		fmt.Fprintf(&userBuilder, "## File tree\n```\n%s\n```\n\n", req.CurrentFileTree)
	}
	if len(req.KeyFiles) > 0 {
		userBuilder.WriteString("## Key file contents\n")
		for name, body := range req.KeyFiles {
			fmt.Fprintf(&userBuilder, "### %s\n```\n%s\n```\n\n", name, body)
		}
	}
	if req.GitDiff != "" {
		fmt.Fprintf(&userBuilder, "## Git diff since previous iteration\n```diff\n%s\n```\n\n", req.GitDiff)
	}
	if req.OutputsSummary != "" {
		fmt.Fprintf(&userBuilder, "## Outputs summary\n%s\n\n", req.OutputsSummary)
	}
	if len(req.PriorVerdictJSON) > 0 {
		fmt.Fprintf(&userBuilder, "## Previous critic verdict\n```json\n%s\n```\n\n", string(req.PriorVerdictJSON))
	}
	if req.WorkingContext != "" {
		fmt.Fprintf(&userBuilder, "## Memory context\n%s\n\n", req.WorkingContext)
	}

	schema := criticStructuredSchema()

	var output criticRawOutput
	call, err := p.callResponsesAPI(ctx, responsesCallInput{
		SystemPrompt: system,
		UserText:     userBuilder.String(),
		Schema:       schema,
		SchemaName:   "critic_verdict",
		MaxOutput:    2048,
		Output:       &output,
	})
	if err != nil {
		return CritiqueResult{}, WrapAnalysisCallError(call, err)
	}
	return CritiqueResult{
		Verdict:            output.Verdict,
		Confidence:         output.Confidence,
		Summary:            output.Summary,
		FlaggedIssues:      output.Issues,
		SuggestedNextSteps: output.NextSteps,
		Call:               call,
	}, nil
}

type criticRawOutput struct {
	Verdict    string          `json:"verdict"`
	Confidence float64         `json:"confidence"`
	Summary    string          `json:"summary"`
	Issues     []CritiqueIssue `json:"flagged_issues"`
	NextSteps  []string        `json:"suggested_next_steps"`
}

func criticStructuredSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"verdict", "confidence", "summary", "flagged_issues", "suggested_next_steps"},
		"properties": map[string]any{
			"verdict": map[string]any{
				"type": "string",
				"enum": []string{"launch_full", "revise", "block", "escalate_to_architect", "conclusive"},
			},
			"confidence": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"summary":    map[string]any{"type": "string"},
			"flagged_issues": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"severity", "category", "message"},
					"properties": map[string]any{
						"file":     map[string]any{"type": "string"},
						"line":     map[string]any{"type": "integer", "minimum": 0},
						"severity": map[string]any{"type": "string", "enum": []string{"critical", "major", "minor"}},
						"category": map[string]any{"type": "string", "enum": []string{"correctness", "methodology", "evaluation", "reward_hack", "other"}},
						"message":  map[string]any{"type": "string"},
					},
				},
			},
			"suggested_next_steps": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
	}
}
```

Note: `callResponsesAPI` is the existing helper for OpenAI structured calls in that file. If its name/signature differs, grep for the other `Review*` / `Plan*` methods in the same file and mirror whatever helper they use (e.g. `p.doStructuredCall(...)`). Do not invent a new helper.

- [ ] **Step 5: Build and run existing provider tests**

```bash
go test ./internal/providers/ -v
```
Expected: existing tests still pass. Mock provider's tests may need an addition; if failure, add a minimal test:

```go
func TestMockReviewCritiqueReturnsOverride(t *testing.T) {
	p := NewMockAnalysisProvider()
	p.SetCriticVerdict("revise")
	res, err := p.ReviewCritique(context.Background(), CritiqueRequest{})
	if err != nil || res.Verdict != "revise" {
		t.Fatalf("unexpected %+v / %v", res, err)
	}
}
```

- [ ] **Step 6: Commit**

```bash
git add internal/providers/
git commit -m "feat(providers): add ReviewCritique to AnalysisProvider (Anthropic + OpenAI + mock)"
```

---

### Task 2.2: `internal/critic/` package — service struct + constructor

**Files:**
- Create: `internal/critic/service.go`
- Create: `internal/critic/service_test.go`
- Create: `internal/critic/prompt.go`

- [ ] **Step 1: Write failing test**

File `internal/critic/service_test.go`:
```go
package critic

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestReviewIterationRecordsVerdict(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)

	// Seed an iteration
	exp := testdb.SeedExperiment(t, store)
	sess, _ := store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{ExperimentID: exp.ID, OpencodeVersion: "v1.4.11"})
	it, _ := store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{SessionID: sess.ID, IterationNumber: 1, Mode: "build"})

	mock := providers.NewMockAnalysisProvider()
	mock.SetCriticVerdict("launch_full")

	svc := NewService(slog.Default(), store, mock)
	res, err := svc.ReviewIteration(ctx, ReviewRequest{
		IterationID:    it.ID,
		ExperimentID:   exp.ID,
		ProposalID:     exp.ProposalID,
		ReviewedGitSHA: "deadbeef",
		ReviewStage:    "pre_launch",
	})
	if err != nil {
		t.Fatalf("ReviewIteration: %v", err)
	}
	if res.Verdict != "launch_full" {
		t.Fatalf("expected launch_full, got %q", res.Verdict)
	}
	reviews, _ := store.ListCriticReviewsByIteration(ctx, it.ID)
	if len(reviews) != 1 || reviews[0].Verdict != "launch_full" {
		t.Fatalf("expected one launch_full review, got %+v", reviews)
	}

	// Sanity: feedback JSON round-trips
	var fb map[string]any
	_ = json.Unmarshal(reviews[0].FeedbackJSON, &fb)
}
```

- [ ] **Step 2: Run it**

```bash
go test ./internal/critic/ -run TestReviewIterationRecordsVerdict -v
```
Expected: FAIL — package undefined.

- [ ] **Step 3: Implement prompt version params**

File `internal/critic/prompt.go`:
```go
package critic

import (
	"encoding/json"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func promptVersionParams() research.EnsurePromptVersionParams {
	schema, _ := json.Marshal(map[string]any{
		"type":   "critic_verdict",
		"fields": []string{"verdict", "confidence", "summary", "flagged_issues", "suggested_next_steps"},
	})
	return research.EnsurePromptVersionParams{
		Name:             "critic-iteration-review",
		Role:             "critic",
		Version:          "v1",
		Template:         "Review engineer iteration code+outputs against pre-registered success criteria. Return structured verdict.",
		OutputSchemaJSON: schema,
		Status:           "active",
	}
}
```

- [ ] **Step 4: Implement service**

File `internal/critic/service.go`:
```go
// Package critic implements the v2 paired-engineer Critic: a fresh-context
// LLM call that reads an engineer iteration's git diff, outputs, and
// pre-registered success criteria, and returns a structured verdict.
package critic

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/Hrishnugg/AutoLab/internal/confidence"
	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Service struct {
	logger   *slog.Logger
	research *research.Store
	analyzer providers.AnalysisProvider
}

func NewService(logger *slog.Logger, store *research.Store, analyzer providers.AnalysisProvider) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{logger: logger, research: store, analyzer: analyzer}
}

type ReviewRequest struct {
	IterationID       string
	ExperimentID      string
	ProposalID        string
	ThreadID          string
	ReviewedGitSHA    string
	ReviewStage       string
	WorkflowRunID     *string
	ProposalTitle     string
	Hypothesis        string
	SuccessCriteria   json.RawMessage
	AGENTSMDBody      string
	GitDiff           string
	CurrentFileTree   string
	KeyFiles          map[string]string
	OutputsSummary    string
	PriorVerdictJSON  json.RawMessage
	WorkingContext    string
}

type ReviewResult struct {
	ReviewID      string
	Verdict       string
	Confidence    float64
	Summary       string
	FlaggedIssues []providers.CritiqueIssue
	NextSteps     []string
}

func (s *Service) ReviewIteration(ctx context.Context, req ReviewRequest) (ReviewResult, error) {
	if s.analyzer == nil {
		return ReviewResult{}, fmt.Errorf("critic: analyzer not configured")
	}
	if req.IterationID == "" || req.ReviewedGitSHA == "" {
		return ReviewResult{}, fmt.Errorf("critic: iteration_id and reviewed_git_sha required")
	}
	stage := req.ReviewStage
	if stage == "" {
		stage = "pre_launch"
	}

	res, err := s.analyzer.ReviewCritique(ctx, providers.CritiqueRequest{
		IterationID:      req.IterationID,
		ExperimentID:     req.ExperimentID,
		ProposalID:       req.ProposalID,
		ThreadID:         req.ThreadID,
		ReviewStage:      stage,
		ProposalTitle:    req.ProposalTitle,
		Hypothesis:       req.Hypothesis,
		SuccessCriteria:  req.SuccessCriteria,
		AGENTSMDBody:     req.AGENTSMDBody,
		GitDiff:          req.GitDiff,
		CurrentFileTree:  req.CurrentFileTree,
		KeyFiles:         req.KeyFiles,
		OutputsSummary:   req.OutputsSummary,
		PriorVerdictJSON: req.PriorVerdictJSON,
		WorkingContext:   req.WorkingContext,
	})
	if err != nil {
		return ReviewResult{}, fmt.Errorf("critic: analyzer call: %w", err)
	}

	llmRunID, err := llmtrace.Persist(ctx, s.research, promptVersionParams(), res.Call)
	if err != nil {
		s.logger.Error("critic: persist llm trace", "error", err)
	}

	feedback, _ := json.Marshal(map[string]any{
		"summary":              res.Summary,
		"suggested_next_steps": res.SuggestedNextSteps,
	})
	flagged, _ := json.Marshal(res.FlaggedIssues)

	review, err := s.research.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:    req.IterationID,
		WorkflowRunID:  req.WorkflowRunID,
		ReviewedGitSHA: req.ReviewedGitSHA,
		ReviewStage:    stage,
		Verdict:        res.Verdict,
		FeedbackJSON:   feedback,
		Confidence:     confidence.Normalize(res.Confidence),
		FlaggedIssues:  flagged,
		LLMRunID:       llmRunID,
	})
	if err != nil {
		return ReviewResult{}, fmt.Errorf("critic: persist review: %w", err)
	}

	if err := s.research.SetEngineerIterationCriticVerdict(ctx, req.IterationID, res.Verdict); err != nil {
		s.logger.Error("critic: update iteration verdict", "error", err)
	}

	return ReviewResult{
		ReviewID:      review.ID,
		Verdict:       res.Verdict,
		Confidence:    confidence.Normalize(res.Confidence),
		Summary:       res.Summary,
		FlaggedIssues: res.FlaggedIssues,
		NextSteps:     res.SuggestedNextSteps,
	}, nil
}
```

- [ ] **Step 5: Run test**

```bash
go test ./internal/critic/ -run TestReviewIterationRecordsVerdict -v
```
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/critic/
git commit -m "feat(critic): add Go-native critic service with fresh-context review"
```

---

### Task 2.3: Success criteria pre-registration on Architect

**Files:**
- Modify: `internal/providers/analysis.go` — extend `ProposalDraft` with `SuccessCriteria []CriterionSpec` (or similar) if not already present, plus schema update.
- Modify: `internal/providers/openai_analysis.go` — update `draftProposal` schema + extraction.
- Modify: `internal/architect/service.go` — thread the structured criteria into `SetProposalSuccessCriteria` at proposal-creation time.
- Modify: `internal/architect/service_test.go`.

- [ ] **Step 1: Inspect current ProposalDraft**

```bash
grep -n "ProposalDraft\b" internal/providers/analysis.go | head
grep -n "success_criteria" internal/providers/openai_analysis.go | head
```

If `ProposalDraft.SuccessCriteria []string` already exists (per agent 2's report, yes), upgrade its type to a structured form:
```go
type CriterionSpec struct {
	Name      string  `json:"name"`
	Threshold float64 `json:"threshold,omitempty"`
	Direction string  `json:"direction,omitempty"` // "gte"|"lte"|"eq"
	Unit      string  `json:"unit,omitempty"`
	Baseline  string  `json:"baseline,omitempty"`
	NegativeResultIsValid bool `json:"negative_result_is_valid,omitempty"`
	Notes     string  `json:"notes,omitempty"`
}

type ProposalDraft struct {
	// ... existing fields unchanged ...
	SuccessCriteria    []string          // KEEP existing for back-compat (human-readable list)
	SuccessCriteriaSpec []CriterionSpec  // NEW — machine-readable, feeds proposals.success_criteria_json
	// ...
}
```

Adding (not replacing) is safer; existing callers keep working.

- [ ] **Step 2: Extend OpenAI schema in `draftProposal`**

Find the schema map used when calling the OpenAI Responses API for `DraftProposal`. Add a property:
```go
"success_criteria_spec": map[string]any{
    "type": "array",
    "items": map[string]any{
        "type": "object",
        "additionalProperties": false,
        "required": []string{"name"},
        "properties": map[string]any{
            "name":      map[string]any{"type": "string"},
            "threshold": map[string]any{"type": "number"},
            "direction": map[string]any{"type": "string", "enum": []string{"gte", "lte", "eq"}},
            "unit":      map[string]any{"type": "string"},
            "baseline":  map[string]any{"type": "string"},
            "negative_result_is_valid": map[string]any{"type": "boolean"},
            "notes":     map[string]any{"type": "string"},
        },
    },
},
```
And include `"success_criteria_spec"` in the `required` list. Mirror into `ProposalDraft`'s parsing.

- [ ] **Step 3: Write architect test**

Append to `internal/architect/service_test.go`:
```go
func TestArchitectPersistsSuccessCriteria(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)

	mock := providers.NewMockAnalysisProvider()
	mock.SetProposalDraft(providers.ProposalDraft{
		ThreadTitle: "T", ThreadGoal: "G",
		ProposalTitle: "P", ProposalSummary: "S", Hypothesis: "H",
		SuccessCriteria: []string{"beat baseline by 2%"},
		SuccessCriteriaSpec: []providers.CriterionSpec{
			{Name: "val_accuracy", Threshold: 0.72, Direction: "gte"},
		},
		Call: &providers.AnalysisCall{ModelProvider: "mock", ModelName: "mock-v1", Status: "succeeded"},
	})

	svc := architect.NewService(slog.Default(), store, mock)
	// Use whatever helper the existing tests use to set up a candidate. If there
	// is no helper, seed a research_item and thread manually with testdb.
	...
	// After Run() completes, fetch the newest proposal and assert:
	props, _ := store.ListProposalsByThread(ctx, threadID, research.ListProposalsParams{Limit: 1})
	if len(props) != 1 {
		t.Fatalf("no proposal created")
	}
	if len(props[0].SuccessCriteriaJSON) == 0 || string(props[0].SuccessCriteriaJSON) == "{}" {
		t.Fatalf("expected success_criteria_json to be set, got %q", string(props[0].SuccessCriteriaJSON))
	}
}
```

(Signatures here are illustrative — reuse the existing test fixture pattern you find in `architect/service_test.go`.)

- [ ] **Step 4: Modify `internal/architect/service.go`**

In the block that runs after `s.research.CreateProposal(...)`, add (guarded):
```go
if len(draft.SuccessCriteriaSpec) > 0 {
    body, _ := json.Marshal(map[string]any{
        "metrics": draft.SuccessCriteriaSpec,
        "human_readable": draft.SuccessCriteria,
    })
    if err := s.research.SetProposalSuccessCriteria(ctx, proposal.ID, body); err != nil {
        s.logger.Error("architect: persist success criteria", "proposal_id", proposal.ID, "error", err)
    }
}
```

Also add `MockAnalysisProvider.SetProposalDraft()` if it doesn't exist, mirroring `SetCriticVerdict()`.

- [ ] **Step 5: Run tests**

```bash
go test ./internal/architect/ -v
```
Expected: PASS (including the new test).

- [ ] **Step 6: Commit**

```bash
git add internal/providers/ internal/architect/
git commit -m "feat(architect): persist structured success criteria for critic pre-registration"
```

---

### Task 2.4: Wire Critic into `internal/app/app.go`

**Files:**
- Modify: `internal/app/app.go`

- [ ] **Step 1: Add imports**

Add to imports in `internal/app/app.go`:
```go
"github.com/Hrishnugg/AutoLab/internal/critic"
```

- [ ] **Step 2: Add app-level field and construct**

Near where chronicler is constructed (grep `chronicler.NewService`), add:
```go
var criticProvider providers.AnalysisProvider
if cfg.CriticProvider != "" {
    if p, err := analysisRegistry.Get(cfg.CriticProvider); err == nil {
        criticProvider = p
    } else {
        logger.Warn("critic: configured provider not found, falling back to default", "provider", cfg.CriticProvider, "error", err)
    }
}
if criticProvider == nil {
    criticProvider = analysisProvider // same default as other services
}
criticService := critic.NewService(logger, researchStore, criticProvider)
```

Add `criticService` to the App struct:
```go
type App struct {
    // ...
    critic *critic.Service
}
// and assign in New:
a.critic = criticService
```

- [ ] **Step 3: Smoke-run**

```bash
go build ./...
go test ./internal/app/... ./internal/critic/...
```
Expected: clean build, tests pass.

- [ ] **Step 4: Commit**

```bash
git add internal/app/app.go
git commit -m "feat(app): wire critic service into app bootstrap"
```

---

### Task 2.5: Operator endpoint to list critic reviews for an iteration

**Files:**
- Modify: `internal/api/handlers.go`
- Modify: `internal/httpserver/router.go`
- Create: `internal/api/handlers_engineer.go`

- [ ] **Step 1: Create `handlers_engineer.go`**

File `internal/api/handlers_engineer.go`:
```go
package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) ListCriticReviewsForIteration(w http.ResponseWriter, r *http.Request) {
	iterationID := chi.URLParam(r, "iterationId")
	if iterationID == "" {
		writeError(w, http.StatusBadRequest, "invalid_param", "iteration id required")
		return
	}
	reviews, err := h.research.ListCriticReviewsByIteration(r.Context(), iterationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviews": reviews})
}
```

- [ ] **Step 2: Register route in `router.go`**

In `internal/httpserver/router.go` alongside other experiment routes (follow existing route group pattern):
```go
r.Get("/engineer-iterations/{iterationId}/critic-reviews", handler.ListCriticReviewsForIteration)
```

- [ ] **Step 3: Smoke test via curl (manual)**

```bash
make run &
sleep 2
curl -s "http://localhost:8080/api/v1/engineer-iterations/77777777-7777-7777-7777-000000000001/critic-reviews" | jq
```
Expected: JSON `{"reviews":[{"verdict":"revise", ...}]}`. Kill backend with `kill %1` or matching PID.

- [ ] **Step 4: Commit**

```bash
git add internal/api/ internal/httpserver/router.go
git commit -m "feat(api): list critic reviews by iteration"
```

---

## Phase 3 — Engineer harness (OpenCode supervision + MCP)

Rationale: this phase delivers the OpenCode process supervisor, the Go SDK wrapper, the event-stream consumer that persists turns and tool calls to `llm_runs` + `engineer_tool_calls`, and the MCP server (hosted via `mark3labs/mcp-go`) that exposes the seven Engineer-facing tools. Budget enforcement, session lifecycle (start/resume/snapshot/kill), and the plan→build transition all live here.

### Task 3.1: Add `mark3labs/mcp-go` dependency

**Files:**
- Modify: `go.mod`, `go.sum`

- [ ] **Step 1: Add the dependency**

```bash
go get github.com/mark3labs/mcp-go@v0.48.0
go mod tidy
```

- [ ] **Step 2: Verify build**

```bash
go build ./...
```
Expected: clean.

- [ ] **Step 3: Commit**

```bash
git add go.mod go.sum
git commit -m "chore(deps): add mark3labs/mcp-go for MCP server hosting"
```

---

### Task 3.2: Add `sst/opencode-sdk-go` dependency

**Files:**
- Modify: `go.mod`, `go.sum`

- [ ] **Step 1: Add**

```bash
go get github.com/sst/opencode-sdk-go@v0.19.2
go mod tidy
```

- [ ] **Step 2: Verify**

```bash
go build ./...
```

- [ ] **Step 3: Commit**

```bash
git add go.mod go.sum
git commit -m "chore(deps): add sst/opencode-sdk-go for opencode integration"
```

---

### Task 3.3: OpenCode process supervisor

**Files:**
- Create: `internal/opencode/supervisor.go`
- Create: `internal/opencode/supervisor_test.go`

- [ ] **Step 1: Write failing test**

File `internal/opencode/supervisor_test.go`:
```go
package opencode

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func requireOpencode(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("opencode")
	if err != nil {
		t.Skip("opencode binary not installed")
	}
	return bin
}

func TestSupervisorStartsAndStops(t *testing.T) {
	bin := requireOpencode(t)
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	sup := NewSupervisor(logger, Config{
		Binary:   bin,
		Host:     "127.0.0.1",
		Port:     0,
		Username: "autolab",
		Password: "test-pw",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := sup.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !strings.HasPrefix(sup.BaseURL(), "http://") {
		t.Fatalf("unexpected base url %q", sup.BaseURL())
	}
	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}
```

- [ ] **Step 2: Implement supervisor**

File `internal/opencode/supervisor.go`:
```go
// Package opencode supervises a long-lived `opencode serve` process and
// exposes its HTTP surface to the rest of the control plane.
package opencode

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	Binary      string
	Host        string
	Port        int // 0 = pick an ephemeral port
	Username    string
	Password    string
	ExtraArgs   []string
	ReadyTimeout time.Duration
}

type Supervisor struct {
	logger *slog.Logger
	cfg    Config

	mu      sync.Mutex
	cmd     *exec.Cmd
	port    int
	running bool
	stopped chan struct{}
}

func NewSupervisor(logger *slog.Logger, cfg Config) *Supervisor {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.Binary == "" {
		cfg.Binary = "opencode"
	}
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	if cfg.Username == "" {
		cfg.Username = "autolab"
	}
	if cfg.ReadyTimeout == 0 {
		cfg.ReadyTimeout = 30 * time.Second
	}
	return &Supervisor{logger: logger, cfg: cfg, stopped: make(chan struct{})}
}

// Start spawns opencode serve. Blocks until either the server becomes ready
// (we see it listening on the port) or ctx/ReadyTimeout expires.
func (s *Supervisor) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	port := s.cfg.Port
	if port == 0 {
		p, err := pickPort()
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("pick port: %w", err)
		}
		port = p
	}
	s.port = port
	args := []string{"serve", "--port", strconv.Itoa(port), "--hostname", s.cfg.Host}
	args = append(args, s.cfg.ExtraArgs...)
	cmd := exec.Command(s.cfg.Binary, args...)
	cmd.Env = append(cmd.Environ(),
		"OPENCODE_SERVER_USERNAME="+s.cfg.Username,
		"OPENCODE_SERVER_PASSWORD="+s.cfg.Password,
	)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("start opencode: %w", err)
	}
	s.cmd = cmd
	s.running = true
	s.mu.Unlock()

	go s.pipeToLog(stdout, "stdout")
	go s.pipeToLog(stderr, "stderr")
	go s.waitProcess()

	return s.waitReady(ctx)
}

func (s *Supervisor) waitReady(ctx context.Context) error {
	deadline := time.Now().Add(s.cfg.ReadyTimeout)
	for {
		if !s.IsRunning() {
			return fmt.Errorf("opencode exited during startup")
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.port)), 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("opencode did not become ready within %s", s.cfg.ReadyTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (s *Supervisor) pipeToLog(rc io.ReadCloser, stream string) {
	defer rc.Close()
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r\n")
		s.logger.Debug("opencode", "stream", stream, "line", line)
	}
}

func (s *Supervisor) waitProcess() {
	if err := s.cmd.Wait(); err != nil {
		s.logger.Warn("opencode exited", "error", err)
	}
	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
	close(s.stopped)
}

func (s *Supervisor) Stop() error {
	s.mu.Lock()
	cmd := s.cmd
	running := s.running
	s.mu.Unlock()
	if !running || cmd == nil || cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return fmt.Errorf("sigterm: %w", err)
	}
	select {
	case <-s.stopped:
		return nil
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		return fmt.Errorf("opencode required SIGKILL")
	}
}

func (s *Supervisor) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Supervisor) BaseURL() string {
	return fmt.Sprintf("http://%s:%d", s.cfg.Host, s.port)
}

func (s *Supervisor) BasicAuth() (string, string) {
	return s.cfg.Username, s.cfg.Password
}

func pickPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
```

- [ ] **Step 3: Run test**

```bash
go test ./internal/opencode/ -run TestSupervisorStartsAndStops -v
```
Expected: PASS (skipped if opencode binary not installed).

- [ ] **Step 4: Commit**

```bash
git add internal/opencode/supervisor.go internal/opencode/supervisor_test.go
git commit -m "feat(opencode): supervisor for long-lived opencode serve process"
```

---

### Task 3.4: OpenCode HTTP client wrapper

**Files:**
- Create: `internal/opencode/client.go`
- Create: `internal/opencode/client_test.go`

Rationale: SDK doesn't expose `/v2` surfaces and has no clean `Subscribe`. Wrap in a small interface that hand-rolls HTTP where needed, so upgrade pain is localized.

- [ ] **Step 1: Write failing test (table-driven with a fake server)**

File `internal/opencode/client_test.go`:
```go
package opencode

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientCreateSessionAndPrompt(t *testing.T) {
	var lastPath string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && strings.Contains(r.URL.Path, "/session"):
			_, _ = io.Copy(io.Discard, r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "ses-1", "directory": "/tmp"})
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/prompt"):
			_, _ = io.Copy(io.Discard, r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{"accepted": true})
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/abort"):
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(ClientConfig{BaseURL: srv.URL, Username: "autolab", Password: "pw"})
	sess, err := client.CreateSession(context.Background(), CreateSessionInput{ProjectID: "proj-1", Directory: "/tmp/w"})
	if err != nil || sess.ID != "ses-1" {
		t.Fatalf("CreateSession: %+v / %v", sess, err)
	}
	if err := client.Prompt(context.Background(), "ses-1", PromptInput{Agent: "plan", Text: "hi"}); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if err := client.Abort(context.Background(), "ses-1"); err != nil {
		t.Fatalf("Abort: %v", err)
	}
	_ = lastPath
}
```

- [ ] **Step 2: Run to see fail**

```bash
go test ./internal/opencode/ -run TestClientCreateSessionAndPrompt -v
```

- [ ] **Step 3: Implement**

File `internal/opencode/client.go`:
```go
package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type ClientConfig struct {
	BaseURL  string
	Username string
	Password string
	HTTP     *http.Client
}

type Client struct {
	cfg  ClientConfig
	http *http.Client
}

func NewClient(cfg ClientConfig) *Client {
	h := cfg.HTTP
	if h == nil {
		h = &http.Client{Timeout: 120 * time.Second}
	}
	return &Client{cfg: cfg, http: h}
}

type Session struct {
	ID        string `json:"id"`
	Directory string `json:"directory,omitempty"`
}

type CreateSessionInput struct {
	ProjectID string
	Directory string
	Title     string
}

func (c *Client) CreateSession(ctx context.Context, in CreateSessionInput) (Session, error) {
	body := map[string]any{"directory": in.Directory}
	if in.Title != "" {
		body["title"] = in.Title
	}
	path := "/session"
	if in.ProjectID != "" {
		path = "/project/" + in.ProjectID + "/session"
	}
	var sess Session
	if err := c.do(ctx, http.MethodPost, path, body, &sess); err != nil {
		return Session{}, err
	}
	return sess, nil
}

type ModelRef struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

type PromptInput struct {
	Agent      string
	Model      *ModelRef
	Text       string
	NoReply    bool
	FormatJSON map[string]any // if non-nil, set {type: "json_schema", schema: ...}
}

func (c *Client) Prompt(ctx context.Context, sessionID string, in PromptInput) error {
	body := map[string]any{
		"agent": in.Agent,
		"parts": []map[string]any{{"type": "text", "text": in.Text}},
	}
	if in.Model != nil {
		body["model"] = in.Model
	}
	if in.NoReply {
		body["noReply"] = true
	}
	if in.FormatJSON != nil {
		body["format"] = map[string]any{"type": "json_schema", "schema": in.FormatJSON}
	}
	return c.do(ctx, http.MethodPost, "/session/"+sessionID+"/prompt", body, nil)
}

func (c *Client) Abort(ctx context.Context, sessionID string) error {
	return c.do(ctx, http.MethodPost, "/session/"+sessionID+"/abort", nil, nil)
}

func (c *Client) Revert(ctx context.Context, sessionID, messageID string) error {
	body := map[string]any{"messageId": messageID}
	return c.do(ctx, http.MethodPost, "/session/"+sessionID+"/revert", body, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal body: %w", err)
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.Username != "" || c.cfg.Password != "" {
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("opencode %s %s: %s: %s", method, path, resp.Status, string(msg))
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
```

- [ ] **Step 4: Run test**

```bash
go test ./internal/opencode/ -run TestClientCreateSessionAndPrompt -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/opencode/client.go internal/opencode/client_test.go
git commit -m "feat(opencode): HTTP client wrapper for session + prompt + abort"
```

---

### Task 3.5: OpenCode event stream subscriber (SSE)

**Files:**
- Create: `internal/opencode/events.go`
- Create: `internal/opencode/events_test.go`

- [ ] **Step 1: Failing test**

File `internal/opencode/events_test.go`:
```go
package opencode

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSubscribeEmitsEvents(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/event", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		fmt.Fprintf(w, "data: {\"type\":\"server.connected\"}\n\n")
		flusher.Flush()
		fmt.Fprintf(w, "data: {\"type\":\"message.updated\",\"properties\":{\"info\":{\"id\":\"m1\",\"role\":\"assistant\",\"modelID\":\"gpt\",\"tokens\":{\"input\":10,\"output\":20},\"cost\":0.01,\"sessionID\":\"s1\"}}}\n\n")
		flusher.Flush()
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(ClientConfig{BaseURL: srv.URL})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ch, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	seen := []string{}
	for i := 0; i < 2; i++ {
		select {
		case ev := <-ch:
			seen = append(seen, ev.Type)
		case <-ctx.Done():
			t.Fatalf("timeout waiting for event")
		}
	}
	if len(seen) != 2 || seen[0] != "server.connected" || seen[1] != "message.updated" {
		t.Fatalf("unexpected events %v", seen)
	}
}
```

- [ ] **Step 2: Implement**

File `internal/opencode/events.go`:
```go
package opencode

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type Event struct {
	Type       string          `json:"type"`
	Properties json.RawMessage `json:"properties,omitempty"`
}

func (c *Client) Subscribe(ctx context.Context) (<-chan Event, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.BaseURL+"/event", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	if c.cfg.Username != "" || c.cfg.Password != "" {
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, fmt.Errorf("opencode /event: %s", resp.Status)
	}
	ch := make(chan Event, 64)
	go func() {
		defer close(ch)
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 128*1024), 4*1024*1024)
		var pendingData strings.Builder
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				payload := pendingData.String()
				pendingData.Reset()
				if payload == "" {
					continue
				}
				var ev Event
				if err := json.Unmarshal([]byte(payload), &ev); err != nil {
					continue
				}
				select {
				case ch <- ev:
				case <-ctx.Done():
					return
				}
				continue
			}
			if strings.HasPrefix(line, "data:") {
				pendingData.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
	}()
	return ch, nil
}
```

- [ ] **Step 3: Run test**

```bash
go test ./internal/opencode/ -run TestSubscribeEmitsEvents -v
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/opencode/events.go internal/opencode/events_test.go
git commit -m "feat(opencode): SSE event stream subscriber"
```

---

### Task 3.6: Event → persistence mapping (llm_runs, engineer_tool_calls)

**Files:**
- Create: `internal/opencode/ingest.go`
- Create: `internal/opencode/ingest_test.go`

- [ ] **Step 1: Failing test**

File `internal/opencode/ingest_test.go`:
```go
package opencode

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestIngestMessageUpdatedWritesLLMRun(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)
	sess, _ := store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID: exp.ID, OpencodeVersion: "v1.4.11",
	})
	it, _ := store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID: sess.ID, IterationNumber: 1, Mode: "build",
	})

	ing := NewIngest(slog.Default(), store)
	ctxRef := IterationRef{SessionID: sess.ID, IterationID: it.ID, OpencodeSessionID: "s-1"}
	ev := Event{
		Type: "message.updated",
		Properties: json.RawMessage(`{"info":{"id":"m1","role":"assistant","providerID":"anthropic","modelID":"claude-sonnet-4-6","tokens":{"input":100,"output":200},"cost":0.003,"sessionID":"s-1"}}`),
	}
	if err := ing.Handle(ctx, ev, ctxRef); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	got, _, _ := store.GetEngineerSession(ctx, sess.ID)
	if got.TotalTokensIn != 100 || got.TotalTokensOut != 200 {
		t.Fatalf("token totals not rolled up: %+v", got)
	}
}

func TestIngestToolPartWritesToolCall(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)
	sess, _ := store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{ExperimentID: exp.ID, OpencodeVersion: "v1.4.11"})
	it, _ := store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{SessionID: sess.ID, IterationNumber: 1, Mode: "build"})

	ing := NewIngest(slog.Default(), store)
	ctxRef := IterationRef{SessionID: sess.ID, IterationID: it.ID, OpencodeSessionID: "s-1"}
	ev := Event{
		Type: "message.part.updated",
		Properties: json.RawMessage(`{"part":{"type":"tool","id":"p1","messageID":"m1","sessionID":"s-1","tool":"bash","state":{"status":"completed","input":{"command":"ls"},"output":"README.md\n"}}}`),
	}
	if err := ing.Handle(ctx, ev, ctxRef); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	calls, _ := store.ListEngineerToolCallsByIteration(ctx, it.ID, 10)
	if len(calls) != 1 || calls[0].ToolName != "bash" {
		t.Fatalf("expected 1 bash tool call, got %+v", calls)
	}
}
```

- [ ] **Step 2: Implement**

File `internal/opencode/ingest.go`:
```go
package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type IterationRef struct {
	SessionID         string
	IterationID       string
	OpencodeSessionID string
	WorkflowRunID     *string
	PromptVersionID   *string
}

type Ingest struct {
	logger   *slog.Logger
	research *research.Store
}

func NewIngest(logger *slog.Logger, store *research.Store) *Ingest {
	if logger == nil {
		logger = slog.Default()
	}
	return &Ingest{logger: logger, research: store}
}

func (i *Ingest) Handle(ctx context.Context, ev Event, ref IterationRef) error {
	switch ev.Type {
	case "message.updated":
		return i.handleMessageUpdated(ctx, ev, ref)
	case "message.part.updated":
		return i.handlePartUpdated(ctx, ev, ref)
	case "session.error":
		i.logger.Warn("opencode session.error", "raw", string(ev.Properties))
		return nil
	case "session.idle", "session.updated", "session.created", "server.connected":
		return nil
	}
	return nil
}

type messageUpdatedProps struct {
	Info struct {
		ID         string `json:"id"`
		Role       string `json:"role"`
		ProviderID string `json:"providerID"`
		ModelID    string `json:"modelID"`
		SessionID  string `json:"sessionID"`
		Tokens     struct {
			Input  int64 `json:"input"`
			Output int64 `json:"output"`
		} `json:"tokens"`
		Cost float64 `json:"cost"`
	} `json:"info"`
}

func (i *Ingest) handleMessageUpdated(ctx context.Context, ev Event, ref IterationRef) error {
	var p messageUpdatedProps
	if err := json.Unmarshal(ev.Properties, &p); err != nil {
		return nil
	}
	if !strings.EqualFold(p.Info.Role, "assistant") {
		return nil
	}
	if p.Info.SessionID != ref.OpencodeSessionID {
		return nil
	}
	costCents := int64(p.Info.Cost * 100)

	if err := i.research.AddEngineerSessionUsage(ctx, ref.SessionID, p.Info.Tokens.Input, p.Info.Tokens.Output, costCents); err != nil {
		return fmt.Errorf("roll up session usage: %w", err)
	}

	_, err := i.research.CreateLLMRun(ctx, research.CreateLLMRunParams{
		WorkflowRunID:       ref.WorkflowRunID,
		PromptVersionID:     ref.PromptVersionID,
		ModelProvider:       p.Info.ProviderID,
		ModelName:           p.Info.ModelID,
		InputTokens:         int(p.Info.Tokens.Input),
		OutputTokens:        int(p.Info.Tokens.Output),
		LatencyMS:           0,
		RequestPayloadJSON:  json.RawMessage(`{}`),
		ResponsePayloadJSON: ev.Properties,
		StructuredOutputJSON: json.RawMessage(`{}`),
		Status:              "succeeded",
	})
	if err != nil {
		return fmt.Errorf("create llm_run from opencode: %w", err)
	}
	return nil
}

type partUpdatedProps struct {
	Part struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		MessageID string          `json:"messageID"`
		SessionID string          `json:"sessionID"`
		Tool      string          `json:"tool"`
		State     json.RawMessage `json:"state"`
	} `json:"part"`
}

type toolState struct {
	Status string          `json:"status"`
	Input  json.RawMessage `json:"input"`
	Output string          `json:"output"`
	Error  string          `json:"error"`
}

func (i *Ingest) handlePartUpdated(ctx context.Context, ev Event, ref IterationRef) error {
	var p partUpdatedProps
	if err := json.Unmarshal(ev.Properties, &p); err != nil {
		return nil
	}
	if p.Part.Type != "tool" || p.Part.SessionID != ref.OpencodeSessionID {
		return nil
	}
	var state toolState
	_ = json.Unmarshal(p.Part.State, &state)
	if state.Status == "" {
		return nil
	}

	source := "builtin"
	if strings.HasPrefix(p.Part.Tool, "autolab_") {
		source = "mcp_autolab"
	} else if strings.Contains(p.Part.Tool, "_") && !isBuiltinOpencodeTool(p.Part.Tool) {
		source = "mcp_other"
	}

	const maxOutput = 16 * 1024
	output := state.Output
	total := int64(len(output))
	if total > maxOutput {
		output = output[:maxOutput]
	}

	if err := i.research.RecordEngineerToolCall(ctx, research.RecordEngineerToolCallParams{
		IterationID:       ref.IterationID,
		OpencodeMessageID: p.Part.MessageID,
		OpencodePartID:    p.Part.ID,
		ToolName:          p.Part.Tool,
		ToolSource:        source,
		Status:            state.Status,
		InputJSON:         state.Input,
		OutputTruncated:   output,
		OutputBytesTotal:  total,
		ErrorMessage:      state.Error,
	}); err != nil {
		return fmt.Errorf("record tool call: %w", err)
	}
	if state.Status == "completed" || state.Status == "error" {
		if err := i.research.IncrementEngineerIterationToolCalls(ctx, ref.IterationID); err != nil {
			return fmt.Errorf("bump iteration tool count: %w", err)
		}
	}
	return nil
}

func isBuiltinOpencodeTool(name string) bool {
	switch name {
	case "bash", "read", "write", "edit", "glob", "grep", "webfetch", "websearch", "todowrite":
		return true
	}
	return false
}
```

- [ ] **Step 3: Run tests**

```bash
go test ./internal/opencode/ -run "TestIngest.*" -v
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/opencode/ingest.go internal/opencode/ingest_test.go
git commit -m "feat(opencode): event ingest → llm_runs + engineer_tool_calls"
```

Implementation note: this task should not leave Engineer OpenCode turns with `prompt_version_id = NULL` by default. Task 3.10 must provide the active Engineer prompt version ID in `IterationRef`, and this ingest path should persist it onto each `llm_runs` row.

---

### Task 3.7: MCP server bootstrap (mountable on Chi)

**Files:**
- Create: `internal/mcpserver/server.go`
- Create: `internal/mcpserver/server_test.go`
- Create: `internal/mcpserver/session.go`

- [ ] **Step 1: Failing test**

File `internal/mcpserver/server_test.go`:
```go
package mcpserver

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMountReturnsHandler(t *testing.T) {
	srv := New(slog.Default(), Options{})
	srv.AddTool("ping", "return pong", nil, func(ctx context.Context, args map[string]any) (map[string]any, error) {
		return map[string]any{"pong": true}, nil
	})
	handler := srv.HTTPHandler()

	ts := httptest.NewServer(handler)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		t.Fatalf("unexpected status %s", resp.Status)
	}
}
```

- [ ] **Step 2: Implement server**

File `internal/mcpserver/server.go`:
```go
// Package mcpserver hosts the AutoLab MCP server for the Engineer.
// It wraps mark3labs/mcp-go and exposes an http.Handler suitable for
// mounting under the existing Chi router.
package mcpserver

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type Options struct {
	Name    string
	Version string
}

type ToolHandler func(ctx context.Context, args map[string]any) (map[string]any, error)

type Server struct {
	logger     *slog.Logger
	mcp        *server.MCPServer
	httpServer *server.StreamableHTTPServer
}

func New(logger *slog.Logger, opts Options) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	if opts.Name == "" {
		opts.Name = "autolab"
	}
	if opts.Version == "" {
		opts.Version = "1.0"
	}
	m := server.NewMCPServer(opts.Name, opts.Version)
	httpSrv := server.NewStreamableHTTPServer(m,
		server.WithEndpointPath("/"),
		server.WithStateLess(false),
		server.WithHTTPContextFunc(contextFunc),
	)
	return &Server{logger: logger, mcp: m, httpServer: httpSrv}
}

// AddTool registers a handler. `schema` is an OpenAI-style JSON schema for
// the arguments (may be nil for zero-arg tools).
func (s *Server) AddTool(name, description string, schema map[string]any, handler ToolHandler) {
	opts := []mcp.ToolOption{mcp.WithDescription(description)}
	// mark3labs/mcp-go has builder helpers like mcp.WithString("key", mcp.Required())
	// Here we accept a pre-built schema for flexibility; if schema is provided,
	// attach it via mcp.WithInputSchema, otherwise pass an empty schema.
	if schema != nil {
		opts = append(opts, mcp.WithInputSchema(schema))
	}
	tool := mcp.NewTool(name, opts...)
	s.mcp.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, _ := req.Arguments.(map[string]any)
		out, err := handler(ctx, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultStructured(out), nil
	})
}

func (s *Server) HTTPHandler() http.Handler {
	return s.httpServer
}
```

If `mcp.WithInputSchema` / `mcp.NewToolResultStructured` signatures differ in v0.48.0, consult the package docs via `go doc github.com/mark3labs/mcp-go/mcp` and adjust. The above is the shape documented in mcp-go v0.48 — minor symbol drift is possible.

File `internal/mcpserver/session.go`:
```go
package mcpserver

import (
	"context"
	"net/http"
	"strings"
)

type sessionKey struct{}

// SessionID is the AutoLab engineer_session id that this MCP request belongs to.
// It's extracted from a prefix path segment (e.g., /api/v1/mcp/engineer/{id}/)
// that the Chi router captures, but we also accept it via Authorization bearer
// token with format "Bearer session:<id>:<secret>".
type SessionContext struct {
	SessionID string
	Token     string
}

func WithSession(ctx context.Context, sc SessionContext) context.Context {
	return context.WithValue(ctx, sessionKey{}, sc)
}

func SessionFromContext(ctx context.Context) (SessionContext, bool) {
	v, ok := ctx.Value(sessionKey{}).(SessionContext)
	return v, ok
}

func contextFunc(ctx context.Context, r *http.Request) context.Context {
	sc := SessionContext{}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		token := strings.TrimPrefix(auth, "Bearer ")
		sc.Token = token
		// Token format: "session:<engineer_session_id>:<secret>"
		parts := strings.SplitN(token, ":", 3)
		if len(parts) == 3 && parts[0] == "session" {
			sc.SessionID = parts[1]
		}
	}
	return WithSession(ctx, sc)
}
```

- [ ] **Step 3: Run test**

```bash
go test ./internal/mcpserver/ -v
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/mcpserver/
git commit -m "feat(mcp): bootstrap AutoLab MCP server mountable on Chi"
```

---

### Task 3.8: MCP tools — read-only first batch (memory, prior experiments, proposal context, critic feedback)

**Files:**
- Create: `internal/mcpserver/tools_readonly.go`
- Create: `internal/mcpserver/tools_readonly_test.go`

- [ ] **Step 1: Failing test (table-driven)**

File `internal/mcpserver/tools_readonly_test.go`:
```go
package mcpserver

import (
	"context"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestSearchMemoryHandler(t *testing.T) {
	store := testdb.NewStore(t)
	_ = store // used below
	h := NewReadOnlyHandlers(nil, store, nil)
	// Without seeding memory, search returns empty but doesn't error.
	res, err := h.SearchMemory(context.Background(), map[string]any{"query": "attention"})
	if err != nil {
		t.Fatalf("SearchMemory: %v", err)
	}
	if res == nil {
		t.Fatalf("expected result map")
	}
}

func TestFetchProposalContextHandler(t *testing.T) {
	ctx := context.Background()
	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)
	sess, _ := store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{ExperimentID: exp.ID, OpencodeVersion: "v1.4.11"})
	h := NewReadOnlyHandlers(nil, store, func(sessionID string) (string, error) {
		if sessionID == sess.ID {
			return exp.ID, nil
		}
		return "", nil
	})
	sc := SessionContext{SessionID: sess.ID}
	ctx = WithSession(ctx, sc)
	res, err := h.FetchProposalContext(ctx, map[string]any{})
	if err != nil {
		t.Fatalf("FetchProposalContext: %v", err)
	}
	if res["proposal_id"] == nil {
		t.Fatalf("expected proposal_id in result")
	}
}
```

- [ ] **Step 2: Implement**

File `internal/mcpserver/tools_readonly.go`:
```go
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

// SessionResolver maps an engineer_session id to its experiment id.
type SessionResolver func(sessionID string) (experimentID string, err error)

type ReadOnlyHandlers struct {
	logger   *slog.Logger
	research *research.Store
	resolve  SessionResolver
}

func NewReadOnlyHandlers(logger *slog.Logger, store *research.Store, resolve SessionResolver) *ReadOnlyHandlers {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReadOnlyHandlers{logger: logger, research: store, resolve: resolve}
}

func (h *ReadOnlyHandlers) RegisterOn(s *Server) {
	s.AddTool("autolab_search_memory", "Query AutoLab's memory RAG store.",
		map[string]any{
			"type": "object", "required": []string{"query"},
			"properties": map[string]any{
				"query": map[string]any{"type": "string"},
				"k":     map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
			},
		}, h.SearchMemory)

	s.AddTool("autolab_get_prior_experiments", "List prior experiments in the current thread.",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
			},
		}, h.GetPriorExperiments)

	s.AddTool("autolab_fetch_prior_experiment", "Fetch a prior experiment's code tree and key outputs.",
		map[string]any{
			"type": "object", "required": []string{"experiment_id"},
			"properties": map[string]any{"experiment_id": map[string]any{"type": "string"}},
		}, h.FetchPriorExperiment)

	s.AddTool("autolab_fetch_proposal_context", "Return current proposal, criteria, referenced URLs.",
		map[string]any{"type": "object", "properties": map[string]any{}}, h.FetchProposalContext)

	s.AddTool("autolab_get_critic_feedback", "Return the latest critic verdict for this session.",
		map[string]any{"type": "object", "properties": map[string]any{}}, h.GetCriticFeedback)
}

func (h *ReadOnlyHandlers) SearchMemory(ctx context.Context, args map[string]any) (map[string]any, error) {
	query, _ := args["query"].(string)
	if query == "" {
		return nil, fmt.Errorf("query required")
	}
	k := 5
	if v, ok := args["k"].(float64); ok && v > 0 {
		k = int(v)
	}
	// Call the memory store; precise method depends on existing
	// internal/memory/ API. Grep for 'SearchChunks' or 'FindSimilar'.
	hits, err := h.research.SearchMemoryChunks(ctx, research.SearchMemoryChunksParams{Query: query, Limit: k})
	if err != nil {
		return nil, fmt.Errorf("search memory: %w", err)
	}
	return map[string]any{"hits": hits}, nil
}

func (h *ReadOnlyHandlers) GetPriorExperiments(ctx context.Context, args map[string]any) (map[string]any, error) {
	sc, _ := SessionFromContext(ctx)
	expID, err := h.resolve(sc.SessionID)
	if err != nil || expID == "" {
		return nil, fmt.Errorf("session not resolvable")
	}
	exp, _, err := h.research.GetExperiment(ctx, expID)
	if err != nil {
		return nil, fmt.Errorf("get experiment: %w", err)
	}
	limit := 10
	if v, ok := args["limit"].(float64); ok && v > 0 {
		limit = int(v)
	}
	list, err := h.research.ListExperimentsByThread(ctx, exp.ThreadID, limit)
	if err != nil {
		return nil, fmt.Errorf("list experiments: %w", err)
	}
	return map[string]any{"experiments": list}, nil
}

func (h *ReadOnlyHandlers) FetchPriorExperiment(ctx context.Context, args map[string]any) (map[string]any, error) {
	id, _ := args["experiment_id"].(string)
	if id == "" {
		return nil, fmt.Errorf("experiment_id required")
	}
	exp, ok, err := h.research.GetExperiment(ctx, id)
	if err != nil || !ok {
		return nil, fmt.Errorf("experiment not found")
	}
	summary := map[string]any{
		"id":               exp.ID,
		"name":             exp.Name,
		"status":           exp.Status,
		"workspace_path":   exp.WorkspacePath,
		"thread_id":        exp.ThreadID,
		"proposal_id":      exp.ProposalID,
	}
	// For v1 we return the metadata only; reading arbitrary workspace trees from
	// an MCP tool is a privilege escalation risk. If the engineer wants file
	// contents it can use its own bash/read tools (constrained to the current
	// workspace). For cross-experiment reuse, the engineer cp's in from
	// workspace_path via bash with explicit paths.
	return summary, nil
}

func (h *ReadOnlyHandlers) FetchProposalContext(ctx context.Context, _ map[string]any) (map[string]any, error) {
	sc, _ := SessionFromContext(ctx)
	expID, err := h.resolve(sc.SessionID)
	if err != nil || expID == "" {
		return nil, fmt.Errorf("session not resolvable")
	}
	exp, _, err := h.research.GetExperiment(ctx, expID)
	if err != nil {
		return nil, err
	}
	prop, _, err := h.research.GetProposal(ctx, exp.ProposalID)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"proposal_id":             prop.ID,
		"title":                   prop.Title,
		"summary":                 prop.Summary,
		"hypothesis":              prop.Hypothesis,
		"execution_plan":          json.RawMessage(prop.ExecutionPlanJSON),
		"evaluation_plan":         json.RawMessage(prop.EvaluationPlanJSON),
		"success_criteria":        json.RawMessage(prop.SuccessCriteriaJSON),
		"risk_assessment":         json.RawMessage(prop.RiskAssessmentJSON),
	}
	return out, nil
}

func (h *ReadOnlyHandlers) GetCriticFeedback(ctx context.Context, _ map[string]any) (map[string]any, error) {
	sc, _ := SessionFromContext(ctx)
	if sc.SessionID == "" {
		return nil, fmt.Errorf("session not set")
	}
	iterations, err := h.research.ListEngineerIterationsBySession(ctx, sc.SessionID)
	if err != nil {
		return nil, err
	}
	if len(iterations) == 0 {
		return map[string]any{"feedback": nil}, nil
	}
	// Latest reviewed iteration.
	for i := len(iterations) - 1; i >= 0; i-- {
		if iterations[i].CriticVerdict != nil {
			review, ok, err := h.research.LatestCriticReviewForIteration(ctx, iterations[i].ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			return map[string]any{
				"iteration_number": iterations[i].IterationNumber,
				"verdict":          review.Verdict,
				"feedback":         json.RawMessage(review.FeedbackJSON),
				"flagged_issues":   json.RawMessage(review.FlaggedIssues),
			}, nil
		}
	}
	return map[string]any{"feedback": nil}, nil
}
```

Note: `SearchMemoryChunks`, `ListExperimentsByThread`, `GetProposal` may have different real names. Grep `internal/research/store_memory.go` / `store_experiments.go` / `store_proposals.go` and align names before compiling. If the method doesn't exist yet (e.g. ListExperimentsByThread), add it — mirror the pagination pattern already present.

- [ ] **Step 3: Run tests**

```bash
go test ./internal/mcpserver/ -run "TestSearchMemoryHandler|TestFetchProposalContextHandler" -v
```

- [ ] **Step 4: Commit**

```bash
git add internal/mcpserver/tools_readonly.go internal/mcpserver/tools_readonly_test.go
git commit -m "feat(mcp): read-only engineer tools (memory, prior experiments, proposal, critic feedback)"
```

---

### Task 3.9: MCP tools — write signals (ready_for_review, blocked, request_architect_revision)

**Files:**
- Create: `internal/mcpserver/tools_signals.go`
- Create: `internal/mcpserver/tools_signals_test.go`

The write signals don't persist data themselves — they publish to a Go channel that the session supervisor listens on. This keeps the MCP handler stateless and unblocks the request immediately.

- [ ] **Step 1: Implement**

File `internal/mcpserver/tools_signals.go`:
```go
package mcpserver

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

type Signal struct {
	Kind           string // "ready_for_review" | "blocked" | "request_architect_revision"
	SessionID      string
	IterationHint  int // optional
	Summary        string
	Reason         string
	ReceivedAt     time.Time
}

type SignalBus struct {
	mu   sync.RWMutex
	chs  map[string]chan Signal // sessionID → delivery channel
	log  *slog.Logger
}

func NewSignalBus(logger *slog.Logger) *SignalBus {
	if logger == nil {
		logger = slog.Default()
	}
	return &SignalBus{chs: make(map[string]chan Signal), log: logger}
}

func (b *SignalBus) Register(sessionID string) <-chan Signal {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch, ok := b.chs[sessionID]
	if !ok {
		ch = make(chan Signal, 8)
		b.chs[sessionID] = ch
	}
	return ch
}

func (b *SignalBus) Release(sessionID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ch, ok := b.chs[sessionID]; ok {
		close(ch)
		delete(b.chs, sessionID)
	}
}

func (b *SignalBus) publish(s Signal) error {
	b.mu.RLock()
	ch, ok := b.chs[s.SessionID]
	b.mu.RUnlock()
	if !ok {
		return fmt.Errorf("session %q not listening", s.SessionID)
	}
	select {
	case ch <- s:
		return nil
	default:
		return fmt.Errorf("session %q signal buffer full", s.SessionID)
	}
}

type SignalHandlers struct {
	logger *slog.Logger
	bus    *SignalBus
}

func NewSignalHandlers(logger *slog.Logger, bus *SignalBus) *SignalHandlers {
	if logger == nil {
		logger = slog.Default()
	}
	return &SignalHandlers{logger: logger, bus: bus}
}

func (h *SignalHandlers) RegisterOn(s *Server) {
	s.AddTool("autolab_declare_ready_for_review",
		"Signal end of authoring iteration. Control plane snapshots workspace and invokes Critic.",
		map[string]any{
			"type":     "object",
			"required": []string{"summary"},
			"properties": map[string]any{
				"summary": map[string]any{"type": "string", "description": "What you did this iteration, what worked, what didn't."},
			},
		}, h.DeclareReadyForReview)

	s.AddTool("autolab_declare_blocked",
		"Signal that you're stuck and need human intervention.",
		map[string]any{
			"type":     "object",
			"required": []string{"reason"},
			"properties": map[string]any{
				"reason": map[string]any{"type": "string"},
			},
		}, h.DeclareBlocked)

	s.AddTool("autolab_request_architect_revision",
		"Escalate: the hypothesis itself is the problem. Terminates session cleanly.",
		map[string]any{
			"type":     "object",
			"required": []string{"reason"},
			"properties": map[string]any{
				"reason": map[string]any{"type": "string"},
			},
		}, h.RequestArchitectRevision)
}

func (h *SignalHandlers) DeclareReadyForReview(ctx context.Context, args map[string]any) (map[string]any, error) {
	sc, _ := SessionFromContext(ctx)
	if sc.SessionID == "" {
		return nil, fmt.Errorf("session not set")
	}
	summary, _ := args["summary"].(string)
	if err := h.bus.publish(Signal{
		Kind: "ready_for_review", SessionID: sc.SessionID,
		Summary: summary, ReceivedAt: time.Now(),
	}); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true, "next": "await_critic_verdict"}, nil
}

func (h *SignalHandlers) DeclareBlocked(ctx context.Context, args map[string]any) (map[string]any, error) {
	sc, _ := SessionFromContext(ctx)
	if sc.SessionID == "" {
		return nil, fmt.Errorf("session not set")
	}
	reason, _ := args["reason"].(string)
	if err := h.bus.publish(Signal{
		Kind: "blocked", SessionID: sc.SessionID, Reason: reason, ReceivedAt: time.Now(),
	}); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true, "next": "human_gate"}, nil
}

func (h *SignalHandlers) RequestArchitectRevision(ctx context.Context, args map[string]any) (map[string]any, error) {
	sc, _ := SessionFromContext(ctx)
	if sc.SessionID == "" {
		return nil, fmt.Errorf("session not set")
	}
	reason, _ := args["reason"].(string)
	if err := h.bus.publish(Signal{
		Kind: "request_architect_revision", SessionID: sc.SessionID, Reason: reason, ReceivedAt: time.Now(),
	}); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true, "next": "architect_revision_queue"}, nil
}
```

- [ ] **Step 2: Test file**

File `internal/mcpserver/tools_signals_test.go`:
```go
package mcpserver

import (
	"context"
	"log/slog"
	"testing"
)

func TestSignalRoundtrip(t *testing.T) {
	bus := NewSignalBus(slog.Default())
	ch := bus.Register("sess-1")
	defer bus.Release("sess-1")

	h := NewSignalHandlers(slog.Default(), bus)
	ctx := WithSession(context.Background(), SessionContext{SessionID: "sess-1"})
	res, err := h.DeclareReadyForReview(ctx, map[string]any{"summary": "done"})
	if err != nil || res["accepted"] != true {
		t.Fatalf("DeclareReadyForReview: %v %+v", err, res)
	}
	sig := <-ch
	if sig.Kind != "ready_for_review" || sig.SessionID != "sess-1" || sig.Summary != "done" {
		t.Fatalf("unexpected signal %+v", sig)
	}
}
```

- [ ] **Step 3: Run tests**

```bash
go test ./internal/mcpserver/ -run TestSignalRoundtrip -v
```

- [ ] **Step 4: Commit**

```bash
git add internal/mcpserver/tools_signals.go internal/mcpserver/tools_signals_test.go
git commit -m "feat(mcp): ready_for_review / blocked / architect_revision signal tools"
```

---

### Task 3.10: Engineer session orchestrator — Start/Resume/Snapshot/Kill

**Files:**
- Create: `internal/enginee2/session.go` *(temporary package name to avoid colliding with v1 `internal/engineer`; final name: `internal/enginee2`)*

Wait — we need to avoid the existing `internal/engineer/` name collision for v1 code. Use `internal/engineer2/` (v2 path) or `internal/engineersession/` as the new package. This plan uses `internal/engineer2/`.

**Files:**
- Create: `internal/engineer2/session.go`
- Create: `internal/engineer2/session_test.go`
- Create: `internal/engineer2/budget.go`

- [ ] **Step 1: Write budget helper**

File `internal/engineer2/budget.go`:
```go
package engineer2

import (
	"fmt"
	"time"
)

type Budget struct {
	IterationCap      int
	TurnsPerIteration int
	TokensPerTurn     int
	TokensPerIter     int
	DollarsPerExpCents int64
	WallClock         time.Duration
	DiskHardBytes     int64
}

type BudgetState struct {
	IterationCount int
	TurnCount      int
	TokensIn       int64
	TokensOut      int64
	CostCents      int64
	StartedAt      time.Time
	DiskBytes      int64
}

type BudgetBreach struct {
	Reason string // "iteration_cap" | "tokens_per_iteration" | "dollars_per_experiment" | "wall_clock" | "disk_hard"
}

func (b *BudgetBreach) Error() string {
	if b == nil {
		return ""
	}
	return "budget breach: " + b.Reason
}

func Check(b Budget, s BudgetState) *BudgetBreach {
	if b.IterationCap > 0 && s.IterationCount > b.IterationCap {
		return &BudgetBreach{Reason: "iteration_cap"}
	}
	if b.TokensPerIter > 0 && (s.TokensIn+s.TokensOut) > int64(b.TokensPerIter) {
		return &BudgetBreach{Reason: "tokens_per_iteration"}
	}
	if b.DollarsPerExpCents > 0 && s.CostCents > b.DollarsPerExpCents {
		return &BudgetBreach{Reason: "dollars_per_experiment"}
	}
	if b.WallClock > 0 && !s.StartedAt.IsZero() && time.Since(s.StartedAt) > b.WallClock {
		return &BudgetBreach{Reason: "wall_clock"}
	}
	if b.DiskHardBytes > 0 && s.DiskBytes > b.DiskHardBytes {
		return &BudgetBreach{Reason: "disk_hard"}
	}
	return nil
}

// String for logging.
func (b Budget) String() string {
	return fmt.Sprintf("iter=%d turns/iter=%d tok/iter=%d $cents=%d wallclock=%s disk=%dB",
		b.IterationCap, b.TurnsPerIteration, b.TokensPerIter, b.DollarsPerExpCents, b.WallClock, b.DiskHardBytes)
}
```

- [ ] **Step 2: Implement session skeleton**

File `internal/engineer2/session.go`:
```go
// Package engineer2 is the v2 Engineer harness that drives OpenCode to
// author experiment code in isolated workspaces under user-configured
// research roots. It coexists with v1 internal/engineer (which remains
// the dispatcher for the local-python smoke path).
package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type Session struct {
	ID           string
	ExperimentID string
	ProposalID   string
	ThreadID     string
	Workspace    workspace.Layout
	OpencodeID   string
	Budget       Budget

	logger     *slog.Logger
	research   *research.Store
	critic     *critic.Service
	scaffolder *workspace.Scaffolder
	client     *opencode.Client
	ingest     *opencode.Ingest
	signals    *mcpserver.SignalBus
	signalCh   <-chan mcpserver.Signal

	mu        sync.Mutex
	iteration int // 0 until started
	state     BudgetState
	closed    bool

	planPromptVersionID   *string
	buildPromptVersionID  *string
	agentsPromptVersionID *string
}

type Dependencies struct {
	Logger     *slog.Logger
	Research   *research.Store
	Critic     *critic.Service
	Scaffolder *workspace.Scaffolder
	Client     *opencode.Client
	Ingest     *opencode.Ingest
	Signals    *mcpserver.SignalBus
}

type StartInput struct {
	ExperimentID   string
	ProposalID     string
	ThreadID       string
	Budget         Budget
	AgentsMDBody   string
	OpencodeConfig []byte
	RequirementsTxt string
	ContextFiles   map[string][]byte
	PlanModel      opencode.ModelRef
	BuildModel     opencode.ModelRef
	InitialPrompt  string
	OpencodeVersion string
}

func Start(ctx context.Context, deps Dependencies, in StartInput) (*Session, error) {
	if deps.Research == nil || deps.Critic == nil || deps.Scaffolder == nil || deps.Client == nil || deps.Signals == nil {
		return nil, fmt.Errorf("engineer2: missing dependency")
	}

	// Persist a top-level workflow_runs row of kind engineer_session and keep
	// its ID available for llm/audit correlation. Follow the existing
	// workflow_runs helpers in internal/research/workflow_runs.go rather than
	// open-coding inserts.
	sessRow, err := deps.Research.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    in.ExperimentID,
		OpencodeVersion: in.OpencodeVersion,
	})
	if err != nil {
		return nil, fmt.Errorf("create engineer_sessions row: %w", err)
	}

	layout, err := deps.Scaffolder.Materialize(ctx, workspace.MaterializeRequest{
		ThreadID:     in.ThreadID,
		ExperimentID: in.ExperimentID,
		AgentsMD:     in.AgentsMDBody,
		OpencodeJSON: in.OpencodeConfig,
		Requirements: in.RequirementsTxt,
		ContextFiles: in.ContextFiles,
	})
	if err != nil {
		_ = deps.Research.TerminateEngineerSession(ctx, sessRow.ID, "killed", "workspace_scaffold_failed")
		return nil, fmt.Errorf("materialize workspace: %w", err)
	}
	if err := deps.Research.SetExperimentWorkspace(ctx, in.ExperimentID, layout.Root, layout.GitRoot); err != nil {
		deps.Logger.Warn("set experiment workspace", "error", err)
	}

	ocSess, err := deps.Client.CreateSession(ctx, opencode.CreateSessionInput{
		Directory: layout.Root,
		Title:     "exp-" + in.ExperimentID,
	})
	if err != nil {
		_ = deps.Research.TerminateEngineerSession(ctx, sessRow.ID, "killed", "opencode_create_failed")
		return nil, fmt.Errorf("create opencode session: %w", err)
	}
	if err := deps.Research.SetEngineerSessionOpencodeID(ctx, sessRow.ID, ocSess.ID); err != nil {
		deps.Logger.Warn("set opencode session id", "error", err)
	}

	// Version the Engineer prompts and AGENTS.md template up front so OpenCode
	// llm_runs can reference prompt_versions the same way the other services do.
	planPV, err := deps.Research.EnsurePromptVersion(ctx, research.EnsurePromptVersionParams{
		Name:     "engineer-session-plan",
		Role:     "engineer",
		Version:  "v1",
		Template: in.InitialPrompt,
		Status:   "active",
	})
	if err != nil {
		return nil, fmt.Errorf("ensure engineer plan prompt version: %w", err)
	}
	buildPV, err := deps.Research.EnsurePromptVersion(ctx, research.EnsurePromptVersionParams{
		Name:     "engineer-session-build",
		Role:     "engineer",
		Version:  "v1",
		Template: "Address critic feedback, update code in the current workspace, rerun targeted validation, then declare ready_for_review.",
		Status:   "active",
	})
	if err != nil {
		return nil, fmt.Errorf("ensure engineer build prompt version: %w", err)
	}
	agentsPV, err := deps.Research.EnsurePromptVersion(ctx, research.EnsurePromptVersionParams{
		Name:     "engineer-agents-md",
		Role:     "engineer",
		Version:  "v1",
		Template: in.AgentsMDBody,
		Status:   "active",
	})
	if err != nil {
		return nil, fmt.Errorf("ensure engineer AGENTS prompt version: %w", err)
	}

	signalCh := deps.Signals.Register(sessRow.ID)

	sess := &Session{
		ID:           sessRow.ID,
		ExperimentID: in.ExperimentID,
		ProposalID:   in.ProposalID,
		ThreadID:     in.ThreadID,
		Workspace:    layout,
		OpencodeID:   ocSess.ID,
		Budget:       in.Budget,
		logger:       deps.Logger.With("engineer_session_id", sessRow.ID, "experiment_id", in.ExperimentID),
		research:     deps.Research,
		critic:       deps.Critic,
		scaffolder:   deps.Scaffolder,
		client:       deps.Client,
		ingest:       deps.Ingest,
		signals:      deps.Signals,
		signalCh:     signalCh,
		state:        BudgetState{StartedAt: time.Now()},
		planPromptVersionID:   &planPV.ID,
		buildPromptVersionID:  &buildPV.ID,
		agentsPromptVersionID: &agentsPV.ID,
	}

	_, _ = deps.Research.CreateAuditEvent(ctx, research.CreateAuditEventParams{
		ActorKind: "workflow",
		ActorRef:  "engineer",
		EventType: "engineer_session_started",
		TargetKind: "experiment",
		TargetID:  &in.ExperimentID,
		PayloadJSON: json.RawMessage(fmt.Sprintf(`{"engineer_session_id":%q,"workspace_path":%q}`, sessRow.ID, layout.Root)),
	})

	if err := sess.startIteration(ctx, in.InitialPrompt, in.PlanModel, "plan"); err != nil {
		_ = sess.Kill(context.Background(), "iteration_start_failed:"+err.Error())
		return nil, err
	}
	return sess, nil
}

func (s *Session) startIteration(ctx context.Context, prompt string, model opencode.ModelRef, agent string) error {
	s.mu.Lock()
	s.iteration++
	n := s.iteration
	s.mu.Unlock()

	// Persist a workflow_runs row of kind engineer_iteration here and thread
	// that ID into CreateEngineerIterationParams.WorkflowRunID so llm_runs
	// created by Task 3.6 can point at a real workflow run.

	itRow, err := s.research.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       s.ID,
		IterationNumber: n,
		Mode:            agent,
	})
	if err != nil {
		return fmt.Errorf("create iteration row: %w", err)
	}
	if err := s.research.IncrementEngineerSessionIteration(ctx, s.ID); err != nil {
		s.logger.Warn("bump iteration count", "error", err)
	}
	_ = itRow // used for wiring ingest ref at Resume() too

	_, _ = s.research.CreateAuditEvent(ctx, research.CreateAuditEventParams{
		ActorKind: "workflow",
		ActorRef:  "engineer",
		EventType: "engineer_iteration_started",
		TargetKind: "experiment",
		TargetID:  &s.ExperimentID,
		PayloadJSON: json.RawMessage(fmt.Sprintf(`{"engineer_session_id":%q,"iteration_id":%q,"iteration_number":%d,"mode":%q}`, s.ID, itRow.ID, n, agent)),
	})

	if err := s.client.Prompt(ctx, s.OpencodeID, opencode.PromptInput{
		Agent: agent,
		Model: &model,
		Text:  prompt,
	}); err != nil {
		return fmt.Errorf("opencode prompt: %w", err)
	}
	return nil
}

// CurrentIteration returns the latest engineer_iterations row for this session.
func (s *Session) CurrentIteration(ctx context.Context) (research.EngineerIteration, error) {
	list, err := s.research.ListEngineerIterationsBySession(ctx, s.ID)
	if err != nil {
		return research.EngineerIteration{}, err
	}
	if len(list) == 0 {
		return research.EngineerIteration{}, fmt.Errorf("no iteration")
	}
	return list[len(list)-1], nil
}

// Snapshot commits + tags the workspace and updates the current iteration row.
func (s *Session) Snapshot(ctx context.Context, summary string) (research.EngineerIteration, string, error) {
	it, err := s.CurrentIteration(ctx)
	if err != nil {
		return research.EngineerIteration{}, "", err
	}
	tag := fmt.Sprintf("iter-%d-ready", it.IterationNumber)
	sha, err := s.scaffolder.CommitAndTag(ctx, s.Workspace.Root,
		fmt.Sprintf("iteration %d ready for review: %s", it.IterationNumber, truncate(summary, 72)),
		tag)
	if err != nil {
		return research.EngineerIteration{}, "", fmt.Errorf("snapshot: %w", err)
	}
	if err := s.research.MarkEngineerIterationReady(ctx, research.MarkEngineerIterationReadyParams{
		IterationID: it.ID, GitSHA: sha, GitTag: tag, Scratchpad: summary,
		TokensIn: s.state.TokensIn, TokensOut: s.state.TokensOut, CostCents: s.state.CostCents,
		TurnCount: s.state.TurnCount,
	}); err != nil {
		return research.EngineerIteration{}, "", err
	}
	return it, sha, nil
}

// Resume starts the next iteration with compressed prior-iteration context plus feedback.
func (s *Session) Resume(ctx context.Context, feedback string, mode string, model opencode.ModelRef) error {
	it, err := s.CurrentIteration(ctx)
	if err != nil {
		return err
	}
	prompt := buildResumePrompt(it, feedback)
	return s.startIteration(ctx, prompt, model, mode)
}

func buildResumePrompt(prev research.EngineerIteration, feedback string) string {
	var b strings.Builder
	b.WriteString("## Critic feedback on prior iteration\n\n")
	b.WriteString(feedback)
	b.WriteString("\n\n## Prior iteration scratchpad\n\n")
	b.WriteString(prev.Scratchpad)
	b.WriteString("\n\n## Your task\n\nAddress the critic feedback above. Update the code, re-run your smoke check, then call `autolab_declare_ready_for_review` with a fresh summary.")
	return b.String()
}

func (s *Session) Kill(ctx context.Context, reason string) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	_ = s.client.Abort(ctx, s.OpencodeID)
	s.signals.Release(s.ID)
	status := "completed"
	if strings.HasPrefix(reason, "budget_") {
		status = "budget_exceeded"
	} else if strings.HasPrefix(reason, "timeout") {
		status = "timeout"
	} else if strings.HasPrefix(reason, "blocked") || strings.HasPrefix(reason, "architect_revision") {
		status = "blocked"
	} else if strings.HasPrefix(reason, "killed") {
		status = "killed"
	}
	if err := s.research.TerminateEngineerSession(ctx, s.ID, status, reason); err != nil {
		s.logger.Warn("terminate session", "error", err)
	}
	_, _ = s.research.CreateAuditEvent(ctx, research.CreateAuditEventParams{
		ActorKind: "workflow",
		ActorRef:  "engineer",
		EventType: "engineer_session_terminated",
		TargetKind: "experiment",
		TargetID:  &s.ExperimentID,
		PayloadJSON: json.RawMessage(fmt.Sprintf(`{"engineer_session_id":%q,"status":%q,"reason":%q}`, s.ID, status, reason)),
	})
	return nil
}

// Signals returns the signal channel so a supervisor can react to
// ready_for_review / blocked / architect_revision requests from the Engineer.
func (s *Session) Signals() <-chan mcpserver.Signal { return s.signalCh }

// IterationRef returns an IterationRef suitable for ingest.
func (s *Session) IterationRef(ctx context.Context) (opencode.IterationRef, error) {
	it, err := s.CurrentIteration(ctx)
	if err != nil {
		return opencode.IterationRef{}, err
	}
	return opencode.IterationRef{
		SessionID:         s.ID,
		IterationID:       it.ID,
		OpencodeSessionID: s.OpencodeID,
		PromptVersionID:   s.promptVersionForMode(it.Mode),
	}, nil
}

func (s *Session) promptVersionForMode(mode string) *string {
	if mode == "plan" {
		return s.planPromptVersionID
	}
	return s.buildPromptVersionID
}

// ObserveTurn records tokens/cost into in-memory state. Also calls the store.
func (s *Session) ObserveTurn(tokensIn, tokensOut, costCents int64) {
	s.mu.Lock()
	s.state.TokensIn += tokensIn
	s.state.TokensOut += tokensOut
	s.state.CostCents += costCents
	s.state.TurnCount++
	s.mu.Unlock()
}

// BudgetSnapshot returns a copy of current budget state.
func (s *Session) BudgetSnapshot() BudgetState {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := s.state
	snap.IterationCount = s.iteration
	return snap
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

var _ = json.Marshal // placeholder if json becomes unused after edits
```

- [ ] **Step 3: Write a smoke test with mocked opencode**

File `internal/engineer2/session_test.go`:
```go
package engineer2

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

func fakeOpencode() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"oc-sess-1"}`))
	})
	mux.HandleFunc("/session/oc-sess-1/prompt", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/session/oc-sess-1/abort", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/session/") && strings.HasSuffix(r.URL.Path, "/prompt") {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	})
	return httptest.NewServer(mux)
}

func TestSessionStartAndSnapshot(t *testing.T) {
	srv := fakeOpencode()
	defer srv.Close()

	store := testdb.NewStore(t)
	exp := testdb.SeedExperiment(t, store)

	scaff := workspace.NewScaffolder(slog.Default(), workspace.ScaffolderConfig{ResearchRoot: t.TempDir()})
	client := opencode.NewClient(opencode.ClientConfig{BaseURL: srv.URL})
	ingest := opencode.NewIngest(slog.Default(), store)
	bus := mcpserver.NewSignalBus(slog.Default())
	mock := providers.NewMockAnalysisProvider()
	mock.SetCriticVerdict("launch_full")
	crit := critic.NewService(slog.Default(), store, mock)

	ctx := context.Background()
	s, err := Start(ctx, Dependencies{
		Logger: slog.Default(), Research: store, Critic: crit,
		Scaffolder: scaff, Client: client, Ingest: ingest, Signals: bus,
	}, StartInput{
		ExperimentID:  exp.ID, ProposalID: exp.ProposalID, ThreadID: exp.ThreadID,
		Budget:        Budget{IterationCap: 4, DollarsPerExpCents: 2500},
		AgentsMDBody:  "# test\n",
		OpencodeConfig: []byte(`{"$schema":"https://opencode.ai/config.json"}`),
		PlanModel:     opencode.ModelRef{ProviderID: "anthropic", ModelID: "haiku"},
		BuildModel:    opencode.ModelRef{ProviderID: "anthropic", ModelID: "sonnet"},
		InitialPrompt: "start",
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, _, err := s.Snapshot(ctx, "summary"); err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if err := s.Kill(ctx, "completed"); err != nil {
		t.Fatalf("Kill: %v", err)
	}
}
```

- [ ] **Step 4: Run**

```bash
go test ./internal/engineer2/ -v
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engineer2/
git commit -m "feat(engineer2): session orchestrator (Start/Snapshot/Resume/Kill) with budget accounting"
```

Implementation note: keep the AGENTS.md prompt version ID in session state or metadata even if it is not the active `PromptVersionID` attached to every Engineer turn. The design doc requires versioning the Engineer plan prompt, build prompt, and AGENTS template.

---

### Task 3.11: Session supervisor goroutine — ties event stream, signals, Critic together

**Files:**
- Create: `internal/engineer2/supervisor.go`

This is the piece that glues everything: one goroutine per live session reads OpenCode events, writes llm_runs/tool_calls via ingest, listens for MCP signals, calls snapshot + Critic, and routes the verdict.

- [ ] **Step 1: Implement supervisor loop**

File `internal/engineer2/supervisor.go`:
```go
package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type VerdictRouter func(ctx context.Context, verdict string, sess *Session, review critic.ReviewResult) error

type Supervisor struct {
	Logger       *slog.Logger
	Client       *opencode.Client
	Ingest       *opencode.Ingest
	Critic       *critic.Service
	Scaffolder   *workspace.Scaffolder
	Research     *research.Store
	Signals      *mcpserver.SignalBus
	BuildModel   opencode.ModelRef
	PlanModel    opencode.ModelRef
	Router       VerdictRouter
	DiskPollEvery time.Duration
}

func (sv *Supervisor) Run(ctx context.Context, sess *Session) error {
	eventCtx, cancelEvents := context.WithCancel(ctx)
	defer cancelEvents()

	events, err := sv.Client.Subscribe(eventCtx)
	if err != nil {
		return fmt.Errorf("subscribe events: %w", err)
	}

	diskTicker := time.NewTicker(coalesceDuration(sv.DiskPollEvery, 30*time.Second))
	defer diskTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			_ = sess.Kill(context.Background(), "killed:context_cancelled")
			return ctx.Err()
		case ev, ok := <-events:
			if !ok {
				_ = sess.Kill(context.Background(), "opencode_stream_closed")
				return fmt.Errorf("opencode event stream closed")
			}
			ref, err := sess.IterationRef(ctx)
			if err != nil {
				continue
			}
			if err := sv.Ingest.Handle(ctx, ev, ref); err != nil {
				sv.Logger.Warn("ingest event", "type", ev.Type, "error", err)
			}
			// Roll in-memory budget state forward for assistant messages.
			if ev.Type == "message.updated" {
				if tokensIn, tokensOut, costCents, ok := parseMessageUsage(ev); ok {
					sess.ObserveTurn(tokensIn, tokensOut, costCents)
				}
			}
			if breach := Check(sess.Budget, sess.BudgetSnapshot()); breach != nil {
				_ = sess.Kill(ctx, "budget_"+breach.Reason)
				return breach
			}
		case sig, ok := <-sess.Signals():
			if !ok {
				return nil
			}
			if err := sv.handleSignal(ctx, sess, sig); err != nil {
				sv.Logger.Error("handle signal", "kind", sig.Kind, "error", err)
				_ = sess.Kill(ctx, "signal_handler_failed")
				return err
			}
		case <-diskTicker.C:
			size, err := workspace.DirSizeBytes(sess.Workspace.Root)
			if err == nil {
				_ = sv.Research.UpdateEngineerSessionDiskPeak(ctx, sess.ID, size)
				if breach := Check(sess.Budget, BudgetState{DiskBytes: size}); breach != nil && breach.Reason == "disk_hard" {
					_ = sess.Kill(ctx, "budget_disk_hard")
					return breach
				}
			}
		}
	}
}

func (sv *Supervisor) handleSignal(ctx context.Context, sess *Session, sig mcpserver.Signal) error {
	switch sig.Kind {
	case "ready_for_review":
		return sv.handleReadyForReview(ctx, sess, sig)
	case "blocked":
		return sess.Kill(ctx, "blocked:"+sig.Reason)
	case "request_architect_revision":
		return sess.Kill(ctx, "architect_revision:"+sig.Reason)
	default:
		return fmt.Errorf("unknown signal %q", sig.Kind)
	}
}

func (sv *Supervisor) handleReadyForReview(ctx context.Context, sess *Session, sig mcpserver.Signal) error {
	it, sha, err := sess.Snapshot(ctx, sig.Summary)
	if err != nil {
		return err
	}

	// Collect critic inputs.
	gitDiff := runGit(ctx, sess.Workspace.Root, "diff", "HEAD~1", "HEAD")
	tree := runGit(ctx, sess.Workspace.Root, "ls-files")

	exp, _, _ := sv.Research.GetExperiment(ctx, sess.ExperimentID)
	prop, _, _ := sv.Research.GetProposal(ctx, sess.ProposalID)

	priorJSON, _ := json.Marshal(map[string]any{"scratchpad": it.Scratchpad})

review, err := sv.Critic.ReviewIteration(ctx, critic.ReviewRequest{
		// Persist a workflow_runs row of kind critic_review before this call and
		// pass its ID via WorkflowRunID so the Critic's llmtrace.Persist call is
		// attached to a real workflow run.
		IterationID:     it.ID,
		ExperimentID:    sess.ExperimentID,
		ProposalID:      sess.ProposalID,
		ThreadID:        sess.ThreadID,
		ReviewedGitSHA:  sha,
		ReviewStage:     "pre_launch",
		ProposalTitle:   prop.Title,
		Hypothesis:      prop.Hypothesis,
		SuccessCriteria: prop.SuccessCriteriaJSON,
		GitDiff:         gitDiff,
		CurrentFileTree: tree,
		OutputsSummary:  sig.Summary,
		PriorVerdictJSON: priorJSON,
	})
	_ = exp // used later for workspace info
	if err != nil {
		return fmt.Errorf("critic review: %w", err)
	}

	if sv.Router != nil {
		return sv.Router(ctx, review.Verdict, sess, review)
	}
	// Default router: launch_full / revise / block / escalate / conclusive.
	switch review.Verdict {
	case "revise":
		return sess.Resume(ctx, review.Summary, "build", sv.BuildModel)
	case "launch_full":
		return sess.Kill(ctx, "handoff:launch_full")
	case "block":
		return sess.Kill(ctx, "blocked:critic_block")
	case "escalate_to_architect":
		return sess.Kill(ctx, "architect_revision:critic_escalated")
	case "conclusive":
		return sess.Kill(ctx, "completed:conclusive")
	default:
		return sess.Kill(ctx, "completed:unknown_verdict")
	}
}

func runGit(ctx context.Context, dir string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func parseMessageUsage(ev opencode.Event) (int64, int64, int64, bool) {
	var p struct {
		Info struct {
			Role   string `json:"role"`
			Tokens struct {
				Input  int64 `json:"input"`
				Output int64 `json:"output"`
			} `json:"tokens"`
			Cost float64 `json:"cost"`
		} `json:"info"`
	}
	if err := json.Unmarshal(ev.Properties, &p); err != nil {
		return 0, 0, 0, false
	}
	if !strings.EqualFold(p.Info.Role, "assistant") {
		return 0, 0, 0, false
	}
	return p.Info.Tokens.Input, p.Info.Tokens.Output, int64(p.Info.Cost * 100), true
}

func coalesceDuration(d, fallback time.Duration) time.Duration {
	if d <= 0 {
		return fallback
	}
	return d
}
```

Implementation note: do not treat `publishLiveUpdate(...)` as a substitute for `audit_events`. This task should explicitly emit audit rows for at least `engineer_ready_for_review` and `critic_verdict_recorded`, with `actor_kind="workflow"` and `actor_ref="engineer"` / `actor_ref="critic"` as appropriate. Session-start / iteration-start / termination audit rows are handled in Task 3.10.

- [ ] **Step 2: Write a small integration test**

Extend `internal/engineer2/session_test.go` with:
```go
func TestSupervisorHandlesReadyForReview(t *testing.T) {
	t.Skip("integration test: requires live opencode binary; exercised in Phase 4 e2e test")
}
```

(Full integration is in Phase 4 Task 4.7.)

- [ ] **Step 3: Run all engineer2 tests**

```bash
go test ./internal/engineer2/ -v
```

- [ ] **Step 4: Commit**

```bash
git add internal/engineer2/supervisor.go internal/engineer2/session_test.go
git commit -m "feat(engineer2): session supervisor loop (events + signals + critic routing)"
```

---

### Task 3.12: Wire MCP server and engineer2 into `internal/app/app.go`

**Files:**
- Modify: `internal/app/app.go`

- [ ] **Step 1: Imports**

Add to the import block:
```go
"github.com/Hrishnugg/AutoLab/internal/engineer2"
"github.com/Hrishnugg/AutoLab/internal/mcpserver"
"github.com/Hrishnugg/AutoLab/internal/opencode"
"github.com/Hrishnugg/AutoLab/internal/workspace"
```

- [ ] **Step 2: Build shared objects during `app.New`**

Near the existing engineer construction:
```go
// Workspace scaffolder (always safe to build)
scaffolder := workspace.NewScaffolder(logger, workspace.ScaffolderConfig{
    ResearchRoot: cfg.AutoLabResearchRoot,
})

// Opencode supervisor + client (only active when sessions are enabled)
var ocSupervisor *opencode.Supervisor
var ocClient *opencode.Client
var ocIngest *opencode.Ingest
var mcpSrv *mcpserver.Server
var signalBus *mcpserver.SignalBus

if cfg.EngineerSessionsEnabled {
    ocSupervisor = opencode.NewSupervisor(logger, opencode.Config{
        Binary:   cfg.OpencodeBinary,
        Host:     cfg.OpencodeServerHost,
        Port:     cfg.OpencodeServerPort,
        Username: cfg.OpencodeServerUsername,
        Password: cfg.OpencodeServerPassword,
    })
    if err := ocSupervisor.Start(ctx); err != nil {
        return nil, fmt.Errorf("opencode supervisor: %w", err)
    }
    ocClient = opencode.NewClient(opencode.ClientConfig{
        BaseURL:  ocSupervisor.BaseURL(),
        Username: cfg.OpencodeServerUsername,
        Password: cfg.OpencodeServerPassword,
    })
    ocIngest = opencode.NewIngest(logger, researchStore)

    signalBus = mcpserver.NewSignalBus(logger)
    mcpSrv = mcpserver.New(logger, mcpserver.Options{Name: "autolab", Version: "1.0"})
    readonly := mcpserver.NewReadOnlyHandlers(logger, researchStore, func(sessionID string) (string, error) {
        sess, ok, err := researchStore.GetEngineerSession(ctx, sessionID)
        if err != nil || !ok {
            return "", fmt.Errorf("session not found")
        }
        return sess.ExperimentID, nil
    })
    readonly.RegisterOn(mcpSrv)
    signals := mcpserver.NewSignalHandlers(logger, signalBus)
    signals.RegisterOn(mcpSrv)
}

// Assign to app
a.opencodeSupervisor = ocSupervisor
a.opencodeClient = ocClient
a.opencodeIngest = ocIngest
a.mcpServer = mcpSrv
a.signalBus = signalBus
a.scaffolder = scaffolder
a.engineer2Supervisor = &engineer2.Supervisor{
    Logger: logger, Client: ocClient, Ingest: ocIngest, Critic: criticService,
    Scaffolder: scaffolder, Research: researchStore, Signals: signalBus,
    BuildModel: opencode.ModelRef{ProviderID: cfg.EngineerBuildProvider, ModelID: cfg.EngineerBuildModel},
    PlanModel:  opencode.ModelRef{ProviderID: cfg.EngineerPlanProvider, ModelID: cfg.EngineerPlanModel},
}
```

Add corresponding fields to the `App` struct.

- [ ] **Step 3: Mount MCP server on router**

In `internal/httpserver/router.go` (or wherever the Chi router is built), after `handler := api.NewHandler(...)`:
```go
if mcp := opts.MCPHandler; mcp != nil {
    router.Mount(opts.MCPMountPath, mcp)
}
```

Extend `RouterOptions` with:
```go
MCPHandler   http.Handler
MCPMountPath string
```

And in `app.go` pass them when constructing the router:
```go
routerOpts.MCPMountPath = cfg.AutoLabMCPMountPath
if a.mcpServer != nil {
    routerOpts.MCPHandler = a.mcpServer.HTTPHandler()
}
```

- [ ] **Step 4: Shutdown hook**

In the shutdown sequence of `app.Run`, after server shutdown but before DB close:
```go
if a.opencodeSupervisor != nil {
    _ = a.opencodeSupervisor.Stop()
}
```

- [ ] **Step 5: Verify build**

```bash
go build ./...
go test ./internal/app/...
```

- [ ] **Step 6: Commit**

```bash
git add internal/app/app.go internal/httpserver/router.go
git commit -m "feat(app): wire opencode supervisor, MCP server, and engineer2 session supervisor"
```

---

## Phase 4 — Outer loop (dispatch → session → critic → launch_full → conclusive)

Rationale: the pieces from Phase 3 are wired but nothing starts a real session yet. Phase 4 introduces the dispatcher that picks an approved proposal, spawns `engineer2.Start`, runs a supervisor goroutine, and on `launch_full` hands off to a refactored version of the existing compute-provider launch path in `internal/engineer/service.go`.

### Task 4.1: Dispatcher — pick approved proposal and spawn engineer2 session

**Files:**
- Create: `internal/engineer2/dispatcher.go`
- Create: `internal/engineer2/dispatcher_test.go`

- [ ] **Step 1: Implement dispatcher**

File `internal/engineer2/dispatcher.go`:
```go
package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"

	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type Dispatcher struct {
	Logger      *slog.Logger
	Research    *research.Store
	Scaffolder  *workspace.Scaffolder
	Client      *opencode.Client
	Supervisor  *Supervisor
	Signals     *dispatcherSignals // hold refs to SignalBus etc.

	OpencodeVersion string
	ResearchRoot    string
	Budget          Budget
	DenyExternalDir bool
	MCPBaseURL      string
	MCPAuthTokenEnv string
	PlanModel       opencode.ModelRef
	BuildModel      opencode.ModelRef

	mu       sync.Mutex
	inflight map[string]bool // experimentID → true when a session is running
}

type dispatcherSignals struct {
	// thin adapter for tests so we can inject a fake bus
}

type DispatchRequest struct {
	Limit int
}

type DispatchResult struct {
	Spawned []string // experiment IDs
	Skipped []string
	Errors  []string
}

func (d *Dispatcher) Dispatch(ctx context.Context, req DispatchRequest) (DispatchResult, error) {
	if d.Research == nil {
		return DispatchResult{}, fmt.Errorf("dispatcher: store not set")
	}
	if req.Limit <= 0 {
		req.Limit = 1
	}
	candidates, err := d.Research.ListEngineerDispatchCandidates(ctx, req.Limit)
	if err != nil {
		return DispatchResult{}, fmt.Errorf("list candidates: %w", err)
	}
	result := DispatchResult{}
	for _, c := range candidates {
		if d.markInflight(c.ExperimentID) {
			result.Skipped = append(result.Skipped, c.ExperimentID)
			continue
		}
		if err := d.spawnForCandidate(ctx, c); err != nil {
			d.Logger.Error("spawn engineer2", "experiment_id", c.ExperimentID, "error", err)
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", c.ExperimentID, err))
			d.clearInflight(c.ExperimentID)
			continue
		}
		result.Spawned = append(result.Spawned, c.ExperimentID)
	}
	return result, nil
}

func (d *Dispatcher) markInflight(expID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.inflight == nil {
		d.inflight = make(map[string]bool)
	}
	if d.inflight[expID] {
		return true
	}
	d.inflight[expID] = true
	return false
}

func (d *Dispatcher) clearInflight(expID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.inflight, expID)
}

func (d *Dispatcher) spawnForCandidate(ctx context.Context, c research.EngineerDispatchCandidate) error {
	// ensure experiment row
	exp, _, err := d.Research.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:   c.ProposalID,
		ThreadID:     c.ThreadID,
		Name:         c.ProposalTitle,
		TemplateName: "engineer2",
		SpecJSON:     c.ExecutionPlanJSON,
	})
	if err != nil {
		return fmt.Errorf("ensure experiment: %w", err)
	}

	prop, _, err := d.Research.GetProposal(ctx, c.ProposalID)
	if err != nil {
		return fmt.Errorf("get proposal: %w", err)
	}

	opencodeCfg, err := workspace.BuildOpencodeConfig(workspace.OpencodeConfigInput{
		MCPBaseURL:       d.MCPBaseURL + "/" + exp.ID,
		MCPAuthTokenEnv:  d.MCPAuthTokenEnv,
		PlanProvider:     d.PlanModel.ProviderID,
		PlanModel:        d.PlanModel.ModelID,
		BuildProvider:    d.BuildModel.ProviderID,
		BuildModel:       d.BuildModel.ModelID,
		DenyExternalDir:  d.DenyExternalDir,
		DenyNetworkTools: true,
	})
	if err != nil {
		return fmt.Errorf("build opencode config: %w", err)
	}
	agentsBody := workspace.GenerateAgentsMD(workspace.AgentsMDInput{
		ProposalTitle:      prop.Title,
		Hypothesis:         prop.Hypothesis,
		SuccessCriteria:    string(prop.SuccessCriteriaJSON),
		ExecutionProvider:  pickProvider(c),
		WorkspaceRoot:      d.workspaceRootFor(exp),
		IterationCap:       d.Budget.IterationCap,
		TurnsPerIteration:  d.Budget.TurnsPerIteration,
		DollarsCap:         float64(d.Budget.DollarsPerExpCents) / 100.0,
		DiskQuotaMB:        d.Budget.DiskHardBytes / 1024 / 1024,
		ParentExperimentID: nilOrString(exp.ParentExperimentID),
	})

	initialPrompt := buildInitialPrompt(prop, c)

	sess, err := Start(ctx, Dependencies{
		Logger: d.Logger, Research: d.Research, Critic: d.Supervisor.Critic,
		Scaffolder: d.Scaffolder, Client: d.Client, Ingest: d.Supervisor.Ingest,
		Signals: d.Supervisor.Signals,
	}, StartInput{
		ExperimentID:  exp.ID,
		ProposalID:    c.ProposalID,
		ThreadID:      c.ThreadID,
		Budget:        d.Budget,
		AgentsMDBody:  agentsBody,
		OpencodeConfig: opencodeCfg,
		PlanModel:     d.PlanModel,
		BuildModel:    d.BuildModel,
		InitialPrompt: initialPrompt,
		OpencodeVersion: d.OpencodeVersion,
	})
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}

	// Run the supervisor for this session in a goroutine.
	go func() {
		defer d.clearInflight(exp.ID)
		if err := d.Supervisor.Run(context.Background(), sess); err != nil {
			d.Logger.Info("session supervisor exited", "session_id", sess.ID, "error", err)
		}
	}()
	return nil
}

func (d *Dispatcher) workspaceRootFor(exp research.Experiment) string {
	return d.ResearchRoot + "/" + exp.ThreadID + "/" + exp.ID
}

func pickProvider(c research.EngineerDispatchCandidate) string {
	// Placeholder: read ComputeEstimate.Provider if set, default to modal.
	var ce struct {
		Provider string `json:"provider"`
	}
	if len(c.ComputeEstimateJSON) > 0 {
		_ = json.Unmarshal(c.ComputeEstimateJSON, &ce)
	}
	if ce.Provider != "" {
		return ce.Provider
	}
	return "modal"
}

func nilOrString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func buildInitialPrompt(prop research.Proposal, c research.EngineerDispatchCandidate) string {
	var b string
	b += "# Your assignment\n\n"
	b += "Read AGENTS.md in the current directory. It has the proposal, hypothesis, success criteria, budgets, and rules.\n\n"
	b += "Start by making a short concrete plan in the workspace scratchpad, then move into **build** mode in this same session and implement it.\n\n"
	b += "Write code in the workspace, run targeted smoke or preflight checks, and keep the scratchpad current with what changed and what remains risky.\n\n"
	b += "Only call `autolab_declare_ready_for_review` when the code and local validation are ready for an external review pass. A `launch_full` verdict means the Critic approved this authored workspace for the full provider run. A `revise` verdict means keep editing in this workspace and address the feedback.\n"
	return b
}
```

- [ ] **Step 2: Dispatcher test (minimal, with fake opencode server)**

File `internal/engineer2/dispatcher_test.go`:
```go
package engineer2

import (
	"testing"
)

func TestDispatcherMarkInflight(t *testing.T) {
	d := &Dispatcher{}
	if d.markInflight("exp-1") {
		t.Fatalf("first call should return false (not yet inflight)")
	}
	if !d.markInflight("exp-1") {
		t.Fatalf("second call should return true (already inflight)")
	}
	d.clearInflight("exp-1")
	if d.markInflight("exp-1") {
		t.Fatalf("after clear, should return false")
	}
}
```

End-to-end dispatcher test (with DB + fake opencode) goes in Task 4.7.

- [ ] **Step 3: Run test**

```bash
go test ./internal/engineer2/ -run TestDispatcherMarkInflight -v
```

- [ ] **Step 4: Commit**

```bash
git add internal/engineer2/dispatcher.go internal/engineer2/dispatcher_test.go
git commit -m "feat(engineer2): dispatcher that spawns sessions for approved proposals"
```

---

### Task 4.2: Iteration cap + human-gate enforcement

**Files:**
- Modify: `internal/engineer2/supervisor.go`
- Modify: `internal/engineer2/supervisor_test.go` (append)

- [ ] **Step 1: Add failing test**

Append to `internal/engineer2/session_test.go`:
```go
func TestBudgetCheckIterationCap(t *testing.T) {
	b := Budget{IterationCap: 4}
	for _, tc := range []struct {
		it   int
		fail bool
	}{{1, false}, {4, false}, {5, true}} {
		breach := Check(b, BudgetState{IterationCount: tc.it})
		got := breach != nil
		if got != tc.fail {
			t.Fatalf("iteration=%d: expected fail=%v got=%v", tc.it, tc.fail, got)
		}
	}
}
```

- [ ] **Step 2: Run**

```bash
go test ./internal/engineer2/ -run TestBudgetCheckIterationCap -v
```
Should already PASS with code from Task 3.10. If not, adjust the `Check` function in `budget.go` so it fires when `IterationCount > IterationCap`.

- [ ] **Step 3: Wire iteration cap into supervisor's revise path**

In `supervisor.handleReadyForReview`, after critic returns a `revise` verdict, check:
```go
case "revise":
    snap := sess.BudgetSnapshot()
    if breach := Check(sess.Budget, snap); breach != nil && breach.Reason == "iteration_cap" {
        return sess.Kill(ctx, "budget_iteration_cap")
    }
    return sess.Resume(ctx, review.Summary, "build", sv.BuildModel)
```

Add a test in `supervisor_test.go` that exercises this via a mocked signal bus. (Pattern: inject a signal, stub Critic to return revise, assert session is killed when cap reached.)

- [ ] **Step 4: Commit**

```bash
git add internal/engineer2/supervisor.go internal/engineer2/session_test.go
git commit -m "feat(engineer2): enforce iteration cap on revise verdicts"
```

---

### Task 4.3: Handoff reviewed workspace to the existing compute-provider launch path on `launch_full`

**Files:**
- Modify: `internal/engineer2/supervisor.go`
- Modify: `internal/engineer/service.go`
- Modify: `internal/engineer/workspace.go`
- Modify: `internal/app/app.go`

- [ ] **Step 1: Extend Supervisor with a callback for launch_full**

In `internal/engineer2/supervisor.go`, add:
```go
type LaunchFullHandler func(ctx context.Context, sess *Session, gitSHA string) error
```

And a `LaunchFull` field on `Supervisor`:
```go
LaunchFull LaunchFullHandler
```

Update the default verdict router to call it:
```go
case "launch_full":
    if sv.LaunchFull != nil {
        if err := sv.LaunchFull(ctx, sess, sha); err != nil {
            sv.Logger.Error("launch_full handler", "error", err)
            return sess.Kill(ctx, "launch_full_failed:"+err.Error())
        }
    }
    return sess.Kill(ctx, "handoff:launch_full")
```

- [ ] **Step 2: Implement the real handler in app.go**

Do **not** implement `launch_full` as only a raw `experiment_runs` insert. The current runtime boundary in `internal/engineer/service.go` creates a materialized run spec, persists launch metadata, and calls `provider.LaunchRun(...)`. Engineer v2 needs a reusable variant of that path that launches from an already-reviewed workspace snapshot instead of a copied template.

Refactor the existing engineer launch path into a helper that can launch a reviewed workspace directly, while keeping the public v1 `Dispatch` and `Sync` signatures unchanged. Suggested shape:
```go
type ReviewedLaunchInput struct {
    ExperimentID   string
    ProposalID     string
    ThreadID       string
    ProviderName   string
    WorkspaceRoot  string
    ReviewedGitSHA string
    Iteration      int
    ParentRunID    *string
}

func (s *Service) LaunchReviewedWorkspace(ctx context.Context, in ReviewedLaunchInput) (research.ExperimentRun, error) {
    // 1. Create experiment_runs row with workspace_uri, git_sha, iteration, and code_ref = reviewed SHA.
    // 2. Build a MaterializedRunSpec from the reviewed workspace tree instead of materializing a template copy.
    // 3. Persist launch metadata exactly the same way the current createAndLaunchRun path does.
    // 4. Call provider.LaunchRun(ctx, runSpec).
    // 5. Persist git-native review artifacts for this run:
    //    - artifact_kind=git_log
    //    - artifact_kind=git_format_patch
    //    using the reviewed SHA / previous reviewed SHA range.
}
```

Then wire `a.engineer2Supervisor.LaunchFull` in `app.go` to call that helper. The provider selection should come from the approved proposal / dispatch candidate, not a hard-coded default.

Implementation notes for the helper:
- Reuse the existing launch metadata / provider metadata update path from `createAndLaunchRun`.
- Reuse the existing sync loop unchanged after launch.
- Persist `git_log` and `git_format_patch` artifacts at handoff time; `patch_bundle` remains historical/back-compat only and should not be written by Engineer v2.
- If the provider requires a clean working tree snapshot, check out the reviewed SHA into the launched workspace tree or export an archive from that SHA before building the run spec.

- [ ] **Step 3: Build + commit**

```bash
go build ./...
git add internal/engineer2/supervisor.go internal/engineer/service.go internal/engineer/workspace.go internal/app/app.go
git commit -m "feat(engineer2): launch reviewed workspaces through the existing provider path"
```

---

### Task 4.4: Post-run Critic invocation (after experiment_runs completes)

**Files:**
- Modify: `internal/engineer/service.go` (in the Sync loop, after a terminal run finishes)
- Modify: `internal/app/app.go` (wire critic into engineer v1 so it can re-invoke post-run)

Rationale: per design §9, "Critic re-invoked on full-run outputs" after the full run completes. The cleanest hook is in the engineer v1 Sync loop — right after `persistRunOutputs` fires for a terminal status, if the run has `iteration IS NOT NULL`, call critic again.

- [ ] **Step 1: Add a callback field to engineer v1**

In `internal/engineer/service.go`, add an exported callback type:
```go
type PostRunCriticCallback func(ctx context.Context, run research.ExperimentRun) error
```
Add a field on `Service`:
```go
postRunCritic PostRunCriticCallback
```
Add a builder:
```go
func (s *Service) WithPostRunCritic(cb PostRunCriticCallback) *Service {
    s.postRunCritic = cb
    return s
}
```

In the Sync loop, after `persistRunOutputs` succeeds for a terminal status, add:
```go
if s.postRunCritic != nil && run.Iteration != nil {
    if err := s.postRunCritic(ctx, run); err != nil {
        s.logger.Warn("post-run critic callback", "run_id", run.ID, "error", err)
    }
}
```

- [ ] **Step 2: Implement the callback in app.go**

```go
engineerService.WithPostRunCritic(func(ctx context.Context, run research.ExperimentRun) error {
    // Find the engineer_session for this run's experiment.
    sess, ok, err := researchStore.GetEngineerSessionByExperiment(ctx, run.ExperimentID)
    if err != nil || !ok {
        return nil // non-engineer2 run
    }
    iterations, err := researchStore.ListEngineerIterationsBySession(ctx, sess.ID)
    if err != nil || len(iterations) == 0 {
        return err
    }
    it := iterations[len(iterations)-1]

    prop, _, _ := researchStore.GetProposal(ctx, run.ProposalID)
    summary := buildOutputsSummary(run) // small helper that stringifies metrics + cost + failure_summary

    _, err = criticService.ReviewIteration(ctx, critic.ReviewRequest{
        IterationID:     it.ID,
        ExperimentID:    run.ExperimentID,
        ProposalID:      run.ProposalID,
        ThreadID:        run.ThreadID,
        ReviewedGitSHA:  derefString(run.GitSHA),
        ReviewStage:     "post_run",
        ProposalTitle:   prop.Title,
        Hypothesis:      prop.Hypothesis,
        SuccessCriteria: prop.SuccessCriteriaJSON,
        OutputsSummary:  summary,
    })
    return err
})
```

Add `buildOutputsSummary` helper in `app.go`:
```go
func buildOutputsSummary(run research.ExperimentRun) string {
    var b strings.Builder
    fmt.Fprintf(&b, "status=%s\n", run.Status)
    if run.FailureSummary != "" {
        fmt.Fprintf(&b, "failure=%s\nfailure_class=%s\n", run.FailureSummary, run.FailureClass)
    }
    if len(run.MetricsJSON) > 0 && string(run.MetricsJSON) != "{}" {
        fmt.Fprintf(&b, "metrics=%s\n", string(run.MetricsJSON))
    }
    fmt.Fprintf(&b, "cost_cents=%d\n", run.CostCents)
    return b.String()
}

func derefString(p *string) string {
    if p == nil {
        return ""
    }
    return *p
}
```

- [ ] **Step 3: Build + test**

```bash
go build ./...
go test ./internal/engineer/... ./internal/critic/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/engineer/service.go internal/app/app.go
git commit -m "feat(engineer): post-run critic callback for engineer2 iterations"
```

---

### Task 4.5: Automation-loop integration (discovery loop spawns engineer2 sessions)

**Files:**
- Modify: `internal/automation/discovery.go`
- Modify: `internal/app/app.go`

- [ ] **Step 1: Add a new engineer2 dispatcher arm to `DiscoveryLoop`**

In `internal/automation/discovery.go`, add a field:
```go
engineer2Dispatcher *engineer2.Dispatcher
engineer2Limit      int
```

Constructor accepts them (nullable — only active when `cfg.EngineerSessionsEnabled`).

In `runCycle`, after the existing engineer_dispatch / engineer_sync calls (or in their place when `EngineerSessionsEnabled`), add:
```go
if d.engineer2Dispatcher != nil {
    if res, err := d.engineer2Dispatcher.Dispatch(ctx, engineer2.DispatchRequest{Limit: d.engineer2Limit}); err != nil {
        d.logger.Error("engineer2 dispatch", "error", err)
    } else {
        d.logger.Info("engineer2 dispatch", "spawned", res.Spawned, "skipped", res.Skipped, "errors", res.Errors)
    }
}
```

- [ ] **Step 2: Wire in `app.go`**

When `cfg.EngineerSessionsEnabled`, construct the dispatcher:
```go
var eng2Dispatcher *engineer2.Dispatcher
if cfg.EngineerSessionsEnabled {
    eng2Dispatcher = &engineer2.Dispatcher{
        Logger: logger, Research: researchStore,
        Scaffolder: scaffolder, Client: ocClient,
        Supervisor: a.engineer2Supervisor,
        OpencodeVersion: cfg.OpencodeVersionPin,
        ResearchRoot: cfg.AutoLabResearchRoot,
        Budget: engineer2.Budget{
            IterationCap: cfg.EngineerIterationCap,
            TurnsPerIteration: cfg.EngineerTurnsPerIteration,
            TokensPerTurn: cfg.EngineerTokensPerTurn,
            TokensPerIter: cfg.EngineerTokensPerIteration,
            DollarsPerExpCents: cfg.EngineerDollarsPerExperimentCents,
            WallClock: cfg.EngineerSessionTimeout,
            DiskHardBytes: cfg.EngineerDiskHardQuotaMB * 1024 * 1024,
        },
        DenyExternalDir: true,
        MCPBaseURL: "http://" + cfg.OpencodeServerHost + ":" + strconv.Itoa(cfg.OpencodeServerPort) + cfg.AutoLabMCPMountPath,
        // Note: MCP URL should actually point back at our control plane, not opencode.
        // Fix: use cfg.HTTPAddr (or known public URL) as the base for MCP.
        MCPAuthTokenEnv: "AUTOLAB_MCP_TOKEN",
        PlanModel: opencode.ModelRef{ProviderID: cfg.EngineerPlanProvider, ModelID: cfg.EngineerPlanModel},
        BuildModel: opencode.ModelRef{ProviderID: cfg.EngineerBuildProvider, ModelID: cfg.EngineerBuildModel},
    }
}
// Pass to DiscoveryLoop constructor.
```

(Build MCPBaseURL from the HTTP server address; ensure it's reachable from the OpenCode subprocess. For `HTTP_ADDR=:8080` on the same host, use `http://127.0.0.1:8080` + mount path.)

- [ ] **Step 3: Build + smoke**

```bash
go build ./...
go test ./internal/automation/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/automation/discovery.go internal/app/app.go
git commit -m "feat(automation): discovery loop drives engineer2 dispatcher when enabled"
```

---

### Task 4.6: Operator endpoints — list engineer sessions, iterations, tool calls

**Files:**
- Modify: `internal/api/handlers_engineer.go`
- Modify: `internal/httpserver/router.go`

- [ ] **Step 1: Add handlers**

Append to `internal/api/handlers_engineer.go`:
```go
func (h *Handler) GetEngineerSessionForExperiment(w http.ResponseWriter, r *http.Request) {
	expID := chi.URLParam(r, "experimentId")
	if expID == "" {
		writeError(w, http.StatusBadRequest, "invalid_param", "experiment id required")
		return
	}
	sess, ok, err := h.research.GetEngineerSessionByExperiment(r.Context(), expID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"session": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}

func (h *Handler) ListEngineerIterations(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "invalid_param", "session id required")
		return
	}
	its, err := h.research.ListEngineerIterationsBySession(r.Context(), sessionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"iterations": its})
}

func (h *Handler) ListEngineerToolCallsForIteration(w http.ResponseWriter, r *http.Request) {
	iterationID := chi.URLParam(r, "iterationId")
	limit := 200
	calls, err := h.research.ListEngineerToolCallsByIteration(r.Context(), iterationID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tool_calls": calls})
}
```

- [ ] **Step 2: Register routes**

In `internal/httpserver/router.go`:
```go
r.Get("/experiments/{experimentId}/engineer-session", handler.GetEngineerSessionForExperiment)
r.Get("/engineer-sessions/{sessionId}/iterations", handler.ListEngineerIterations)
r.Get("/engineer-iterations/{iterationId}/tool-calls", handler.ListEngineerToolCallsForIteration)
```

- [ ] **Step 3: Smoke test**

```bash
make run &
sleep 2
curl -s "http://localhost:8080/api/v1/experiments/99999999-9999-9999-9999-000000000001/engineer-session" | jq
curl -s "http://localhost:8080/api/v1/engineer-sessions/66666666-6666-6666-6666-000000000001/iterations" | jq
```
Expected: JSON responses matching seed fixtures. Kill backend.

- [ ] **Step 4: Commit**

```bash
git add internal/api/ internal/httpserver/router.go
git commit -m "feat(api): engineer session, iteration, tool-call endpoints"
```

---

### Task 4.7: End-to-end integration test

**Files:**
- Create: `internal/engineer2/e2e_test.go`
- Create: `scripts/smoke-engineer2.sh`

- [ ] **Step 1: Write the e2e test (skipped unless opencode + db are present)**

File `internal/engineer2/e2e_test.go`:
```go
//go:build e2e

package engineer2

import (
	"context"
	"log/slog"
	"os/exec"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

func TestE2EMockCriticLaunchFull(t *testing.T) {
	if _, err := exec.LookPath("opencode"); err != nil {
		t.Skip("opencode binary not installed")
	}
	logger := slog.Default()
	store := testdb.NewStore(t)

	// Start the OpenCode supervisor
	sup := opencode.NewSupervisor(logger, opencode.Config{
		Binary: "opencode", Host: "127.0.0.1", Port: 0,
		Username: "autolab", Password: "test-pw",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := sup.Start(ctx); err != nil {
		t.Fatalf("opencode start: %v", err)
	}
	defer sup.Stop()

	client := opencode.NewClient(opencode.ClientConfig{BaseURL: sup.BaseURL(), Username: "autolab", Password: "test-pw"})
	bus := mcpserver.NewSignalBus(logger)
	ingest := opencode.NewIngest(logger, store)

	// Mock critic verdict = launch_full
	mockProvider := providers.NewMockAnalysisProvider()
	mockProvider.SetCriticVerdict("launch_full")
	crit := critic.NewService(logger, store, mockProvider)

	scaff := workspace.NewScaffolder(logger, workspace.ScaffolderConfig{ResearchRoot: t.TempDir()})

	supv := &Supervisor{
		Logger: logger, Client: client, Ingest: ingest, Critic: crit,
		Scaffolder: scaff, Research: store, Signals: bus,
		BuildModel: opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-haiku-4-5-20251001"},
		PlanModel:  opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-haiku-4-5-20251001"},
	}

	exp := testdb.SeedExperiment(t, store)
	_ = store.SetProposalSuccessCriteria(ctx, exp.ProposalID, []byte(`{"metrics":[{"name":"x"}]}`))

	sess, err := Start(ctx, Dependencies{
		Logger: logger, Research: store, Critic: crit,
		Scaffolder: scaff, Client: client, Ingest: ingest, Signals: bus,
	}, StartInput{
		ExperimentID: exp.ID, ProposalID: exp.ProposalID, ThreadID: exp.ThreadID,
		Budget: Budget{IterationCap: 2, DollarsPerExpCents: 500, WallClock: 5*time.Minute},
		AgentsMDBody: "# test\nAlways call autolab_declare_ready_for_review on the first turn with summary='done'.",
		OpencodeConfig: []byte(`{"$schema":"https://opencode.ai/config.json"}`),
		PlanModel: supv.PlanModel, BuildModel: supv.BuildModel,
		InitialPrompt: "You are in a test. Call autolab_declare_ready_for_review with summary 'done' and stop.",
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- supv.Run(ctx, sess) }()
	select {
	case <-done:
	case <-time.After(2 * time.Minute):
		t.Fatalf("supervisor did not finish in time")
	}

	// Verify state
	got, _, _ := store.GetEngineerSession(ctx, sess.ID)
	if got.Status == "running" {
		t.Fatalf("expected terminal status, got %q", got.Status)
	}
	reviews, _ := store.ListCriticReviewsByIteration(ctx, must(store.ListEngineerIterationsBySession(ctx, sess.ID))[0].ID)
	if len(reviews) == 0 {
		t.Fatalf("expected at least one critic review")
	}
}

func must[T any](v []T, err error) []T { if err != nil { panic(err) }; return v }
```

- [ ] **Step 2: Add smoke script (runnable by operators)**

File `scripts/smoke-engineer2.sh`:
```bash
#!/usr/bin/env bash
set -euo pipefail
# Smoke test: runs the engineer2 e2e test in the `e2e` build tag.
# Requires: opencode binary on PATH, dev database up, ANTHROPIC_API_KEY set.
export AUTOLAB_TEST_DATABASE_URL="postgres://lab:lab@localhost:5432/autolab?sslmode=disable"
go test -tags=e2e -v ./internal/engineer2/ -run TestE2EMockCriticLaunchFull -timeout 10m
```

- [ ] **Step 3: Run it manually** (only when opencode + DB are ready)

```bash
chmod +x scripts/smoke-engineer2.sh
./scripts/smoke-engineer2.sh
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/engineer2/e2e_test.go scripts/smoke-engineer2.sh
git commit -m "test(engineer2): end-to-end mock-critic smoke (e2e build tag)"
```

---

## Phase 5 — Operator UI

Rationale: operators need to observe what the Engineer and Critic are doing — iteration timeline, latest verdict, workspace path, cost, tool-call stream. Phase 5 builds that incrementally: schemas → hooks → components → panel insertion → dedicated list/detail routes.

### Task 5.1: Zod schemas for engineer sessions, iterations, critic reviews, tool calls

**Files:**
- Create: `web/src/lib/schemas/engineer-sessions.ts`
- Create: `web/src/lib/schemas/engineer-iterations.ts`
- Create: `web/src/lib/schemas/critic-reviews.ts`
- Create: `web/src/lib/schemas/engineer-tool-calls.ts`

- [ ] **Step 1: Write the schemas**

File `web/src/lib/schemas/engineer-sessions.ts`:
```ts
import { z } from 'zod';

export const EngineerSessionSchema = z.object({
  id: z.string(),
  experiment_id: z.string(),
  opencode_version: z.string(),
  opencode_session_id: z.string().nullable().optional(),
  status: z.enum(['running', 'completed', 'blocked', 'budget_exceeded', 'timeout', 'killed']),
  terminal_reason: z.string().default(''),
  iteration_count: z.number(),
  total_tokens_in: z.number(),
  total_tokens_out: z.number(),
  total_cost_cents: z.number(),
  disk_bytes_peak: z.number(),
  metadata: z.record(z.string(), z.unknown()).optional(),
  started_at: z.string(),
  ended_at: z.string().nullable().optional(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

export const EngineerSessionEnvelopeSchema = z.object({ session: EngineerSessionSchema.nullable() });

export type EngineerSession = z.infer<typeof EngineerSessionSchema>;
```

File `web/src/lib/schemas/engineer-iterations.ts`:
```ts
import { z } from 'zod';

export const EngineerIterationSchema = z.object({
  id: z.string(),
  session_id: z.string(),
  iteration_number: z.number(),
  status: z.enum(['authoring', 'ready_for_review', 'reviewed', 'resumed', 'terminal']),
  mode: z.enum(['plan', 'build']),
  ready_git_sha: z.string().nullable().optional(),
  ready_git_tag: z.string().nullable().optional(),
  scratchpad: z.string(),
  critic_verdict: z.string().nullable().optional(),
  tokens_in: z.number(),
  tokens_out: z.number(),
  cost_cents: z.number(),
  turn_count: z.number(),
  tool_call_count: z.number(),
  started_at: z.string(),
  ready_at: z.string().nullable().optional(),
  ended_at: z.string().nullable().optional(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

export const EngineerIterationsEnvelopeSchema = z.object({ iterations: z.array(EngineerIterationSchema) });

export type EngineerIteration = z.infer<typeof EngineerIterationSchema>;
```

File `web/src/lib/schemas/critic-reviews.ts`:
```ts
import { z } from 'zod';

export const CriticIssueSchema = z.object({
  file: z.string().optional(),
  line: z.number().optional(),
  severity: z.enum(['critical', 'major', 'minor']),
  category: z.enum(['correctness', 'methodology', 'evaluation', 'reward_hack', 'other']),
  message: z.string(),
}).passthrough();

export const CriticReviewSchema = z.object({
  id: z.string(),
  iteration_id: z.string(),
  reviewed_git_sha: z.string(),
  review_stage: z.enum(['pre_launch', 'post_run']),
  verdict: z.enum(['launch_full', 'revise', 'block', 'escalate_to_architect', 'conclusive']),
  feedback_json: z.record(z.string(), z.unknown()),
  confidence: z.number(),
  flagged_issues: z.array(CriticIssueSchema).default([]),
  llm_run_id: z.string().nullable().optional(),
  created_at: z.string(),
}).passthrough();

export const CriticReviewsEnvelopeSchema = z.object({ reviews: z.array(CriticReviewSchema) });

export type CriticReview = z.infer<typeof CriticReviewSchema>;
export type CriticIssue = z.infer<typeof CriticIssueSchema>;
```

File `web/src/lib/schemas/engineer-tool-calls.ts`:
```ts
import { z } from 'zod';

export const EngineerToolCallSchema = z.object({
  id: z.string(),
  iteration_id: z.string(),
  opencode_message_id: z.string(),
  opencode_part_id: z.string(),
  tool_name: z.string(),
  tool_source: z.enum(['builtin', 'mcp_autolab', 'mcp_other']),
  status: z.enum(['pending', 'running', 'completed', 'error']),
  input_json: z.record(z.string(), z.unknown()),
  output_truncated: z.string(),
  output_bytes_total: z.number(),
  error_message: z.string(),
  duration_ms: z.number(),
  started_at: z.string(),
  finished_at: z.string().nullable().optional(),
}).passthrough();

export const EngineerToolCallsEnvelopeSchema = z.object({ tool_calls: z.array(EngineerToolCallSchema) });

export type EngineerToolCall = z.infer<typeof EngineerToolCallSchema>;
```

- [ ] **Step 2: Typecheck**

```bash
cd web && npx tsc --noEmit
```
Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add web/src/lib/schemas/engineer-sessions.ts web/src/lib/schemas/engineer-iterations.ts web/src/lib/schemas/critic-reviews.ts web/src/lib/schemas/engineer-tool-calls.ts
git commit -m "feat(web): zod schemas for engineer v2 + critic UI"
```

---

### Task 5.2: Query-key extensions + custom hooks

**Files:**
- Modify: `web/src/lib/query-keys.ts`
- Create: `web/src/lib/use-engineer-sessions.ts`

- [ ] **Step 1: Extend query-keys**

Append to `web/src/lib/query-keys.ts`:
```ts
  engineerSessions: {
    all: ['engineer-sessions'] as const,
    forExperiment: (experimentId: string) => ['engineer-sessions', 'for-experiment', experimentId] as const,
    iterations: (sessionId: string) => ['engineer-sessions', sessionId, 'iterations'] as const,
  },
  criticReviews: {
    all: ['critic-reviews'] as const,
    byIteration: (iterationId: string) => ['critic-reviews', 'by-iteration', iterationId] as const,
  },
  engineerToolCalls: {
    byIteration: (iterationId: string) => ['engineer-tool-calls', 'by-iteration', iterationId] as const,
  },
```

- [ ] **Step 2: Custom hooks**

File `web/src/lib/use-engineer-sessions.ts`:
```ts
import { useQuery } from '@tanstack/react-query';
import { fetchApiParsed } from '@/lib/api-client';
import { EngineerSessionEnvelopeSchema } from '@/lib/schemas/engineer-sessions';
import { EngineerIterationsEnvelopeSchema } from '@/lib/schemas/engineer-iterations';
import { CriticReviewsEnvelopeSchema } from '@/lib/schemas/critic-reviews';
import { EngineerToolCallsEnvelopeSchema } from '@/lib/schemas/engineer-tool-calls';
import { queryKeys } from '@/lib/query-keys';

export function useEngineerSessionForExperiment(experimentId: string) {
  return useQuery({
    queryKey: queryKeys.engineerSessions.forExperiment(experimentId),
    queryFn: () => fetchApiParsed(
      `/api/v1/experiments/${experimentId}/engineer-session`,
      undefined,
      EngineerSessionEnvelopeSchema,
    ),
    enabled: !!experimentId,
    staleTime: 5_000,
  });
}

export function useEngineerIterations(sessionId: string | undefined) {
  return useQuery({
    queryKey: sessionId ? queryKeys.engineerSessions.iterations(sessionId) : ['engineer-sessions', 'noop'],
    queryFn: () => fetchApiParsed(
      `/api/v1/engineer-sessions/${sessionId}/iterations`,
      undefined,
      EngineerIterationsEnvelopeSchema,
    ),
    enabled: !!sessionId,
    staleTime: 3_000,
  });
}

export function useCriticReviews(iterationId: string | undefined) {
  return useQuery({
    queryKey: iterationId ? queryKeys.criticReviews.byIteration(iterationId) : ['critic-reviews', 'noop'],
    queryFn: () => fetchApiParsed(
      `/api/v1/engineer-iterations/${iterationId}/critic-reviews`,
      undefined,
      CriticReviewsEnvelopeSchema,
    ),
    enabled: !!iterationId,
    staleTime: 5_000,
  });
}

export function useEngineerToolCalls(iterationId: string | undefined) {
  return useQuery({
    queryKey: iterationId ? queryKeys.engineerToolCalls.byIteration(iterationId) : ['engineer-tool-calls', 'noop'],
    queryFn: () => fetchApiParsed(
      `/api/v1/engineer-iterations/${iterationId}/tool-calls`,
      undefined,
      EngineerToolCallsEnvelopeSchema,
    ),
    enabled: !!iterationId,
    staleTime: 3_000,
  });
}
```

- [ ] **Step 3: Typecheck**

```bash
cd web && npx tsc --noEmit
```

- [ ] **Step 4: Commit**

```bash
git add web/src/lib/query-keys.ts web/src/lib/use-engineer-sessions.ts
git commit -m "feat(web): query keys and hooks for engineer v2 data"
```

---

### Task 5.3: UI primitives — CriticVerdictBadge, IterationTimeline, WorkspaceLink

**Files:**
- Create: `web/src/components/ui/critic-verdict-badge.tsx`
- Create: `web/src/components/ui/iteration-timeline.tsx`
- Create: `web/src/components/ui/workspace-link.tsx`

- [ ] **Step 1: Verdict badge**

File `web/src/components/ui/critic-verdict-badge.tsx`:
```tsx
import type { CriticReview } from '@/lib/schemas/critic-reviews';

const VERDICT_STYLES: Record<CriticReview['verdict'], { label: string; className: string }> = {
  launch_full:           { label: 'Launch full',  className: 'bg-forest/40 text-text-primary' },
  revise:                { label: 'Revise',        className: 'bg-amber/40 text-text-primary' },
  block:                 { label: 'Blocked',       className: 'bg-coral/40 text-text-primary' },
  escalate_to_architect: { label: 'Architect',     className: 'bg-coral/30 text-text-primary' },
  conclusive:            { label: 'Conclusive',    className: 'bg-sage/60 text-text-primary' },
};

export function CriticVerdictBadge({ verdict }: { verdict: CriticReview['verdict'] }) {
  const v = VERDICT_STYLES[verdict];
  return (
    <span className={`glass-pill font-body text-[11px] font-medium uppercase tracking-[0.06em] ${v.className}`}>
      {v.label}
    </span>
  );
}
```

- [ ] **Step 2: Iteration timeline**

File `web/src/components/ui/iteration-timeline.tsx`:
```tsx
import type { EngineerIteration } from '@/lib/schemas/engineer-iterations';
import { CriticVerdictBadge } from './critic-verdict-badge';

interface Props {
  iterations: EngineerIteration[];
  selectedId?: string;
  onSelect?: (id: string) => void;
}

export function IterationTimeline({ iterations, selectedId, onSelect }: Props) {
  if (iterations.length === 0) {
    return <p className="font-body text-sm text-text-muted">No iterations yet.</p>;
  }
  return (
    <ol className="flex flex-col gap-3">
      {iterations.map((it) => {
        const active = it.id === selectedId;
        return (
          <li key={it.id}>
            <button
              type="button"
              onClick={() => onSelect?.(it.id)}
              className={`w-full glass-card px-4 py-3 text-left transition-colors ${active ? 'ring-2 ring-forest/40' : 'hover:bg-white/60'}`}
            >
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2">
                  <span className="font-data text-sm font-semibold text-text-primary">#{it.iteration_number}</span>
                  <span className="font-body text-[11px] uppercase tracking-[0.06em] text-text-secondary">{it.mode}</span>
                  <span className="font-body text-[11px] uppercase tracking-[0.06em] text-text-muted">{it.status.replace('_', ' ')}</span>
                </div>
                {it.critic_verdict ? <CriticVerdictBadge verdict={it.critic_verdict as any} /> : null}
              </div>
              <div className="mt-2 flex items-center gap-4 font-body text-xs text-text-muted">
                <span>{it.turn_count} turns</span>
                <span>{it.tool_call_count} tools</span>
                <span>${(it.cost_cents / 100).toFixed(2)}</span>
                {it.ready_git_sha ? <code className="font-data text-[11px]">{it.ready_git_sha.slice(0, 7)}</code> : null}
              </div>
            </button>
          </li>
        );
      })}
    </ol>
  );
}
```

- [ ] **Step 3: Workspace link**

File `web/src/components/ui/workspace-link.tsx`:
```tsx
interface Props {
  workspacePath: string | null | undefined;
}

export function WorkspaceLink({ workspacePath }: Props) {
  if (!workspacePath) {
    return <span className="font-body text-xs text-text-muted">workspace not set</span>;
  }
  return (
    <div className="flex items-center gap-2">
      <code className="font-data text-xs text-text-primary">{workspacePath}</code>
      <button
        type="button"
        onClick={() => navigator.clipboard.writeText(workspacePath)}
        className="glass-pill font-body text-[11px] uppercase tracking-[0.06em]"
      >
        copy
      </button>
    </div>
  );
}
```

- [ ] **Step 4: Typecheck**

```bash
cd web && npx tsc --noEmit
```

- [ ] **Step 5: Commit**

```bash
git add web/src/components/ui/critic-verdict-badge.tsx web/src/components/ui/iteration-timeline.tsx web/src/components/ui/workspace-link.tsx
git commit -m "feat(web): UI primitives for engineer v2 panels"
```

---

### Task 5.4: Engineer session panel + insert on experiment detail page

**Files:**
- Create: `web/src/components/panels/engineer-session-panel.tsx`
- Modify: `web/src/routes/experiments/$experimentId.tsx`

- [ ] **Step 1: Panel component**

File `web/src/components/panels/engineer-session-panel.tsx`:
```tsx
import { useState } from 'react';
import { useEngineerSessionForExperiment, useEngineerIterations, useCriticReviews } from '@/lib/use-engineer-sessions';
import { IterationTimeline } from '@/components/ui/iteration-timeline';
import { WorkspaceLink } from '@/components/ui/workspace-link';
import { CriticVerdictBadge } from '@/components/ui/critic-verdict-badge';

export function EngineerSessionPanel({ experimentId }: { experimentId: string }) {
  const sessQuery = useEngineerSessionForExperiment(experimentId);
  const sess = sessQuery.data?.session ?? null;
  const [selectedIter, setSelectedIter] = useState<string | undefined>();
  const itersQuery = useEngineerIterations(sess?.id);
  const iterations = itersQuery.data?.iterations ?? [];
  const activeIter = iterations.find((it) => it.id === selectedIter) ?? iterations.at(-1);
  const reviewsQuery = useCriticReviews(activeIter?.id);
  const reviews = reviewsQuery.data?.reviews ?? [];
  const latestReview = reviews.at(-1);

  if (sessQuery.isLoading) {
    return <div className="glass-panel px-6 py-5 font-body text-sm text-text-muted">Loading engineer session…</div>;
  }
  if (!sess) {
    return (
      <section className="glass-panel px-6 py-5">
        <h3 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Engineer session</h3>
        <p className="mt-3 font-body text-sm text-text-muted">No active engineer v2 session for this experiment.</p>
      </section>
    );
  }

  return (
    <section className="glass-panel px-6 py-5">
      <div className="flex items-center justify-between">
        <h3 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Engineer session</h3>
        <span className="font-body text-[11px] uppercase tracking-[0.06em] text-text-primary">{sess.status.replace('_', ' ')}</span>
      </div>
      <div className="mt-3 flex flex-col gap-1 font-body text-xs text-text-muted">
        <div className="flex items-center gap-4">
          <span>OpenCode {sess.opencode_version}</span>
          <span>{sess.iteration_count} iteration{sess.iteration_count === 1 ? '' : 's'}</span>
          <span>${(sess.total_cost_cents / 100).toFixed(2)}</span>
          <span>{sess.total_tokens_in + sess.total_tokens_out} tokens</span>
        </div>
        <WorkspaceLink workspacePath={(sess as any).metadata?.workspace_path ?? null} />
      </div>

      <div className="mt-5 grid grid-cols-[1fr_auto] gap-4">
        <div>
          <h4 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Iterations</h4>
          <div className="mt-2">
            <IterationTimeline iterations={iterations} selectedId={activeIter?.id} onSelect={setSelectedIter} />
          </div>
        </div>
        <div className="w-[320px]">
          <h4 className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary">Latest critic verdict</h4>
          {latestReview ? (
            <div className="mt-2 glass-card px-3 py-3">
              <CriticVerdictBadge verdict={latestReview.verdict} />
              <p className="mt-2 font-body text-sm text-text-primary">
                {(latestReview.feedback_json as any)?.summary ?? ''}
              </p>
              {latestReview.flagged_issues.length > 0 && (
                <ul className="mt-2 flex flex-col gap-1 font-body text-xs text-text-muted">
                  {latestReview.flagged_issues.map((issue, i) => (
                    <li key={i}>
                      [{issue.severity}] {issue.file ? `${issue.file}:${issue.line ?? '?'} — ` : ''}
                      {issue.message}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ) : (
            <p className="mt-2 font-body text-sm text-text-muted">No critic review yet.</p>
          )}
        </div>
      </div>
    </section>
  );
}
```

- [ ] **Step 2: Insert into experiment detail page**

Open `web/src/routes/experiments/$experimentId.tsx`. Find the sidebar container (the `w-[380px] shrink-0` column, per agent 6's report). Below the existing Cost card, add:
```tsx
<ErrorBoundary>
  <EngineerSessionPanel experimentId={experimentId} />
</ErrorBoundary>
```
Add import:
```tsx
import { EngineerSessionPanel } from '@/components/panels/engineer-session-panel';
```

Also extend the existing `useLiveSubscription` call on this page to include the new topics and keys:
```tsx
useLiveSubscription({
  topics: ['experiments', 'proposals', 'threads', 'artifacts', 'audit', 'llm'],
  refs: [
    { kind: 'experiment', id: experimentId },
    // engineer_session refs will match via topics alone since we don't know session id yet
  ],
  queryKeys: [
    ['experiments'],
    ['experiments', 'detail', experimentId],
    ['engineer-sessions', 'for-experiment', experimentId],
    ['engineer-sessions'],
    ['critic-reviews'],
  ],
  fallbackIntervalMs: experiment && ACTIVE_RUN_STATUSES.has(experiment.status) ? 5000 : false,
});
```

- [ ] **Step 3: Typecheck + run the UI**

```bash
cd web && npx tsc --noEmit
cd web && npm run dev &
sleep 3
open http://localhost:5173/experiments/99999999-9999-9999-9999-000000000001
# Visually verify the Engineer Session panel renders with seeded data.
# Kill with `kill %1`.
```

- [ ] **Step 4: Commit**

```bash
git add web/src/components/panels/engineer-session-panel.tsx web/src/routes/experiments/$experimentId.tsx
git commit -m "feat(web): engineer session panel on experiment detail"
```

---

### Task 5.5: Standalone `/engineer-sessions` list route

**Files:**
- Create: `web/src/routes/engineer-sessions/index.tsx`
- Modify: `web/src/router.tsx`
- Modify: `internal/api/handlers_engineer.go` (add a list endpoint)
- Modify: `internal/httpserver/router.go`

- [ ] **Step 1: Backend list endpoint**

Add to `handlers_engineer.go`:
```go
func (h *Handler) ListEngineerSessions(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	limit := parseLimit(r)
	sessions, err := h.research.ListEngineerSessions(r.Context(), research.ListEngineerSessionsParams{
		Status: status,
		Limit:  limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}
```
Add `ListEngineerSessions` + `ListEngineerSessionsParams` to `store_engineer_sessions.go` following the existing List-with-optional-status pattern. Route:
```go
r.Get("/engineer-sessions", handler.ListEngineerSessions)
```

- [ ] **Step 2: Frontend route**

File `web/src/routes/engineer-sessions/index.tsx`:
```tsx
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { z } from 'zod';
import { fetchApiParsed } from '@/lib/api-client';
import { EngineerSessionSchema } from '@/lib/schemas/engineer-sessions';

const ListEnvelope = z.object({ sessions: z.array(EngineerSessionSchema) });

export function EngineerSessionsPage() {
  const { data } = useQuery({
    queryKey: ['engineer-sessions', 'list'],
    queryFn: () => fetchApiParsed('/api/v1/engineer-sessions', undefined, ListEnvelope),
    staleTime: 5_000,
  });
  const sessions = data?.sessions ?? [];

  return (
    <main className="px-10 py-8">
      <h1 className="font-editorial text-[36px] font-light tracking-[-0.02em] text-text-primary">Engineer sessions</h1>
      <table className="mt-6 w-full border-separate border-spacing-y-2">
        <thead>
          <tr className="font-body text-[11px] uppercase tracking-[0.06em] text-text-secondary text-left">
            <th>Experiment</th><th>Status</th><th>Iter</th><th>Cost</th><th>Tokens</th><th>Started</th>
          </tr>
        </thead>
        <tbody>
          {sessions.map((s) => (
            <tr key={s.id} className="glass-card">
              <td className="px-3 py-2">
                <Link to="/experiments/$experimentId" params={{ experimentId: s.experiment_id }} className="font-data text-sm text-text-primary hover:underline">
                  {s.experiment_id.slice(0, 8)}
                </Link>
              </td>
              <td className="px-3 py-2 font-body text-sm">{s.status.replace('_', ' ')}</td>
              <td className="px-3 py-2 font-data text-sm">{s.iteration_count}</td>
              <td className="px-3 py-2 font-data text-sm">${(s.total_cost_cents / 100).toFixed(2)}</td>
              <td className="px-3 py-2 font-data text-sm">{(s.total_tokens_in + s.total_tokens_out).toLocaleString()}</td>
              <td className="px-3 py-2 font-body text-xs text-text-muted">{new Date(s.started_at).toLocaleString()}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </main>
  );
}
```

- [ ] **Step 3: Register route**

In `web/src/router.tsx`:
```tsx
import { EngineerSessionsPage } from './routes/engineer-sessions';

const engineerSessionsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/engineer-sessions',
  component: EngineerSessionsPage,
});

const routeTree = rootRoute.addChildren([
  // ... existing routes
  engineerSessionsRoute,
]);
```

- [ ] **Step 4: Smoke**

```bash
cd web && npm run dev &
sleep 3
open http://localhost:5173/engineer-sessions
```

- [ ] **Step 5: Commit**

```bash
git add web/src/routes/engineer-sessions/ web/src/router.tsx internal/api/ internal/httpserver/router.go internal/research/store_engineer_sessions.go
git commit -m "feat(web): engineer sessions list route + backend list endpoint"
```

---

### Task 5.6: Component tests

**Files:**
- Create: `web/src/components/ui/critic-verdict-badge.test.tsx`
- Create: `web/src/components/ui/iteration-timeline.test.tsx`
- Create: `web/src/components/panels/engineer-session-panel.test.tsx`

- [ ] **Step 1: Verdict badge test**

File `web/src/components/ui/critic-verdict-badge.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react';
import { describe, it, expect } from 'vitest';
import { CriticVerdictBadge } from './critic-verdict-badge';

describe('CriticVerdictBadge', () => {
  it.each([
    ['launch_full', 'Launch full'],
    ['revise', 'Revise'],
    ['block', 'Blocked'],
    ['escalate_to_architect', 'Architect'],
    ['conclusive', 'Conclusive'],
  ] as const)('renders %s as %s', (verdict, label) => {
    render(<CriticVerdictBadge verdict={verdict as any} />);
    expect(screen.getByText(label)).toBeInTheDocument();
  });
});
```

- [ ] **Step 2: Panel test (using test harness mocks)**

File `web/src/components/panels/engineer-session-panel.test.tsx`:
```tsx
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { cleanup, screen, waitFor } from '@testing-library/react';
import { renderWithQuery } from '@/test/route-harness';

const { apiMockState } = vi.hoisted(() => ({
  apiMockState: { handlers: {} as Record<string, unknown>, error: null as Error | null },
}));

vi.mock('@/lib/api-client', async () => (await import('@/test/mocks')).apiClientMock(apiMockState));

describe('EngineerSessionPanel', () => {
  beforeEach(() => { apiMockState.handlers = {}; apiMockState.error = null; });
  afterEach(cleanup);

  it('shows no-session state when API returns null', async () => {
    apiMockState.handlers['/api/v1/experiments/e1/engineer-session'] = { session: null };
    const { EngineerSessionPanel } = await import('./engineer-session-panel');
    renderWithQuery(<EngineerSessionPanel experimentId="e1" />);
    await waitFor(() => expect(screen.getByText(/no active engineer/i)).toBeInTheDocument());
  });

  it('renders iteration timeline when session exists', async () => {
    apiMockState.handlers['/api/v1/experiments/e1/engineer-session'] = {
      session: { id: 's1', experiment_id: 'e1', opencode_version: 'v1.4.11', status: 'running',
        terminal_reason: '', iteration_count: 1, total_tokens_in: 10, total_tokens_out: 20, total_cost_cents: 42,
        disk_bytes_peak: 0, started_at: '2026-04-18T00:00:00Z', created_at: '2026-04-18T00:00:00Z', updated_at: '2026-04-18T00:00:00Z' },
    };
    apiMockState.handlers['/api/v1/engineer-sessions/s1/iterations'] = {
      iterations: [{ id: 'it1', session_id: 's1', iteration_number: 1, status: 'ready_for_review',
        mode: 'build', scratchpad: 'ok', tokens_in: 1, tokens_out: 2, cost_cents: 10,
        turn_count: 3, tool_call_count: 5, started_at: '2026-04-18T00:00:00Z',
        created_at: '2026-04-18T00:00:00Z', updated_at: '2026-04-18T00:00:00Z', critic_verdict: 'launch_full' }],
    };
    apiMockState.handlers['/api/v1/engineer-iterations/it1/critic-reviews'] = { reviews: [] };
    const { EngineerSessionPanel } = await import('./engineer-session-panel');
    renderWithQuery(<EngineerSessionPanel experimentId="e1" />);
    await waitFor(() => expect(screen.getByText('Launch full')).toBeInTheDocument());
  });
});
```

- [ ] **Step 3: Run**

```bash
cd web && npx vitest run
```
Expected: all tests pass.

- [ ] **Step 4: Commit**

```bash
git add web/src/components/
git commit -m "test(web): component tests for engineer panel + verdict badge"
```

---

## Phase 6 — Hardening and dogfooding

Rationale: get the system to the point where we're willing to run real proposals through it. This phase adds failure-taxonomy classes, the critic revise-rate health metric, operator docs, and a workspace-retention policy.

### Task 6.1: Extend failure taxonomy

**Files:**
- Modify: `internal/research/workflow_runs.go` — expand the `failure_class` vocabulary used by the Sync loop.
- Modify: `internal/engineer/service.go` — `classifyExperimentFailure` to add new class mappings for `provider_run_expired`, `engineer_timeout`, `engineer_budget_exceeded`, `critic_block`, `architect_escalation`.
- Modify: `web/src/lib/format.ts` — map the new codes to human strings.

- [ ] **Step 1: Update Go-side classifier**

In `classifyExperimentFailure`, add branches matching `terminal_reason` prefixes from engineer2:
```go
case strings.HasPrefix(summary, "budget_iteration_cap"):
    return "engineer_iteration_cap", "engineer", true, "review_iterations"
case strings.HasPrefix(summary, "budget_dollars_per_experiment"):
    return "engineer_budget_exceeded", "engineer", false, "raise_budget_or_review"
case strings.HasPrefix(summary, "budget_wall_clock"):
    return "engineer_timeout", "engineer", true, "rerun_or_extend_timeout"
case strings.HasPrefix(summary, "budget_disk_hard"):
    return "engineer_disk_exhausted", "engineer", true, "clear_workspaces_or_raise_quota"
case strings.HasPrefix(summary, "blocked:critic_block"):
    return "critic_block", "engineer", false, "human_review"
case strings.HasPrefix(summary, "architect_revision:"):
    return "architect_escalation", "engineer", false, "architect_revises_proposal"
case strings.HasPrefix(summary, "handoff:launch_full"):
    return "", "", false, ""  // successful handoff, not a failure
```

- [ ] **Step 2: Update frontend `formatApiError`**

Add entries in `API_ERROR_MESSAGES`:
```ts
engineer_iteration_cap: 'Engineer hit iteration cap (4 by default).',
engineer_budget_exceeded: 'Engineer exceeded dollar budget for this experiment.',
engineer_timeout: 'Engineer session wall-clock timeout.',
engineer_disk_exhausted: 'Workspace exceeded disk quota.',
critic_block: 'Critic blocked the experiment — needs human review.',
architect_escalation: 'Critic escalated to Architect for proposal revision.',
```

- [ ] **Step 3: Commit**

```bash
git add internal/engineer/service.go web/src/lib/format.ts
git commit -m "feat: extended failure taxonomy for engineer v2 terminations"
```

---

### Task 6.2: Critic revise-rate health metric

**Files:**
- Modify: `internal/research/metrics.go` — add a `CriticReviseRate` field to `ControlPlaneMetrics`.
- Modify: `internal/api/handlers.go` (GET `/admin/metrics` response).

- [ ] **Step 1: Add Go-side computation**

Add a method:
```go
func (s *Store) GetCriticReviseRate(ctx context.Context, since time.Time) (float64, int, error) {
    // total = count of critic_reviews with review_stage='pre_launch' since `since`
    // revises = count of those with verdict='revise'
    var total, revises int
    if err := s.db.QueryRow(ctx, `
        SELECT
          COUNT(*) FILTER (WHERE review_stage = 'pre_launch'),
          COUNT(*) FILTER (WHERE review_stage = 'pre_launch' AND verdict = 'revise')
        FROM critic_reviews
        WHERE created_at >= $1
    `, since).Scan(&total, &revises); err != nil {
        return 0, 0, err
    }
    if total == 0 {
        return 0, 0, nil
    }
    return float64(revises) / float64(total), total, nil
}
```

- [ ] **Step 2: Add to ControlPlaneMetrics + emit at admin/metrics**

Grep `ControlPlaneMetrics` and add:
```go
CriticReviseRate24h float64 `json:"critic_revise_rate_24h"`
CriticReviewCount24h int   `json:"critic_review_count_24h"`
```
Populate in whichever method builds `ControlPlaneMetrics`:
```go
rate, count, _ := s.GetCriticReviseRate(ctx, time.Now().Add(-24*time.Hour))
metrics.CriticReviseRate24h = rate
metrics.CriticReviewCount24h = count
```

- [ ] **Step 3: Log a warning when rate drops below threshold**

In the same builder:
```go
if count >= 10 && rate < cfg.CriticReviseRateAlert {
    slog.Warn("critic revise-rate below threshold",
        "rate", rate, "count", count, "threshold", cfg.CriticReviseRateAlert)
}
```

- [ ] **Step 4: Test**

Add a targeted test in `internal/research/metrics_test.go` that seeds some critic_reviews and verifies the computed rate.

- [ ] **Step 5: Commit**

```bash
git add internal/research/metrics.go internal/research/metrics_test.go internal/api/
git commit -m "feat(metrics): track critic revise-rate as health indicator"
```

---

### Task 6.3: Operator docs

**Files:**
- Create: `docs/operators/engineer-v2-runbook.md`

- [ ] **Step 1: Write the runbook**

File `docs/operators/engineer-v2-runbook.md`:
```markdown
# Engineer v2 operator runbook

## What Engineer v2 does

On approved proposals with success criteria, the control plane spawns an
OpenCode-driven session that writes experiment code in a per-experiment
workspace under `$AUTOLAB_RESEARCH_ROOT/<thread>/<experiment>/`. The
Critic reviews each iteration; a `launch_full` verdict hands off to the
existing compute provider to run the engineer-authored code.

## How to enable it

Set these env vars, then restart `make run`:
- `ENGINEER_SESSIONS_ENABLED=true`
- `AUTOLAB_RESEARCH_ROOT=$HOME/research/autolab`
- `OPENCODE_SERVER_PASSWORD=<random-strong-secret>`
- `ANTHROPIC_API_KEY=<your key>` (Critic defaults to anthropic/claude-sonnet-4-6)

Confirm OpenCode is installed and pinned:
```
opencode --version   # must match OPENCODE_VERSION_PIN (v1.4.11)
```

## How to read an engineer session

1. Open `/experiments/<id>` in the operator UI.
2. "Engineer session" panel shows iteration timeline, cost, tokens, and latest Critic verdict.
3. Click an iteration in the timeline to focus its Critic review + tool calls (if on the detail page).
4. `cd $AUTOLAB_RESEARCH_ROOT/<thread>/<experiment>` to inspect code directly.

## How to debug a stuck session

- **Status = running, no new iterations for 30m:** OpenCode likely lost the stream. Check `slog` output for `opencode event stream closed`. Kill via `POST /experiments/{id}/cancel`; resubmit proposal.
- **Status = timeout:** session hit `ENGINEER_SESSION_TIMEOUT` wall-clock. Investigate via git log in the workspace. If the engineer was making progress, raise the timeout; if it was spinning, tighten the prompt.
- **Status = budget_exceeded:** review `engineer_iteration_cap` / `engineer_budget_exceeded` in `failure_class`. Human gate.
- **Status = blocked:** Critic or Engineer signaled block. Read the scratchpad in the last iteration and the flagged_issues in the last critic review.

## How to inject feedback mid-session

Not supported in v1. If an operator wants to nudge a running session, the clean path is: cancel it (preserves workspace), update the proposal (or re-prompt the Architect), re-dispatch.

## Workspace retention

Workspaces are kept indefinitely by default, but the intended v1 retention posture is "keep repo + outputs, prune regenerable environments sooner." To reclaim space:
- `find $AUTOLAB_RESEARCH_ROOT -name '.venv' -type d -mtime +30 -exec rm -rf {} +`
- Leave `AGENTS.md`, git history, outputs, and logs in place unless the entire workspace is being archived.
- Archive completed experiment workspaces to object storage (future work).

## Health checks

- `GET /api/v1/admin/metrics` includes `critic_revise_rate_24h`. Expect
  0.2–0.5 under normal operation. If it drops below 0.1 on >= 10 reviews,
  the Critic may be rubber-stamping; investigate its prompt/model.
- `GET /api/v1/admin/live-stats` shows WebSocket drops; engineer panels
  should invalidate queries within ~2s of session transitions.
```

- [ ] **Step 2: Commit**

```bash
git add docs/operators/engineer-v2-runbook.md
git commit -m "docs(operators): engineer v2 runbook"
```

---

### Task 6.4: Makefile targets

**Files:**
- Modify: `Makefile`

- [ ] **Step 1: Add targets**

Append to `Makefile`:
```make
smoke-engineer2: ## Run engineer2 e2e smoke test (requires opencode, dev DB, ANTHROPIC_API_KEY)
	./scripts/smoke-engineer2.sh

engineer2-workspaces-size: ## Report disk usage per experiment workspace
	@du -sh $${AUTOLAB_RESEARCH_ROOT:-$$HOME/research/autolab}/*/* 2>/dev/null | sort -h || true

engineer2-workspaces-clean: ## Remove venvs older than 30d across all workspaces
	@find $${AUTOLAB_RESEARCH_ROOT:-$$HOME/research/autolab} -type d -name '.venv' -mtime +30 -exec rm -rf {} + || true
```

- [ ] **Step 2: Commit**

```bash
git add Makefile
git commit -m "chore(make): add engineer2 smoke + workspace management targets"
```

---

### Task 6.5: README update

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Add a section pointing to the runbook**

Append near the end of the README:
```markdown
## Engineer v2 / Critic

AutoLab ships a code-authoring Engineer (OpenCode-driven) and a Critic
(fresh-context structured-output LLM call). Disabled by default. See
[docs/operators/engineer-v2-runbook.md](docs/operators/engineer-v2-runbook.md)
for enablement and debugging. Design in [engineer-critic-harness-design.md](engineer-critic-harness-design.md).
```

- [ ] **Step 2: Commit**

```bash
git add README.md
git commit -m "docs: point README to engineer v2 runbook"
```

---

### Task 6.6: Final `make ci` gate

- [ ] **Step 1: Run full CI**

```bash
make ci
```
Expected: all checks pass (fmt, lint, test, web-lint, web-test).

- [ ] **Step 2: If any step fails, diagnose and fix**

Common failures:
- `go fmt` diff: `make fmt`, re-commit.
- `go vet` complaint on unused import after refactor: remove.
- Frontend lint: `cd web && npm run lint -- --fix`.
- Vitest: run failing test locally, fix, re-run.

- [ ] **Step 3: After green CI, merge-ready tag**

```bash
git log --oneline | head -60  # eyeball the delta
```

---

## Self-review

### 1. Spec coverage

Walking the design doc section-by-section:

- **§3 — What changes / doesn't change:** Phase 1 workspace model + Phase 3 harness + Phase 2 Critic cover all enumerated changes. Backward-compat retained: `internal/engineer/` v1 untouched except for the post-run critic callback and failure-class extensions. ✓
- **§4 — Architecture overview:** control plane + opencode supervisor + session supervisor + critic + chronicler flow all mapped (Task 3.3, 3.10, 3.11, 4.3, 4.4). ✓
- **§5 — Engineer:** tools exposed via MCP (Task 3.8, 3.9); AGENTS.md generator (Task 1.4); inner loop + iteration cap (Task 4.2); budgets + kill switches (budget.go in Task 3.10, disk quota in Task 3.11). ✓
- **§6 — Critic:** Go-native structured-output call (Task 2.1, 2.2); fresh context each invocation (explicit in service.go — `ReviewIteration` builds a request per call); verdict enum (Task 0.3 + 2.1); pre-registered success criteria (Task 0.6 + 2.3). ✓
- **§7 — Chronicler changes:** unchanged; post-run handoff from engineer2 lands via existing engineer sync → chronicler path. Not a task in this plan because nothing breaks. Flagged here.
- **§8 — Workspace model:** layout (Task 1.1); per-experiment git (Task 1.2); per-experiment venv (Task 1.3); parent_experiment_id plumbing (existing column, referenced in AGENTS.md Task 1.4); `AUTOLAB_RESEARCH_ROOT` (Task 0.14). ✓
- **§9 — Execution flow E2E:** Tasks 4.1 → 4.2 → 4.3 → 4.4 cover step-by-step. E2E test in Task 4.7. ✓
- **§10 — Provider selection:** `pickProvider` helper in Task 4.1 dispatcher; local-only preference not fully implemented — dispatcher infers provider from `ComputeEstimateJSON.provider`, which the existing Architect already populates. Partial coverage; v1-adequate.
- **§11 — Data model changes:** Tasks 0.1–0.7 cover every listed table/field, Task 0.15 extends artifact kinds for git-native review outputs, and `engineer_tool_calls` covers the observability addendum from §14. ✓
- **§12 — Integration with existing systems:** workflow_runs kinds (Task 0.1, with real engineer_session / engineer_iteration / critic_review rows threaded through Tasks 3.10 and 3.11); llm_runs (Task 3.6, now with Engineer prompt version IDs supplied by Task 3.10); audit_events (explicit lifecycle rows emitted in Tasks 3.10 and 3.11, not just live updates); artifacts (`git_log` + `git_format_patch` added in Task 0.15 and written during Task 4.3; `patch_bundle` retained only for historical compatibility). ✓
- **§13 — Safety and isolation:** OpenCode file-root + bash cwd via `opencode.json` permissions (Task 1.5); scoped env (OPENCODE_SERVER_PASSWORD not propagated to workspace); process supervision (Task 3.3); disk quota (Task 1.7 + Task 3.11); network allowlist (best-effort, in AGENTS.md + opencode.json deny of webfetch/websearch). ✓
- **§14 — Observability:** `llm_runs` persistence (Task 3.6); `engineer_tool_calls` (Tasks 0.7 + 3.6); cost rollup (Task 3.6 + ObserveTurn in Task 3.10); operator UI (Phase 5); failure taxonomy (Task 6.1). ✓
- **§15 — Known risks and mitigations:** pre-registered criteria, fresh-context Critic, layered budgets, iteration cap, observability all addressed. Revise-rate metric (Task 6.2) addresses "critic becomes rubber-stamp." ✓
- **§16 — V1 scope:** every "in scope" item has tasks. "Out of scope" items deliberately not addressed. ✓
- **§19 — Implementation phases:** maps directly onto Phase 0–6 in this plan.

### 2. Placeholder scan

- All code blocks contain real code, not pseudo-code stubs.
- Exceptions: Step notes that say "Grep for `X` and mirror real signature" where the agent reports couldn't pin down exact method names because they evolve. Flagged inline — the worker executing those tasks must grep first. Not a planning failure; it's an honest acknowledgment that the plan can't hardcode signatures it didn't read.
- `SearchMemoryChunks` in Task 3.8 is called out as needing grep-to-align.
- Task 0.11 is explicit about extending existing struct scanners in multiple places — the worker must read current code first.
- Task 5.5 adds `ListEngineerSessions` and asks the worker to follow existing List-with-filter pattern.

No "TODO" / "TBD" / "implement later" placeholders.

### 3. Type consistency

- `EngineerSession.TotalTokensIn / TotalTokensOut / TotalCostCents` — int64 everywhere (Tasks 0.1, 0.8, 3.6, 3.11).
- `EngineerIteration.IterationNumber` — `int` in Go, `z.number()` in TS.
- `CriticReview.Verdict` — same 5-value enum in DB (Task 0.3), Go type (Task 2.1 `providers.CritiqueResult.Verdict` and `research.CriticReview.Verdict`), Zod (Task 5.1), and UI badge (Task 5.3).
- `Budget.DollarsPerExpCents` int64 consistently; AGENTS.md prints dollars with `/100.0` (Task 1.4).
- Store method names: `CreateEngineerSession`, `CreateEngineerIteration`, `CreateCriticReview`, `RecordEngineerToolCall` — consistent verb usage.
- MCP tool names: `autolab_` prefix consistently in opencode.json (Task 1.5), tool registration (Task 3.8, 3.9), tool-source detection (Task 3.6).

One drift caught on review: the design doc's `feedback_json` is stored directly as feedback JSON, but the service in Task 2.2 wraps it in `{"summary": ..., "suggested_next_steps": [...]}`. That's a deliberate choice (keeps the raw LLM summary separate from the flagged_issues array), documented in the store column comment. Acceptable; the UI (Task 5.4) reads `feedback_json.summary` which matches the shape written.

### 4. Dependency order

- Phase 0 schema work lands before later phases depend on it; store methods, seed data, config, and the artifact-kind extension all stay within Phase 0.
- Phase 1 paths before scaffolder before venv before AGENTS.md / opencode.json before hydrate.
- Phase 2 provider interface before critic service before architect persistence before app wiring.
- Phase 3 deps before supervisor before client before events before ingest before MCP server before signal tools before session before supervisor loop before app wiring.
- Phase 4 dispatcher uses Phase 3 session; post-run callback uses Phase 2 critic; automation loop uses Phase 4 dispatcher.
- Phase 5 schemas before hooks before primitives before panel before route.
- Phase 6 taxonomy before metric before docs.

Nothing out of order.

---

*Plan authored: 2026-04-18. Supersedes any earlier informal planning around Engineer v2.*
