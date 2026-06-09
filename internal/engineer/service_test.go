package engineer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

func TestEstimateBudgetCents(t *testing.T) {
	smallJSON, _ := json.Marshal(map[string]any{"tier": "small"})
	mediumJSON, _ := json.Marshal(map[string]any{"tier": "medium"})
	largeJSON, _ := json.Marshal(map[string]any{"tier": "large"})
	explicitJSON, _ := json.Marshal(map[string]any{"budget_cents": 9876})

	if got := estimateBudgetCents(smallJSON); got != 1500 {
		t.Fatalf("expected 1500, got %d", got)
	}
	if got := estimateBudgetCents(mediumJSON); got != 4000 {
		t.Fatalf("expected 4000, got %d", got)
	}
	if got := estimateBudgetCents(largeJSON); got != 10000 {
		t.Fatalf("expected 10000, got %d", got)
	}
	if got := estimateBudgetCents(explicitJSON); got != 9876 {
		t.Fatalf("expected explicit budget, got %d", got)
	}
}

func TestClassifyExperimentFailureEngineerV2Reasons(t *testing.T) {
	tests := []struct {
		name          string
		status        string
		summary       string
		wantClass     string
		wantStage     string
		wantRetryable bool
		wantAction    string
	}{
		{
			name:          "provider run expired",
			status:        "failed",
			summary:       "provider_run_expired",
			wantClass:     "provider_run_expired",
			wantStage:     "sync",
			wantRetryable: true,
			wantAction:    "rerun_or_verify",
		},
		{
			name:          "iteration cap",
			status:        "failed",
			summary:       "budget_iteration_cap",
			wantClass:     "engineer_iteration_cap",
			wantStage:     "engineer_authoring",
			wantRetryable: true,
			wantAction:    "review_iterations",
		},
		{
			name:          "turn budget",
			status:        "failed",
			summary:       "budget_total_turns",
			wantClass:     "engineer_budget_exceeded",
			wantStage:     "engineer_authoring",
			wantRetryable: false,
			wantAction:    "raise_budget_or_review",
		},
		{
			name:          "cost budget",
			status:        "failed",
			summary:       "budget_total_cost_cents",
			wantClass:     "engineer_budget_exceeded",
			wantStage:     "engineer_authoring",
			wantRetryable: false,
			wantAction:    "raise_budget_or_review",
		},
		{
			name:          "disk quota",
			status:        "failed",
			summary:       "budget_disk_hard_quota",
			wantClass:     "engineer_disk_exhausted",
			wantStage:     "engineer_authoring",
			wantRetryable: true,
			wantAction:    "clear_workspaces_or_raise_quota",
		},
		{
			name:          "wall clock",
			status:        "timed_out",
			summary:       "timeout:wall_clock",
			wantClass:     "engineer_timeout",
			wantStage:     "engineer_authoring",
			wantRetryable: true,
			wantAction:    "rerun_or_extend_timeout",
		},
		{
			name:          "critic block",
			status:        "failed",
			summary:       "blocked:critic_block",
			wantClass:     "critic_block",
			wantStage:     "critic",
			wantRetryable: false,
			wantAction:    "human_review",
		},
		{
			name:          "architect escalation",
			status:        "failed",
			summary:       "architect_revision:critic_escalated",
			wantClass:     "architect_escalation",
			wantStage:     "critic",
			wantRetryable: false,
			wantAction:    "architect_revises_proposal",
		},
		{
			name:          "legacy operator cancel",
			status:        "cancelled",
			summary:       "Run cancelled by operator.",
			wantClass:     "operator_cancelled",
			wantStage:     "execution",
			wantRetryable: true,
			wantAction:    "rerun_after_review",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotClass, gotStage, gotRetryable, gotAction := classifyExperimentFailure(tt.status, tt.summary)
			if gotClass != tt.wantClass || gotStage != tt.wantStage || gotRetryable != tt.wantRetryable || gotAction != tt.wantAction {
				t.Fatalf("unexpected classification: class=%q stage=%q retryable=%v action=%q", gotClass, gotStage, gotRetryable, gotAction)
			}
		})
	}
}

func TestValidateRunSpecChoosesLocalForSmallRun(t *testing.T) {
	config, capability := testLocalValidationConfig([]string{"T4_or_equivalent"})
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeAuto,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           2,
		MemoryMiB:     4096,
		GPU:           "cpu",
		Timeout:       "20m",
		BudgetCents:   1500,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, config, capability)
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.ExecutionMode != ExecutionModeLocalPython {
		t.Fatalf("expected local_python, got %s", result.Resolved.ExecutionMode)
	}
}

