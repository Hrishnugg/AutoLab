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
	FallbackLaunches    int      `json:"fallback_launches"`
	Blocked             int      `json:"blocked"`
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
	Skipped       int      `json:"skipped"`
	ExperimentIDs []string `json:"experiment_ids"`
	RunIDs        []string `json:"run_ids"`
}

type PostRunCriticInput struct {
	ExperimentID         string
	ProposalID           string
	ThreadID             string
	RunID                string
	ParentRunID          string
	ProviderName         string
	ProviderRunID        string
	Status               string
	WorkspaceURI         string
	GitSHA               string
	IterationNumber      int
	MetricsJSON          json.RawMessage
	CostCents            int64
	StartedAt            *time.Time
	FinishedAt           *time.Time
	Summary              string
	FailureSummary       string
	FailureClass         string
	FailureStage         string
	ProviderMetadataJSON json.RawMessage
	LogPayloadJSON       json.RawMessage
}

type PostRunCriticCallback func(context.Context, PostRunCriticInput) error

type researchStore interface {
	ListEngineerDispatchCandidates(context.Context, int) ([]research.EngineerDispatchCandidate, error)
	ListEngineerSyncCandidates(context.Context, int) ([]research.EngineerSyncCandidate, error)
	ApplyExperimentRunSync(context.Context, research.ApplyExperimentRunSyncParams) error
	GetExperimentDetail(context.Context, string) (research.ExperimentDetail, error)
	EnsureExperiment(context.Context, research.EnsureExperimentParams) (research.Experiment, bool, error)
	CreateExperimentRun(context.Context, research.CreateExperimentRunParams) (research.ExperimentRun, error)
	UpdateExperimentRunLaunch(context.Context, research.UpdateExperimentRunLaunchParams) error
	SetExperimentRunGitMetadata(context.Context, string, string, int) error
	UpsertArtifact(context.Context, research.UpsertArtifactParams) error
	InsertDiscoveryEntry(context.Context, research.InsertDiscoveryEntryParams) error
}

type Service struct {
	logger          *slog.Logger
	research        researchStore
	providers       *providers.Registry
	storage         *storage.LocalStore
	config          ServiceConfig
	localCapability LocalCapabilityProfile
	refresher       manifests.RefreshScheduler
	strategic       strategic.Scheduler
	scheduler       architect.Scheduler
	taste           taste.Scheduler
	postRunCritic   PostRunCriticCallback
}

type providerLaunchError struct {
	Provider string
	Err      error
}

func (e *providerLaunchError) Error() string {
	if e == nil {
		return "provider launch failed"
	}
	return fmt.Sprintf("launch %s run: %v", e.Provider, e.Err)
}

