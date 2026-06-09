package workspace

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateAgentsFileIncludesCriticalInstructions(t *testing.T) {
	workspaceRoot := filepath.Join(t.TempDir(), "thread-abc", "exp-abc")
	successCriteria := json.RawMessage(`{
		"human_readable": ["beat the baseline accuracy", "keep latency under 20ms"],
		"criteria": [
			{
				"name": "val_accuracy",
				"threshold": 0.72,
				"direction": "gte",
				"unit": "pct",
				"baseline": 0.69,
				"negative_result_is_valid": false,
				"notes": "measured on held-out validation set"
			}
		]
	}`)

	body, err := GenerateAgentsFile(AgentsFileInput{
		ExperimentID:              "exp-abc",
		ThreadID:                  "thread-abc",
		ProposalTitle:             "Ablate attention layers",
		ProposalSummary:           "Measure the effect of removing the fourth attention block.",
		Hypothesis:                "Removing layer 4 attention improves speed at minimal accuracy cost.",
		SourceTitle:               "Paper Reproduction Seed",
		CanonicalURL:              "https://example.com/paper",
		SuccessCriteriaJSON:       successCriteria,
		ExecutionProvider:         "local_python",
		WorkspaceRoot:             workspaceRoot,
		IterationCap:              4,
		TurnsPerIteration:         30,
		DollarsPerExperimentCents: 2500,
		DiskHardQuotaMB:           20480,
		ParentExperimentID:        "exp-prev-123",
		ReferencedFiles:           []string{"context/paper.pdf", "context/reference_repo/", "outputs/"},
	})
	if err != nil {
		t.Fatalf("GenerateAgentsFile returned error: %v", err)
	}

	md := string(body)
	for _, want := range []string{
		"Ablate attention layers",
		"Removing layer 4 attention improves speed",
		"Paper Reproduction Seed",
		"https://example.com/paper",
		"beat the baseline accuracy",
		"val_accuracy",
		"local_python",
		workspaceRoot,
		"exp-prev-123",
		"context/paper.pdf",
		"outputs/",
		"Isolation is best-effort",
		"scratchpad.md is advisory",
		"declare_ready_for_review",
		"iteration cap: 4",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("AGENTS.md missing %q\n--- OUTPUT ---\n%s", want, md)
		}
	}
}

func TestGenerateAgentsFileRejectsMissingWorkspaceRoot(t *testing.T) {
	_, err := GenerateAgentsFile(AgentsFileInput{
		ExperimentID:      "exp-abc",
		ThreadID:          "thread-abc",
		ProposalTitle:     "Test",
		ExecutionProvider: "local_python",
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}
