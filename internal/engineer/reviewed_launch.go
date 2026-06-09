package engineer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

const reviewedWorkspaceTemplateName = "engineer2_reviewed_workspace"

type ReviewedWorkspaceLaunchInput struct {
	ExperimentID     string
	ProposalID       string
	ThreadID         string
	AuthoringRunID   string
	SessionID        string
	WorkspaceRoot    string
	ReviewedGitSHA   string
	IterationNumber  int
	ReviewID         string
	WorkflowRunID    string
	Verdict          string
	Summary          string
	Confidence       float64
	NextSteps        []string
	ReadySummary     string
	ProviderName     string
	AdditionalFields map[string]any
}

type ReviewedWorkspaceLaunchResult struct {
	Run research.ExperimentRun `json:"run"`
}

func (s *Service) LaunchReviewedWorkspace(ctx context.Context, in ReviewedWorkspaceLaunchInput) (ReviewedWorkspaceLaunchResult, error) {
	if s == nil || s.research == nil {
		return ReviewedWorkspaceLaunchResult{}, fmt.Errorf("engineer service not configured")
	}
	if s.providers == nil {
		return ReviewedWorkspaceLaunchResult{}, fmt.Errorf("compute provider registry not configured")
	}
	if err := validateReviewedWorkspaceLaunchInput(in); err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}

	detail, err := s.research.GetExperimentDetail(ctx, strings.TrimSpace(in.ExperimentID))
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}
	if strings.TrimSpace(detail.Experiment.ID) == "" {
		return ReviewedWorkspaceLaunchResult{}, fmt.Errorf("experiment %s not found", in.ExperimentID)
	}
	candidate, err := engineerDispatchCandidateFromExperiment(detail.Experiment)
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, fmt.Errorf("build launch context from experiment spec: %w", err)
	}
	if strings.TrimSpace(candidate.ProposalID) == "" {
		candidate.ProposalID = strings.TrimSpace(in.ProposalID)
	}
	if strings.TrimSpace(candidate.ThreadID) == "" {
		candidate.ThreadID = strings.TrimSpace(in.ThreadID)
	}

	manifest := reviewedWorkspaceManifest()
	spec := buildAgentRunSpec(candidate, manifest, s.config)
	providerName := selectReviewedLaunchProvider(in, candidate, s.config)
	if providerName == "" {
		providerName = ExecutionModeLocalPython
	}
	spec.ExecutionMode = providerName
	spec.TemplateName = reviewedWorkspaceTemplateName
	spec.Command, err = selectReviewedLaunchCommand(in.WorkspaceRoot, candidate)
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}
	spec.ExpectedOutputs = append([]string(nil), manifest.ExpectedArtifacts...)

	validation := RunSpecValidationResult{
		Original: spec,
		Resolved: spec,
		Warnings: []string{"reviewed_workspace_launch_bypasses_template_materialization"},
	}
	specMap, err := reviewedLaunchSpecMap(candidate, detail.Experiment, in, validation)
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}

	runConfigJSON, datasetRefsJSON, err := reviewedLaunchRunJSON(in, validation, spec)
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}
	run, err := s.research.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:         detail.Experiment.ID,
		ParentRunID:          nullableParentRun(strings.TrimSpace(in.AuthoringRunID)),
		ProviderName:         providerName,
		RunStatus:            "queued",
		CodeRef:              strings.TrimSpace(in.ReviewedGitSHA),
		DatasetRefsJSON:      datasetRefsJSON,
		EnvironmentRef:       providerName,
		Seed:                 42,
		RunConfigJSON:        runConfigJSON,
		WorkspaceURI:         storage.FileURIFromPath(strings.TrimSpace(in.WorkspaceRoot)),
		ProviderMetadataJSON: json.RawMessage(`{"launch_phase":"pre_launch","reviewed_workspace":true}`),
	})
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}

	workspace := reviewedMaterializedWorkspace(run, detail.Experiment, candidate, in, validation, spec, runConfigJSON, datasetRefsJSON)
	if err := s.persistWorkspaceManifest(ctx, run.ID, workspace); err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}
	if err := s.persistReviewedGitArtifacts(ctx, run.ID, in); err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}
	if err := s.research.SetExperimentRunGitMetadata(ctx, run.ID, strings.TrimSpace(in.ReviewedGitSHA), in.IterationNumber); err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}

	preLaunchMetadataJSON, err := runProviderMetadataJSON(validation, reviewedLaunchMetadata(in, map[string]any{"launch_phase": "pre_launch"}))
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}
	if err := s.research.UpdateExperimentRunLaunch(ctx, research.UpdateExperimentRunLaunchParams{
		ExperimentID:         detail.Experiment.ID,
		RunID:                run.ID,
		Status:               "queued",
		CodeRef:              strings.TrimSpace(in.ReviewedGitSHA),
		DatasetRefsJSON:      datasetRefsJSON,
		EnvironmentRef:       providerName,
		Seed:                 42,
		RunConfigJSON:        runConfigJSON,
		WorkspaceURI:         workspace.URI,
		ProviderMetadataJSON: preLaunchMetadataJSON,
	}); err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}

	provider, err := s.providers.Get(providerName)
	if err != nil {
		if failureErr := s.recordRunFailure(ctx, detail.Experiment.ID, run.ID, validation, err.Error(), reviewedLaunchMetadata(in, map[string]any{
			"launch_phase": "provider_lookup_failed",
			"error":        err.Error(),
		}), "fix_provider_configuration_or_retry"); failureErr != nil {
			return ReviewedWorkspaceLaunchResult{}, failureErr
		}
		return ReviewedWorkspaceLaunchResult{}, fmt.Errorf("lookup reviewed workspace provider %q: %w", providerName, err)
	}

	providerRun, err := provider.LaunchRun(ctx, buildProviderRunSpec(detail.Experiment.ID, candidate, workspace, validation, specMap))
	if err != nil {
		if failureErr := s.recordRunFailure(ctx, detail.Experiment.ID, run.ID, validation, err.Error(), reviewedLaunchMetadata(in, map[string]any{
			"launch_phase": "provider_launch_failed",
			"error":        err.Error(),
		})); failureErr != nil {
			return ReviewedWorkspaceLaunchResult{}, failureErr
		}
		return ReviewedWorkspaceLaunchResult{}, &providerLaunchError{Provider: providerName, Err: err}
	}

	providerMetadataJSON, err := runProviderMetadataJSON(validation, reviewedLaunchMetadata(in, mergeMetadataMaps(
		map[string]any{"launch_phase": "launched"},
		providerRun.Metadata,
	)))
	if err != nil {
		return ReviewedWorkspaceLaunchResult{}, fmt.Errorf("marshal reviewed launch metadata: %w", err)
	}
	if err := s.research.UpdateExperimentRunLaunch(ctx, research.UpdateExperimentRunLaunchParams{
		ExperimentID:         detail.Experiment.ID,
		RunID:                run.ID,
		ProviderRunID:        providerRun.ProviderRunID,
		Status:               providerRun.Status,
		CodeRef:              strings.TrimSpace(in.ReviewedGitSHA),
		DatasetRefsJSON:      datasetRefsJSON,
		EnvironmentRef:       providerName,
		Seed:                 42,
		RunConfigJSON:        runConfigJSON,
		WorkspaceURI:         workspace.URI,
		CostSource:           stringFromMetadata(providerRun.Metadata, "cost_source"),
		ProviderMetadataJSON: providerMetadataJSON,
	}); err != nil {
		return ReviewedWorkspaceLaunchResult{}, err
	}
	run.ProviderRunID = providerRun.ProviderRunID
	run.Status = providerRun.Status
	run.WorkspaceURI = workspace.URI
	run.GitSHA = stringPtr(strings.TrimSpace(in.ReviewedGitSHA))
	run.Iteration = intPtr(in.IterationNumber)
	return ReviewedWorkspaceLaunchResult{Run: run}, nil
}

