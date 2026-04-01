package engineer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

type Dispatcher interface {
	Dispatch(context.Context, DispatchRequest) (DispatchResult, error)
}

type Syncer interface {
	Sync(context.Context, SyncRequest) (SyncResult, error)
}

type Reader interface {
	GetExperiment(context.Context, string) (research.ExperimentDetail, error)
}

type Controller interface {
	Cancel(context.Context, string) error
	Pause(context.Context, string) error
	Rerun(context.Context, string) (research.ExperimentRunDetail, error)
}

type DispatchRequest struct {
	Limit int `json:"limit"`
}

type DispatchResult struct {
	Processed           int      `json:"processed"`
	Dispatched          int      `json:"dispatched"`
	ExistingExperiments int      `json:"existing_experiments"`
	ExperimentIDs       []string `json:"experiment_ids"`
	RunIDs              []string `json:"run_ids"`
}

type SyncRequest struct {
	Limit int `json:"limit"`
}

type SyncResult struct {
	Processed     int      `json:"processed"`
	Succeeded     int      `json:"succeeded"`
	Failed        int      `json:"failed"`
	Running       int      `json:"running"`
	Cancelled     int      `json:"cancelled"`
	ExperimentIDs []string `json:"experiment_ids"`
	RunIDs        []string `json:"run_ids"`
}

type Service struct {
	logger    *slog.Logger
	research  *research.Store
	providers *providers.Registry
	storage   *storage.LocalStore
	config    ServiceConfig
	refresher manifests.RefreshScheduler
	strategic strategic.Scheduler
	scheduler architect.Scheduler
	taste     taste.Scheduler
}

func NewService(
	logger *slog.Logger,
	researchStore *research.Store,
	providerRegistry *providers.Registry,
	artifactStore *storage.LocalStore,
	config ServiceConfig,
) *Service {
	if strings.TrimSpace(config.WorkspacesDir) == "" {
		config.WorkspacesDir = ".data/workspaces"
	}
	if config.LocalExecTimeout <= 0 {
		config.LocalExecTimeout = 45 * time.Minute
	}
	if config.LocalPromotionMaxRuntime <= 0 {
		config.LocalPromotionMaxRuntime = 30 * time.Minute
	}
	if config.LocalPromotionMaxBudgetCents <= 0 {
		config.LocalPromotionMaxBudgetCents = 2500
	}
	if strings.TrimSpace(config.DefaultProvider) == "" {
		config.DefaultProvider = "modal"
	}

	return &Service{
		logger:    logger,
		research:  researchStore,
		providers: providerRegistry,
		storage:   artifactStore,
		config:    config,
	}
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) WithStrategicScheduler(scheduler strategic.Scheduler) *Service {
	s.strategic = scheduler
	return s
}

func (s *Service) WithArchitectScheduler(scheduler architect.Scheduler) *Service {
	s.scheduler = scheduler
	return s
}

func (s *Service) WithTasteScheduler(scheduler taste.Scheduler) *Service {
	s.taste = scheduler
	return s
}

