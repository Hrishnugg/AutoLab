package discoverymesh

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/fulltext"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

type Planner interface {
	PlanBatch(context.Context, BatchRequest) (BatchResult, error)
	WaitBatch(context.Context, string) (BatchResult, error)
	RunMerge(context.Context, MergeRequest) (MergeResult, error)
	ExecuteWorkflowTask(context.Context) (any, error)
	GetBatch(context.Context, string) (research.DiscoveryBatch, bool, error)
	ListTasks(context.Context, research.ListDiscoveryTasksParams) ([]research.DiscoveryTask, error)
	GetTask(context.Context, string) (research.DiscoveryTask, bool, error)
	ListScoutEvidence(context.Context, research.ListScoutEvidenceParams) ([]research.ScoutEvidence, error)
	RequeueRunningTasks(context.Context) error
}

type BatchRequest struct {
	TriggerKind      string
	Source           string
	Query            string
	TopicShard       string
	MaxResults       int
	SearchEngine     string
	AllowlistProfile string
	AuthProfile      string
	MaxPages         int
}

type BatchResult struct {
	BatchID       string          `json:"batch_id"`
	Status        string          `json:"status"`
	RootTaskCount int             `json:"root_task_count"`
	TaskCount     int             `json:"task_count"`
	LatestError   string          `json:"latest_error,omitempty"`
	SummaryJSON   json.RawMessage `json:"summary"`
	CreatedAt     time.Time       `json:"created_at"`
	FinishedAt    *time.Time      `json:"finished_at,omitempty"`
}

type MergeRequest struct {
	Limit      int    `json:"limit"`
	Source     string `json:"source,omitempty"`
	TopicShard string `json:"topic_shard,omitempty"`
}

type MergeResult struct {
	BatchID         string          `json:"batch_id"`
	Status          string          `json:"status"`
	Enqueued        int             `json:"enqueued"`
	ResearchItemIDs []string        `json:"research_item_ids"`
	SummaryJSON     json.RawMessage `json:"summary"`
	LatestError     string          `json:"latest_error,omitempty"`
}

type Config struct {
	CorroborateScoreThreshold      float64
	CorroborateConfidenceThreshold float64
	RevisitScoreThreshold          float64
	RevisitConfidenceThreshold     float64
	RevisitDelay                   time.Duration
	CorroborateMaxResults          int
}

type Service struct {
	logger          *slog.Logger
	research        *research.Store
	sources         *discoverysources.Service
	scout           *scout.Service
	plannerAnalyzer providers.AnalysisProvider
	fulltext        fulltext.Hydrator
	refresher       manifests.RefreshScheduler
	config          Config
}

type sourceScanPayload struct {
	Task            discoverysources.DiscoveryTask `json:"task"`
	PlanID          string                         `json:"plan_id,omitempty"`
	PlanCandidateID string                         `json:"plan_candidate_id,omitempty"`
	ExecutionMode   string                         `json:"execution_mode,omitempty"`
}

type corroboratePayload struct {
	Sources    []string `json:"sources"`
	MaxResults int      `json:"max_results"`
}

func NewService(logger *slog.Logger, researchStore *research.Store, sources *discoverysources.Service, scoutService *scout.Service, plannerAnalyzer providers.AnalysisProvider, hydrator fulltext.Hydrator, config Config) *Service {
	if config.CorroborateScoreThreshold <= 0 {
		config.CorroborateScoreThreshold = 70
	}
	if config.CorroborateConfidenceThreshold <= 0 {
		config.CorroborateConfidenceThreshold = 60
	}
	if config.RevisitScoreThreshold <= 0 {
		config.RevisitScoreThreshold = 80
	}
	if config.RevisitConfidenceThreshold <= 0 {
		config.RevisitConfidenceThreshold = 70
	}
	if config.RevisitDelay <= 0 {
		config.RevisitDelay = 14 * 24 * time.Hour
	}
	if config.CorroborateMaxResults <= 0 {
		config.CorroborateMaxResults = 5
	}

	return &Service{
		logger:          logger,
		research:        researchStore,
		sources:         sources,
		scout:           scoutService,
		plannerAnalyzer: plannerAnalyzer,
		fulltext:        hydrator,
		config:          config,
	}
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) RequeueRunningTasks(ctx context.Context) error {
	if s.research == nil {
		return fmt.Errorf("discovery mesh not configured")
	}
	return s.research.RequeueRunningDiscoveryTasks(ctx, []string{
		"source_scan",
		"corroborate",
		"hydrate_paper",
		"merge_candidate",
	})
}