func TestValidateRunSpecChoosesModalForLargeRun(t *testing.T) {
	config, capability := testLocalValidationConfig([]string{"A100_or_equivalent"})
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeAuto,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           8,
		MemoryMiB:     16384,
		GPU:           "A100",
		Timeout:       "2h",
		BudgetCents:   10000,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, config, capability)
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.ExecutionMode != ExecutionModeModal {
		t.Fatalf("expected modal, got %s", result.Resolved.ExecutionMode)
	}
}

func TestValidateRunSpecRejectsDisallowedBaseImage(t *testing.T) {
	config, capability := testLocalValidationConfig(nil)
	_, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeModal,
		BaseImage:     "ubuntu:latest",
		Command:       []string{"python", "template/main.py"},
		CPU:           2,
		MemoryMiB:     4096,
		Timeout:       "20m",
		BudgetCents:   1500,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, config, capability)
	if err == nil {
		t.Fatal("expected validation error for disallowed base image")
	}
}

func TestValidateRunSpecNormalizesFreeformGPUDescriptions(t *testing.T) {
	config, capability := testLocalValidationConfig([]string{"A100_or_equivalent"})
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeAuto,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           8,
		MemoryMiB:     16384,
		GPU:           "4-8x A100 80GB class GPUs plus CPU simulator workers",
		Timeout:       "2h",
		BudgetCents:   10000,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, config, capability)
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.GPU != "A100_or_equivalent" {
		t.Fatalf("expected normalized gpu class, got %q", result.Resolved.GPU)
	}
	if result.Resolved.ExecutionMode != ExecutionModeModal {
		t.Fatalf("expected modal execution for normalized gpu, got %q", result.Resolved.ExecutionMode)
	}
}

func TestValidateRunSpecNormalizesCPUOnlyGPUDescriptions(t *testing.T) {
	config, capability := testLocalValidationConfig(nil)
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeAuto,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           4,
		MemoryMiB:     8192,
		GPU:           "CPU-only",
		Timeout:       "45m",
		BudgetCents:   4000,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, config, capability)
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.GPU != "cpu" {
		t.Fatalf("expected cpu gpu class, got %q", result.Resolved.GPU)
	}
	if result.Resolved.ExecutionMode != ExecutionModeModal {
		t.Fatalf("expected modal execution for over-budget cpu run, got %q", result.Resolved.ExecutionMode)
	}
}

func TestValidateRunSpecAllowsExplicitLocalGPUWhenCapabilitySupportsIt(t *testing.T) {
	config, capability := testLocalValidationConfig([]string{"A100_or_equivalent"})
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeLocalPython,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           6,
		MemoryMiB:     24576,
		GPU:           "A100",
		Timeout:       "90m",
		BudgetCents:   9000,
		NetworkPolicy: NetworkPolicyStandard,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, config, capability)
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.ExecutionMode != ExecutionModeLocalPython {
		t.Fatalf("expected explicit local_python execution, got %q", result.Resolved.ExecutionMode)
	}
}

func TestValidateRunSpecRejectsExplicitLocalGPUWhenCapabilityMissing(t *testing.T) {
	config, capability := testLocalValidationConfig(nil)
	_, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeLocalPython,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           6,
		MemoryMiB:     24576,
		GPU:           "A100",
		Timeout:       "90m",
		BudgetCents:   9000,
		NetworkPolicy: NetworkPolicyStandard,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, config, capability)
	if err == nil {
		t.Fatal("expected local capability validation error")
	}
	if !strings.Contains(err.Error(), "local capability") {
		t.Fatalf("expected local capability error, got %v", err)
	}
}

func TestIsModalFallbackEligibleError(t *testing.T) {
	if !isModalFallbackEligibleError(&providerLaunchError{
		Provider: ExecutionModeModal,
		Err:      errors.New("rpc error: code = ResourceExhausted desc = Workspace has exceeded its spend limit"),
	}) {
		t.Fatal("expected spend-limit modal error to be fallback-eligible")
	}
	if isModalFallbackEligibleError(&providerLaunchError{
		Provider: ExecutionModeModal,
		Err:      errors.New("experiment process exited with code 1"),
	}) {
		t.Fatal("expected ordinary in-run failure to be ineligible for fallback")
	}
}