func (s *Service) Dispatch(ctx context.Context, req DispatchRequest) (DispatchResult, error) {
	if s.research == nil {
		return DispatchResult{}, fmt.Errorf("engineer service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	candidates, err := s.research.ListEngineerDispatchCandidates(ctx, limit)
	if err != nil {
		return DispatchResult{}, err
	}

	result := DispatchResult{
		Processed:     len(candidates),
		ExperimentIDs: make([]string, 0, len(candidates)),
		RunIDs:        make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		experimentID, runIDs, created, err := s.dispatchCandidate(ctx, candidate)
		if err != nil {
			return DispatchResult{}, err
		}
		if !created {
			result.ExistingExperiments++
			continue
		}

		result.Dispatched++
		result.ExperimentIDs = append(result.ExperimentIDs, experimentID)
		result.RunIDs = append(result.RunIDs, runIDs...)
		if s.refresher != nil {
			if err := s.refresher.ScheduleProposalAndThread(ctx, candidate.ProposalID, candidate.ThreadID, "engineer_dispatch_created_experiment_state"); err != nil {
				return DispatchResult{}, fmt.Errorf("schedule manifest refresh from engineer dispatch: %w", err)
			}
		}
	}

	return result, nil
}

func (s *Service) Sync(ctx context.Context, req SyncRequest) (SyncResult, error) {
	if s.research == nil {
		return SyncResult{}, fmt.Errorf("engineer service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 25
	}

	candidates, err := s.research.ListEngineerSyncCandidates(ctx, limit)
	if err != nil {
		return SyncResult{}, err
	}

	result := SyncResult{
		Processed:     len(candidates),
		ExperimentIDs: make([]string, 0, len(candidates)),
		RunIDs:        make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		provider, err := s.providers.Get(candidate.ProviderName)
		if err != nil {
			return SyncResult{}, err
		}

		status, err := provider.GetRun(ctx, candidate.ProviderRunID)
		if err != nil {
			return SyncResult{}, fmt.Errorf("get provider run status for %s: %w", candidate.RunID, err)
		}

		metricsJSON, err := json.Marshal(status.Metrics)
		if err != nil {
			return SyncResult{}, fmt.Errorf("marshal metrics: %w", err)
		}
		providerMetadataJSON, err := json.Marshal(status.ProviderMetadata)
		if err != nil {
			return SyncResult{}, fmt.Errorf("marshal provider metadata: %w", err)
		}
		failureClass, failureStage, retryable, recommendedAction := classifyExperimentFailure(status.Status, status.FailureSummary)

		if err := s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
			ExperimentID:              candidate.ExperimentID,
			RunID:                     candidate.RunID,
			Status:                    status.Status,
			MetricsJSON:               metricsJSON,
			CostCents:                 status.CostCents,
			StartedAt:                 status.StartedAt,
			FinishedAt:                status.FinishedAt,
			FailureSummary:            status.FailureSummary,
			FailureClass:              failureClass,
			FailureStage:              failureStage,
			Retryable:                 retryable,
			RecommendedOperatorAction: recommendedAction,
			ProviderMetadataJSON:      providerMetadataJSON,
		}); err != nil {
			return SyncResult{}, err
		}

		if isTerminalRunStatus(status.Status) {
			if err := s.persistRunOutputs(ctx, candidate, status, metricsJSON); err != nil {
				return SyncResult{}, err
			}
		}

		result.ExperimentIDs = append(result.ExperimentIDs, candidate.ExperimentID)
		result.RunIDs = append(result.RunIDs, candidate.RunID)

		switch status.Status {
		case "succeeded":
			result.Succeeded++
		case "failed", "timed_out":
			result.Failed++
		case "cancelled":
			result.Cancelled++
		default:
			result.Running++
		}

		if s.refresher != nil {
			if err := s.refresher.ScheduleProposalAndThread(ctx, candidate.ProposalID, candidate.ThreadID, "engineer_sync_updated_run_state"); err != nil {
				return SyncResult{}, fmt.Errorf("schedule manifest refresh from engineer sync: %w", err)
			}
		}
		if s.strategic != nil && isTerminalRunStatus(status.Status) {
			if err := s.strategic.ScheduleThreadReview(ctx, candidate.ThreadID, "experiment_transition"); err != nil {
				return SyncResult{}, fmt.Errorf("schedule strategic thread review from engineer sync: %w", err)
			}
		}
		if s.scheduler != nil && isTerminalRunStatus(status.Status) {
			if err := s.scheduler.ScheduleThreadPlan(ctx, candidate.ThreadID, "experiment_transition"); err != nil {
				return SyncResult{}, fmt.Errorf("schedule architect thread plan from engineer sync: %w", err)
			}
		}
		if s.taste != nil && isTerminalRunStatus(status.Status) {
			if err := s.taste.ScheduleRollupRefresh(ctx, taste.RollupRefreshRequest{
				ThreadID: candidate.ThreadID,
				Reason:   "experiment_transition",
			}); err != nil {
				return SyncResult{}, fmt.Errorf("schedule taste rollup refresh from engineer sync: %w", err)
			}
		}
	}

	return result, nil
}

func (s *Service) GetExperiment(ctx context.Context, experimentID string) (research.ExperimentDetail, error) {
	if s.research == nil {
		return research.ExperimentDetail{}, fmt.Errorf("engineer service not configured")
	}
	return s.research.GetExperimentDetail(ctx, experimentID)
}

func (s *Service) Cancel(ctx context.Context, experimentID string) error {
	detail, err := s.GetExperiment(ctx, experimentID)
	if err != nil {
		return err
	}

	run, err := latestActiveRun(detail.Runs)
	if err != nil {
		return err
	}

	provider, err := s.providers.Get(run.ProviderName)
	if err != nil {
		return err
	}
	if err := provider.CancelRun(ctx, run.ProviderRunID); err != nil {
		return err
	}

	metadataJSON, _ := json.Marshal(map[string]any{
		"cancelled_by": "operator",
		"provider":     run.ProviderName,
	})
	failureClass, failureStage, retryable, recommendedAction := classifyExperimentFailure("cancelled", "Run cancelled by operator.")
	if err := s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:              detail.Experiment.ID,
		RunID:                     run.ID,
		Status:                    "cancelled",
		MetricsJSON:               json.RawMessage(`{}`),
		FailureSummary:            "Run cancelled by operator.",
		FailureClass:              failureClass,
		FailureStage:              failureStage,
		Retryable:                 retryable,
		RecommendedOperatorAction: recommendedAction,
		ProviderMetadataJSON:      metadataJSON,
		FinishedAt:                timePointer(time.Now().UTC()),
	}); err != nil {
		return err
	}
	if s.refresher != nil {
		if err := s.refresher.ScheduleProposalAndThread(ctx, detail.Experiment.ProposalID, detail.Experiment.ThreadID, "engineer_cancelled_run"); err != nil {
			return err
		}
	}
	if s.taste != nil {
		if err := s.taste.ScheduleRollupRefresh(ctx, taste.RollupRefreshRequest{
			ThreadID: detail.Experiment.ThreadID,
			Reason:   "experiment_cancelled",
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Rerun(ctx context.Context, experimentID string) (research.ExperimentRunDetail, error) {
	if s.research == nil {
		return research.ExperimentRunDetail{}, fmt.Errorf("engineer service not configured")
	}

	detail, err := s.research.GetExperimentDetail(ctx, experimentID)
	if err != nil {
		return research.ExperimentRunDetail{}, err
	}
	if _, err := latestActiveRun(detail.Runs); err == nil {
		return research.ExperimentRunDetail{}, fmt.Errorf("active run already exists")
	} else if !strings.Contains(err.Error(), "no active run found") {
		return research.ExperimentRunDetail{}, err
	}

	candidate, err := engineerDispatchCandidateFromExperiment(detail.Experiment)
	if err != nil {
		return research.ExperimentRunDetail{}, err
	}

	templateName := strings.TrimSpace(detail.Experiment.TemplateName)
	if templateName == "" {
		templateName = "paper_reproduction_v1"
	}
	templateManifest, _, err := loadTemplateManifest(templateName)
	if err != nil {
		return research.ExperimentRunDetail{}, err
	}

	specMap, _, validation, err := s.buildExperimentSpec(candidate, templateManifest)
	if err != nil {
		return research.ExperimentRunDetail{}, err
	}

	var parentRunID *string
	if len(detail.Runs) > 0 {
		parentRunID = &detail.Runs[0].ID
	}

	run, err := s.createAndLaunchRun(ctx, detail.Experiment, parentRunID, candidate, specMap, validation, map[string]any{
		"launch_reason": "operator_rerun",
	})
	targetRunID := run.ID
	if err != nil {
		if validation.Resolved.ExecutionMode == ExecutionModeLocalPython && providers.IsPreflightError(err) {
			runIDs, promoteErr := s.promoteLocalPreflightFailure(ctx, detail.Experiment, run, candidate, specMap, templateManifest, validation, err)
			if len(runIDs) > 0 {
				targetRunID = runIDs[len(runIDs)-1]
			}
			if promoteErr != nil {
				return research.ExperimentRunDetail{}, promoteErr
			}
		} else {
			return research.ExperimentRunDetail{}, fmt.Errorf("rerun experiment %s: %w", experimentID, err)
		}
	}

	if s.refresher != nil {
		if err := s.refresher.ScheduleProposalAndThread(ctx, detail.Experiment.ProposalID, detail.Experiment.ThreadID, "experiment_rerun_requested"); err != nil {
			return research.ExperimentRunDetail{}, err
		}
	}

	updatedDetail, err := s.research.GetExperimentDetail(ctx, experimentID)
	if err != nil {
		return research.ExperimentRunDetail{}, err
	}
	for _, item := range updatedDetail.Runs {
		if item.ID == targetRunID {
			return item, nil
		}
	}

	return research.ExperimentRunDetail{}, fmt.Errorf("rerun experiment %s: launched run not found", experimentID)
}

func (s *Service) Pause(ctx context.Context, experimentID string) error {
	detail, err := s.GetExperiment(ctx, experimentID)
	if err != nil {
		return err
	}

	run, err := latestActiveRun(detail.Runs)
	if err != nil {
		return err
	}

	provider, err := s.providers.Get(run.ProviderName)
	if err != nil {
		return err
	}
	return provider.PauseRun(ctx, run.ProviderRunID)
}

func (s *Service) dispatchCandidate(ctx context.Context, candidate research.EngineerDispatchCandidate) (string, []string, bool, error) {
	templateName := "paper_reproduction_v1"
	templateManifest, _, err := loadTemplateManifest(templateName)
	if err != nil {
		return "", nil, false, err
	}

	specMap, experimentSpecJSON, validation, err := s.buildExperimentSpec(candidate, templateManifest)
	if err != nil {
		return "", nil, false, err
	}

	experiment, created, err := s.research.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:         candidate.ProposalID,
		ThreadID:           candidate.ThreadID,
		BacklogItemID:      candidate.BacklogItemID,
		ParentExperimentID: candidate.SourceExperimentID,
		ExperimentKind:     experimentKindForBacklog(candidate.BacklogKind),
		Name:               experimentName(experimentTitle(candidate)),
		Objective:          experimentObjective(candidate),
		TemplateName:       templateName,
		SpecJSON:           experimentSpecJSON,
		Status:             "queued",
		BudgetCents:        validation.Resolved.BudgetCents,
	})
	if err != nil {
		return "", nil, false, err
	}
	if !created {
		runIDs, relaunched, err := s.retryPendingLaunch(ctx, experiment, candidate, specMap, validation)
		if err != nil {
			return "", nil, false, err
		}
		if relaunched {
			return experiment.ID, runIDs, true, nil
		}
		return experiment.ID, nil, false, nil
	}

	run, err := s.createAndLaunchRun(ctx, experiment, nil, candidate, specMap, validation, map[string]any{})
	if err != nil {
		if validation.Resolved.ExecutionMode == ExecutionModeLocalPython && providers.IsPreflightError(err) {
			runIDs, promoteErr := s.promoteLocalPreflightFailure(ctx, experiment, run, candidate, specMap, templateManifest, validation, err)
			return experiment.ID, runIDs, true, promoteErr
		}
		return "", nil, false, fmt.Errorf("launch provider run for proposal %s: %w", candidate.ProposalID, err)
	}

	return experiment.ID, []string{run.ID}, true, nil
}

func (s *Service) retryPendingLaunch(
	ctx context.Context,
	experiment research.Experiment,
	candidate research.EngineerDispatchCandidate,
	specMap map[string]any,
	validation RunSpecValidationResult,
) ([]string, bool, error) {
	detail, err := s.research.GetExperimentDetail(ctx, experiment.ID)
	if err != nil {
		return nil, false, err
	}
	if len(detail.Runs) == 0 {
		return nil, false, nil
	}

	latestRun := detail.Runs[0]
	if strings.TrimSpace(latestRun.ProviderRunID) != "" || !strings.EqualFold(latestRun.Status, "queued") {
		return nil, false, nil
	}

	failureSummary := "Previous launch attempt never recorded a provider_run_id; replacing queued run."
	failureClass, failureStage, retryable, recommendedAction := classifyExperimentFailure("failed", failureSummary)
	providerMetadataJSON, _ := runProviderMetadataJSON(validation, map[string]any{
		"launch_phase":    "replaced_before_provider_launch",
		"failure_summary": failureSummary,
	})
	if err := s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:              experiment.ID,
		RunID:                     latestRun.ID,
		Status:                    "failed",
		MetricsJSON:               json.RawMessage(`{}`),
		FailureSummary:            failureSummary,
		FailureClass:              failureClass,
		FailureStage:              failureStage,
		Retryable:                 retryable,
		RecommendedOperatorAction: recommendedAction,
		ProviderMetadataJSON:      providerMetadataJSON,
		FinishedAt:                timePointer(time.Now().UTC()),
	}); err != nil {
		return nil, false, err
	}

	replacementRun, err := s.createAndLaunchRun(ctx, experiment, &latestRun.ID, candidate, specMap, validation, map[string]any{
		"launch_reason": "retry_after_missing_provider_run_id",
	})
	if err != nil {
		return nil, false, fmt.Errorf("retry launch for proposal %s: %w", candidate.ProposalID, err)
	}

	return []string{latestRun.ID, replacementRun.ID}, true, nil
}