func (e *providerLaunchError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type launchRunResult struct {
	Run       research.ExperimentRun
	RunIDs    []string
	Launched  bool
	Fallback  bool
	Blocked   bool
	BlockText string
}

type dispatchCandidateResult struct {
	ExperimentID string
	RunIDs       []string
	Created      bool
	Dispatched   bool
	FallbackUsed bool
	Blocked      bool
}

func NewService(
	logger *slog.Logger,
	researchStore researchStore,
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
	localCapability := buildLocalCapabilityProfile(config)

	return &Service{
		logger:          logger,
		research:        researchStore,
		providers:       providerRegistry,
		storage:         artifactStore,
		config:          config,
		localCapability: localCapability,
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

func (s *Service) WithPostRunCritic(callback PostRunCriticCallback) *Service {
	s.postRunCritic = callback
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
		outcome, err := s.dispatchCandidate(ctx, candidate)
		if err != nil {
			return DispatchResult{}, err
		}
		if !outcome.Created {
			result.ExistingExperiments++
			continue
		}

		result.ExperimentIDs = append(result.ExperimentIDs, outcome.ExperimentID)
		result.RunIDs = append(result.RunIDs, outcome.RunIDs...)
		if outcome.Blocked {
			result.Blocked++
		} else {
			result.Dispatched++
			if outcome.FallbackUsed {
				result.FallbackLaunches++
			}
		}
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
		if strings.TrimSpace(candidate.ProviderRunID) == "" {
			result.Skipped++
			if s.logger != nil {
				s.logger.Warn("engineer sync skipped: empty provider_run_id",
					slog.String("run_id", candidate.RunID),
					slog.String("experiment_id", candidate.ExperimentID),
					slog.String("provider", candidate.ProviderName),
					slog.String("status", candidate.Status))
			}
			continue
		}

		provider, err := s.providers.Get(candidate.ProviderName)
		if err != nil {
			return SyncResult{}, err
		}

		status, err := provider.GetRun(ctx, candidate.ProviderRunID)
		if err != nil {
			// Provider lost the run (sandbox GC'd, cluster forgot, seed
			// fixture references a non-existent id, etc.). Treat as
			// recoverable: mark the run failed with a distinctive class
			// so operators can rerun, rather than 500-ing the whole sync.
			if errors.Is(err, providers.ErrProviderRunNotFound) {
				if s.logger != nil {
					s.logger.Warn("engineer sync: provider run expired",
						slog.String("run_id", candidate.RunID),
						slog.String("experiment_id", candidate.ExperimentID),
						slog.String("provider", candidate.ProviderName),
						slog.String("provider_run_id", candidate.ProviderRunID))
				}
				failureSummary := fmt.Sprintf("provider %q lost sandbox %q", candidate.ProviderName, candidate.ProviderRunID)
				providerMetadataJSON := providerMetadataOrEmpty(candidate.ProviderMetadataJSON)
				if applyErr := s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
					ExperimentID:              candidate.ExperimentID,
					RunID:                     candidate.RunID,
					Status:                    "failed",
					MetricsJSON:               json.RawMessage(`{}`),
					FailureSummary:            failureSummary,
					FailureClass:              "provider_run_expired",
					FailureStage:              "sync",
					Retryable:                 true,
					RecommendedOperatorAction: "rerun_or_verify",
					ProviderObservedState:     "not_found",
					ProviderObservedAt:        timePointer(time.Now().UTC()),
					ProviderLastError:         err.Error(),
					ProviderMetadataJSON:      providerMetadataJSON,
				}); applyErr != nil {
					return SyncResult{}, applyErr
				}
				s.enqueuePostRunCritic(ctx, candidate, providers.ProviderRunStatus{
					ProviderRunID:    candidate.ProviderRunID,
					Status:           "failed",
					Metrics:          map[string]any{},
					FailureSummary:   failureSummary,
					ProviderMetadata: rawJSONToMap(candidate.ProviderMetadataJSON),
				}, json.RawMessage(`{}`), providerMetadataJSON, "provider_run_expired", "sync")
				result.Failed++
				continue
			}
			return SyncResult{}, fmt.Errorf("get provider run status for %s: %w", candidate.RunID, err)
		}

		metricsJSON, err := json.Marshal(status.Metrics)
		if err != nil {
			return SyncResult{}, fmt.Errorf("marshal metrics: %w", err)
		}
		providerMetadataJSON, err := json.Marshal(mergeMetadataMaps(rawJSONToMap(candidate.ProviderMetadataJSON), status.ProviderMetadata))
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
			CostSource:                status.CostSource,
			CostObservedAt:            status.CostObservedAt,
			StartedAt:                 status.StartedAt,
			FinishedAt:                status.FinishedAt,
			ProviderObservedState:     status.ProviderState,
			ProviderObservedAt:        status.ProviderObserved,
			ProviderExitCode:          status.ProviderExitCode,
			ProviderLastError:         status.ProviderLastError,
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
			s.enqueuePostRunCritic(ctx, candidate, status, metricsJSON, providerMetadataJSON, failureClass, failureStage)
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
		if errors.Is(err, providers.ErrProviderRunNotFound) {
			failureSummary := fmt.Sprintf("provider %q lost sandbox %q before cancel could complete", run.ProviderName, run.ProviderRunID)
			providerMetadataJSON := providerMetadataOrEmpty(run.ProviderMetadata)
			if applyErr := s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
				ExperimentID:              detail.Experiment.ID,
				RunID:                     run.ID,
				Status:                    "failed",
				MetricsJSON:               json.RawMessage(`{}`),
				FailureSummary:            failureSummary,
				FailureClass:              "provider_run_expired",
				FailureStage:              "cancel",
				Retryable:                 true,
				RecommendedOperatorAction: "rerun_or_verify",
				ProviderObservedState:     "not_found",
				ProviderObservedAt:        timePointer(time.Now().UTC()),
				ProviderLastError:         err.Error(),
				ProviderMetadataJSON:      providerMetadataJSON,
				FinishedAt:                timePointer(time.Now().UTC()),
			}); applyErr != nil {
				return applyErr
			}
			return nil
		}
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
		ProviderObservedState:     "cancelled",
		ProviderObservedAt:        timePointer(time.Now().UTC()),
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

	launchResult, err := s.launchRunWithFallbacks(ctx, detail.Experiment, parentRunID, candidate, specMap, templateManifest, validation, map[string]any{
		"launch_reason": "operator_rerun",
	})
	if err != nil {
		return research.ExperimentRunDetail{}, fmt.Errorf("rerun experiment %s: %w", experimentID, err)
	}

	if s.refresher != nil {
		if err := s.refresher.ScheduleProposalAndThread(ctx, detail.Experiment.ProposalID, detail.Experiment.ThreadID, "experiment_rerun_requested"); err != nil {
			return research.ExperimentRunDetail{}, err
		}
	}
	if launchResult.Blocked {
		return research.ExperimentRunDetail{}, fmt.Errorf("rerun experiment %s blocked: %s", experimentID, launchResult.BlockText)
	}
	targetRunID := launchResult.Run.ID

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