func TestDispatchSkipsBlockedCandidateAndContinues(t *testing.T) {
	store := newFakeEngineerStore([]research.EngineerDispatchCandidate{
		testDispatchCandidate("proposal-blocked", "thread-1", "Blocked proposal", map[string]any{
			"execution_mode":           "modal",
			"gpu_class":                "A100_or_equivalent",
			"expected_runtime_minutes": 60,
			"budget_cents":             9000,
			"network_policy":           "restricted",
			"cpu":                      8,
			"memory_mib":               16384,
		}),
		testDispatchCandidate("proposal-success", "thread-1", "Local proposal", map[string]any{
			"execution_mode":           "local_python",
			"gpu_class":                "cpu",
			"expected_runtime_minutes": 10,
			"budget_cents":             1000,
			"network_policy":           "standard",
			"cpu":                      2,
			"memory_mib":               4096,
		}),
	})
	service := newTestEngineerService(t, store, testLocalCapabilityOverride(nil), providers.NewRegistry(
		scriptedProvider{
			name: "modal",
			launch: func(spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
				return providers.ProviderRun{}, errors.New("rpc error: code = ResourceExhausted desc = Workspace has exceeded its spend limit")
			},
		},
		scriptedProvider{
			name: "local_python",
			launch: func(spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
				return providers.ProviderRun{
					ProviderRunID: "local-" + spec.RunID,
					Status:        "running",
					Metadata:      map[string]any{"provider": "local_python"},
				}, nil
			},
		},
	))

	result, err := service.Dispatch(context.Background(), DispatchRequest{Limit: 5})
	if err != nil {
		t.Fatalf("Dispatch returned error: %v", err)
	}
	if result.Dispatched != 1 || result.Blocked != 1 || result.FallbackLaunches != 0 {
		t.Fatalf("unexpected dispatch result: %+v", result)
	}
	if len(store.applySyncCalls) != 1 {
		t.Fatalf("expected one blocked run sync write, got %d", len(store.applySyncCalls))
	}
	if !strings.Contains(strings.ToLower(store.applySyncCalls[0].FailureSummary), "local fallback unavailable") {
		t.Fatalf("expected blocked failure summary, got %q", store.applySyncCalls[0].FailureSummary)
	}
}

func TestDispatchCountsSuccessfulModalFallbackLaunch(t *testing.T) {
	store := newFakeEngineerStore([]research.EngineerDispatchCandidate{
		testDispatchCandidate("proposal-fallback", "thread-1", "Fallback proposal", map[string]any{
			"execution_mode":           "modal",
			"gpu_class":                "T4_or_equivalent",
			"expected_runtime_minutes": 20,
			"budget_cents":             2000,
			"network_policy":           "standard",
			"cpu":                      4,
			"memory_mib":               8192,
		}),
	})
	service := newTestEngineerService(t, store, testLocalCapabilityOverride([]string{"T4_or_equivalent"}), providers.NewRegistry(
		scriptedProvider{
			name: "modal",
			launch: func(spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
				return providers.ProviderRun{}, errors.New("rpc error: code = ResourceExhausted desc = Workspace has exceeded its spend limit")
			},
		},
		scriptedProvider{
			name: "local_python",
			launch: func(spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
				return providers.ProviderRun{
					ProviderRunID: "local-" + spec.RunID,
					Status:        "running",
					Metadata: map[string]any{
						"provider": "local_python",
					},
				}, nil
			},
		},
	))

	result, err := service.Dispatch(context.Background(), DispatchRequest{Limit: 5})
	if err != nil {
		t.Fatalf("Dispatch returned error: %v", err)
	}
	if result.Dispatched != 1 || result.Blocked != 0 || result.FallbackLaunches != 1 {
		t.Fatalf("unexpected dispatch result: %+v", result)
	}
	if len(store.applySyncCalls) != 1 {
		t.Fatalf("expected original modal run failure to be persisted, got %d sync writes", len(store.applySyncCalls))
	}
	if len(store.runsByExperiment) != 1 {
		t.Fatalf("expected experiment runs to be created, got %d experiments", len(store.runsByExperiment))
	}
	for _, runs := range store.runsByExperiment {
		if len(runs) != 2 {
			t.Fatalf("expected original and fallback child runs, got %d", len(runs))
		}
		if runs[0].ParentRunID == nil {
			t.Fatalf("expected fallback run to be parent-linked, got %+v", runs[0])
		}
	}
}