func (s *Service) createAndLaunchRun(
	ctx context.Context,
	experiment research.Experiment,
	parentRunID *string,
	candidate research.EngineerDispatchCandidate,
	specMap map[string]any,
	validation RunSpecValidationResult,
	launchMetadata map[string]any,
) (research.ExperimentRun, error) {
	run, err := s.research.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:    experiment.ID,
		ParentRunID:     parentRunID,
		ProviderName:    validation.Resolved.ExecutionMode,
		RunStatus:       "queued",
		CodeRef:         "",
		DatasetRefsJSON: json.RawMessage(`[]`),
		EnvironmentRef:  validation.Resolved.ExecutionMode,
		Seed:            42,
		RunConfigJSON:   json.RawMessage(`{}`),
		WorkspaceURI:    "",
	})
	if err != nil {
		return research.ExperimentRun{}, err
	}

	workspace, err := materializeWorkspace(ctx, s.config, experiment, run, candidate, validation, specMap)
	if err != nil {
		return run, err
	}
	if err := s.persistWorkspaceManifest(ctx, run.ID, workspace); err != nil {
		return run, err
	}

	preLaunchMetadata := map[string]any{
		"launch_phase": "pre_launch",
	}
	for key, value := range launchMetadata {
		preLaunchMetadata[key] = value
	}
	preLaunchMetadataJSON, err := runProviderMetadataJSON(validation, preLaunchMetadata)
	if err != nil {
		return run, err
	}
	if err := s.research.UpdateExperimentRunLaunch(ctx, research.UpdateExperimentRunLaunchParams{
		ExperimentID:         experiment.ID,
		RunID:                run.ID,
		ProviderRunID:        "",
		Status:               "queued",
		CodeRef:              workspace.CodeRef,
		DatasetRefsJSON:      workspace.DatasetRefsJSON,
		EnvironmentRef:       workspace.EnvironmentRef,
		Seed:                 42,
		RunConfigJSON:        workspace.RunConfigJSON,
		WorkspaceURI:         workspace.URI,
		ProviderMetadataJSON: preLaunchMetadataJSON,
	}); err != nil {
		return run, err
	}

	provider, err := s.providers.Get(validation.Resolved.ExecutionMode)
	if err != nil {
		return run, err
	}

	runSpec := buildProviderRunSpec(experiment.ID, candidate, workspace, validation, specMap)
	providerRun, err := provider.LaunchRun(ctx, runSpec)
	if err != nil {
		return run, err
	}

	providerMetadataJSON, err := runProviderMetadataJSON(validation, providerRun.Metadata)
	if err != nil {
		return run, fmt.Errorf("marshal provider launch metadata: %w", err)
	}
	if err := s.research.UpdateExperimentRunLaunch(ctx, research.UpdateExperimentRunLaunchParams{
		ExperimentID:         experiment.ID,
		RunID:                run.ID,
		ProviderRunID:        providerRun.ProviderRunID,
		Status:               providerRun.Status,
		CodeRef:              workspace.CodeRef,
		DatasetRefsJSON:      workspace.DatasetRefsJSON,
		EnvironmentRef:       workspace.EnvironmentRef,
		Seed:                 42,
		RunConfigJSON:        workspace.RunConfigJSON,
		WorkspaceURI:         workspace.URI,
		ProviderMetadataJSON: providerMetadataJSON,
	}); err != nil {
		return run, err
	}

	return run, nil
}

