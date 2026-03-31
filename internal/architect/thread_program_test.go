package architect

import (
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestShouldSkipThreadPlanBeforeProviderIgnoresArchitectDiscoveries(t *testing.T) {
	planTime := time.Date(2026, time.March, 30, 10, 0, 0, 0, time.UTC)
	detail := research.ThreadDetail{
		ActiveProgram: &research.ThreadProgramState{
			Plan: research.ThreadProgramPlan{CreatedAt: planTime},
		},
	}

	discoveries := []research.DiscoveryEntry{
		{
			SourceWorkflow: "architect",
			CreatedAt:      planTime.Add(2 * time.Minute),
		},
	}

	if !shouldSkipThreadPlanBeforeProvider(detail, nil, discoveries) {
		t.Fatalf("expected unchanged rerun with only architect discoveries to skip")
	}
}

func TestShouldSkipThreadPlanBeforeProviderDetectsPublishedReport(t *testing.T) {
	planTime := time.Date(2026, time.March, 30, 10, 0, 0, 0, time.UTC)
	detail := research.ThreadDetail{
		ActiveProgram: &research.ThreadProgramState{
			Plan: research.ThreadProgramPlan{CreatedAt: planTime},
		},
		LatestReport: &research.Report{
			Status:    "published",
			CreatedAt: planTime.Add(1 * time.Minute),
			UpdatedAt: planTime.Add(1 * time.Minute),
		},
	}

	if shouldSkipThreadPlanBeforeProvider(detail, nil, nil) {
		t.Fatalf("expected published report after active plan to force replanning")
	}
}

func TestShouldSkipThreadPlanBeforeProviderDetectsRevisionRequest(t *testing.T) {
	planTime := time.Date(2026, time.March, 30, 10, 0, 0, 0, time.UTC)
	detail := research.ThreadDetail{
		ActiveProgram: &research.ThreadProgramState{
			Plan: research.ThreadProgramPlan{CreatedAt: planTime},
		},
	}
	proposals := []research.ThreadPlanningProposal{
		{Status: "revision_requested"},
	}

	if shouldSkipThreadPlanBeforeProvider(detail, proposals, nil) {
		t.Fatalf("expected revision_requested proposals to force replanning")
	}
}

func TestShouldSkipThreadPlanBeforeProviderDetectsTerminalExperimentRun(t *testing.T) {
	planTime := time.Date(2026, time.March, 30, 10, 0, 0, 0, time.UTC)
	detail := research.ThreadDetail{
		ActiveProgram: &research.ThreadProgramState{
			Plan: research.ThreadProgramPlan{CreatedAt: planTime},
		},
		LatestExperiment: &research.ManifestExperimentSummary{
			Experiment: research.Experiment{Status: "succeeded"},
			Runs: []research.ExperimentRunDetail{
				{
					UpdatedAt: planTime.Add(3 * time.Minute),
				},
			},
		},
	}

	if shouldSkipThreadPlanBeforeProvider(detail, nil, nil) {
		t.Fatalf("expected terminal experiment activity after active plan to force replanning")
	}
}