func (s *Service) dispatchCandidate(ctx context.Context, candidate research.EngineerDispatchCandidate) (dispatchCandidateResult, error) {
	templateName := "paper_reproduction_v1"
	templateManifest, _, err := loadTemplateManifest(templateName)
	if err != nil {
		return dispatchCandidateResult{}, err
	}

	specMap, experimentSpecJSON, validation, err := s.buildExperimentSpec(candidate, templateManifest)
	if err != nil {
		return dispatchCandidateResult{}, err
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
		return dispatchCandidateResult{}, err
	}
	if !created {
		outcome, err := s.retryPendingLaunch(ctx, experiment, candidate, specMap, templateManifest, validation)
		if err != nil {
			return dispatchCandidateResult{}, err
		}
		outcome.ExperimentID = experiment.ID
		return outcome, nil
	}

	launchResult, err := s.launchRunWithFallbacks(ctx, experiment, nil, candidate, specMap, templateManifest, validation, map[string]any{})
	if err != nil {
		return dispatchCandidateResult{}, fmt.Errorf("launch provider run for proposal %s: %w", candidate.ProposalID, err)
	}

	return dispatchCandidateResult{
		ExperimentID: experiment.ID,
		RunIDs:       launchResult.RunIDs,
		Created:      true,
		Dispatched:   launchResult.Launched,
		FallbackUsed: launchResult.Fallback,
		Blocked:      launchResult.Blocked,
	}, nil
}

func (s *Service) retryPendingLaunch(
	ctx context.Context,
	experiment research.Experiment,
	candidate research.EngineerDispatchCandidate,
	specMap map[string]any,
	templateManifest TemplateManifest,
	validation RunSpecValidationResult,
) (dispatchCandidateResult, error) {
	detail, err := s.research.GetExperimentDetail(ctx, experiment.ID)
	if err != nil {
		return dispatchCandidateResult{}, err
	}
	if len(detail.Runs) == 0 {
		return dispatchCandidateResult{}, nil
	}

	latestRun := detail.Runs[0]
	if strings.TrimSpace(latestRun.ProviderRunID) != "" || !strings.EqualFold(latestRun.Status, "queued") {
		return dispatchCandidateResult{}, nil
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
		return dispatchCandidateResult{}, err
	}

	launchResult, err := s.launchRunWithFallbacks(ctx, experiment, &latestRun.ID, candidate, specMap, templateManifest, validation, map[string]any{
		"launch_reason": "retry_after_missing_provider_run_id",
	})
	if err != nil {
		return dispatchCandidateResult{}, fmt.Errorf("retry launch for proposal %s: %w", candidate.ProposalID, err)
	}

	runIDs := append([]string{latestRun.ID}, launchResult.RunIDs...)
	return dispatchCandidateResult{
		RunIDs:       runIDs,
		Created:      true,
		Dispatched:   launchResult.Launched,
		FallbackUsed: launchResult.Fallback,
		Blocked:      launchResult.Blocked,
	}, nil
}