func (s *Service) promoteLocalPreflightFailure(
	ctx context.Context,
	experiment research.Experiment,
	originalRun research.ExperimentRun,
	candidate research.EngineerDispatchCandidate,
	specMap map[string]any,
	templateManifest TemplateManifest,
	validation RunSpecValidationResult,
	launchErr error,
) ([]string, error) {
	failureSummary := launchErr.Error()
	failureClass, failureStage, retryable, recommendedAction := classifyExperimentFailure("failed", failureSummary)
	metadataJSON, _ := runProviderMetadataJSON(validation, map[string]any{
		"provider":      ExecutionModeLocalPython,
		"launch_reason": "preflight_failed",
		"error":         failureSummary,
	})
	if err := s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:              experiment.ID,
		RunID:                     originalRun.ID,
		Status:                    "failed",
		MetricsJSON:               json.RawMessage(`{}`),
		FailureSummary:            failureSummary,
		FailureClass:              failureClass,
		FailureStage:              failureStage,
		Retryable:                 retryable,
		RecommendedOperatorAction: recommendedAction,
		ProviderMetadataJSON:      metadataJSON,
		FinishedAt:                timePointer(time.Now().UTC()),
	}); err != nil {
		return nil, err
	}

	modalProvider, err := s.providers.Get("modal")
	if err != nil {
		return nil, fmt.Errorf("local preflight failed and modal promotion unavailable: %w", err)
	}

	promotedValidation := validation
	promotedValidation.Resolved.ExecutionMode = ExecutionModeModal
	promotedValidation.Warnings = append(append([]string(nil), validation.Warnings...), "promoted_after_local_preflight_failure")
	promotedValidation, err = validateRunSpec(promotedValidation.Resolved, templateManifest, s.config)
	if err != nil {
		return nil, fmt.Errorf("revalidate promoted modal run: %w", err)
	}

	promotedRun, err := s.research.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:         experiment.ID,
		ParentRunID:          &originalRun.ID,
		ProviderName:         ExecutionModeModal,
		RunStatus:            "queued",
		CodeRef:              "",
		DatasetRefsJSON:      json.RawMessage(`[]`),
		EnvironmentRef:       ExecutionModeModal,
		Seed:                 42,
		RunConfigJSON:        json.RawMessage(`{}`),
		WorkspaceURI:         "",
		FailureSummary:       "",
		ProviderMetadataJSON: json.RawMessage(`{}`),
	})
	if err != nil {
		return nil, err
	}

	promotedWorkspace, err := materializeWorkspace(ctx, s.config, experiment, promotedRun, candidate, promotedValidation, specMap)
	if err != nil {
		return nil, err
	}
	if err := s.persistWorkspaceManifest(ctx, promotedRun.ID, promotedWorkspace); err != nil {
		return nil, err
	}

	preLaunchMetadataJSON, err := runProviderMetadataJSON(promotedValidation, map[string]any{
		"launch_reason": "promoted",
		"launch_phase":  "pre_launch",
	})
	if err != nil {
		return nil, err
	}
	if err := s.research.UpdateExperimentRunLaunch(ctx, research.UpdateExperimentRunLaunchParams{
		ExperimentID:         experiment.ID,
		RunID:                promotedRun.ID,
		ProviderRunID:        "",
		Status:               "queued",
		CodeRef:              promotedWorkspace.CodeRef,
		DatasetRefsJSON:      promotedWorkspace.DatasetRefsJSON,
		EnvironmentRef:       promotedWorkspace.EnvironmentRef,
		Seed:                 42,
		RunConfigJSON:        promotedWorkspace.RunConfigJSON,
		WorkspaceURI:         promotedWorkspace.URI,
		ProviderMetadataJSON: preLaunchMetadataJSON,
	}); err != nil {
		return nil, err
	}

	runSpec := buildProviderRunSpec(experiment.ID, candidate, promotedWorkspace, promotedValidation, specMap)
	providerRun, err := modalProvider.LaunchRun(ctx, runSpec)
	if err != nil {
		return nil, fmt.Errorf("launch promoted modal run: %w", err)
	}

	providerMetadataJSON, _ := runProviderMetadataJSON(promotedValidation, providerRun.Metadata)
	if err := s.research.UpdateExperimentRunLaunch(ctx, research.UpdateExperimentRunLaunchParams{
		ExperimentID:         experiment.ID,
		RunID:                promotedRun.ID,
		ProviderRunID:        providerRun.ProviderRunID,
		Status:               providerRun.Status,
		CodeRef:              promotedWorkspace.CodeRef,
		DatasetRefsJSON:      promotedWorkspace.DatasetRefsJSON,
		EnvironmentRef:       ExecutionModeModal,
		Seed:                 42,
		RunConfigJSON:        promotedWorkspace.RunConfigJSON,
		WorkspaceURI:         promotedWorkspace.URI,
		ProviderMetadataJSON: providerMetadataJSON,
	}); err != nil {
		return nil, err
	}

	return []string{originalRun.ID, promotedRun.ID}, nil
}