func TestLaunchReviewedWorkspaceUsesReviewedRootAndPersistsGitArtifacts(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}

	ctx := context.Background()
	workspaceRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspaceRoot, "run_reproduction.py"), []byte("print('ok')\n"), 0o644); err != nil {
		t.Fatalf("write reproduction script: %v", err)
	}
	gitCmd := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, git, args...)
		cmd.Dir = workspaceRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, strings.TrimSpace(string(out)))
		}
		return strings.TrimSpace(string(out))
	}
	gitCmd("init", "-q")
	gitCmd("checkout", "-q", "-B", "main")
	gitCmd("config", "user.name", "AutoLab Test")
	gitCmd("config", "user.email", "test@autolab.local")
	gitCmd("add", "-A")
	gitCmd("commit", "-q", "-m", "ready")
	sha := gitCmd("rev-parse", "HEAD")

	compute := map[string]any{
		"execution_mode": "local_python",
		"cpu":            2,
		"memory_mib":     4096,
		"budget_cents":   1200,
		"command":        []string{"python", "run_reproduction.py"},
	}
	candidate := testDispatchCandidate("proposal-reviewed", "thread-reviewed", "Reviewed proposal", compute)
	specJSON, _ := json.Marshal(map[string]any{
		"proposal_id":       candidate.ProposalID,
		"thread_id":         candidate.ThreadID,
		"title":             candidate.ProposalTitle,
		"summary":           candidate.ProposalSummary,
		"hypothesis":        candidate.Hypothesis,
		"execution_plan":    rawJSONToAny(candidate.ExecutionPlanJSON),
		"evaluation_plan":   rawJSONToAny(candidate.EvaluationPlanJSON),
		"compute_estimate":  rawJSONToAny(candidate.ComputeEstimateJSON),
		"risk_assessment":   rawJSONToAny(candidate.RiskAssessmentJSON),
		"approved_by":       candidate.ApprovedBy,
		"backlog_kind":      "primary",
		"backlog_item_id":   "",
		"backlog_title":     "",
		"backlog_objective": "",
	})
	store := newFakeEngineerStore(nil)
	store.experiments["experiment-reviewed"] = research.Experiment{
		ID:           "experiment-reviewed",
		ProposalID:   candidate.ProposalID,
		ThreadID:     candidate.ThreadID,
		Name:         candidate.ProposalTitle,
		Objective:    candidate.Hypothesis,
		TemplateName: reviewedWorkspaceTemplateName,
		SpecJSON:     specJSON,
	}

	var launched providers.MaterializedRunSpec
	service := newTestEngineerService(t, store, testLocalCapabilityOverride(nil), providers.NewRegistry(scriptedProvider{
		name: "local_python",
		launch: func(spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
			launched = spec
			return providers.ProviderRun{
				ProviderRunID: "local-reviewed",
				Status:        "running",
				Metadata:      map[string]any{"provider": "local_python"},
			}, nil
		},
	}))

	result, err := service.LaunchReviewedWorkspace(ctx, ReviewedWorkspaceLaunchInput{
		ExperimentID:    "experiment-reviewed",
		ProposalID:      candidate.ProposalID,
		ThreadID:        candidate.ThreadID,
		AuthoringRunID:  "authoring-run-1",
		SessionID:       "session-1",
		WorkspaceRoot:   workspaceRoot,
		ReviewedGitSHA:  sha,
		IterationNumber: 1,
		ReviewID:        "review-1",
		Verdict:         "launch_full",
		Summary:         "ready",
	})
	if err != nil {
		t.Fatalf("LaunchReviewedWorkspace returned error: %v", err)
	}
	if result.Run.ProviderRunID != "local-reviewed" || result.Run.ParentRunID == nil || *result.Run.ParentRunID != "authoring-run-1" {
		t.Fatalf("unexpected launched run: %+v", result.Run)
	}
	if launched.WorkspacePath != workspaceRoot || strings.Join(launched.Command, " ") != "python run_reproduction.py" {
		t.Fatalf("unexpected provider spec: %+v", launched)
	}
	if launched.Spec["reviewed_git_sha"] != sha || launched.Spec["reviewed_workspace"] != true {
		t.Fatalf("provider spec missing reviewed metadata: %+v", launched.Spec)
	}

	seen := make(map[string]bool)
	for _, artifact := range store.artifacts {
		seen[artifact.ArtifactKind] = true
	}
	for _, kind := range []string{"workspace_manifest", "git_log", "git_format_patch"} {
		if !seen[kind] {
			t.Fatalf("expected artifact kind %q, got %+v", kind, store.artifacts)
		}
	}
}