func (s *Service) PlanBatch(ctx context.Context, req BatchRequest) (BatchResult, error) {
	if s.research == nil || s.sources == nil {
		return BatchResult{}, fmt.Errorf("discovery mesh not configured")
	}

	rootFiltersJSON, err := json.Marshal(map[string]any{
		"source":            strings.TrimSpace(req.Source),
		"query":             strings.TrimSpace(req.Query),
		"topic_shard":       strings.TrimSpace(req.TopicShard),
		"max_results":       req.MaxResults,
		"search_engine":     strings.TrimSpace(req.SearchEngine),
		"allowlist_profile": strings.TrimSpace(req.AllowlistProfile),
		"auth_profile":      strings.TrimSpace(req.AuthProfile),
		"max_pages":         req.MaxPages,
	})
	if err != nil {
		return BatchResult{}, fmt.Errorf("marshal discovery batch root filters: %w", err)
	}

	triggerKind := strings.TrimSpace(req.TriggerKind)
	if triggerKind == "" {
		triggerKind = "manual"
	}
	batch, err := s.research.CreateDiscoveryBatch(ctx, research.CreateDiscoveryBatchParams{
		TriggerKind:     triggerKind,
		RootFiltersJSON: rootFiltersJSON,
	})
	if err != nil {
		return BatchResult{}, err
	}

	tasks, err := s.planRootTasks(req)
	if err != nil {
		return BatchResult{}, err
	}
	if len(tasks) == 0 {
		summaryJSON, _ := json.Marshal(map[string]any{
			"task_count":      0,
			"root_task_count": 0,
		})
		if updateErr := s.research.UpdateDiscoveryBatch(ctx, research.UpdateDiscoveryBatchParams{
			ID:          batch.ID,
			Status:      "succeeded",
			SummaryJSON: summaryJSON,
			Finished:    true,
		}); updateErr != nil {
			return BatchResult{}, updateErr
		}
		fresh, _, getErr := s.research.GetDiscoveryBatch(ctx, batch.ID)
		if getErr != nil {
			return BatchResult{}, getErr
		}
		return batchResultFromRecord(fresh, 0), nil
	}

	for _, task := range tasks {
		payloadJSON, err := json.Marshal(sourceScanPayload{Task: task})
		if err != nil {
			return BatchResult{}, fmt.Errorf("marshal source scan task payload: %w", err)
		}
		if _, err := s.research.CreateDiscoveryTaskWithWorkflow(ctx, research.CreateDiscoveryTaskParams{
			BatchID:          batch.ID,
			TaskKind:         "source_scan",
			Priority:         100,
			Source:           task.Source,
			TopicShard:       task.TopicShard,
			Query:            task.Query,
			InputPayloadJSON: payloadJSON,
		}); err != nil {
			return BatchResult{}, err
		}
	}

	fresh, ok, err := s.research.GetDiscoveryBatch(ctx, batch.ID)
	if err != nil {
		return BatchResult{}, err
	}
	if !ok {
		return BatchResult{}, fmt.Errorf("planned discovery batch disappeared")
	}
	return batchResultFromRecord(fresh, len(tasks)), nil
}

func (s *Service) planRootTasks(req BatchRequest) ([]discoverysources.DiscoveryTask, error) {
	source := strings.TrimSpace(req.Source)
	request := discoverysources.DiscoverRequest{
		Query:            strings.TrimSpace(req.Query),
		TopicShard:       strings.TrimSpace(req.TopicShard),
		MaxResults:       req.MaxResults,
		SearchEngine:     strings.TrimSpace(req.SearchEngine),
		AllowlistProfile: strings.TrimSpace(req.AllowlistProfile),
		AuthProfile:      strings.TrimSpace(req.AuthProfile),
		MaxPages:         req.MaxPages,
	}
	if source != "" {
		if strings.EqualFold(source, "websearch") {
			request.RunMode = "interactive_web"
			request.DisableDefaultSince = true
		}
		return s.sources.PlanTasks(source, request)
	}
	return s.sources.PlanDefaultTasks("api", request)
}