func (s *Service) buildExperimentSpec(candidate research.EngineerDispatchCandidate, manifest TemplateManifest) (map[string]any, json.RawMessage, RunSpecValidationResult, error) {
	originalRunSpec := buildAgentRunSpec(candidate, manifest, s.config)
	validation, err := validateRunSpec(originalRunSpec, manifest, s.config)
	if err != nil {
		return nil, nil, RunSpecValidationResult{}, err
	}

	specMap := map[string]any{
		"proposal_id":       candidate.ProposalID,
		"thread_id":         candidate.ThreadID,
		"backlog_item_id":   derefString(candidate.BacklogItemID),
		"backlog_kind":      candidate.BacklogKind,
		"backlog_title":     candidate.BacklogTitle,
		"backlog_objective": candidate.BacklogObjective,
		"title":             experimentTitle(candidate),
		"summary":           candidate.ProposalSummary,
		"hypothesis":        experimentObjective(candidate),
		"execution_plan":    rawJSONToAny(candidate.ExecutionPlanJSON),
		"evaluation_plan":   rawJSONToAny(candidate.EvaluationPlanJSON),
		"compute_estimate":  rawJSONToAny(candidate.ComputeEstimateJSON),
		"risk_assessment":   rawJSONToAny(candidate.RiskAssessmentJSON),
		"approved_by":       candidate.ApprovedBy,
		"budget_cents":      validation.Resolved.BudgetCents,
		"run_spec": map[string]any{
			"original": validation.Original,
			"resolved": validation.Resolved,
			"warnings": validation.Warnings,
		},
	}
	specJSON, err := json.Marshal(specMap)
	if err != nil {
		return nil, nil, RunSpecValidationResult{}, fmt.Errorf("marshal experiment spec: %w", err)
	}
	return specMap, specJSON, validation, nil
}