func validateReviewedWorkspaceLaunchInput(in ReviewedWorkspaceLaunchInput) error {
	switch {
	case strings.TrimSpace(in.ExperimentID) == "":
		return fmt.Errorf("experiment id is required")
	case strings.TrimSpace(in.ProposalID) == "":
		return fmt.Errorf("proposal id is required")
	case strings.TrimSpace(in.ThreadID) == "":
		return fmt.Errorf("thread id is required")
	case strings.TrimSpace(in.WorkspaceRoot) == "":
		return fmt.Errorf("workspace root is required")
	case strings.TrimSpace(in.ReviewedGitSHA) == "":
		return fmt.Errorf("reviewed git sha is required")
	case in.IterationNumber <= 0:
		return fmt.Errorf("iteration number must be positive")
	default:
		return nil
	}
}

func reviewedWorkspaceManifest() TemplateManifest {
	return TemplateManifest{
		Name:               reviewedWorkspaceTemplateName,
		Version:            "v1",
		Entrypoint:         "run_reproduction.py",
		DefaultTimeout:     "45m",
		DefaultBudgetCents: 2500,
		ExpectedArtifacts:  []string{"outputs/run_summary.json", "outputs/metrics.json", "outputs/report.md", "outputs/artifacts_manifest.json"},
		SupportsLocal:      true,
		SupportsModal:      true,
	}
}