func (s *Service) WaitBatch(ctx context.Context, batchID string) (BatchResult, error) {
	if s.research == nil {
		return BatchResult{}, fmt.Errorf("discovery mesh not configured")
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		batch, ok, err := s.research.GetDiscoveryBatch(ctx, batchID)
		if err != nil {
			return BatchResult{}, err
		}
		if !ok {
			return BatchResult{}, fmt.Errorf("discovery batch %s not found", batchID)
		}
		result := batchResultFromRecord(batch, 0)
		switch batch.Status {
		case "succeeded", "partial", "failed", "cancelled":
			return result, nil
		}

		select {
		case <-ctx.Done():
			return BatchResult{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Service) RunMerge(ctx context.Context, req MergeRequest) (MergeResult, error) {
	if s.research == nil {
		return MergeResult{}, fmt.Errorf("discovery mesh not configured")
	}

	batch, err := s.research.CreateDiscoveryBatch(ctx, research.CreateDiscoveryBatchParams{
		TriggerKind: "manual",
		RootFiltersJSON: mustJSON(map[string]any{
			"mode":        "merge_only",
			"source":      strings.TrimSpace(req.Source),
			"topic_shard": strings.TrimSpace(req.TopicShard),
			"limit":       req.Limit,
		}),
	})
	if err != nil {
		return MergeResult{}, err
	}

	candidates, err := s.research.ListMergeCandidates(ctx, research.ListScoutCandidatesParams{
		Limit:      req.Limit,
		Source:     strings.TrimSpace(req.Source),
		TopicShard: strings.TrimSpace(req.TopicShard),
	})
	if err != nil {
		return MergeResult{}, err
	}

	enqueued := 0
	researchItemIDs := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		payloadJSON, err := json.Marshal(map[string]any{
			"reason": "manual_remesh",
		})
		if err != nil {
			return MergeResult{}, fmt.Errorf("marshal merge task payload: %w", err)
		}
		if _, err := s.research.CreateDiscoveryTaskWithWorkflow(ctx, research.CreateDiscoveryTaskParams{
			BatchID:          batch.ID,
			TaskKind:         "merge_candidate",
			Priority:         150,
			TargetKind:       "research_item",
			TargetID:         &candidate.ID,
			InputPayloadJSON: payloadJSON,
		}); err != nil {
			return MergeResult{}, err
		}
		enqueued++
		researchItemIDs = append(researchItemIDs, candidate.ID)
	}

	if enqueued == 0 {
		if err := s.research.UpdateDiscoveryBatch(ctx, research.UpdateDiscoveryBatchParams{
			ID:          batch.ID,
			Status:      "succeeded",
			SummaryJSON: mustJSON(map[string]any{"task_count": 0, "enqueued": 0}),
			Finished:    true,
		}); err != nil {
			return MergeResult{}, err
		}
	}

	fresh, _, err := s.research.GetDiscoveryBatch(ctx, batch.ID)
	if err != nil {
		return MergeResult{}, err
	}
	return MergeResult{
		BatchID:         batch.ID,
		Status:          fresh.Status,
		Enqueued:        enqueued,
		ResearchItemIDs: researchItemIDs,
		SummaryJSON:     fresh.SummaryJSON,
		LatestError:     fresh.LatestError,
	}, nil
}

func (s *Service) ExecuteWorkflowTask(ctx context.Context) (any, error) {
	if s.research == nil {
		return nil, fmt.Errorf("discovery mesh not configured")
	}

	workflowRunID := jobs.WorkflowRunID(ctx)
	if workflowRunID == "" {
		return nil, fmt.Errorf("missing workflow run context")
	}

	task, ok, err := s.research.GetDiscoveryTaskForWorkflowRun(ctx, workflowRunID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("discovery task for workflow run %s not found", workflowRunID)
	}

	if err := s.research.MarkDiscoveryTaskRunning(ctx, task.ID); err != nil {
		return nil, err
	}

	var (
		result any
		status = "succeeded"
	)
	defer func() {
		resultJSON := mustJSON(result)
		errorText := ""
		if err != nil {
			status = "failed"
			errorText = err.Error()
		}
		if completeErr := s.research.CompleteDiscoveryTask(context.Background(), research.CompleteDiscoveryTaskParams{
			ID:                task.ID,
			Status:            status,
			ResultPayloadJSON: resultJSON,
			Error:             errorText,
		}); completeErr != nil && s.logger != nil {
			s.logger.Error("complete discovery task", "task_id", task.ID, "error", completeErr)
		}
	}()

	switch task.TaskKind {
	case "source_scan":
		var taskResult sourceScanTaskResult
		taskResult, status, err = s.executeSourceScanTask(ctx, task)
		result = taskResult
	case "corroborate":
		var taskResult corroborateTaskResult
		taskResult, status, err = s.executeCorroborateTask(ctx, task)
		result = taskResult
	case "hydrate_paper":
		var taskResult hydrateTaskResult
		taskResult, status, err = s.executeHydrateTask(ctx, task)
		result = taskResult
	case "merge_candidate":
		var taskResult mergeTaskResult
		taskResult, status, err = s.executeMergeTask(ctx, task)
		result = taskResult
	default:
		err = fmt.Errorf("unsupported discovery task kind %q", task.TaskKind)
	}

	return result, err
}

func (s *Service) GetBatch(ctx context.Context, id string) (research.DiscoveryBatch, bool, error) {
	return s.research.GetDiscoveryBatch(ctx, id)
}

func (s *Service) ListTasks(ctx context.Context, params research.ListDiscoveryTasksParams) ([]research.DiscoveryTask, error) {
	return s.research.ListDiscoveryTasks(ctx, params)
}

func (s *Service) GetTask(ctx context.Context, id string) (research.DiscoveryTask, bool, error) {
	return s.research.GetDiscoveryTask(ctx, id)
}

func (s *Service) ListScoutEvidence(ctx context.Context, params research.ListScoutEvidenceParams) ([]research.ScoutEvidence, error) {
	return s.research.ListScoutEvidence(ctx, params)
}

type sourceScanTaskResult struct {
	Source           string   `json:"source"`
	TopicShard       string   `json:"topic_shard"`
	ResearchItemIDs  []string `json:"research_item_ids"`
	Persisted        int      `json:"persisted"`
	Failed           int      `json:"failed"`
	EvidenceWritten  int      `json:"evidence_written"`
	MergeTasks       int      `json:"merge_tasks"`
	CorroborateTasks int      `json:"corroborate_tasks"`
	HydrateTasks     int      `json:"hydrate_tasks"`
}

type corroborateTaskResult struct {
	ResearchItemID  string   `json:"research_item_id"`
	Sources         []string `json:"sources"`
	EvidenceWritten int      `json:"evidence_written"`
	MergeTasks      int      `json:"merge_tasks"`
	Persisted       int      `json:"persisted"`
	Failed          int      `json:"failed"`
}

type hydrateTaskResult struct {
	ResearchItemID string                    `json:"research_item_id"`
	Hydration      *fulltext.HydrationResult `json:"hydration,omitempty"`
	MergeTasks     int                       `json:"merge_tasks"`
}

type mergeTaskResult struct {
	ResearchItemID       string `json:"research_item_id"`
	Recommendation       string `json:"recommendation"`
	BootstrappedEvidence int    `json:"bootstrapped_evidence"`
	RevisitScheduled     bool   `json:"revisit_scheduled"`
}

func (s *Service) executeSourceScanTask(ctx context.Context, task research.DiscoveryTask) (sourceScanTaskResult, string, error) {
	if blocked, err := s.directionWatchBlocksAutomation(ctx, task.DirectionKey); err != nil {
		return sourceScanTaskResult{}, "failed", err
	} else if blocked {
		return sourceScanTaskResult{
			Source:     task.Source,
			TopicShard: task.TopicShard,
		}, "succeeded", nil
	}

	var payload sourceScanPayload
	if len(task.InputPayloadJSON) > 0 {
		if err := json.Unmarshal(task.InputPayloadJSON, &payload); err != nil {
			return sourceScanTaskResult{}, "failed", fmt.Errorf("decode source scan task payload: %w", err)
		}
	}
	request := discoverysources.DiscoverRequest{
		Query:               firstNonEmpty(payload.Task.Query, task.Query),
		Source:              firstNonEmpty(payload.Task.Source, task.Source),
		TopicShard:          firstNonEmpty(payload.Task.TopicShard, task.TopicShard),
		RunMode:             payload.Task.RunMode,
		AuthProfile:         payload.Task.AuthProfile,
		AllowlistProfile:    payload.Task.AllowlistProfile,
		SearchEngine:        payload.Task.SearchEngine,
		MaxPages:            payload.Task.MaxPages,
		MaxResults:          payload.Task.MaxResults,
		Since:               payload.Task.Since,
		DisableDefaultSince: payload.Task.Since == nil,
	}

	result, err := s.sources.SyncSource(ctx, firstNonEmpty(payload.Task.Source, task.Source), request)
	if err != nil {
		return sourceScanTaskResult{}, "failed", err
	}

	candidates, err := s.research.ListScoutCandidatesByIDs(ctx, result.ResearchItemIDs, task.Source, task.TopicShard)
	if err != nil {
		return sourceScanTaskResult{}, "failed", err
	}

	out := sourceScanTaskResult{
		Source:          task.Source,
		TopicShard:      task.TopicShard,
		ResearchItemIDs: result.ResearchItemIDs,
		Persisted:       result.Persisted,
		Failed:          result.Failed,
	}

	for _, candidate := range candidates {
		evidence, _, err := s.scout.EvaluateCandidateEvidence(ctx, candidate)
		if err != nil {
			return out, "failed", err
		}

		for _, item := range evidence {
			if _, err := s.research.CreateScoutEvidence(ctx, research.CreateScoutEvidenceParams{
				ResearchItemID:    item.ResearchItemID,
				ObservationID:     item.ObservationID,
				DiscoveryTaskID:   task.ID,
				Source:            item.Source,
				TopicShard:        item.TopicShard,
				ScoutKey:          item.ScoutKey,
				ScoutLabel:        item.ScoutLabel,
				Recommendation:    item.Recommendation,
				RelevanceScore:    item.RelevanceScore,
				NoveltyScore:      item.NoveltyScore,
				UrgencyScore:      item.UrgencyScore,
				BridgingScore:     item.BridgingScore,
				TractabilityScore: item.TractabilityScore,
				ImpactScore:       item.ImpactScore,
				CommunityScore:    item.CommunityScore,
				StrategicFitScore: item.StrategicFitScore,
				FinalScore:        item.FinalScore,
				Confidence:        item.Confidence,
				Rationale:         item.Rationale,
				SignalsJSON:       item.SignalsJSON,
				ExplanationJSON:   item.ExplanationJSON,
				ModelProvider:     item.ModelProvider,
				ModelName:         item.ModelName,
			}); err != nil {
				return out, "failed", err
			}
			out.EvidenceWritten++
		}
		shouldCorroborate, shouldHydrate := shouldSpawnCorroboration(candidate, evidence, s.config)

		created, err := s.ensureMergeTask(ctx, task.BatchID, candidate.ID)
		if err != nil {
			return out, "failed", err
		}
		if created {
			out.MergeTasks++
		}

		if shouldCorroborate {
			created, err := s.ensureCorroborateTask(ctx, task, candidate)
			if err != nil {
				return out, "failed", err
			}
			if created {
				out.CorroborateTasks++
			}

			if shouldHydrate {
				created, err := s.ensureHydrateTask(ctx, task.BatchID, candidate.ID)
				if err != nil {
					return out, "failed", err
				}
				if created {
					out.HydrateTasks++
				}
			}
		}
	}

	status := "succeeded"
	if result.Failed > 0 {
		status = "partial"
	}
	return out, status, nil
}

func (s *Service) executeCorroborateTask(ctx context.Context, task research.DiscoveryTask) (corroborateTaskResult, string, error) {
	if task.TargetID == nil {
		return corroborateTaskResult{}, "failed", fmt.Errorf("corroborate task missing target")
	}

	candidates, err := s.research.ListScoutCandidatesByIDs(ctx, []string{*task.TargetID}, "", task.TopicShard)
	if err != nil {
		return corroborateTaskResult{}, "failed", err
	}
	if len(candidates) == 0 {
		return corroborateTaskResult{}, "failed", fmt.Errorf("corroborate target candidate not found")
	}
	candidate := candidates[0]

	var payload corroboratePayload
	if len(task.InputPayloadJSON) > 0 {
		if err := json.Unmarshal(task.InputPayloadJSON, &payload); err != nil {
			return corroborateTaskResult{}, "failed", fmt.Errorf("decode corroborate payload: %w", err)
		}
	}
	if payload.MaxResults <= 0 {
		payload.MaxResults = s.config.CorroborateMaxResults
	}
	if len(payload.Sources) == 0 {
		payload.Sources = corroborationSourcesForCandidate(task.Source, candidate.Kind)
	}

	out := corroborateTaskResult{
		ResearchItemID: candidate.ID,
		Sources:        payload.Sources,
	}

	for _, sourceName := range payload.Sources {
		result, err := s.sources.SyncSource(ctx, sourceName, corroborationRequestForSource(sourceName, candidate, task.TopicShard, payload.MaxResults))
		if err != nil {
			out.Failed++
			continue
		}
		out.Persisted += result.Persisted
		matches, err := s.research.ListScoutCandidatesByIDs(ctx, result.ResearchItemIDs, sourceName, task.TopicShard)
		if err != nil {
			return out, "failed", err
		}
		for _, match := range matches {
			evidence, _, err := s.scout.EvaluateCandidateEvidence(ctx, match)
			if err != nil {
				return out, "failed", err
			}
			for _, item := range evidence {
				if _, err := s.research.CreateScoutEvidence(ctx, research.CreateScoutEvidenceParams{
					ResearchItemID:    item.ResearchItemID,
					ObservationID:     item.ObservationID,
					DiscoveryTaskID:   task.ID,
					Source:            item.Source,
					TopicShard:        item.TopicShard,
					ScoutKey:          item.ScoutKey,
					ScoutLabel:        item.ScoutLabel,
					Recommendation:    item.Recommendation,
					RelevanceScore:    item.RelevanceScore,
					NoveltyScore:      item.NoveltyScore,
					UrgencyScore:      item.UrgencyScore,
					BridgingScore:     item.BridgingScore,
					TractabilityScore: item.TractabilityScore,
					ImpactScore:       item.ImpactScore,
					CommunityScore:    item.CommunityScore,
					StrategicFitScore: item.StrategicFitScore,
					FinalScore:        item.FinalScore,
					Confidence:        item.Confidence,
					Rationale:         item.Rationale,
					SignalsJSON:       item.SignalsJSON,
					ExplanationJSON:   item.ExplanationJSON,
					ModelProvider:     item.ModelProvider,
					ModelName:         item.ModelName,
				}); err != nil {
					return out, "failed", err
				}
				out.EvidenceWritten++
			}
			created, err := s.ensureMergeTask(ctx, task.BatchID, match.ID)
			if err != nil {
				return out, "failed", err
			}
			if created {
				out.MergeTasks++
			}
		}
	}

	status := "succeeded"
	if out.Failed > 0 {
		status = "partial"
	}
	return out, status, nil
}

func (s *Service) executeHydrateTask(ctx context.Context, task research.DiscoveryTask) (hydrateTaskResult, string, error) {
	if task.TargetID == nil {
		return hydrateTaskResult{}, "failed", fmt.Errorf("hydrate task missing target")
	}
	if s.fulltext == nil {
		return hydrateTaskResult{}, "failed", fmt.Errorf("fulltext hydrator not configured")
	}

	hydration, err := s.fulltext.HydrateResearchItem(ctx, *task.TargetID)
	if err != nil {
		return hydrateTaskResult{}, "failed", err
	}
	out := hydrateTaskResult{
		ResearchItemID: *task.TargetID,
		Hydration:      &hydration,
	}
	created, err := s.ensureMergeTask(ctx, task.BatchID, *task.TargetID)
	if err != nil {
		return out, "failed", err
	}
	if created {
		out.MergeTasks++
	}
	return out, "succeeded", nil
}

func (s *Service) executeMergeTask(ctx context.Context, task research.DiscoveryTask) (mergeTaskResult, string, error) {
	if task.TargetID == nil {
		return mergeTaskResult{}, "failed", fmt.Errorf("merge task missing target")
	}

	candidates, err := s.research.ListScoutCandidatesByIDs(ctx, []string{*task.TargetID}, "", "")
	if err != nil {
		return mergeTaskResult{}, "failed", err
	}
	if len(candidates) == 0 {
		return mergeTaskResult{}, "failed", fmt.Errorf("merge target candidate not found")
	}
	candidate := candidates[0]
	version, err := s.scout.EnsureTasteVersion(ctx)
	if err != nil {
		return mergeTaskResult{}, "failed", err
	}

	evidenceRows, err := s.research.ListLatestScoutEvidenceForResearchItem(ctx, candidate.ID)
	if err != nil {
		return mergeTaskResult{}, "failed", err
	}

	out := mergeTaskResult{
		ResearchItemID: candidate.ID,
	}

	if len(evidenceRows) == 0 {
		evidence, ensuredVersion, err := s.scout.EvaluateCandidateEvidence(ctx, candidate)
		if err != nil {
			return out, "failed", err
		}
		version = ensuredVersion
		for _, item := range evidence {
			if _, err := s.research.CreateScoutEvidence(ctx, research.CreateScoutEvidenceParams{
				ResearchItemID:    item.ResearchItemID,
				ObservationID:     item.ObservationID,
				DiscoveryTaskID:   task.ID,
				Source:            item.Source,
				TopicShard:        item.TopicShard,
				ScoutKey:          item.ScoutKey,
				ScoutLabel:        item.ScoutLabel,
				Recommendation:    item.Recommendation,
				RelevanceScore:    item.RelevanceScore,
				NoveltyScore:      item.NoveltyScore,
				UrgencyScore:      item.UrgencyScore,
				BridgingScore:     item.BridgingScore,
				TractabilityScore: item.TractabilityScore,
				ImpactScore:       item.ImpactScore,
				CommunityScore:    item.CommunityScore,
				StrategicFitScore: item.StrategicFitScore,
				FinalScore:        item.FinalScore,
				Confidence:        item.Confidence,
				Rationale:         item.Rationale,
				SignalsJSON:       item.SignalsJSON,
				ExplanationJSON:   item.ExplanationJSON,
				ModelProvider:     item.ModelProvider,
				ModelName:         item.ModelName,
			}); err != nil {
				return out, "failed", err
			}
			out.BootstrappedEvidence++
		}
		evidenceRows, err = s.research.ListLatestScoutEvidenceForResearchItem(ctx, candidate.ID)
		if err != nil {
			return out, "failed", err
		}
	}

	mergeInput := make([]scout.ObservationEvidence, 0, len(evidenceRows))
	for _, item := range evidenceRows {
		mergeInput = append(mergeInput, scout.ObservationEvidence{
			ResearchItemID:    item.ResearchItemID,
			ObservationID:     item.ObservationID,
			Source:            item.Source,
			TopicShard:        item.TopicShard,
			ScoutKey:          item.ScoutKey,
			ScoutLabel:        item.ScoutLabel,
			Recommendation:    item.Recommendation,
			RelevanceScore:    item.RelevanceScore,
			NoveltyScore:      item.NoveltyScore,
			UrgencyScore:      item.UrgencyScore,
			BridgingScore:     item.BridgingScore,
			TractabilityScore: item.TractabilityScore,
			ImpactScore:       item.ImpactScore,
			CommunityScore:    item.CommunityScore,
			StrategicFitScore: item.StrategicFitScore,
			FinalScore:        item.FinalScore,
			Confidence:        item.Confidence,
			Rationale:         item.Rationale,
			SignalsJSON:       item.SignalsJSON,
			ExplanationJSON:   item.ExplanationJSON,
			ModelProvider:     item.ModelProvider,
			ModelName:         item.ModelName,
		})
	}

	merged, err := s.scout.MergeObservationEvidence(candidate, version.ID, mergeInput)
	if err != nil {
		return out, "failed", err
	}

	if err := s.research.UpsertScoutFinding(ctx, merged.Finding); err != nil {
		return out, "failed", err
	}
	if err := s.research.UpsertTasteScore(ctx, merged.Score); err != nil {
		return out, "failed", err
	}
	if s.refresher != nil {
		if err := s.refresher.ScheduleForResearchItem(ctx, candidate.ID, "scout_mesh_merged_candidate"); err != nil {
			return out, "failed", err
		}
	}

	out.Recommendation = merged.Recommendation
	if strings.TrimSpace(merged.DirectionKey) != "" {
		if err := s.upsertDirectionWatch(ctx, candidate, merged, mergeInput, nil, nil); err != nil {
			return out, "failed", err
		}
	}
	revisitScheduled, agendaSources, nextScheduledFor, err := s.scheduleRevisitIfNeeded(ctx, candidate, merged, mergeInput)
	if err != nil {
		return out, "failed", err
	}
	out.RevisitScheduled = revisitScheduled
	if err := s.upsertDirectionWatch(ctx, candidate, merged, mergeInput, agendaSources, nextScheduledFor); err != nil {
		return out, "failed", err
	}
	if err := s.publishMergedDiscoveryEntry(ctx, candidate, merged, mergeInput, revisitScheduled, agendaSources); err != nil && s.logger != nil {
		s.logger.Error("publish merged scout discovery entry", "research_item_id", candidate.ID, "error", err)
	}
	return out, "succeeded", nil
}

func (s *Service) ensureMergeTask(ctx context.Context, batchID string, researchItemID string) (bool, error) {
	exists, err := s.research.HasPendingDiscoveryTask(ctx, batchID, "merge_candidate", "research_item", researchItemID)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	payloadJSON, _ := json.Marshal(map[string]any{"reason": "mesh_merge"})
	_, err = s.research.CreateDiscoveryTaskWithWorkflow(ctx, research.CreateDiscoveryTaskParams{
		BatchID:          batchID,
		TaskKind:         "merge_candidate",
		Priority:         150,
		TargetKind:       "research_item",
		TargetID:         &researchItemID,
		InputPayloadJSON: payloadJSON,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) ensureCorroborateTask(ctx context.Context, parentTask research.DiscoveryTask, candidate research.ScoutCandidate) (bool, error) {
	exists, err := s.research.HasPendingDiscoveryTask(ctx, parentTask.BatchID, "corroborate", "research_item", candidate.ID)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	payloadJSON, _ := json.Marshal(corroboratePayload{
		Sources:    corroborationSourcesForCandidate(parentTask.Source, candidate.Kind),
		MaxResults: s.config.CorroborateMaxResults,
	})
	_, err = s.research.CreateDiscoveryTaskWithWorkflow(ctx, research.CreateDiscoveryTaskParams{
		BatchID:          parentTask.BatchID,
		ParentTaskID:     &parentTask.ID,
		TaskKind:         "corroborate",
		Priority:         120,
		Source:           parentTask.Source,
		TopicShard:       parentTask.TopicShard,
		Query:            candidate.Title,
		TargetKind:       "research_item",
		TargetID:         &candidate.ID,
		InputPayloadJSON: payloadJSON,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) ensureHydrateTask(ctx context.Context, batchID string, researchItemID string) (bool, error) {
	exists, err := s.research.HasPendingDiscoveryTask(ctx, batchID, "hydrate_paper", "research_item", researchItemID)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	_, err = s.research.CreateDiscoveryTaskWithWorkflow(ctx, research.CreateDiscoveryTaskParams{
		BatchID:    batchID,
		TaskKind:   "hydrate_paper",
		Priority:   110,
		TargetKind: "research_item",
		TargetID:   &researchItemID,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) scheduleRevisitIfNeeded(ctx context.Context, candidate research.ScoutCandidate, merged scout.MergeOutput, evidence []scout.ObservationEvidence) (bool, []string, *time.Time, error) {
	if strings.TrimSpace(merged.DirectionKey) == "" {
		return false, nil, nil, nil
	}
	if merged.Score.FinalScore < s.config.RevisitScoreThreshold || merged.Score.Confidence < s.config.RevisitConfidenceThreshold {
		return false, nil, nil, nil
	}
	if blocked, err := s.directionWatchBlocksAutomation(ctx, merged.DirectionKey); err != nil {
		return false, nil, nil, err
	} else if blocked {
		return false, nil, nil, nil
	}

	var watch *research.DiscoveryDirectionWatch
	if s.research != nil {
		existingWatch, ok, err := s.research.GetDiscoveryDirectionWatch(ctx, merged.DirectionKey)
		if err != nil {
			return false, nil, nil, err
		}
		if ok {
			watch = &existingWatch
		}
	}

	agendaPlan, err := s.planDirectionAgenda(ctx, candidate, merged, evidence, watch)
	if err != nil {
		return false, nil, nil, err
	}
	if len(agendaPlan.SelectedCandidates) == 0 && len(agendaPlan.Tasks) == 0 {
		return false, nil, nil, nil
	}

	plannedSources := agendaPlan.Sources
	until := time.Now().UTC().Add(agendaPlan.Delay)
	exists, err := s.research.HasQueuedDirectionScan(ctx, merged.DirectionKey, agendaPlan.TopicShard, until)
	if err != nil {
		return false, nil, nil, err
	}
	if exists {
		for index := range agendaPlan.SelectedCandidates {
			if agendaPlan.SelectedCandidates[index].ExecutionMode != "auto" {
				continue
			}
			agendaPlan.SelectedCandidates[index].ExecutionMode = "suppressed"
			agendaPlan.SelectedCandidates[index].SuppressionReason = "direction_scan_already_queued"
		}
		agendaPlan.Tasks = nil
		agendaPlan.Status = "queued_duplicate"
	}
	priority := 90
	dispatchHeld := false
	if !exists {
		if dispatchPolicy, queuePriority, found, err := s.research.ResearchItemThreadAllocationHint(ctx, candidate.ID); err == nil && found {
			if dispatchPolicy == "hold" {
				dispatchHeld = true
			}
			if queuePriority > priority {
				priority = queuePriority
			}
		} else if err != nil {
			return false, nil, nil, err
		}
	}
	if dispatchHeld {
		for index := range agendaPlan.SelectedCandidates {
			if agendaPlan.SelectedCandidates[index].ExecutionMode != "auto" {
				continue
			}
			agendaPlan.SelectedCandidates[index].ExecutionMode = "suppressed"
			agendaPlan.SelectedCandidates[index].SuppressionReason = "thread_allocation_hold"
		}
		agendaPlan.Tasks = nil
		agendaPlan.Status = "dispatch_held"
	}

	persistedPlan, err := s.persistDirectionAgendaPlan(ctx, merged.DirectionKey, agendaPlan)
	if err != nil {
		return false, nil, nil, err
	}
	if exists || dispatchHeld {
		return false, plannedSources, nil, nil
	}
	if len(agendaPlan.Tasks) == 0 {
		return false, plannedSources, nil, nil
	}

	batch, err := s.research.CreateDiscoveryBatch(ctx, research.CreateDiscoveryBatchParams{
		TriggerKind: "watch_revisit",
		RootFiltersJSON: mustJSON(map[string]any{
			"direction_key":       merged.DirectionKey,
			"direction_summary":   merged.DirectionSummary,
			"topic_shard":         agendaPlan.TopicShard,
			"query":               agendaPlan.Query,
			"source":              candidate.Source,
			"planner_agenda":      true,
			"planner_sources":     agendaPlan.Sources,
			"plan_id":             persistedPlan.ID,
			"predicted_horizon":   merged.PredictedHorizonDays,
			"recommended_delay_h": int(agendaPlan.Delay.Hours()),
		}),
	})
	if err != nil {
		return false, nil, nil, err
	}

	scheduledFor := until
	for _, selected := range agendaPlan.SelectedCandidates {
		if selected.ExecutionMode != "auto" {
			continue
		}
		plannedTask, ok := plannedAgendaTaskByKey(agendaPlan.Tasks, selected.Source, selected.Query)
		if !ok {
			continue
		}
		candidateID := persistedPlan.CandidateIDs[plannerStorageKey(selected)]
		payloadJSON, _ := json.Marshal(sourceScanPayload{
			Task:            plannedTask,
			PlanID:          persistedPlan.ID,
			PlanCandidateID: candidateID,
			ExecutionMode:   selected.ExecutionMode,
		})
		createdTask, err := s.research.CreateDiscoveryTaskWithWorkflow(ctx, research.CreateDiscoveryTaskParams{
			BatchID:          batch.ID,
			TaskKind:         "source_scan",
			Priority:         priority,
			Source:           plannedTask.Source,
			TopicShard:       plannedTask.TopicShard,
			Query:            plannedTask.Query,
			DirectionKey:     merged.DirectionKey,
			ScheduledFor:     &scheduledFor,
			InputPayloadJSON: payloadJSON,
		})
		if err != nil {
			return false, nil, nil, err
		}
		if err := s.linkDirectionAgendaCandidateTask(ctx, candidateID, createdTask.ID); err != nil {
			return false, nil, nil, err
		}
	}

	return true, plannedSources, &scheduledFor, nil
}

func (s *Service) directionWatchBlocksAutomation(ctx context.Context, directionKey string) (bool, error) {
	if s.research == nil || strings.TrimSpace(directionKey) == "" {
		return false, nil
	}

	watch, ok, err := s.research.GetDiscoveryDirectionWatch(ctx, directionKey)
	if err != nil {
		return false, fmt.Errorf("get discovery direction watch: %w", err)
	}
	if !ok {
		return false, nil
	}
	return directionWatchBlocksAutomationStatus(watch.Status), nil
}

func directionWatchBlocksAutomationStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "paused", "dismissed":
		return true
	default:
		return false
	}
}

func batchResultFromRecord(batch research.DiscoveryBatch, rootTaskCount int) BatchResult {
	taskCount := 0
	if summary := decodeJSONMap(batch.SummaryJSON); summary != nil {
		taskCount = intNumber(summary["task_count"])
		if rootTaskCount == 0 {
			rootTaskCount = intNumber(summary["root_task_count"])
		}
	}
	return BatchResult{
		BatchID:       batch.ID,
		Status:        batch.Status,
		RootTaskCount: rootTaskCount,
		TaskCount:     taskCount,
		LatestError:   batch.LatestError,
		SummaryJSON:   batch.SummaryJSON,
		CreatedAt:     batch.CreatedAt,
		FinishedAt:    batch.FinishedAt,
	}
}

func primaryTopicShardFromEvidence(evidence []scout.ObservationEvidence) string {
	for _, item := range evidence {
		if strings.TrimSpace(item.TopicShard) != "" {
			return strings.TrimSpace(item.TopicShard)
		}
	}
	return ""
}

func decodeJSONMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func intNumber(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	default:
		return 0
	}
}

func mustJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return data
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}
