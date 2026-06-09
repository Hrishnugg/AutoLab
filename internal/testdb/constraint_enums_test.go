package testdb

import (
	"context"
	"regexp"
	"sort"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

var constraintLiteralPattern = regexp.MustCompile(`'([^']+)'`)

// The workflow_runs_workflow_kind_check and proposals_status_check constraints
// are dropped-and-readded wholesale by migrations, so an omitted value silently
// narrows the enum. These tests pin the live constraint to the canonical Go
// lists in internal/research/enums.go — editing either side without the other
// fails here.
func TestWorkflowKindConstraintMatchesCanonicalList(t *testing.T) {
	assertConstraintLiterals(t, "workflow_runs_workflow_kind_check", research.WorkflowRunKinds)
}

func TestProposalStatusConstraintMatchesCanonicalList(t *testing.T) {
	assertConstraintLiterals(t, "proposals_status_check", research.ProposalStatuses)
}

func assertConstraintLiterals(t *testing.T, constraintName string, canonical []string) {
	t.Helper()

	db := New(t)
	ctx := context.Background()

	var definition string
	err := db.Pool.QueryRow(ctx, `
		SELECT pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE conname = $1
	`, constraintName).Scan(&definition)
	if err != nil {
		t.Fatalf("load constraint %s: %v", constraintName, err)
	}

	got := map[string]bool{}
	for _, match := range constraintLiteralPattern.FindAllStringSubmatch(definition, -1) {
		got[match[1]] = true
	}

	want := map[string]bool{}
	for _, value := range canonical {
		want[value] = true
	}

	var missingFromDB, missingFromGo []string
	for value := range want {
		if !got[value] {
			missingFromDB = append(missingFromDB, value)
		}
	}
	for value := range got {
		if !want[value] {
			missingFromGo = append(missingFromGo, value)
		}
	}
	sort.Strings(missingFromDB)
	sort.Strings(missingFromGo)

	if len(missingFromDB) > 0 || len(missingFromGo) > 0 {
		t.Fatalf(
			"constraint %s diverges from internal/research/enums.go:\n  in Go list but not in DB constraint: %v\n  in DB constraint but not in Go list: %v\n  constraint definition: %s",
			constraintName, missingFromDB, missingFromGo, definition,
		)
	}
}