func selectReviewedLaunchProvider(in ReviewedWorkspaceLaunchInput, candidate research.EngineerDispatchCandidate, cfg ServiceConfig) string {
	if provider := strings.ToLower(strings.TrimSpace(in.ProviderName)); provider != "" {
		return provider
	}
	estimate := parseComputeEstimate(candidate.ComputeEstimateJSON)
	if mode := strings.ToLower(strings.TrimSpace(estimate.ExecutionMode)); mode != "" && mode != ExecutionModeAuto {
		return mode
	}
	if hint := strings.ToLower(strings.TrimSpace(estimate.ProviderHint)); hint != "" && hint != ExecutionModeAuto {
		return hint
	}
	return strings.ToLower(strings.TrimSpace(cfg.DefaultProvider))
}

func selectReviewedLaunchCommand(workspaceRoot string, candidate research.EngineerDispatchCandidate) ([]string, error) {
	estimate := parseComputeEstimate(candidate.ComputeEstimateJSON)
	if len(estimate.Command) > 0 {
		return append([]string(nil), estimate.Command...), nil
	}
	for _, name := range []string{"run_reproduction.py", "main.py"} {
		path := filepath.Join(strings.TrimSpace(workspaceRoot), name)
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return []string{"python", name}, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("inspect reviewed launch command %s: %w", path, err)
		}
	}
	return nil, fmt.Errorf("reviewed workspace launch requires compute_estimate.command, run_reproduction.py, or main.py in %s", strings.TrimSpace(workspaceRoot))
}

func reviewedLaunchRunJSON(in ReviewedWorkspaceLaunchInput, validation RunSpecValidationResult, spec RunSpec) (json.RawMessage, json.RawMessage, error) {
	runConfig, err := json.Marshal(map[string]any{
		"provider_name":       spec.ExecutionMode,
		"template_name":       reviewedWorkspaceTemplateName,
		"template_version":    "v1",
		"command":             spec.Command,
		"timeout":             spec.Timeout,
		"budget_cents":        spec.BudgetCents,
		"workspace_uri":       storage.FileURIFromPath(strings.TrimSpace(in.WorkspaceRoot)),
		"reviewed_git_sha":    strings.TrimSpace(in.ReviewedGitSHA),
		"iteration":           in.IterationNumber,
		"authoring_run_id":    strings.TrimSpace(in.AuthoringRunID),
		"critic_review_id":    strings.TrimSpace(in.ReviewID),
		"critic_workflow_run": strings.TrimSpace(in.WorkflowRunID),
		"run_spec": map[string]any{
			"original": validation.Original,
			"resolved": validation.Resolved,
			"warnings": validation.Warnings,
		},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal reviewed run config: %w", err)
	}
	datasetRefs, err := json.Marshal([]string{"reviewed-engineer-workspace"})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal reviewed dataset refs: %w", err)
	}
	return runConfig, datasetRefs, nil
}