func (s *Service) launchRunWithFallbacks(
	ctx context.Context,
	experiment research.Experiment,
	parentRunID *string,
	candidate research.EngineerDispatchCandidate,
	specMap map[string]any,
	templateManifest TemplateManifest,
	validation RunSpecValidationResult,
	launchMetadata map[string]any,
) (launchRunResult, error) {
	run, err := s.createAndLaunchRun(ctx, experiment, parentRunID, candidate, specMap, validation, launchMetadata)
	if err == nil {
		return launchRunResult{
			Run:      run,
			RunIDs:   []string{run.ID},
			Launched: true,
		}, nil
	}
	if run.ID == "" {
		return launchRunResult{}, err
	}

	switch {
	case validation.Resolved.ExecutionMode == ExecutionModeLocalPython && providers.IsPreflightError(err):
		return s.promoteLocalPreflightFailure(ctx, experiment, run, candidate, specMap, templateManifest, validation, err)
	case validation.Resolved.ExecutionMode == ExecutionModeModal && isModalFallbackEligibleError(err):
		return s.fallbackModalLaunchFailure(ctx, experiment, run, candidate, specMap, templateManifest, validation, launchMetadata, err)
	case isProviderLaunchError(err):
		blockText := fmt.Sprintf("%s launch failed: %s", validation.Resolved.ExecutionMode, err)
		if failureErr := s.recordRunFailure(ctx, experiment.ID, run.ID, validation, blockText, mergeMetadataMaps(
			defaultLaunchMetadata(validation.Resolved.ExecutionMode, validation.Resolved.ExecutionMode),
			map[string]any{
				"launch_phase": "provider_launch_failed",
				"error":        err.Error(),
			},
			launchMetadata,
		)); failureErr != nil {
			return launchRunResult{}, failureErr
		}
		return launchRunResult{
			RunIDs:    []string{run.ID},
			Blocked:   true,
			BlockText: blockText,
		}, nil
	default:
		return launchRunResult{}, err
	}
}