func TestSyncInvokesPostRunCriticForReviewedWorkspaceRun(t *testing.T) {
	parentRunID := "authoring-run-1"
	gitSHA := "abc1234"
	iteration := 2
	store := newFakeEngineerStore(nil)
	store.syncCandidates = []research.EngineerSyncCandidate{{
		ExperimentID:         "experiment-1",
		ExperimentName:       "Reviewed experiment",
		ProposalID:           "proposal-1",
		ThreadID:             "thread-1",
		RunID:                "full-run-1",
		ParentRunID:          &parentRunID,
		ProviderName:         "modal",
		ProviderRunID:        "provider-run-1",
		Status:               "running",
		WorkspaceURI:         "file:///tmp/reviewed-workspace",
		GitSHA:               &gitSHA,
		Iteration:            &iteration,
		ProviderMetadataJSON: json.RawMessage(`{"reviewed_workspace":true}`),
	}}

	provider := scriptedProvider{
		name: "modal",
		getRun: func(string) (providers.ProviderRunStatus, error) {
			return providers.ProviderRunStatus{
				ProviderRunID:    "provider-run-1",
				Status:           "succeeded",
				Metrics:          map[string]any{"accuracy": 0.91},
				CostCents:        123,
				CostSource:       "modal_resource_estimate",
				CostObservedAt:   timePointer(time.Now().UTC()),
				ProviderState:    "succeeded",
				ProviderObserved: timePointer(time.Now().UTC()),
				Summary:          "full run completed",
				LogPayload:       map[string]any{"stdout_tail": "ok"},
				FailureSummary:   "",
				ProviderMetadata: map[string]any{
					"provider_status": "done",
				},
			}, nil
		},
	}
	var callbackInput PostRunCriticInput
	callbacks := 0
	service := NewService(nil, store, providers.NewRegistry(provider), nil, ServiceConfig{DefaultProvider: "modal"}).
		WithPostRunCritic(func(_ context.Context, input PostRunCriticInput) error {
			callbacks++
			callbackInput = input
			return nil
		})

	result, err := service.Sync(context.Background(), SyncRequest{Limit: 1})
	if err != nil {
		t.Fatalf("Sync returned error: %v", err)
	}
	if result.Succeeded != 1 || len(store.applySyncCalls) != 1 {
		t.Fatalf("unexpected sync result=%+v apply=%+v", result, store.applySyncCalls)
	}
	if callbacks != 1 {
		t.Fatalf("expected one post-run callback, got %d", callbacks)
	}
	if store.applySyncCalls[0].CostSource != "modal_resource_estimate" || store.applySyncCalls[0].ProviderObservedState != "succeeded" {
		t.Fatalf("expected cost/provider state sync fields, got %+v", store.applySyncCalls[0])
	}
	if callbackInput.RunID != "full-run-1" || callbackInput.ParentRunID != parentRunID || callbackInput.GitSHA != gitSHA || callbackInput.IterationNumber != iteration {
		t.Fatalf("unexpected callback input: %+v", callbackInput)
	}
	if !strings.Contains(string(callbackInput.MetricsJSON), "accuracy") || !strings.Contains(string(callbackInput.ProviderMetadataJSON), "reviewed_workspace") {
		t.Fatalf("callback input missing metrics/metadata: %+v", callbackInput)
	}
}

func TestSyncSkipsPostRunCriticForNonReviewedRuns(t *testing.T) {
	iteration := 1
	store := newFakeEngineerStore(nil)
	store.syncCandidates = []research.EngineerSyncCandidate{{
		ExperimentID:         "experiment-1",
		ExperimentName:       "Regular experiment",
		ProposalID:           "proposal-1",
		ThreadID:             "thread-1",
		RunID:                "run-1",
		ProviderName:         "modal",
		ProviderRunID:        "provider-run-1",
		Status:               "running",
		Iteration:            &iteration,
		ProviderMetadataJSON: json.RawMessage(`{"reviewed_workspace":false}`),
	}}
	provider := scriptedProvider{
		name: "modal",
		getRun: func(string) (providers.ProviderRunStatus, error) {
			return providers.ProviderRunStatus{ProviderRunID: "provider-run-1", Status: "succeeded", Metrics: map[string]any{}}, nil
		},
	}
	callbacks := 0
	service := NewService(nil, store, providers.NewRegistry(provider), nil, ServiceConfig{DefaultProvider: "modal"}).
		WithPostRunCritic(func(context.Context, PostRunCriticInput) error {
			callbacks++
			return nil
		})

	if _, err := service.Sync(context.Background(), SyncRequest{Limit: 1}); err != nil {
		t.Fatalf("Sync returned error: %v", err)
	}
	if callbacks != 0 {
		t.Fatalf("expected no post-run callback, got %d", callbacks)
	}
}

func TestSyncInvokesPostRunCriticForExpiredReviewedWorkspaceRun(t *testing.T) {
	parentRunID := "authoring-run-1"
	gitSHA := "abc1234"
	iteration := 1
	store := newFakeEngineerStore(nil)
	store.syncCandidates = []research.EngineerSyncCandidate{{
		ExperimentID:         "experiment-1",
		ExperimentName:       "Reviewed experiment",
		ProposalID:           "proposal-1",
		ThreadID:             "thread-1",
		RunID:                "full-run-1",
		ParentRunID:          &parentRunID,
		ProviderName:         "modal",
		ProviderRunID:        "provider-run-1",
		Status:               "running",
		WorkspaceURI:         "file:///tmp/reviewed-workspace",
		GitSHA:               &gitSHA,
		Iteration:            &iteration,
		ProviderMetadataJSON: json.RawMessage(`{"reviewed_workspace":true}`),
	}}
	provider := scriptedProvider{
		name: "modal",
		getRun: func(string) (providers.ProviderRunStatus, error) {
			return providers.ProviderRunStatus{}, providers.ErrProviderRunNotFound
		},
	}
	var callbackInput PostRunCriticInput
	callbacks := 0
	service := NewService(nil, store, providers.NewRegistry(provider), nil, ServiceConfig{DefaultProvider: "modal"}).
		WithPostRunCritic(func(_ context.Context, input PostRunCriticInput) error {
			callbacks++
			callbackInput = input
			return nil
		})

	result, err := service.Sync(context.Background(), SyncRequest{Limit: 1})
	if err != nil {
		t.Fatalf("Sync returned error: %v", err)
	}
	if result.Failed != 1 || len(store.applySyncCalls) != 1 {
		t.Fatalf("unexpected sync result=%+v apply=%+v", result, store.applySyncCalls)
	}
	if callbacks != 1 {
		t.Fatalf("expected one post-run callback, got %d", callbacks)
	}
	if callbackInput.Status != "failed" || callbackInput.FailureClass != "provider_run_expired" || callbackInput.FailureStage != "sync" {
		t.Fatalf("unexpected expired-run callback input: %+v", callbackInput)
	}
}