func (s *Service) persistWorkspaceManifest(ctx context.Context, runID string, workspace MaterializedWorkspace) error {
	if s.storage == nil {
		return nil
	}

	storageURI, checksum, sizeBytes, err := s.saveArtifactBytes(ctx, runID, "workspace_manifest.json", workspace.ManifestJSON)
	if err != nil {
		return err
	}
	metadataJSON, _ := json.Marshal(map[string]any{
		"workspace_uri": workspace.URI,
		"manifest_path": workspace.ManifestPath,
	})
	return s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "experiment_run",
		OwnerID:      runID,
		ArtifactKind: "workspace_manifest",
		StorageURI:   storageURI,
		ContentType:  "application/json",
		Checksum:     checksum,
		SizeBytes:    sizeBytes,
		MetadataJSON: metadataJSON,
	})
}

func (s *Service) persistRunOutputs(ctx context.Context, candidate research.EngineerSyncCandidate, status providers.ProviderRunStatus, metricsJSON []byte) error {
	if s.storage != nil {
		workspacePath := workspacePathFromURI(candidate.WorkspaceURI)
		if workspacePath != "" {
			if err := s.persistWorkspaceFileArtifact(ctx, candidate.RunID, "run_summary", filepath.Join(workspacePath, "outputs", "run_summary.json"), "application/json", "run_summary.json"); err != nil {
				return err
			}
			if err := s.persistWorkspaceFileArtifact(ctx, candidate.RunID, "metrics_json", filepath.Join(workspacePath, "outputs", "metrics.json"), "application/json", "metrics.json"); err != nil {
				return err
			}
			if err := s.persistWorkspaceFileArtifact(ctx, candidate.RunID, "stdout_log", filepath.Join(workspacePath, "logs", "stdout.log"), "text/plain", "stdout.log"); err != nil {
				return err
			}
			if err := s.persistWorkspaceFileArtifact(ctx, candidate.RunID, "stderr_log", filepath.Join(workspacePath, "logs", "stderr.log"), "text/plain", "stderr.log"); err != nil {
				return err
			}

			evalPayload := readLocalFile(filepath.Join(workspacePath, "outputs", "eval_log.json"))
			if len(evalPayload) == 0 {
				payload, err := json.Marshal(map[string]any{
					"summary":     status.Summary,
					"metrics":     status.Metrics,
					"log_payload": status.LogPayload,
					"synced_at":   time.Now().UTC().Format(time.RFC3339),
				})
				if err != nil {
					return fmt.Errorf("marshal run log: %w", err)
				}
				evalPayload = payload
			}
			if err := s.persistArtifactBytesWithKind(ctx, candidate.RunID, "eval_log", "eval_log.json", "application/json", evalPayload, map[string]any{
				"provider_name":   candidate.ProviderName,
				"provider_run_id": candidate.ProviderRunID,
				"status":          status.Status,
			}); err != nil {
				return err
			}

			if workspaceManifest, err := loadWorkspaceManifest(filepath.Join(workspacePath, "manifest.json")); err == nil {
				if patchBundle, ok, err := createPatchBundle(workspaceManifest.SourceTemplatePath, filepath.Join(workspacePath, "template")); err != nil {
					return err
				} else if ok {
					if err := s.persistArtifactBytesWithKind(ctx, candidate.RunID, "patch_bundle", "patch_bundle.json", "application/json", patchBundle, map[string]any{
						"workspace_uri": candidate.WorkspaceURI,
					}); err != nil {
						return err
					}
				}
			}
		}
	}

	discoveryPayloadJSON, err := json.Marshal(map[string]any{
		"metrics":       rawJSONToAny(metricsJSON),
		"provider_name": candidate.ProviderName,
		"status":        status.Status,
		"cost_cents":    status.CostCents,
	})
	if err != nil {
		return fmt.Errorf("marshal discovery payload: %w", err)
	}

	threadID := candidate.ThreadID
	proposalID := candidate.ProposalID
	runID := candidate.RunID
	if err := s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:        &threadID,
		ProposalID:      &proposalID,
		ExperimentRunID: &runID,
		SourceWorkflow:  "engineer",
		EntryType:       discoveryEntryType(status.Status),
		Title:           fmt.Sprintf("Experiment %s %s", candidate.ExperimentName, status.Status),
		Body:            status.Summary,
		PayloadJSON:     discoveryPayloadJSON,
	}); err != nil {
		return err
	}

	return nil
}