func (s *Service) fallbackModalLaunchFailure(
	ctx context.Context,
	experiment research.Experiment,
	originalRun research.ExperimentRun,
	candidate research.EngineerDispatchCandidate,
	specMap map[string]any,
	templateManifest TemplateManifest,
	validation RunSpecValidationResult,
	launchMetadata map[string]any,
	launchErr error,
) (launchRunResult, error) {
	fallbackSummary := launchErr.Error()
	canFallback, reason := s.localCapability.SupportsFallback(validation.Resolved)
	if !canFallback {
		blockText := fmt.Sprintf("modal launch failed before provider run establishment: %s. local fallback unavailable: %s", fallbackSummary, reason)
		if err := s.recordRunFailure(ctx, experiment.ID, originalRun.ID, validation, blockText, mergeMetadataMaps(
			defaultLaunchMetadata(ExecutionModeModal, ExecutionModeModal),
			map[string]any{
				"launch_phase":              "provider_launch_failed",
				"fallback_evaluated":        true,
				"fallback_from":             ExecutionModeModal,
				"fallback_to":               ExecutionModeLocalPython,
				"fallback_reason":           fallbackSummary,
				"local_fallback_blocker":    reason,
				"local_capability_snapshot": s.localCapability.Snapshot(),
				"error":                     fallbackSummary,
			},
			launchMetadata,
		), "restore_modal_or_adjust_local_capability"); err != nil {
			return launchRunResult{}, err
		}
		return launchRunResult{
			RunIDs:    []string{originalRun.ID},
			Blocked:   true,
			BlockText: blockText,
		}, nil
	}

	originalFailureSummary := fmt.Sprintf("modal launch failed before provider run establishment: %s. relaunched via local_python fallback", fallbackSummary)
	if err := s.recordRunFailure(ctx, experiment.ID, originalRun.ID, validation, originalFailureSummary, mergeMetadataMaps(
		defaultLaunchMetadata(ExecutionModeModal, ExecutionModeModal),
		map[string]any{
			"launch_phase":              "provider_launch_failed",
			"fallback_evaluated":        true,
			"fallback_from":             ExecutionModeModal,
			"fallback_to":               ExecutionModeLocalPython,
			"fallback_reason":           fallbackSummary,
			"fallback_result":           "launching_local_python",
			"local_capability_snapshot": s.localCapability.Snapshot(),
			"error":                     fallbackSummary,
		},
		launchMetadata,
	)); err != nil {
		return launchRunResult{}, err
	}

	fallbackValidation := validation
	fallbackValidation.Resolved.ExecutionMode = ExecutionModeLocalPython
	fallbackValidation.Warnings = append(append([]string(nil), validation.Warnings...), "fallback_after_modal_launch_failure")
	revalidated, err := validateRunSpec(fallbackValidation.Resolved, templateManifest, s.config, s.localCapability)
	if err != nil {
		blockText := fmt.Sprintf("modal launch failed before provider run establishment: %s. local fallback unavailable: %s", fallbackSummary, err)
		if err := s.recordRunFailure(ctx, experiment.ID, originalRun.ID, validation, blockText, mergeMetadataMaps(
			defaultLaunchMetadata(ExecutionModeModal, ExecutionModeModal),
			map[string]any{
				"launch_phase":              "provider_launch_failed",
				"fallback_evaluated":        true,
				"fallback_from":             ExecutionModeModal,
				"fallback_to":               ExecutionModeLocalPython,
				"fallback_reason":           fallbackSummary,
				"local_fallback_blocker":    err.Error(),
				"local_capability_snapshot": s.localCapability.Snapshot(),
				"error":                     fallbackSummary,
			},
			launchMetadata,
		), "restore_modal_or_adjust_local_capability"); err != nil {
			return launchRunResult{}, err
		}
		return launchRunResult{
			RunIDs:    []string{originalRun.ID},
			Blocked:   true,
			BlockText: blockText,
		}, nil
	}

	fallbackRun, err := s.createAndLaunchRun(ctx, experiment, &originalRun.ID, candidate, specMap, revalidated, mergeMetadataMaps(
		map[string]any{
			"launch_reason":             "fallback_after_modal_launch_failure",
			"primary_provider":          ExecutionModeModal,
			"launched_provider":         ExecutionModeLocalPython,
			"fallback_from":             ExecutionModeModal,
			"fallback_to":               ExecutionModeLocalPython,
			"fallback_reason":           fallbackSummary,
			"local_capability_snapshot": s.localCapability.Snapshot(),
		},
		launchMetadata,
	))
	result := launchRunResult{
		RunIDs:   []string{originalRun.ID},
		Fallback: true,
	}
	if fallbackRun.ID != "" {
		result.RunIDs = append(result.RunIDs, fallbackRun.ID)
	}
	if err != nil {
		if fallbackRun.ID != "" && isProviderLaunchErrorForProvider(err, ExecutionModeLocalPython) {
			blockText := fmt.Sprintf("modal launch failed before provider run establishment: %s. local fallback launch failed: %s", fallbackSummary, err)
			if failureErr := s.recordRunFailure(ctx, experiment.ID, fallbackRun.ID, revalidated, blockText, mergeMetadataMaps(
				defaultLaunchMetadata(ExecutionModeModal, ExecutionModeLocalPython),
				map[string]any{
					"launch_reason":             "fallback_after_modal_launch_failure",
					"launch_phase":              "provider_launch_failed",
					"fallback_from":             ExecutionModeModal,
					"fallback_to":               ExecutionModeLocalPython,
					"fallback_reason":           fallbackSummary,
					"local_capability_snapshot": s.localCapability.Snapshot(),
					"error":                     err.Error(),
				},
				launchMetadata,
			), "restore_modal_or_adjust_local_capability"); failureErr != nil {
				return launchRunResult{}, failureErr
			}
			result.Blocked = true
			result.BlockText = blockText
			return result, nil
		}
		return launchRunResult{}, err
	}

	result.Run = fallbackRun
	result.Launched = true
	return result, nil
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

	preLaunchMetadata := mergeMetadataMaps(defaultLaunchMetadata(validation.Resolved.ExecutionMode, validation.Resolved.ExecutionMode), map[string]any{
		"launch_phase": "pre_launch",
	}, launchMetadata)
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
		return run, &providerLaunchError{Provider: validation.Resolved.ExecutionMode, Err: err}
	}

	runSpec := buildProviderRunSpec(experiment.ID, candidate, workspace, validation, specMap)
	providerRun, err := provider.LaunchRun(ctx, runSpec)
	if err != nil {
		return run, &providerLaunchError{Provider: validation.Resolved.ExecutionMode, Err: err}
	}

	providerMetadataJSON, err := runProviderMetadataJSON(validation, mergeMetadataMaps(
		defaultLaunchMetadata(validation.Resolved.ExecutionMode, validation.Resolved.ExecutionMode),
		map[string]any{"launch_phase": "launched"},
		launchMetadata,
		providerRun.Metadata,
	))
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
		CostSource:           stringFromMetadata(providerRun.Metadata, "cost_source"),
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
) (launchRunResult, error) {
	failureSummary := launchErr.Error()
	if err := s.recordRunFailure(ctx, experiment.ID, originalRun.ID, validation, failureSummary, mergeMetadataMaps(
		defaultLaunchMetadata(ExecutionModeLocalPython, ExecutionModeLocalPython),
		map[string]any{
			"launch_reason":   "preflight_failed",
			"launch_phase":    "provider_launch_failed",
			"fallback_from":   ExecutionModeLocalPython,
			"fallback_to":     ExecutionModeModal,
			"fallback_reason": failureSummary,
			"error":           failureSummary,
		},
	)); err != nil {
		return launchRunResult{}, err
	}

	promotedValidation := validation
	promotedValidation.Resolved.ExecutionMode = ExecutionModeModal
	promotedValidation.Warnings = append(append([]string(nil), validation.Warnings...), "promoted_after_local_preflight_failure")
	promotedValidation, err := validateRunSpec(promotedValidation.Resolved, templateManifest, s.config, s.localCapability)
	if err != nil {
		return launchRunResult{}, fmt.Errorf("revalidate promoted modal run: %w", err)
	}

	promotedRun, err := s.createAndLaunchRun(ctx, experiment, &originalRun.ID, candidate, specMap, promotedValidation, map[string]any{
		"launch_reason":     "promoted_after_local_preflight_failure",
		"primary_provider":  ExecutionModeLocalPython,
		"launched_provider": ExecutionModeModal,
		"fallback_from":     ExecutionModeLocalPython,
		"fallback_to":       ExecutionModeModal,
		"fallback_reason":   failureSummary,
	})
	result := launchRunResult{
		RunIDs:   []string{originalRun.ID},
		Fallback: true,
	}
	if promotedRun.ID != "" {
		result.RunIDs = append(result.RunIDs, promotedRun.ID)
	}
	if err != nil {
		if promotedRun.ID != "" && isProviderLaunchErrorForProvider(err, ExecutionModeModal) {
			blockText := fmt.Sprintf("modal promotion after local preflight failure failed: %s", err)
			if failureErr := s.recordRunFailure(ctx, experiment.ID, promotedRun.ID, promotedValidation, blockText, mergeMetadataMaps(
				defaultLaunchMetadata(ExecutionModeLocalPython, ExecutionModeModal),
				map[string]any{
					"launch_reason":   "promoted_after_local_preflight_failure",
					"launch_phase":    "provider_launch_failed",
					"fallback_from":   ExecutionModeLocalPython,
					"fallback_to":     ExecutionModeModal,
					"fallback_reason": failureSummary,
					"error":           err.Error(),
				},
			)); failureErr != nil {
				return launchRunResult{}, failureErr
			}
			result.Blocked = true
			result.BlockText = blockText
			return result, nil
		}
		return launchRunResult{}, err
	}

	result.Run = promotedRun
	result.Launched = true
	return result, nil
}