func TestCancelMarksExpiredProviderRunRecoverable(t *testing.T) {
	store := newFakeEngineerStore(nil)
	experiment := research.Experiment{
		ID:           "experiment-1",
		ProposalID:   "proposal-1",
		ThreadID:     "thread-1",
		Name:         "Expired modal run",
		Status:       "running",
		TemplateName: "paper_reproduction_v1",
	}
	store.experiments[experiment.ID] = experiment
	store.runsByExperiment[experiment.ID] = []research.ExperimentRun{{
		ID:            "run-1",
		ExperimentID:  experiment.ID,
		ProviderName:  "modal",
		ProviderRunID: "sb-expired",
		Status:        "running",
		WorkspaceURI:  "file:///tmp/expired-modal",
	}}
	provider := scriptedProvider{
		name: "modal",
		cancel: func(providerRunID string) error {
			if providerRunID != "sb-expired" {
				t.Fatalf("unexpected provider run id %q", providerRunID)
			}
			return providers.ErrProviderRunNotFound
		},
	}
	service := NewService(nil, store, providers.NewRegistry(provider), nil, ServiceConfig{DefaultProvider: "modal"})

	if err := service.Cancel(context.Background(), experiment.ID); err != nil {
		t.Fatalf("Cancel returned error: %v", err)
	}
	if len(store.applySyncCalls) != 1 {
		t.Fatalf("expected one sync update, got %d", len(store.applySyncCalls))
	}
	call := store.applySyncCalls[0]
	if call.Status != "failed" || call.FailureClass != "provider_run_expired" || call.FailureStage != "cancel" || !call.Retryable {
		t.Fatalf("unexpected cancel sync params: %+v", call)
	}
	if call.ProviderObservedState != "not_found" || call.ProviderObservedAt == nil || call.ProviderLastError == "" {
		t.Fatalf("expected provider not_found observation, got %+v", call)
	}
}

func testLocalValidationConfig(gpuClasses []string) (ServiceConfig, LocalCapabilityProfile) {
	maxCPU := 16.0
	maxMemory := 65536
	maxRuntime := 6 * time.Hour
	maxBudget := int64(20000)
	config := ServiceConfig{
		DefaultModalBaseImage:        "python:3.11-slim",
		DefaultNetworkPolicy:         NetworkPolicyRestricted,
		LocalPromotionMaxRuntime:     30 * time.Minute,
		LocalPromotionMaxBudgetCents: 2500,
		LocalCapabilityOverride: LocalCapabilityOverride{
			AutoDetect:     false,
			AutoDetectSet:  true,
			MaxCPU:         &maxCPU,
			MaxMemoryMiB:   &maxMemory,
			GPUClasses:     gpuClasses,
			GPUClassesSet:  true,
			MaxRuntime:     &maxRuntime,
			MaxBudgetCents: &maxBudget,
		},
	}
	return config, buildLocalCapabilityProfile(config)
}

func testLocalCapabilityOverride(gpuClasses []string) LocalCapabilityOverride {
	maxCPU := 16.0
	maxMemory := 65536
	maxRuntime := 6 * time.Hour
	maxBudget := int64(20000)
	return LocalCapabilityOverride{
		AutoDetect:     false,
		AutoDetectSet:  true,
		MaxCPU:         &maxCPU,
		MaxMemoryMiB:   &maxMemory,
		GPUClasses:     gpuClasses,
		GPUClassesSet:  true,
		MaxRuntime:     &maxRuntime,
		MaxBudgetCents: &maxBudget,
	}
}

