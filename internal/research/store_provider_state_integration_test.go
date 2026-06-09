package research_test

import (
	"context"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/providerstate"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestProviderRunStatePersistenceAndSyncCandidates(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	experimentID, runID := seedModalExperimentRun(t, ctx, db)

	state, err := db.Store.GetProviderRunState(ctx, "modal", "sb-123")
	if err != nil {
		t.Fatalf("get provider run state: %v", err)
	}
	if state.ExperimentID != experimentID || state.RunID != runID || state.ProviderMetadata["workspace_path"] != "/tmp/autolab-run" {
		t.Fatalf("unexpected initial provider state: %+v", state)
	}

	observedAt := time.Now().UTC()
	exitCode := 0
	reconcileAttempts := 2
	costCents := int64(9)
	if err := db.Store.RecordProviderRunState(ctx, providerstate.RunStateUpdate{
		ProviderName:              "modal",
		ProviderRunID:             "sb-123",
		ProviderObservedState:     "succeeded",
		ProviderObservedAt:        &observedAt,
		ProviderExitCode:          &exitCode,
		ProviderReconcileAttempts: &reconcileAttempts,
		ProviderLastError:         "",
		CostCents:                 &costCents,
		CostSource:                "modal_resource_estimate",
		CostObservedAt:            &observedAt,
		ProviderMetadata: map[string]any{
			"provider_observed_state": "succeeded",
		},
	}); err != nil {
		t.Fatalf("record provider run state: %v", err)
	}

	state, err = db.Store.GetProviderRunState(ctx, "modal", "sb-123")
	if err != nil {
		t.Fatalf("get updated provider run state: %v", err)
	}
	if state.ProviderObservedState != "succeeded" || state.ProviderExitCode == nil || *state.ProviderExitCode != 0 || state.ProviderReconcileAttempts != 2 {
		t.Fatalf("unexpected updated provider state: %+v", state)
	}
	if state.CostCents != 9 || state.CostSource != "modal_resource_estimate" || state.CostObservedAt == nil {
		t.Fatalf("unexpected cost state: %+v", state)
	}

	candidates, err := db.Store.ListEngineerSyncCandidates(ctx, 10)
	if err != nil {
		t.Fatalf("list sync candidates: %v", err)
	}
	if len(candidates) != 1 || candidates[0].RunID != runID || candidates[0].ProviderRunID != "sb-123" {
		t.Fatalf("unexpected sync candidates: %+v", candidates)
	}

	assertIndexExists(t, ctx, db, "idx_experiment_runs_provider_active_sync")
}

func seedModalExperimentRun(t *testing.T, ctx context.Context, db *testdb.DB) (string, string) {
	t.Helper()

	var threadID string
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO research_threads (slug, title, owner_kind)
		VALUES ('modal-reconcile-test-' || substr(gen_random_uuid()::text, 1, 8), 'Modal Reconcile Test', 'human')
		RETURNING id::text
	`).Scan(&threadID); err != nil {
		t.Fatalf("insert thread: %v", err)
	}

	var proposalID string
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO proposals (thread_id, title, summary, hypothesis, status)
		VALUES ($1::uuid, 'Modal proposal', 'summary', 'hypothesis', 'scheduled')
		RETURNING id::text
	`, threadID).Scan(&proposalID); err != nil {
		t.Fatalf("insert proposal: %v", err)
	}

	var experimentID string
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO experiments (proposal_id, thread_id, name, objective, template_name, status, budget_cents)
		VALUES ($1::uuid, $2::uuid, 'Modal experiment', 'objective', 'paper_reproduction_v1', 'running', 2500)
		RETURNING id::text
	`, proposalID, threadID).Scan(&experimentID); err != nil {
		t.Fatalf("insert experiment: %v", err)
	}

	var runID string
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO experiment_runs (
			experiment_id,
			provider_name,
			provider_run_id,
			status,
			workspace_uri,
			provider_metadata
		) VALUES (
			$1::uuid,
			'modal',
			'sb-123',
			'running',
			'file:///tmp/autolab-run',
			'{"workspace_path":"/tmp/autolab-run","sandbox_id":"sb-123"}'::jsonb
		)
		RETURNING id::text
	`, experimentID).Scan(&runID); err != nil {
		t.Fatalf("insert experiment run: %v", err)
	}

	return experimentID, runID
}

func assertIndexExists(t *testing.T, ctx context.Context, db *testdb.DB, indexName string) {
	t.Helper()

	var exists bool
	if err := db.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM pg_indexes
			WHERE schemaname = 'public'
			  AND indexname = $1
		)
	`, indexName).Scan(&exists); err != nil {
		t.Fatalf("check index %s: %v", indexName, err)
	}
	if !exists {
		t.Fatalf("expected index %s to exist", indexName)
	}
}