func (s *Service) buildExperimentSpec(candidate research.EngineerDispatchCandidate, manifest TemplateManifest) (map[string]any, json.RawMessage, RunSpecValidationResult, error) {
	originalRunSpec := buildAgentRunSpec(candidate, manifest, s.config)
	validation, err := validateRunSpec(originalRunSpec, manifest, s.config, s.localCapability)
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

			if workspaceManifest, err := loadWorkspaceManifest(filepath.Join(workspacePath, "manifest.json")); err == nil && strings.TrimSpace(workspaceManifest.SourceTemplatePath) != "" {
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

func isEngineer2ReviewedWorkspaceRun(candidate research.EngineerSyncCandidate) bool {
	if candidate.Iteration == nil || *candidate.Iteration <= 0 {
		return false
	}
	if candidate.ParentRunID == nil || strings.TrimSpace(*candidate.ParentRunID) == "" {
		return false
	}
	metadata := rawJSONToMap(candidate.ProviderMetadataJSON)
	return boolFromMetadata(metadata["reviewed_workspace"])
}

func (s *Service) enqueuePostRunCritic(ctx context.Context, candidate research.EngineerSyncCandidate, status providers.ProviderRunStatus, metricsJSON, providerMetadataJSON json.RawMessage, failureClass, failureStage string) {
	if s.postRunCritic == nil || !isEngineer2ReviewedWorkspaceRun(candidate) {
		return
	}
	input := buildPostRunCriticInput(candidate, status, metricsJSON, providerMetadataJSON, failureClass, failureStage)
	if err := s.postRunCritic(ctx, input); err != nil && s.logger != nil {
		s.logger.Warn("post-run critic callback",
			slog.String("run_id", candidate.RunID),
			slog.String("experiment_id", candidate.ExperimentID),
			slog.String("error", err.Error()))
	}
}

func buildPostRunCriticInput(candidate research.EngineerSyncCandidate, status providers.ProviderRunStatus, metricsJSON, providerMetadataJSON json.RawMessage, failureClass, failureStage string) PostRunCriticInput {
	logPayloadJSON, err := json.Marshal(status.LogPayload)
	if err != nil {
		logPayloadJSON = json.RawMessage(`{}`)
	}
	parentRunID := ""
	if candidate.ParentRunID != nil {
		parentRunID = strings.TrimSpace(*candidate.ParentRunID)
	}
	gitSHA := ""
	if candidate.GitSHA != nil {
		gitSHA = strings.TrimSpace(*candidate.GitSHA)
	}
	iterationNumber := 0
	if candidate.Iteration != nil {
		iterationNumber = *candidate.Iteration
	}
	return PostRunCriticInput{
		ExperimentID:         strings.TrimSpace(candidate.ExperimentID),
		ProposalID:           strings.TrimSpace(candidate.ProposalID),
		ThreadID:             strings.TrimSpace(candidate.ThreadID),
		RunID:                strings.TrimSpace(candidate.RunID),
		ParentRunID:          parentRunID,
		ProviderName:         strings.TrimSpace(candidate.ProviderName),
		ProviderRunID:        strings.TrimSpace(candidate.ProviderRunID),
		Status:               strings.TrimSpace(status.Status),
		WorkspaceURI:         strings.TrimSpace(candidate.WorkspaceURI),
		GitSHA:               gitSHA,
		IterationNumber:      iterationNumber,
		MetricsJSON:          append(json.RawMessage(nil), metricsJSON...),
		CostCents:            status.CostCents,
		StartedAt:            status.StartedAt,
		FinishedAt:           status.FinishedAt,
		Summary:              strings.TrimSpace(status.Summary),
		FailureSummary:       strings.TrimSpace(status.FailureSummary),
		FailureClass:         strings.TrimSpace(failureClass),
		FailureStage:         strings.TrimSpace(failureStage),
		ProviderMetadataJSON: append(json.RawMessage(nil), providerMetadataJSON...),
		LogPayloadJSON:       logPayloadJSON,
	}
}

func boolFromMetadata(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	default:
		return false
	}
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

func (s *Service) recordRunFailure(
	ctx context.Context,
	experimentID string,
	runID string,
	validation RunSpecValidationResult,
	failureSummary string,
	metadata map[string]any,
	recommendedActionOverride ...string,
) error {
	failureClass, failureStage, retryable, recommendedAction := classifyExperimentFailure("failed", failureSummary)
	if len(recommendedActionOverride) > 0 && strings.TrimSpace(recommendedActionOverride[0]) != "" {
		recommendedAction = strings.TrimSpace(recommendedActionOverride[0])
	}
	metadataJSON, err := runProviderMetadataJSON(validation, metadata)
	if err != nil {
		return err
	}
	return s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:              experimentID,
		RunID:                     runID,
		Status:                    "failed",
		MetricsJSON:               json.RawMessage(`{}`),
		FailureSummary:            failureSummary,
		FailureClass:              failureClass,
		FailureStage:              failureStage,
		Retryable:                 retryable,
		RecommendedOperatorAction: recommendedAction,
		ProviderMetadataJSON:      metadataJSON,
		FinishedAt:                timePointer(time.Now().UTC()),
	})
}