func (s *Service) persistWorkspaceFileArtifact(ctx context.Context, runID, artifactKind, path, contentType, targetName string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read workspace artifact %s: %w", path, err)
	}
	return s.persistArtifactBytesWithKind(ctx, runID, artifactKind, targetName, contentType, content, nil)
}

func (s *Service) persistArtifactBytesWithKind(ctx context.Context, runID, artifactKind, targetName, contentType string, data []byte, metadata map[string]any) error {
	storageURI, checksum, sizeBytes, err := s.saveArtifactBytes(ctx, runID, targetName, data)
	if err != nil {
		return err
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal artifact metadata: %w", err)
	}
	return s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "experiment_run",
		OwnerID:      runID,
		ArtifactKind: artifactKind,
		StorageURI:   storageURI,
		ContentType:  contentType,
		Checksum:     checksum,
		SizeBytes:    sizeBytes,
		MetadataJSON: metadataJSON,
	})
}

func (s *Service) saveArtifactBytes(ctx context.Context, runID, filename string, data []byte) (string, string, int64, error) {
	storageURI, err := s.storage.Save(ctx, filepath.Join("experiment_runs", runID, filename), data)
	if err != nil {
		return "", "", 0, fmt.Errorf("persist artifact %s: %w", filename, err)
	}
	checksum := sha256.Sum256(data)
	return storageURI, hex.EncodeToString(checksum[:]), int64(len(data)), nil
}

func buildProviderRunSpec(
	experimentID string,
	candidate research.EngineerDispatchCandidate,
	workspace MaterializedWorkspace,
	validation RunSpecValidationResult,
	specMap map[string]any,
) providers.MaterializedRunSpec {
	return providers.MaterializedRunSpec{
		RunID:           workspace.WorkspaceManifest.RunID,
		ExperimentID:    experimentID,
		ProposalID:      candidate.ProposalID,
		ThreadID:        candidate.ThreadID,
		TemplateName:    validation.Resolved.TemplateName,
		WorkspacePath:   workspace.Path,
		BaseImage:       validation.Resolved.BaseImage,
		Command:         workspace.Command,
		Environment:     workspace.Environment,
		CPU:             validation.Resolved.CPU,
		MemoryMiB:       validation.Resolved.MemoryMiB,
		GPU:             validation.Resolved.GPU,
		Timeout:         validation.Resolved.timeoutDuration(),
		BudgetCents:     validation.Resolved.BudgetCents,
		NetworkPolicy:   validation.Resolved.NetworkPolicy,
		SecretRefs:      append([]string(nil), validation.Resolved.SecretRefs...),
		ExpectedOutputs: append([]string(nil), validation.Resolved.ExpectedOutputs...),
		Spec:            specMap,
	}
}

func runProviderMetadataJSON(validation RunSpecValidationResult, providerMetadata map[string]any) (json.RawMessage, error) {
	payload := map[string]any{
		"run_spec": map[string]any{
			"original": validation.Original,
			"resolved": validation.Resolved,
			"warnings": validation.Warnings,
		},
	}
	for key, value := range providerMetadata {
		payload[key] = value
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal run provider metadata: %w", err)
	}
	return data, nil
}

func experimentName(proposalTitle string) string {
	return fmt.Sprintf("Experiment: %s", strings.TrimSpace(proposalTitle))
}

func experimentTitle(candidate research.EngineerDispatchCandidate) string {
	if strings.TrimSpace(candidate.BacklogTitle) != "" {
		return candidate.BacklogTitle
	}
	return candidate.ProposalTitle
}

func experimentObjective(candidate research.EngineerDispatchCandidate) string {
	if strings.TrimSpace(candidate.BacklogObjective) != "" {
		return candidate.BacklogObjective
	}
	return candidate.Hypothesis
}