func newTestEngineerService(t *testing.T, store researchStore, capabilityOverride LocalCapabilityOverride, registry *providers.Registry) *Service {
	t.Helper()

	workspaceRoot := t.TempDir()
	artifactStore := storage.NewLocalStore(filepath.Join(workspaceRoot, "artifacts"))
	return &Service{
		logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		research:  store,
		providers: registry,
		storage:   artifactStore,
		config: ServiceConfig{
			WorkspacesDir:                filepath.Join(workspaceRoot, "workspaces"),
			DefaultProvider:              ExecutionModeModal,
			DefaultModalBaseImage:        "python:3.11-slim",
			DefaultNetworkPolicy:         NetworkPolicyRestricted,
			LocalExecTimeout:             45 * time.Minute,
			LocalPromotionMaxRuntime:     30 * time.Minute,
			LocalPromotionMaxBudgetCents: 2500,
			LocalCapabilityOverride:      capabilityOverride,
		},
		localCapability: buildLocalCapabilityProfile(ServiceConfig{
			DefaultModalBaseImage:        "python:3.11-slim",
			DefaultNetworkPolicy:         NetworkPolicyRestricted,
			LocalExecTimeout:             45 * time.Minute,
			LocalPromotionMaxRuntime:     30 * time.Minute,
			LocalPromotionMaxBudgetCents: 2500,
			LocalCapabilityOverride:      capabilityOverride,
		}),
	}
}

func testDispatchCandidate(proposalID, threadID, title string, compute map[string]any) research.EngineerDispatchCandidate {
	computeJSON, _ := json.Marshal(compute)
	return research.EngineerDispatchCandidate{
		ProposalID:          proposalID,
		ThreadID:            threadID,
		ProposalTitle:       title,
		ProposalSummary:     title + " summary",
		Hypothesis:          title + " hypothesis",
		ExecutionPlanJSON:   json.RawMessage(`{"steps":[]}`),
		EvaluationPlanJSON:  json.RawMessage(`{"checks":[]}`),
		ComputeEstimateJSON: computeJSON,
		RiskAssessmentJSON:  json.RawMessage(`{"risks":[]}`),
		ApprovedBy:          "tester",
	}
}

type scriptedProvider struct {
	name   string
	launch func(providers.MaterializedRunSpec) (providers.ProviderRun, error)
	getRun func(string) (providers.ProviderRunStatus, error)
	cancel func(string) error
}

func (p scriptedProvider) Name() string {
	return p.name
}

func (p scriptedProvider) Capabilities() providers.ProviderCapabilities {
	return providers.ProviderCapabilities{
		SupportsLocalWorkspaces: true,
		SupportsRemoteExecution: true,
	}
}

func (p scriptedProvider) LaunchRun(_ context.Context, spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
	if p.launch == nil {
		return providers.ProviderRun{}, fmt.Errorf("launch not configured")
	}
	return p.launch(spec)
}

func (p scriptedProvider) GetRun(_ context.Context, providerRunID string) (providers.ProviderRunStatus, error) {
	if p.getRun != nil {
		return p.getRun(providerRunID)
	}
	return providers.ProviderRunStatus{}, nil
}

func (p scriptedProvider) CancelRun(_ context.Context, providerRunID string) error {
	if p.cancel != nil {
		return p.cancel(providerRunID)
	}
	return nil
}

func (p scriptedProvider) PauseRun(_ context.Context, _ string) error {
	return providers.ErrPauseUnsupported
}

type fakeEngineerStore struct {
	dispatchCandidates []research.EngineerDispatchCandidate
	syncCandidates     []research.EngineerSyncCandidate
	experiments        map[string]research.Experiment
	experimentByKey    map[string]string
	runsByExperiment   map[string][]research.ExperimentRun
	applySyncCalls     []research.ApplyExperimentRunSyncParams
	artifacts          []research.UpsertArtifactParams
	nextExperimentID   int
	nextRunID          int
}

func newFakeEngineerStore(candidates []research.EngineerDispatchCandidate) *fakeEngineerStore {
	return &fakeEngineerStore{
		dispatchCandidates: append([]research.EngineerDispatchCandidate(nil), candidates...),
		experiments:        make(map[string]research.Experiment),
		experimentByKey:    make(map[string]string),
		runsByExperiment:   make(map[string][]research.ExperimentRun),
	}
}

func (s *fakeEngineerStore) ListEngineerDispatchCandidates(_ context.Context, _ int) ([]research.EngineerDispatchCandidate, error) {
	return append([]research.EngineerDispatchCandidate(nil), s.dispatchCandidates...), nil
}

func (s *fakeEngineerStore) ListEngineerSyncCandidates(_ context.Context, _ int) ([]research.EngineerSyncCandidate, error) {
	return append([]research.EngineerSyncCandidate(nil), s.syncCandidates...), nil
}