func defaultLaunchMetadata(primaryProvider, launchedProvider string) map[string]any {
	return map[string]any{
		"primary_provider":  primaryProvider,
		"launched_provider": launchedProvider,
	}
}

func mergeMetadataMaps(values ...map[string]any) map[string]any {
	merged := make(map[string]any)
	for _, value := range values {
		for key, item := range value {
			merged[key] = item
		}
	}
	return merged
}

func stringFromMetadata(metadata map[string]any, key string) string {
	if metadata == nil {
		return ""
	}
	if value, ok := metadata[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func isProviderLaunchError(err error) bool {
	var target *providerLaunchError
	return errors.As(err, &target)
}

func isProviderLaunchErrorForProvider(err error, provider string) bool {
	var target *providerLaunchError
	if !errors.As(err, &target) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(target.Provider), strings.TrimSpace(provider))
}

func isModalFallbackEligibleError(err error) bool {
	if !isProviderLaunchErrorForProvider(err, ExecutionModeModal) {
		return false
	}
	summary := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(summary, "modal provider not configured"):
		return true
	case strings.Contains(summary, "create modal client"):
		return true
	case strings.Contains(summary, "lookup modal app"):
		return true
	case strings.Contains(summary, "create modal sandbox"):
		return true
	case strings.Contains(summary, "resourceexhausted"):
		return true
	case strings.Contains(summary, "spend limit"):
		return true
	case strings.Contains(summary, "quota"):
		return true
	case strings.Contains(summary, "unauthenticated"):
		return true
	case strings.Contains(summary, "permissiondenied"):
		return true
	case strings.Contains(summary, "auth"):
		return true
	case providers.IsPreflightError(err):
		return true
	default:
		return false
	}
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

func rawJSONToMap(data json.RawMessage) map[string]any {
	if len(data) == 0 {
		return map[string]any{}
	}

	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		return map[string]any{}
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
	trimmed := strings.TrimSpace(uri)
	if !strings.HasPrefix(trimmed, "file://") {
		return trimmed
	}
	path, err := storage.PathFromFileURI(trimmed)
	if err != nil {
		return strings.TrimPrefix(trimmed, "file://")
	}
	return path
}

func timePointer(value time.Time) *time.Time {
	return &value
}

func providerMetadataOrEmpty(metadata json.RawMessage) json.RawMessage {
	if len(metadata) == 0 {
		return json.RawMessage(`{}`)
	}
	return metadata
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

// ClassifyExperimentFailureSummary exposes failure classification for
// cross-package contract tests: engineer2 produces the structured reason
// strings (budget_*, timeout:*, blocked:*, architect_revision:*) that this
// classifier consumes, and a round-trip test in engineer2 guards that wording
// drift cannot silently reclassify them into the generic execution bucket.
func ClassifyExperimentFailureSummary(status, failureSummary string) (class, stage string, retryable bool, action string) {
	return classifyExperimentFailure(status, failureSummary)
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
	case strings.Contains(summary, "provider_run_expired"):
		return "provider_run_expired", "sync", true, "rerun_or_verify"
	case strings.HasPrefix(summary, "budget_iteration_cap"):
		return "engineer_iteration_cap", "engineer_authoring", true, "review_iterations"
	case strings.HasPrefix(summary, "budget_total_turns"), strings.HasPrefix(summary, "budget_total_cost_cents"),
		strings.HasPrefix(summary, "budget_iteration_turns"), strings.HasPrefix(summary, "budget_iteration_tokens"):
		return "engineer_budget_exceeded", "engineer_authoring", false, "raise_budget_or_review"
	case strings.HasPrefix(summary, "budget_disk_hard_quota"):
		return "engineer_disk_exhausted", "engineer_authoring", true, "clear_workspaces_or_raise_quota"
	case strings.HasPrefix(summary, "timeout:wall_clock"):
		return "engineer_timeout", "engineer_authoring", true, "rerun_or_extend_timeout"
	case strings.HasPrefix(summary, "blocked:critic_block"):
		return "critic_block", "critic", false, "human_review"
	case strings.HasPrefix(summary, "architect_revision:"):
		return "architect_escalation", "critic", false, "architect_revises_proposal"
	case status == "timed_out" || strings.Contains(summary, "timed out") || strings.Contains(summary, "timeout"):
		return "timeout", "execution", true, "inspect_logs_and_rerun"
	case strings.Contains(summary, "local fallback unavailable"):
		return "launch", "launch", true, "restore_modal_or_adjust_local_capability"
	case strings.Contains(summary, "spend limit") || strings.Contains(summary, "quota") || strings.Contains(summary, "resourceexhausted"):
		return "resource", "launch", true, "restore_provider_capacity_or_retry"
	case strings.Contains(summary, "modal provider not configured") || strings.Contains(summary, "create modal client") || strings.Contains(summary, "lookup modal app") || strings.Contains(summary, "permissiondenied") || strings.Contains(summary, "unauthenticated"):
		return "launch", "launch", true, "fix_provider_configuration_or_retry"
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
