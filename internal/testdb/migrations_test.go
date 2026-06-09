package testdb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineerSliceMigrationsReverseAndReapply(t *testing.T) {
	ctx := context.Background()
	db := New(t)

	for _, filename := range []string{
		"000038_git_artifact_kinds.down.sql",
		"000037_engineer_tool_calls.down.sql",
		"000036_proposals_success_criteria.down.sql",
		"000035_experiment_runs_git_iteration.down.sql",
		"000034_experiments_workspace.down.sql",
		"000033_critic_reviews.down.sql",
		"000032_engineer_iterations.down.sql",
		"000031_engineer_sessions.down.sql",
	} {
		execMigrationFile(t, ctx, db, filename)
	}
	assertEngineerSliceSchemaAbsent(t, ctx, db)

	for _, filename := range []string{
		"000031_engineer_sessions.up.sql",
		"000032_engineer_iterations.up.sql",
		"000033_critic_reviews.up.sql",
		"000034_experiments_workspace.up.sql",
		"000035_experiment_runs_git_iteration.up.sql",
		"000036_proposals_success_criteria.up.sql",
		"000037_engineer_tool_calls.up.sql",
		"000038_git_artifact_kinds.up.sql",
	} {
		execMigrationFile(t, ctx, db, filename)
	}
	assertEngineerSliceSchemaPresent(t, ctx, db)
}

func TestModalRunReconciliationMigrationReverseAndReapply(t *testing.T) {
	ctx := context.Background()
	db := New(t)

	execMigrationFile(t, ctx, db, "000040_modal_run_reconciliation.down.sql")
	assertColumnCount(t, ctx, db, "experiment_runs", []string{
		"provider_observed_state",
		"provider_observed_at",
		"provider_exit_code",
		"provider_reconcile_attempts",
		"provider_last_error",
		"cost_source",
		"cost_observed_at",
	}, 0)
	assertIndexCount(t, ctx, db, "idx_experiment_runs_provider_active_sync", 0)

	execMigrationFile(t, ctx, db, "000040_modal_run_reconciliation.up.sql")
	assertColumnCount(t, ctx, db, "experiment_runs", []string{
		"provider_observed_state",
		"provider_observed_at",
		"provider_exit_code",
		"provider_reconcile_attempts",
		"provider_last_error",
		"cost_source",
		"cost_observed_at",
	}, 7)
	assertIndexCount(t, ctx, db, "idx_experiment_runs_provider_active_sync", 1)
}

func execMigrationFile(t *testing.T, ctx context.Context, db *DB, filename string) {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join(repoRoot(), "migrations", filename))
	if err != nil {
		t.Fatalf("read migration %s: %v", filename, err)
	}
	if _, err := db.Pool.Exec(ctx, string(payload)); err != nil {
		t.Fatalf("apply migration %s: %v", filename, err)
	}
}

func assertEngineerSliceSchemaAbsent(t *testing.T, ctx context.Context, db *DB) {
	t.Helper()

	for _, tableName := range []string{"engineer_sessions", "engineer_iterations", "critic_reviews", "engineer_tool_calls"} {
		var exists bool
		if err := db.Pool.QueryRow(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, tableName).Scan(&exists); err != nil {
			t.Fatalf("check table %s absence: %v", tableName, err)
		}
		if exists {
			t.Fatalf("expected table %s to be absent after down migrations", tableName)
		}
	}

	assertColumnCount(t, ctx, db, "experiments", []string{"workspace_path", "workspace_git_root"}, 0)
	assertColumnCount(t, ctx, db, "experiment_runs", []string{"git_sha", "iteration"}, 0)
	assertColumnCount(t, ctx, db, "proposals", []string{"success_criteria_json"}, 0)

	assertConstraintContains(t, ctx, db, "workflow_runs_workflow_kind_check", []string{"engineer_session", "engineer_iteration", "critic_review"}, false)
	assertConstraintContains(t, ctx, db, "prompt_versions_role_check", []string{"engineer", "critic"}, false)
	assertConstraintContains(t, ctx, db, "artifacts_artifact_kind_check", []string{"git_log", "git_format_patch"}, false)
}

func assertEngineerSliceSchemaPresent(t *testing.T, ctx context.Context, db *DB) {
	t.Helper()

	for _, tableName := range []string{"engineer_sessions", "engineer_iterations", "critic_reviews", "engineer_tool_calls"} {
		var exists bool
		if err := db.Pool.QueryRow(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, tableName).Scan(&exists); err != nil {
			t.Fatalf("check table %s presence: %v", tableName, err)
		}
		if !exists {
			t.Fatalf("expected table %s to be present after up migrations", tableName)
		}
	}

	assertColumnCount(t, ctx, db, "experiments", []string{"workspace_path", "workspace_git_root"}, 2)
	assertColumnCount(t, ctx, db, "experiment_runs", []string{"git_sha", "iteration"}, 2)
	assertColumnCount(t, ctx, db, "proposals", []string{"success_criteria_json"}, 1)

	assertConstraintContains(t, ctx, db, "workflow_runs_workflow_kind_check", []string{"engineer_session", "engineer_iteration", "critic_review"}, true)
	assertConstraintContains(t, ctx, db, "prompt_versions_role_check", []string{"engineer", "critic"}, true)
	assertConstraintContains(t, ctx, db, "artifacts_artifact_kind_check", []string{"git_log", "git_format_patch"}, true)
}

func assertColumnCount(t *testing.T, ctx context.Context, db *DB, tableName string, columnNames []string, want int) {
	t.Helper()

	var got int
	if err := db.Pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name = $1
		  AND column_name = ANY($2)
	`, tableName, columnNames).Scan(&got); err != nil {
		t.Fatalf("count columns on %s: %v", tableName, err)
	}
	if got != want {
		t.Fatalf("expected %d matching columns on %s, got %d", want, tableName, got)
	}
}

func assertIndexCount(t *testing.T, ctx context.Context, db *DB, indexName string, want int) {
	t.Helper()

	var got int
	if err := db.Pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM pg_indexes
		WHERE schemaname = 'public'
		  AND indexname = $1
	`, indexName).Scan(&got); err != nil {
		t.Fatalf("count index %s: %v", indexName, err)
	}
	if got != want {
		t.Fatalf("expected index %s count %d, got %d", indexName, want, got)
	}
}

func assertConstraintContains(t *testing.T, ctx context.Context, db *DB, constraintName string, required []string, wantPresent bool) {
	t.Helper()

	var definition string
	if err := db.Pool.QueryRow(ctx, `
		SELECT pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE conname = $1
	`, constraintName).Scan(&definition); err != nil {
		t.Fatalf("load constraint %s: %v", constraintName, err)
	}

	for _, token := range required {
		hasToken := strings.Contains(definition, "'"+token+"'")
		if hasToken != wantPresent {
			t.Fatalf("constraint %s token %q presence mismatch: wantPresent=%v definition=%s", constraintName, token, wantPresent, definition)
		}
	}
}
