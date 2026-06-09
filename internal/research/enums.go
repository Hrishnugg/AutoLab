package research

// WorkflowRunKinds is the canonical list backing the
// workflow_runs_workflow_kind_check DB constraint. The constraint is
// dropped-and-readded wholesale by migrations (most recently
// migrations/000031_engineer_sessions.up.sql); a migration that edits it MUST
// update this list (and vice versa). The DB-gated test
// internal/testdb/constraint_enums_test.go enforces the match so an omitted
// value can no longer silently narrow the constraint.
var WorkflowRunKinds = []string{
	"ingest",
	"scout",
	"architect",
	"architect_thread_plan",
	"review",
	"council",
	"engineer_dispatch",
	"engineer_sync",
	"engineer_session",
	"engineer_iteration",
	"critic_review",
	"chronicler",
	"manifest_rebuild",
	"manifest_refresh",
	"discovery_sync",
	"web_discovery",
	"taste_backtest",
	"taste_convergence",
	"taste_internal_consistency",
	"taste_compare",
	"taste_outcome_backfill",
	"taste_rollup_refresh",
	"scout_source_scan",
	"scout_corroborate",
	"scout_hydrate",
	"scout_merge",
	"strategic_council",
}

// ProposalStatuses is the canonical list backing proposals_status_check
// (most recently redefined in migrations/000026_architect_thread_programs.up.sql).
var ProposalStatuses = []string{
	"draft",
	"under_review",
	"revision_requested",
	"council_required",
	"human_gate_required",
	"approved",
	"rejected",
	"scheduled",
	"superseded",
	"cancelled",
}