func reviewedLaunchSpecMap(candidate research.EngineerDispatchCandidate, experiment research.Experiment, in ReviewedWorkspaceLaunchInput, validation RunSpecValidationResult) (map[string]any, error) {
	return map[string]any{
		"proposal_id":        firstNonEmpty(candidate.ProposalID, in.ProposalID),
		"thread_id":          firstNonEmpty(candidate.ThreadID, in.ThreadID),
		"title":              experimentTitle(candidate),
		"summary":            candidate.ProposalSummary,
		"hypothesis":         experimentObjective(candidate),
		"execution_plan":     rawJSONToAny(candidate.ExecutionPlanJSON),
		"evaluation_plan":    rawJSONToAny(candidate.EvaluationPlanJSON),
		"compute_estimate":   rawJSONToAny(candidate.ComputeEstimateJSON),
		"risk_assessment":    rawJSONToAny(candidate.RiskAssessmentJSON),
		"experiment_id":      experiment.ID,
		"workspace_root":     strings.TrimSpace(in.WorkspaceRoot),
		"reviewed_git_sha":   strings.TrimSpace(in.ReviewedGitSHA),
		"iteration_number":   in.IterationNumber,
		"critic_review_id":   strings.TrimSpace(in.ReviewID),
		"engineer_session":   strings.TrimSpace(in.SessionID),
		"authoring_run_id":   strings.TrimSpace(in.AuthoringRunID),
		"reviewed_workspace": true,
		"run_spec": map[string]any{
			"original": validation.Original,
			"resolved": validation.Resolved,
			"warnings": validation.Warnings,
		},
	}, nil
}

func reviewedMaterializedWorkspace(run research.ExperimentRun, experiment research.Experiment, candidate research.EngineerDispatchCandidate, in ReviewedWorkspaceLaunchInput, validation RunSpecValidationResult, spec RunSpec, runConfigJSON, datasetRefsJSON json.RawMessage) MaterializedWorkspace {
	environment := map[string]string{
		"AUTOLAB_RUN_ID":              run.ID,
		"AUTOLAB_EXPERIMENT_ID":       experiment.ID,
		"AUTOLAB_PROPOSAL_ID":         firstNonEmpty(candidate.ProposalID, in.ProposalID),
		"AUTOLAB_THREAD_ID":           firstNonEmpty(candidate.ThreadID, in.ThreadID),
		"AUTOLAB_PROVIDER":            spec.ExecutionMode,
		"AUTOLAB_REVIEWED_GIT_SHA":    strings.TrimSpace(in.ReviewedGitSHA),
		"AUTOLAB_ENGINEER_SESSION_ID": strings.TrimSpace(in.SessionID),
		"AUTOLAB_ENGINEER_ITERATION":  fmt.Sprintf("%d", in.IterationNumber),
		"AUTOLAB_CRITIC_REVIEW_ID":    strings.TrimSpace(in.ReviewID),
	}
	for key, value := range spec.EntrypointEnv {
		environment[key] = value
	}

	manifest := WorkspaceManifest{
		RunID:              run.ID,
		ExperimentID:       experiment.ID,
		ProposalID:         firstNonEmpty(candidate.ProposalID, in.ProposalID),
		ThreadID:           firstNonEmpty(candidate.ThreadID, in.ThreadID),
		TemplateName:       reviewedWorkspaceTemplateName,
		TemplateVersion:    "v1",
		CreatedAt:          time.Now().UTC(),
		Command:            append([]string(nil), spec.Command...),
		Environment:        environment,
		OriginalRunSpec:    validation.Original,
		ResolvedRunSpec:    validation.Resolved,
		ValidationWarnings: append([]string(nil), validation.Warnings...),
		SourceTemplateHash: map[string]string{},
	}
	manifestJSON, _ := json.MarshalIndent(manifest, "", "  ")
	return MaterializedWorkspace{
		Path:              strings.TrimSpace(in.WorkspaceRoot),
		URI:               storage.FileURIFromPath(strings.TrimSpace(in.WorkspaceRoot)),
		ManifestJSON:      manifestJSON,
		RunConfigJSON:     runConfigJSON,
		WorkspaceManifest: manifest,
		TemplateManifest:  reviewedWorkspaceManifest(),
		Command:           append([]string(nil), spec.Command...),
		Environment:       environment,
		CodeRef:           strings.TrimSpace(in.ReviewedGitSHA),
		EnvironmentRef:    spec.ExecutionMode,
		DatasetRefsJSON:   datasetRefsJSON,
		ResolvedRunSpec:   validation.Resolved,
	}
}