func experimentKindForBacklog(kind string) string {
	switch strings.TrimSpace(kind) {
	case "ablation", "follow_up", "rerun":
		return strings.TrimSpace(kind)
	default:
		return "primary"
	}
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func estimateBudgetCents(computeEstimateJSON json.RawMessage) int64 {
	var payload struct {
		Tier        string `json:"tier"`
		BudgetCents int64  `json:"budget_cents"`
	}
	_ = json.Unmarshal(computeEstimateJSON, &payload)

	if payload.BudgetCents > 0 {
		return payload.BudgetCents
	}

	switch strings.ToLower(strings.TrimSpace(payload.Tier)) {
	case "small":
		return 1500
	case "large":
		return 10000
	default:
		return 4000
	}
}

func rawJSONToAny(data json.RawMessage) any {
	if len(data) == 0 {
		return map[string]any{}
	}

	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return string(data)
	}
	return value
}

func isTerminalRunStatus(status string) bool {
	switch status {
	case "succeeded", "failed", "cancelled", "timed_out":
		return true
	default:
		return false
	}
}

func discoveryEntryType(status string) string {
	if status == "succeeded" {
		return "result"
	}
	return "warning"
}

func latestActiveRun(runs []research.ExperimentRunDetail) (research.ExperimentRunDetail, error) {
	for _, run := range runs {
		switch run.Status {
		case "queued", "starting", "running":
			return run, nil
		}
	}
	return research.ExperimentRunDetail{}, fmt.Errorf("no active run found")
}

func workspacePathFromURI(uri string) string {
	return strings.TrimPrefix(strings.TrimSpace(uri), "file://")
}

func timePointer(value time.Time) *time.Time {
	return &value
}

func readLocalFile(path string) []byte {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return content
}

func engineerDispatchCandidateFromExperiment(experiment research.Experiment) (research.EngineerDispatchCandidate, error) {
	var spec struct {
		ProposalID       string          `json:"proposal_id"`
		ThreadID         string          `json:"thread_id"`
		BacklogItemID    string          `json:"backlog_item_id"`
		BacklogKind      string          `json:"backlog_kind"`
		BacklogTitle     string          `json:"backlog_title"`
		BacklogObjective string          `json:"backlog_objective"`
		Title            string          `json:"title"`
		Summary          string          `json:"summary"`
		Hypothesis       string          `json:"hypothesis"`
		ExecutionPlan    json.RawMessage `json:"execution_plan"`
		EvaluationPlan   json.RawMessage `json:"evaluation_plan"`
		ComputeEstimate  json.RawMessage `json:"compute_estimate"`
		RiskAssessment   json.RawMessage `json:"risk_assessment"`
		ApprovedBy       string          `json:"approved_by"`
	}
	if err := json.Unmarshal(experiment.SpecJSON, &spec); err != nil {
		return research.EngineerDispatchCandidate{}, fmt.Errorf("decode experiment spec: %w", err)
	}

	var backlogItemID *string
	if text := strings.TrimSpace(spec.BacklogItemID); text != "" {
		backlogItemID = &text
	} else if experiment.BacklogItemID != nil {
		backlogItemID = experiment.BacklogItemID
	}

	return research.EngineerDispatchCandidate{
		ProposalID:          firstNonEmpty(spec.ProposalID, experiment.ProposalID),
		ThreadID:            firstNonEmpty(spec.ThreadID, experiment.ThreadID),
		ProposalTitle:       firstNonEmpty(spec.Title, experiment.Name),
		ProposalSummary:     spec.Summary,
		Hypothesis:          spec.Hypothesis,
		ExecutionPlanJSON:   spec.ExecutionPlan,
		EvaluationPlanJSON:  spec.EvaluationPlan,
		ComputeEstimateJSON: spec.ComputeEstimate,
		RiskAssessmentJSON:  spec.RiskAssessment,
		ApprovedBy:          spec.ApprovedBy,
		BacklogItemID:       backlogItemID,
		BacklogTitle:        spec.BacklogTitle,
		BacklogObjective:    spec.BacklogObjective,
		BacklogKind:         firstNonEmpty(spec.BacklogKind, experiment.ExperimentKind),
		SourceExperimentID:  experiment.ParentExperimentID,
	}, nil
}

func classifyExperimentFailure(status, failureSummary string) (string, string, bool, string) {
	status = strings.ToLower(strings.TrimSpace(status))
	summary := strings.ToLower(strings.TrimSpace(failureSummary))
	if status != "failed" && status != "timed_out" && status != "cancelled" {
		return "", "", false, ""
	}

	switch {
	case status == "cancelled" || strings.Contains(summary, "cancelled by operator"):
		return "operator_cancelled", "execution", true, "rerun_after_review"
	case status == "timed_out" || strings.Contains(summary, "timed out") || strings.Contains(summary, "timeout"):
		return "timeout", "execution", true, "inspect_logs_and_rerun"
	case strings.Contains(summary, "preflight") || strings.Contains(summary, "provider_run_id"):
		return "launch", "launch", true, "fix_configuration_or_retry"
	case strings.Contains(summary, "memory") || strings.Contains(summary, "oom"):
		return "resource", "execution", true, "increase_budget_or_memory"
	default:
		return "execution", "execution", true, "inspect_logs"
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
