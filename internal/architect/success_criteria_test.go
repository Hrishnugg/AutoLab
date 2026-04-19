package architect

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestBuildSuccessCriteriaPayloadIncludesHumanAndStructured(t *testing.T) {
	payload, err := buildSuccessCriteriaPayload(
		[]string{" beat baseline ", "beat baseline", "document failure mode"},
		[]providers.CriterionSpec{
			{Name: " val_accuracy ", Threshold: 0.72, Direction: "gte"},
			{Name: ""},
		},
	)
	if err != nil {
		t.Fatalf("build success criteria payload: %v", err)
	}

	var parsed struct {
		HumanReadable []string                  `json:"human_readable"`
		Criteria      []providers.CriterionSpec `json:"criteria"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal success criteria payload: %v", err)
	}
	if len(parsed.HumanReadable) != 2 || parsed.HumanReadable[0] != "beat baseline" || parsed.HumanReadable[1] != "document failure mode" {
		t.Fatalf("unexpected human_readable criteria: %+v", parsed.HumanReadable)
	}
	if len(parsed.Criteria) != 1 || parsed.Criteria[0].Name != "val_accuracy" {
		t.Fatalf("unexpected structured criteria: %+v", parsed.Criteria)
	}
}

func TestRunSeedModePersistsSuccessCriteriaJSON(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	testdb.SeedArchitectCandidate(t, ctx, db.Store)

	svc := NewService(slog.Default(), db.Store, providers.NewMockAnalysisProvider())
	result, err := svc.Run(ctx, RunRequest{Limit: 1})
	if err != nil {
		t.Fatalf("architect run: %v", err)
	}
	if len(result.ProposalIDs) != 1 {
		t.Fatalf("expected one created proposal, got %+v", result)
	}

	proposal, ok, err := db.Store.GetPlanningProposal(ctx, result.ProposalIDs[0])
	if err != nil {
		t.Fatalf("get planning proposal: %v", err)
	}
	if !ok {
		t.Fatal("expected proposal to exist")
	}
	if !hasPersistedSuccessCriteria(proposal.SuccessCriteriaJSON) {
		t.Fatalf("expected success_criteria_json to be persisted, got %s", string(proposal.SuccessCriteriaJSON))
	}

	var parsed struct {
		HumanReadable []string `json:"human_readable"`
		Criteria      []struct {
			Name string `json:"name"`
		} `json:"criteria"`
	}
	if err := json.Unmarshal(proposal.SuccessCriteriaJSON, &parsed); err != nil {
		t.Fatalf("unmarshal proposal success criteria: %v", err)
	}
	if len(parsed.HumanReadable) == 0 || len(parsed.Criteria) == 0 {
		t.Fatalf("expected both human and structured criteria, got %+v", parsed)
	}
}

func TestPersistRevisionProposalSuccessCriteriaPreservesSourceWhenRevisionOmitsCriteria(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	svc := NewService(slog.Default(), db.Store)

	sourceProposal := testdb.SeedProposal(t, ctx, db.Store)
	sourcePayload, err := buildSuccessCriteriaPayload([]string{"preserve this criterion"}, []providers.CriterionSpec{{Name: "preserved_metric"}})
	if err != nil {
		t.Fatalf("build source payload: %v", err)
	}
	if err := db.Store.SetProposalSuccessCriteria(ctx, sourceProposal.ID, sourcePayload); err != nil {
		t.Fatalf("seed source success criteria: %v", err)
	}
	if err := db.Store.UpdateProposalStatus(ctx, sourceProposal.ID, "revision_requested", nil); err != nil {
		t.Fatalf("mark source proposal revision_requested: %v", err)
	}
	source, ok, err := db.Store.GetPlanningProposal(ctx, sourceProposal.ID)
	if err != nil {
		t.Fatalf("get source proposal: %v", err)
	}
	if !ok {
		t.Fatal("expected source proposal")
	}

	child, _, err := db.Store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             source.ThreadID,
		SourceResearchItemID: derefString(source.SourceResearchItemID),
		ParentProposalID:     &source.ID,
		SupersedesProposalID: &source.ID,
		RevisionNumber:       source.RevisionNumber + 1,
		RevisionReason:       "Preserve criteria",
		SkipActiveLookup:     true,
		Title:                "Child Proposal",
		Summary:              "Revision child",
		Hypothesis:           "Child hypothesis",
		ExecutionPlanJSON:    source.ExecutionPlanJSON,
		BaselinesJSON:        []byte(`[]`),
		EvaluationPlanJSON:   source.EvaluationPlanJSON,
		ComputeEstimateJSON:  source.ComputeEstimateJSON,
		RiskAssessmentJSON:   source.RiskAssessmentJSON,
		Status:               "draft",
		CreatedBy:            "test",
	})
	if err != nil {
		t.Fatalf("create child proposal: %v", err)
	}

	if err := svc.persistRevisionProposalSuccessCriteria(ctx, child.ID, source, providers.ThreadProgramProposalRevision{
		SourceProposalID: source.ID,
	}); err != nil {
		t.Fatalf("persist preserved revision criteria: %v", err)
	}

	got, ok, err := db.Store.GetPlanningProposal(ctx, child.ID)
	if err != nil {
		t.Fatalf("get child proposal: %v", err)
	}
	if !ok {
		t.Fatal("expected child proposal")
	}
	if string(got.SuccessCriteriaJSON) != string(source.SuccessCriteriaJSON) {
		t.Fatalf("expected preserved criteria %s, got %s", string(source.SuccessCriteriaJSON), string(got.SuccessCriteriaJSON))
	}
}

func TestPersistRevisionProposalSuccessCriteriaOverwritesSourceWhenRevisionProvidesCriteria(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	svc := NewService(slog.Default(), db.Store)

	sourceProposal := testdb.SeedProposal(t, ctx, db.Store)
	if err := db.Store.SetProposalSuccessCriteria(ctx, sourceProposal.ID, []byte(`{"human_readable":["old"],"criteria":[{"name":"old_metric"}]}`)); err != nil {
		t.Fatalf("seed source success criteria: %v", err)
	}
	if err := db.Store.UpdateProposalStatus(ctx, sourceProposal.ID, "revision_requested", nil); err != nil {
		t.Fatalf("mark source proposal revision_requested: %v", err)
	}
	source, ok, err := db.Store.GetPlanningProposal(ctx, sourceProposal.ID)
	if err != nil {
		t.Fatalf("get source proposal: %v", err)
	}
	if !ok {
		t.Fatal("expected source proposal")
	}

	child, _, err := db.Store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             source.ThreadID,
		SourceResearchItemID: derefString(source.SourceResearchItemID),
		ParentProposalID:     &source.ID,
		SupersedesProposalID: &source.ID,
		RevisionNumber:       source.RevisionNumber + 1,
		RevisionReason:       "Overwrite criteria",
		SkipActiveLookup:     true,
		Title:                "Child Proposal Overwrite",
		Summary:              "Revision child",
		Hypothesis:           "Child hypothesis",
		ExecutionPlanJSON:    source.ExecutionPlanJSON,
		BaselinesJSON:        []byte(`[]`),
		EvaluationPlanJSON:   source.EvaluationPlanJSON,
		ComputeEstimateJSON:  source.ComputeEstimateJSON,
		RiskAssessmentJSON:   source.RiskAssessmentJSON,
		Status:               "draft",
		CreatedBy:            "test",
	})
	if err != nil {
		t.Fatalf("create child proposal: %v", err)
	}

	if err := svc.persistRevisionProposalSuccessCriteria(ctx, child.ID, source, providers.ThreadProgramProposalRevision{
		SourceProposalID: source.ID,
		SuccessCriteria:  []string{"new criterion"},
	}); err != nil {
		t.Fatalf("persist overwritten revision criteria: %v", err)
	}

	got, ok, err := db.Store.GetPlanningProposal(ctx, child.ID)
	if err != nil {
		t.Fatalf("get child proposal: %v", err)
	}
	if !ok {
		t.Fatal("expected child proposal")
	}

	var parsed struct {
		HumanReadable []string `json:"human_readable"`
		Criteria      []struct {
			Name string `json:"name"`
		} `json:"criteria"`
	}
	if err := json.Unmarshal(got.SuccessCriteriaJSON, &parsed); err != nil {
		t.Fatalf("unmarshal child success criteria: %v", err)
	}
	if len(parsed.HumanReadable) != 1 || parsed.HumanReadable[0] != "new criterion" {
		t.Fatalf("unexpected overwritten human criteria: %+v", parsed.HumanReadable)
	}
	if len(parsed.Criteria) != 0 {
		t.Fatalf("expected overwritten revision criteria to clear structured specs, got %+v", parsed.Criteria)
	}
}