func reviewedLaunchMetadata(in ReviewedWorkspaceLaunchInput, values map[string]any) map[string]any {
	base := map[string]any{
		"reviewed_workspace":  true,
		"engineer_session_id": strings.TrimSpace(in.SessionID),
		"authoring_run_id":    strings.TrimSpace(in.AuthoringRunID),
		"reviewed_git_sha":    strings.TrimSpace(in.ReviewedGitSHA),
		"iteration":           in.IterationNumber,
		"critic_review_id":    strings.TrimSpace(in.ReviewID),
		"critic_workflow_run": strings.TrimSpace(in.WorkflowRunID),
		"critic_verdict":      strings.TrimSpace(in.Verdict),
		"critic_confidence":   in.Confidence,
		"critic_summary":      strings.TrimSpace(in.Summary),
		"critic_next_steps":   append([]string(nil), in.NextSteps...),
		"ready_summary":       strings.TrimSpace(in.ReadySummary),
	}
	for key, value := range in.AdditionalFields {
		base[key] = value
	}
	for key, value := range values {
		base[key] = value
	}
	return base
}

func (s *Service) persistReviewedGitArtifacts(ctx context.Context, runID string, in ReviewedWorkspaceLaunchInput) error {
	if s.storage == nil {
		return nil
	}

	workspaceRoot := strings.TrimSpace(in.WorkspaceRoot)
	readySHA := strings.TrimSpace(in.ReviewedGitSHA)
	logBody, patchBody, rangeLabel, err := reviewedGitArtifacts(ctx, workspaceRoot, readySHA, in.IterationNumber)
	if err != nil {
		return fmt.Errorf("build reviewed git artifacts: %w", err)
	}
	metadata := map[string]any{
		"workspace_root":   workspaceRoot,
		"reviewed_git_sha": readySHA,
		"iteration":        in.IterationNumber,
		"range":            rangeLabel,
	}
	if err := s.persistArtifactBytesWithKind(ctx, runID, "git_log", "git_log.txt", "text/plain", logBody, metadata); err != nil {
		return err
	}
	if err := s.persistArtifactBytesWithKind(ctx, runID, "git_format_patch", "git_format_patch.patch", "text/plain", patchBody, metadata); err != nil {
		return err
	}
	return nil
}

func reviewedGitArtifacts(ctx context.Context, workspaceRoot, readySHA string, iterationNumber int) ([]byte, []byte, string, error) {
	if iterationNumber > 1 {
		prevTag := fmt.Sprintf("iter-%d-ready", iterationNumber-1)
		if _, err := gitCombinedOutput(ctx, workspaceRoot, "rev-parse", "--verify", prevTag); err == nil {
			rangeLabel := prevTag + ".." + readySHA
			logBody, err := gitCombinedOutput(ctx, workspaceRoot, "log", "--stat", "--decorate", "--oneline", rangeLabel)
			if err != nil {
				return nil, nil, "", err
			}
			patchBody, err := gitCombinedOutput(ctx, workspaceRoot, "format-patch", "--stdout", rangeLabel)
			if err != nil {
				return nil, nil, "", err
			}
			return logBody, patchBody, rangeLabel, nil
		}
	}

	logBody, err := gitCombinedOutput(ctx, workspaceRoot, "log", "--stat", "--decorate", "--oneline", "--reverse", readySHA)
	if err != nil {
		return nil, nil, "", err
	}
	patchBody, err := gitCombinedOutput(ctx, workspaceRoot, "format-patch", "--stdout", "--root", readySHA)
	if err != nil {
		return nil, nil, "", err
	}
	return logBody, patchBody, "--root.." + readySHA, nil
}

func gitCombinedOutput(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = strings.TrimSpace(dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git %v: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func nullableParentRun(id string) *string {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	return stringPtr(strings.TrimSpace(id))
}

func intPtr(value int) *int {
	return &value
}

func stringPtr(value string) *string {
	return &value
}