func (s *fakeEngineerStore) ApplyExperimentRunSync(_ context.Context, params research.ApplyExperimentRunSyncParams) error {
	s.applySyncCalls = append(s.applySyncCalls, params)
	runs := s.runsByExperiment[params.ExperimentID]
	for i := range runs {
		if runs[i].ID != params.RunID {
			continue
		}
		runs[i].Status = params.Status
		runs[i].FailureSummary = params.FailureSummary
		runs[i].FailureClass = params.FailureClass
		runs[i].FailureStage = params.FailureStage
		runs[i].Retryable = params.Retryable
		runs[i].RecommendedOperatorAction = params.RecommendedOperatorAction
	}
	s.runsByExperiment[params.ExperimentID] = runs
	return nil
}

func (s *fakeEngineerStore) GetExperimentDetail(_ context.Context, experimentID string) (research.ExperimentDetail, error) {
	experiment, ok := s.experiments[experimentID]
	if !ok {
		return research.ExperimentDetail{}, fmt.Errorf("experiment %s not found", experimentID)
	}
	runs := s.runsByExperiment[experimentID]
	detailRuns := make([]research.ExperimentRunDetail, 0, len(runs))
	for _, run := range runs {
		detailRuns = append(detailRuns, research.ExperimentRunDetail{
			ID:                        run.ID,
			ParentRunID:               run.ParentRunID,
			ProviderName:              run.ProviderName,
			ProviderRunID:             run.ProviderRunID,
			Status:                    run.Status,
			WorkspaceURI:              run.WorkspaceURI,
			FailureSummary:            run.FailureSummary,
			FailureClass:              run.FailureClass,
			FailureStage:              run.FailureStage,
			Retryable:                 run.Retryable,
			RecommendedOperatorAction: run.RecommendedOperatorAction,
		})
	}
	return research.ExperimentDetail{
		Experiment: experiment,
		Runs:       detailRuns,
	}, nil
}

func (s *fakeEngineerStore) EnsureExperiment(_ context.Context, params research.EnsureExperimentParams) (research.Experiment, bool, error) {
	key := params.ProposalID + ":" + derefString(params.BacklogItemID)
	if experimentID, ok := s.experimentByKey[key]; ok {
		return s.experiments[experimentID], false, nil
	}
	s.nextExperimentID++
	experiment := research.Experiment{
		ID:                 fmt.Sprintf("experiment-%d", s.nextExperimentID),
		ProposalID:         params.ProposalID,
		ThreadID:           params.ThreadID,
		BacklogItemID:      params.BacklogItemID,
		ParentExperimentID: params.ParentExperimentID,
		ExperimentKind:     params.ExperimentKind,
		Name:               params.Name,
		Objective:          params.Objective,
		TemplateName:       params.TemplateName,
		Status:             params.Status,
		BudgetCents:        params.BudgetCents,
		SpecJSON:           params.SpecJSON,
	}
	s.experimentByKey[key] = experiment.ID
	s.experiments[experiment.ID] = experiment
	return experiment, true, nil
}

func (s *fakeEngineerStore) CreateExperimentRun(_ context.Context, params research.CreateExperimentRunParams) (research.ExperimentRun, error) {
	s.nextRunID++
	run := research.ExperimentRun{
		ID:            fmt.Sprintf("run-%d", s.nextRunID),
		ExperimentID:  params.ExperimentID,
		ParentRunID:   params.ParentRunID,
		ProviderName:  params.ProviderName,
		ProviderRunID: params.ProviderRunID,
		Status:        params.RunStatus,
		WorkspaceURI:  params.WorkspaceURI,
	}
	s.runsByExperiment[params.ExperimentID] = append([]research.ExperimentRun{run}, s.runsByExperiment[params.ExperimentID]...)
	return run, nil
}

func (s *fakeEngineerStore) UpdateExperimentRunLaunch(_ context.Context, params research.UpdateExperimentRunLaunchParams) error {
	runs := s.runsByExperiment[params.ExperimentID]
	for i := range runs {
		if runs[i].ID != params.RunID {
			continue
		}
		runs[i].ProviderRunID = params.ProviderRunID
		runs[i].Status = params.Status
		runs[i].WorkspaceURI = params.WorkspaceURI
	}
	s.runsByExperiment[params.ExperimentID] = runs
	return nil
}

func (s *fakeEngineerStore) SetExperimentRunGitMetadata(_ context.Context, runID, gitSHA string, iteration int) error {
	for experimentID, runs := range s.runsByExperiment {
		for i := range runs {
			if runs[i].ID != runID {
				continue
			}
			runs[i].GitSHA = &gitSHA
			runs[i].Iteration = &iteration
		}
		s.runsByExperiment[experimentID] = runs
	}
	return nil
}

func (s *fakeEngineerStore) UpsertArtifact(_ context.Context, params research.UpsertArtifactParams) error {
	s.artifacts = append(s.artifacts, params)
	return nil
}

func (s *fakeEngineerStore) InsertDiscoveryEntry(context.Context, research.InsertDiscoveryEntryParams) error {
	return nil
}
