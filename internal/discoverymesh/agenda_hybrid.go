package discoverymesh

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

const (
	maxHybridAgendaAutoCandidates = 4
	minHybridAgendaAutoCandidates = 2
	discoveryAgendaRecentWindow   = 14 * 24 * time.Hour
	discoveryAgendaRecentLimit    = 50
	discoveryAgendaFeedHitLimit   = 6
)

type directionAgendaCandidate struct {
	Source            string  `json:"source"`
	Query             string  `json:"query"`
	TopicShard        string  `json:"topic_shard,omitempty"`
	RunMode           string  `json:"run_mode,omitempty"`
	MaxResults        int     `json:"max_results,omitempty"`
	CandidateOrigin   string  `json:"candidate_origin"`
	NoveltyClass      string  `json:"novelty_class,omitempty"`
	SignalFamily      string  `json:"signal_family,omitempty"`
	PreferredMode     string  `json:"preferred_mode,omitempty"`
	ExecutionMode     string  `json:"execution_mode,omitempty"`
	SuppressionReason string  `json:"suppression_reason,omitempty"`
	Rationale         string  `json:"rationale,omitempty"`
	ModelConfidence   float64 `json:"model_confidence,omitempty"`
	Rank              int     `json:"rank,omitempty"`
	Score             float64 `json:"score,omitempty"`
}

type directionAgendaCandidateSnapshot struct {
	Source            string  `json:"source"`
	Query             string  `json:"query"`
	CandidateOrigin   string  `json:"candidate_origin"`
	NoveltyClass      string  `json:"novelty_class,omitempty"`
	SignalFamily      string  `json:"signal_family,omitempty"`
	PreferredMode     string  `json:"preferred_mode,omitempty"`
	ExecutionMode     string  `json:"execution_mode,omitempty"`
	SuppressionReason string  `json:"suppression_reason,omitempty"`
	Rationale         string  `json:"rationale,omitempty"`
	ModelConfidence   float64 `json:"model_confidence,omitempty"`
	Rank              int     `json:"rank,omitempty"`
}

type persistedDirectionAgendaPlan struct {
	ID           string
	CandidateIDs map[string]string
}

func baselineAgendaCandidateForTask(task discoverysources.DiscoveryTask, candidateKind string) directionAgendaCandidate {
	source := strings.TrimSpace(task.Source)
	query := strings.TrimSpace(task.Query)
	return directionAgendaCandidate{
		Source:          source,
		Query:           query,
		TopicShard:      strings.TrimSpace(task.TopicShard),
		RunMode:         strings.TrimSpace(task.RunMode),
		MaxResults:      task.MaxResults,
		CandidateOrigin: "baseline",
		NoveltyClass:    baselineAgendaNoveltyClass(source, candidateKind),
		SignalFamily:    defaultAgendaSignalFamily(source, ""),
		PreferredMode:   defaultAgendaPreferredMode(source, ""),
		Rationale:       baselineAgendaRationale(source),
	}
}

func (s *Service) planDirectionAgenda(ctx context.Context, candidate research.ScoutCandidate, merged scout.MergeOutput, evidence []scout.ObservationEvidence, watch *research.DiscoveryDirectionWatch) (directionAgendaPlan, error) {
	plan := s.buildDirectionAgendaPlan(candidate, merged, evidence, watch)
	assignAgendaCandidateRanks(plan.BaselineCandidates)
	if len(plan.BaselineCandidates) == 0 {
		return plan, nil
	}

	if s.plannerAnalyzer == nil || s.sources == nil {
		return fallbackDirectionAgendaPlan(plan, "planner_unavailable", "Planner unavailable; using templated baseline agenda."), nil
	}

	taskSummary, recentTasks, feedHits, priorAgendaSources, enabledSources, err := s.loadDirectionPlanningContext(ctx, candidate, merged, plan.TopicShard, watch)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("load discovery agenda planning context", "direction_key", merged.DirectionKey, "error", err)
		}
		return fallbackDirectionAgendaPlan(plan, "planner_context_failed", "Planner context unavailable; using templated baseline agenda."), nil
	}

	request := providers.DiscoveryAgendaRequest{
		DirectionKey:         strings.TrimSpace(merged.DirectionKey),
		Summary:              firstNonEmpty(merged.DirectionSummary, candidate.Summary, candidate.Title),
		TopicShard:           strings.TrimSpace(plan.TopicShard),
		CandidateKind:        strings.TrimSpace(candidate.Kind),
		CandidateSource:      strings.TrimSpace(candidate.Source),
		CandidateTitle:       strings.TrimSpace(candidate.Title),
		CandidateSummary:     strings.TrimSpace(candidate.Summary),
		MergedRecommendation: strings.TrimSpace(merged.Recommendation),
		PredictedHorizon:     predictedHorizonLabel(merged.PredictedHorizonDays),
		StrongestScore:       merged.Score.FinalScore,
		StrongestConfidence:  merged.Score.Confidence,
		WatchStatus:          directionWatchStatusValue(watch),
		MergedCount:          directionWatchMergedCount(watch),
		SupportSources:       orderedUniqueNonEmpty(append([]string{candidate.Source}, supportSourcesFromEvidence(evidence)...)),
		PriorAgendaSources:   priorAgendaSources,
		RecentTaskSummary:    taskSummary,
		RecentTasks:          discoveryAgendaTasksFromRecords(trimDiscoveryAgendaTasksForPrompt(recentTasks, 10)),
		EnabledSources:       enabledSources,
		LatestFeedHits:       feedHits,
		BaselineCandidates:   providerAgendaCandidates(plan.BaselineCandidates),
	}

	result, err := s.plannerAnalyzer.PlanDiscoveryAgenda(ctx, request)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("plan discovery agenda", "direction_key", merged.DirectionKey, "error", err)
		}
		return fallbackDirectionAgendaPlan(plan, "planner_failed", "Planner failed; using templated baseline agenda."), nil
	}

	plan.PromptVersionID, plan.LLMRunID = s.persistDiscoveryAgendaTrace(ctx, result.Call)
	plan.Summary = firstNonEmpty(strings.TrimSpace(result.Summary), plan.Summary)
	plan.GeneratedCandidates = s.prepareGeneratedAgendaCandidates(candidate, plan.TopicShard, plan.BaselineCandidates, result.Candidates, recentTasks, priorAgendaSources)
	assignAgendaCandidateRanks(plan.GeneratedCandidates)

	selected := selectHybridAgendaCandidates(plan.BaselineCandidates, plan.GeneratedCandidates)
	if countAutoAgendaCandidates(selected) == 0 {
		summary := firstNonEmpty(plan.Summary, "Planner candidates were suppressed by guardrails; using templated baseline agenda.")
		return fallbackDirectionAgendaPlan(plan, "planner_zero_usable", summary), nil
	}

	tasks, selected := s.buildAgendaTasksFromCandidates(candidate, merged, plan.TopicShard, plan.Tasks, selected)
	if len(tasks) == 0 {
		return fallbackDirectionAgendaPlan(plan, "planner_materialization_failed", "Planner candidates did not materialize into runnable tasks; using templated baseline agenda."), nil
	}

	plan.Status = "planner_succeeded"
	plan.Tasks = tasks
	plan.SelectedCandidates = selected
	plan.Sources = agendaSourcesFromCandidates(selected)
	assignAgendaCandidateRanks(plan.BaselineCandidates)
	assignAgendaCandidateRanks(plan.GeneratedCandidates)
	return plan, nil
}

func fallbackDirectionAgendaPlan(plan directionAgendaPlan, status string, summary string) directionAgendaPlan {
	plan.Status = strings.TrimSpace(status)
	if strings.TrimSpace(summary) != "" {
		plan.Summary = strings.TrimSpace(summary)
	}
	plan.SelectedCandidates = fallbackSelectedAgendaCandidates(plan.BaselineCandidates)
	plan.Sources = agendaSourcesFromCandidates(plan.SelectedCandidates)
	assignAgendaCandidateRanks(plan.BaselineCandidates)
	assignAgendaCandidateRanks(plan.GeneratedCandidates)
	return plan
}

func (s *Service) loadDirectionPlanningContext(ctx context.Context, candidate research.ScoutCandidate, merged scout.MergeOutput, topicShard string, watch *research.DiscoveryDirectionWatch) (providers.DiscoveryAgendaTaskSummary, []research.DiscoveryTask, []providers.DiscoveryAgendaFeedHit, []string, []string, error) {
	var (
		taskSummary providers.DiscoveryAgendaTaskSummary
		recentTasks []research.DiscoveryTask
	)
	if s.research != nil && strings.TrimSpace(merged.DirectionKey) != "" {
		taskRows, err := s.research.ListDiscoveryTasks(ctx, research.ListDiscoveryTasksParams{
			Limit:        discoveryAgendaRecentLimit,
			DirectionKey: merged.DirectionKey,
		})
		if err != nil {
			return providers.DiscoveryAgendaTaskSummary{}, nil, nil, nil, nil, err
		}
		recentTasks = taskRows
		taskSummary = discoveryAgendaTaskSummaryFromTasks(taskRows)

		if detail, ok, err := s.research.GetDiscoveryDirectionDetail(ctx, merged.DirectionKey, 10); err == nil && ok {
			taskSummary = discoveryAgendaTaskSummaryFromDetail(detail.TaskSummary, taskRows)
		}
	}

	feedHits, err := s.loadLatestDiscoveryAgendaFeedHits(ctx, candidate, merged, topicShard)
	if err != nil {
		return providers.DiscoveryAgendaTaskSummary{}, nil, nil, nil, nil, err
	}

	enabledSources := []string(nil)
	if s.sources != nil {
		enabledSources = s.sources.EnabledSources()
	}
	return taskSummary, recentTasks, feedHits, directionWatchAgendaSources(watch), enabledSources, nil
}

func discoveryAgendaTaskSummaryFromTasks(tasks []research.DiscoveryTask) providers.DiscoveryAgendaTaskSummary {
	summary := providers.DiscoveryAgendaTaskSummary{}
	cutoff := time.Now().UTC().Add(-discoveryAgendaRecentWindow)
	for _, task := range tasks {
		summary.TotalCount++
		switch strings.TrimSpace(task.Status) {
		case "queued":
			summary.QueuedCount++
		case "running":
			summary.RunningCount++
		case "succeeded":
			summary.SucceededCount++
		case "failed":
			summary.FailedCount++
			if plannerTaskReferenceTime(task).After(cutoff) {
				summary.RecentFailureCount++
			}
		}
		switch discoveryAgendaTaskExecutionMode(task) {
		case "shadow":
			summary.ShadowCount++
		case "auto":
			summary.AutoCount++
		}
	}
	return summary
}

func discoveryAgendaTaskSummaryFromDetail(detail research.DiscoveryDirectionTaskSummary, recentTasks []research.DiscoveryTask) providers.DiscoveryAgendaTaskSummary {
	summary := discoveryAgendaTaskSummaryFromTasks(recentTasks)
	summary.TotalCount = detail.TotalTasks
	summary.QueuedCount = detail.QueuedTasks
	summary.RunningCount = detail.RunningTasks
	summary.SucceededCount = detail.SucceededTasks
	summary.FailedCount = detail.FailedTasks
	return summary
}

func discoveryAgendaTasksFromRecords(tasks []research.DiscoveryTask) []providers.DiscoveryAgendaTask {
	out := make([]providers.DiscoveryAgendaTask, 0, len(tasks))
	for _, task := range tasks {
		createdAt := task.CreatedAt
		updatedAt := task.UpdatedAt
		out = append(out, providers.DiscoveryAgendaTask{
			Source:        strings.TrimSpace(task.Source),
			Query:         strings.TrimSpace(task.Query),
			Status:        strings.TrimSpace(task.Status),
			ExecutionMode: discoveryAgendaTaskExecutionMode(task),
			FailureReason: strings.TrimSpace(task.Error),
			CreatedAt:     &createdAt,
			UpdatedAt:     &updatedAt,
		})
	}
	return out
}

func trimDiscoveryAgendaTasksForPrompt(tasks []research.DiscoveryTask, limit int) []research.DiscoveryTask {
	if limit <= 0 || len(tasks) <= limit {
		return tasks
	}
	return tasks[:limit]
}

func discoveryAgendaTaskExecutionMode(task research.DiscoveryTask) string {
	var payload sourceScanPayload
	if len(task.InputPayloadJSON) > 0 && json.Unmarshal(task.InputPayloadJSON, &payload) == nil {
		if strings.TrimSpace(payload.ExecutionMode) != "" {
			return strings.TrimSpace(payload.ExecutionMode)
		}
	}
	if strings.EqualFold(strings.TrimSpace(task.Source), "socialnews") {
		return "shadow"
	}
	return "auto"
}

func (s *Service) loadLatestDiscoveryAgendaFeedHits(ctx context.Context, candidate research.ScoutCandidate, merged scout.MergeOutput, topicShard string) ([]providers.DiscoveryAgendaFeedHit, error) {
	if s.research == nil || s.sources == nil {
		return nil, nil
	}

	terms := discoveryAgendaTerms(firstNonEmpty(merged.DirectionSummary, candidate.Title), candidate.Title, candidate.Summary, topicShard)
	sourceNames := []string{"releasefeeds", "socialnews", "paperswithcode"}
	out := make([]providers.DiscoveryAgendaFeedHit, 0, discoveryAgendaFeedHitLimit)
	for _, sourceName := range sourceNames {
		if !s.sources.HasSource(sourceName) {
			continue
		}
		candidates, err := s.research.ListScoutCandidates(ctx, research.ListScoutCandidatesParams{
			Limit:      12,
			Source:     sourceName,
			TopicShard: strings.TrimSpace(topicShard),
		})
		if err != nil {
			return nil, err
		}
		for _, item := range candidates {
			if !matchesDiscoveryAgendaTerms(discoveryAgendaSearchText(item.Title, item.Summary, strings.Join(item.Tags, " "), item.CanonicalURL), terms) {
				continue
			}
			out = append(out, providers.DiscoveryAgendaFeedHit{
				Source:       strings.TrimSpace(sourceName),
				Publisher:    discoveryAgendaPublisher(item.Source, item.Tags),
				Title:        strings.TrimSpace(item.Title),
				Summary:      strings.TrimSpace(item.Summary),
				CanonicalURL: strings.TrimSpace(item.CanonicalURL),
				Tags:         append([]string{}, item.Tags...),
			})
			if len(out) >= discoveryAgendaFeedHitLimit {
				return out, nil
			}
		}
	}
	return out, nil
}

func (s *Service) prepareGeneratedAgendaCandidates(candidate research.ScoutCandidate, topicShard string, baseline []directionAgendaCandidate, generated []providers.DiscoveryAgendaCandidate, recentTasks []research.DiscoveryTask, priorAgendaSources []string) []directionAgendaCandidate {
	baselineKeys := make(map[string]struct{}, len(baseline))
	for _, item := range baseline {
		baselineKeys[plannerCandidateKey(item.Source, item.Query)] = struct{}{}
	}

	exactRecentKeys := plannerRecentExactQueryKeys(recentTasks)
	recentQueriesBySource := plannerRecentQueriesBySource(recentTasks)
	seenGenerated := make(map[string]struct{}, len(generated))
	out := make([]directionAgendaCandidate, 0, len(generated))
	for _, raw := range generated {
		item := normalizeAgendaCandidate(raw, topicShard)
		item.CandidateOrigin = "generated"
		switch {
		case item.Source == "":
			item.ExecutionMode = "suppressed"
			item.SuppressionReason = "missing_source"
		case !s.sources.HasSource(item.Source):
			item.ExecutionMode = "suppressed"
			item.SuppressionReason = "source_not_enabled"
		case !plannerSourceAllowedForCandidateKind(item.Source, candidate.Kind):
			item.ExecutionMode = "suppressed"
			item.SuppressionReason = "source_not_allowed_for_kind"
		case !s.sources.AllowsSource(item.Source, topicShard):
			item.ExecutionMode = "suppressed"
			item.SuppressionReason = "source_not_allowed_for_topic"
		case item.Query == "":
			item.ExecutionMode = "suppressed"
			item.SuppressionReason = "empty_query"
		case len(item.Query) > 160:
			item.ExecutionMode = "suppressed"
			item.SuppressionReason = "query_too_long"
		default:
			key := plannerCandidateKey(item.Source, item.Query)
			if _, ok := baselineKeys[key]; ok {
				item.ExecutionMode = "suppressed"
				item.SuppressionReason = "duplicate_baseline_query"
			} else if _, ok := seenGenerated[key]; ok {
				item.ExecutionMode = "suppressed"
				item.SuppressionReason = "duplicate_generated_query"
			} else if _, ok := exactRecentKeys[key]; ok {
				item.ExecutionMode = "suppressed"
				item.SuppressionReason = "recent_exact_query"
			} else {
				seenGenerated[key] = struct{}{}
				item.Score = item.ModelConfidence
				if !containsTrimmedString(priorAgendaSources, item.Source) {
					item.Score += 10
				}
				switch item.NoveltyClass {
				case "coverage_gap":
					item.Score += 10
				case "benchmark_check", "release_monitor":
					item.Score += 5
				}
				if plannerHasNearDuplicateQuery(item.Source, item.Query, recentQueriesBySource[item.Source]) {
					item.Score -= 20
				}
				if plannerSourceFailureStreak(recentTasks, item.Source) >= 2 {
					item.Score -= 10
				}
				if item.Source == "socialnews" || item.PreferredMode == "shadow" {
					item.ExecutionMode = "shadow"
				}
			}
		}
		out = append(out, item)
	}

	sort.SliceStable(out, func(i, j int) bool {
		leftCategory := generatedCandidateSortCategory(out[i])
		rightCategory := generatedCandidateSortCategory(out[j])
		if leftCategory != rightCategory {
			return leftCategory < rightCategory
		}
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].ModelConfidence != out[j].ModelConfidence {
			return out[i].ModelConfidence > out[j].ModelConfidence
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].Query < out[j].Query
	})

	autoCount := 0
	autoSources := map[string]struct{}{}
	for i := range out {
		if out[i].ExecutionMode == "shadow" || out[i].ExecutionMode == "suppressed" {
			continue
		}
		if autoCount >= maxHybridAgendaAutoCandidates {
			out[i].ExecutionMode = "suppressed"
			out[i].SuppressionReason = "auto_limit"
			continue
		}
		if _, ok := autoSources[out[i].Source]; ok {
			out[i].ExecutionMode = "suppressed"
			out[i].SuppressionReason = "source_limit"
			continue
		}
		out[i].ExecutionMode = "auto"
		autoSources[out[i].Source] = struct{}{}
		autoCount++
	}
	return out
}

func selectHybridAgendaCandidates(baseline []directionAgendaCandidate, generated []directionAgendaCandidate) []directionAgendaCandidate {
	for i := range baseline {
		baseline[i].ExecutionMode = "suppressed"
		baseline[i].SuppressionReason = "baseline_not_selected"
	}

	selectedAuto := make([]directionAgendaCandidate, 0, maxHybridAgendaAutoCandidates)
	selectedShadow := make([]directionAgendaCandidate, 0, len(generated))
	autoSources := make(map[string]struct{}, maxHybridAgendaAutoCandidates)
	for _, item := range generated {
		switch item.ExecutionMode {
		case "auto":
			selectedAuto = append(selectedAuto, item)
			autoSources[item.Source] = struct{}{}
		case "shadow":
			selectedShadow = append(selectedShadow, item)
		}
	}
	if len(selectedAuto) == 0 {
		return nil
	}

	targetAuto := len(selectedAuto)
	if targetAuto < minHybridAgendaAutoCandidates {
		targetAuto = minHybridAgendaAutoCandidates
	}
	if targetAuto > maxHybridAgendaAutoCandidates {
		targetAuto = maxHybridAgendaAutoCandidates
	}

	for i := range baseline {
		if len(selectedAuto) >= targetAuto {
			break
		}
		if _, ok := autoSources[baseline[i].Source]; ok {
			baseline[i].SuppressionReason = "source_limit"
			continue
		}
		baseline[i].ExecutionMode = "auto"
		baseline[i].SuppressionReason = ""
		selectedAuto = append(selectedAuto, baseline[i])
		autoSources[baseline[i].Source] = struct{}{}
	}

	selected := make([]directionAgendaCandidate, 0, len(selectedAuto)+len(selectedShadow))
	selected = append(selected, selectedAuto...)
	selected = append(selected, selectedShadow...)
	return selected
}

func fallbackSelectedAgendaCandidates(baseline []directionAgendaCandidate) []directionAgendaCandidate {
	selected := make([]directionAgendaCandidate, 0, len(baseline))
	for i := range baseline {
		baseline[i].ExecutionMode = defaultAgendaPreferredMode(baseline[i].Source, baseline[i].PreferredMode)
		baseline[i].SuppressionReason = ""
		selected = append(selected, baseline[i])
	}
	return selected
}

func (s *Service) buildAgendaTasksFromCandidates(candidate research.ScoutCandidate, merged scout.MergeOutput, topicShard string, baselineTasks []discoverysources.DiscoveryTask, selected []directionAgendaCandidate) ([]discoverysources.DiscoveryTask, []directionAgendaCandidate) {
	taskMap := make(map[string]discoverysources.DiscoveryTask, len(baselineTasks))
	for _, task := range baselineTasks {
		taskMap[plannerCandidateKey(task.Source, task.Query)] = task
	}

	outTasks := make([]discoverysources.DiscoveryTask, 0, len(selected))
	outSelected := make([]directionAgendaCandidate, 0, len(selected))
	for _, item := range selected {
		if item.ExecutionMode != "auto" {
			outSelected = append(outSelected, item)
			continue
		}

		task, ok := taskMap[plannerCandidateKey(item.Source, item.Query)]
		if !ok {
			task, ok = s.plannerTaskForCandidate(item, candidate, merged, topicShard)
		}
		if !ok {
			item.ExecutionMode = "suppressed"
			item.SuppressionReason = "task_planning_failed"
			continue
		}
		outTasks = append(outTasks, task)
		outSelected = append(outSelected, item)
	}
	return outTasks, outSelected
}

func (s *Service) plannerTaskForCandidate(item directionAgendaCandidate, candidate research.ScoutCandidate, merged scout.MergeOutput, topicShard string) (discoverysources.DiscoveryTask, bool) {
	if s.sources == nil {
		return discoverysources.DiscoveryTask{}, false
	}
	request := plannerDiscoverRequest(item.Source, candidate, merged, topicShard)
	request.Query = strings.TrimSpace(item.Query)
	if item.MaxResults > 0 {
		request.MaxResults = item.MaxResults
	}
	tasks, err := s.sources.PlanTasks(item.Source, request)
	if err != nil || len(tasks) == 0 {
		return discoverysources.DiscoveryTask{}, false
	}
	return tasks[0], true
}

func (s *Service) persistDirectionAgendaPlan(ctx context.Context, directionKey string, plan directionAgendaPlan) (persistedDirectionAgendaPlan, error) {
	if s.research == nil || strings.TrimSpace(directionKey) == "" {
		return persistedDirectionAgendaPlan{}, nil
	}

	createdPlan, err := s.research.CreateDiscoveryDirectionPlan(ctx, research.CreateDiscoveryDirectionPlanParams{
		DirectionKey:          strings.TrimSpace(directionKey),
		TopicShard:            strings.TrimSpace(plan.TopicShard),
		PlanMode:              "hybrid",
		PlannerSummary:        strings.TrimSpace(plan.Summary),
		PlannerStatus:         strings.TrimSpace(plan.Status),
		PromptVersionID:       plan.PromptVersionID,
		LLMRunID:              plan.LLMRunID,
		BaselineSnapshotJSON:  mustJSON(directionAgendaSnapshots(plan.BaselineCandidates)),
		GeneratedSnapshotJSON: mustJSON(directionAgendaSnapshots(plan.GeneratedCandidates)),
		SelectedSnapshotJSON:  mustJSON(directionAgendaSnapshots(plan.SelectedCandidates)),
	})
	if err != nil {
		return persistedDirectionAgendaPlan{}, err
	}

	refs := persistedDirectionAgendaPlan{
		ID:           createdPlan.ID,
		CandidateIDs: make(map[string]string, len(plan.BaselineCandidates)+len(plan.GeneratedCandidates)),
	}
	for _, bucket := range [][]directionAgendaCandidate{plan.BaselineCandidates, plan.GeneratedCandidates} {
		for _, item := range bucket {
			row, err := s.research.CreateDiscoveryDirectionPlanCandidate(ctx, research.CreateDiscoveryDirectionPlanCandidateParams{
				PlanID:            createdPlan.ID,
				Source:            strings.TrimSpace(item.Source),
				Query:             strings.TrimSpace(item.Query),
				CandidateOrigin:   strings.TrimSpace(item.CandidateOrigin),
				NoveltyClass:      strings.TrimSpace(item.NoveltyClass),
				SignalFamily:      strings.TrimSpace(item.SignalFamily),
				Rationale:         strings.TrimSpace(item.Rationale),
				ModelConfidence:   item.ModelConfidence,
				Rank:              item.Rank,
				ExecutionMode:     firstNonEmpty(item.ExecutionMode, "suppressed"),
				SuppressionReason: strings.TrimSpace(item.SuppressionReason),
			})
			if err != nil {
				return persistedDirectionAgendaPlan{}, err
			}
			refs.CandidateIDs[plannerStorageKey(item)] = row.ID
		}
	}
	return refs, nil
}

func (s *Service) linkDirectionAgendaCandidateTask(ctx context.Context, candidateID string, taskID string) error {
	if s.research == nil || strings.TrimSpace(candidateID) == "" || strings.TrimSpace(taskID) == "" {
		return nil
	}
	if _, _, err := s.research.UpdateDiscoveryDirectionPlanCandidateTask(ctx, research.UpdateDiscoveryDirectionPlanCandidateTaskParams{
		CandidateID:           strings.TrimSpace(candidateID),
		LinkedDiscoveryTaskID: stringPointer(strings.TrimSpace(taskID)),
	}); err != nil {
		return err
	}
	return nil
}

func (s *Service) persistDiscoveryAgendaTrace(ctx context.Context, call *providers.AnalysisCall) (*string, *string) {
	if s.research == nil || call == nil {
		return nil, nil
	}
	promptVersion, err := s.research.EnsurePromptVersion(ctx, discoveryAgendaPromptVersionParams())
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("ensure discovery agenda prompt version", "error", err)
		}
		return nil, nil
	}
	promptVersionID := promptVersion.ID
	llmRunID, err := llmtrace.Persist(ctx, s.research, discoveryAgendaPromptVersionParams(), call)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("persist discovery agenda llm trace", "error", err)
		}
		return &promptVersionID, nil
	}
	return &promptVersionID, llmRunID
}

func discoveryAgendaPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(map[string]any{
		"type": "discovery_agenda_plan",
		"fields": []string{
			"summary",
			"candidates[].source",
			"candidates[].query",
			"candidates[].novelty_class",
			"candidates[].rationale",
			"candidates[].confidence",
			"candidates[].signal_family",
			"candidates[].preferred_mode",
			"candidates[].max_results",
		},
	})

	return research.EnsurePromptVersionParams{
		Name:             providers.DiscoveryAgendaPlannerPromptName,
		Role:             "planner",
		Version:          "v1",
		Template:         "Generate additive, bounded discovery agenda candidates for a watched direction and return structured JSON with rationale, novelty class, signal family, and preferred execution mode.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func providerAgendaCandidates(items []directionAgendaCandidate) []providers.DiscoveryAgendaCandidate {
	out := make([]providers.DiscoveryAgendaCandidate, 0, len(items))
	for _, item := range items {
		candidate := providers.DiscoveryAgendaCandidate{
			Source:        strings.TrimSpace(item.Source),
			Query:         strings.TrimSpace(item.Query),
			NoveltyClass:  strings.TrimSpace(item.NoveltyClass),
			Rationale:     strings.TrimSpace(item.Rationale),
			Confidence:    item.ModelConfidence,
			SignalFamily:  strings.TrimSpace(item.SignalFamily),
			PreferredMode: defaultAgendaPreferredMode(item.Source, item.PreferredMode),
		}
		if item.MaxResults > 0 {
			maxResults := item.MaxResults
			candidate.MaxResults = &maxResults
		}
		out = append(out, candidate)
	}
	return out
}

func directionAgendaSnapshots(items []directionAgendaCandidate) []directionAgendaCandidateSnapshot {
	out := make([]directionAgendaCandidateSnapshot, 0, len(items))
	for _, item := range items {
		out = append(out, directionAgendaCandidateSnapshot{
			Source:            strings.TrimSpace(item.Source),
			Query:             strings.TrimSpace(item.Query),
			CandidateOrigin:   strings.TrimSpace(item.CandidateOrigin),
			NoveltyClass:      strings.TrimSpace(item.NoveltyClass),
			SignalFamily:      strings.TrimSpace(item.SignalFamily),
			PreferredMode:     strings.TrimSpace(item.PreferredMode),
			ExecutionMode:     strings.TrimSpace(item.ExecutionMode),
			SuppressionReason: strings.TrimSpace(item.SuppressionReason),
			Rationale:         strings.TrimSpace(item.Rationale),
			ModelConfidence:   item.ModelConfidence,
			Rank:              item.Rank,
		})
	}
	return out
}

func normalizeAgendaCandidate(item providers.DiscoveryAgendaCandidate, topicShard string) directionAgendaCandidate {
	query := normalizePlannerQuery(item.Query)
	maxResults := 0
	if item.MaxResults != nil {
		maxResults = *item.MaxResults
	}
	return directionAgendaCandidate{
		Source:          strings.ToLower(strings.TrimSpace(item.Source)),
		Query:           query,
		TopicShard:      strings.TrimSpace(topicShard),
		RunMode:         plannerRunMode(item.Source),
		MaxResults:      maxResults,
		NoveltyClass:    strings.ToLower(strings.TrimSpace(item.NoveltyClass)),
		SignalFamily:    defaultAgendaSignalFamily(item.Source, item.SignalFamily),
		PreferredMode:   defaultAgendaPreferredMode(item.Source, item.PreferredMode),
		Rationale:       strings.TrimSpace(item.Rationale),
		ModelConfidence: item.Confidence,
	}
}

func normalizePlannerQuery(value string) string {
	var builder strings.Builder
	lastSpace := false
	for _, r := range strings.TrimSpace(value) {
		if r > 127 {
			continue
		}
		if unicode.IsSpace(r) {
			if builder.Len() > 0 && !lastSpace {
				builder.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		builder.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(builder.String())
}

func plannerRunMode(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), "websearch") || strings.EqualFold(strings.TrimSpace(source), "socialnews") {
		return "interactive_web"
	}
	return "api"
}

func generatedCandidateSortCategory(item directionAgendaCandidate) int {
	switch item.ExecutionMode {
	case "":
		return 0
	case "shadow":
		return 1
	default:
		return 2
	}
}

func defaultAgendaSignalFamily(source string, value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "core", "release_feed", "social_news":
		return value
	}
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "releasefeeds":
		return "release_feed"
	case "socialnews":
		return "social_news"
	default:
		return "core"
	}
}

func defaultAgendaPreferredMode(source string, value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "auto", "shadow":
		if strings.EqualFold(strings.TrimSpace(source), "socialnews") {
			return "shadow"
		}
		return value
	}
	if strings.EqualFold(strings.TrimSpace(source), "socialnews") {
		return "shadow"
	}
	return "auto"
}

func baselineAgendaNoveltyClass(source string, candidateKind string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "releasefeeds":
		return "release_monitor"
	case "socialnews":
		return "community_signal"
	case "paperswithcode":
		return "benchmark_check"
	case "github", "huggingface":
		return "implementation_followup"
	case "semanticscholar", "openalex":
		return "corroboration_followup"
	case "websearch":
		if strings.EqualFold(strings.TrimSpace(candidateKind), "repo") {
			return "implementation_followup"
		}
		return "coverage_gap"
	default:
		return "coverage_gap"
	}
}

func baselineAgendaRationale(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "github":
		return "Deterministic repo follow-up for implementations, issues, and evaluation harnesses."
	case "huggingface":
		return "Deterministic checkpoint and model-card follow-up for runnable artifacts."
	case "semanticscholar", "openalex":
		return "Deterministic corroboration pass for paper, citation, and benchmark coverage."
	case "websearch":
		return "Deterministic broad search for benchmark, release, and implementation coverage gaps."
	default:
		return "Deterministic follow-up for this source surface."
	}
}

func plannerSourceAllowedForCandidateKind(source string, candidateKind string) bool {
	source = strings.ToLower(strings.TrimSpace(source))
	switch strings.ToLower(strings.TrimSpace(candidateKind)) {
	case "repo":
		return map[string]bool{
			"github":          true,
			"websearch":       true,
			"huggingface":     true,
			"paperswithcode":  true,
			"releasefeeds":    true,
			"socialnews":      true,
			"openalex":        true,
			"semanticscholar": true,
		}[source]
	case "model":
		return map[string]bool{
			"huggingface":     true,
			"github":          true,
			"websearch":       true,
			"paperswithcode":  true,
			"releasefeeds":    true,
			"socialnews":      true,
			"openalex":        true,
			"semanticscholar": true,
		}[source]
	default:
		return map[string]bool{
			"semanticscholar": true,
			"openalex":        true,
			"github":          true,
			"huggingface":     true,
			"websearch":       true,
			"paperswithcode":  true,
			"releasefeeds":    true,
			"socialnews":      true,
		}[source]
	}
}

func agendaSourcesFromCandidates(items []directionAgendaCandidate) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item.ExecutionMode == "suppressed" {
			continue
		}
		out = append(out, item.Source)
	}
	return orderedUniqueNonEmpty(out)
}

func countAutoAgendaCandidates(items []directionAgendaCandidate) int {
	count := 0
	for _, item := range items {
		if item.ExecutionMode == "auto" {
			count++
		}
	}
	return count
}

func assignAgendaCandidateRanks(items []directionAgendaCandidate) {
	for i := range items {
		items[i].Rank = i + 1
	}
}

func plannerCandidateKey(source string, query string) string {
	return strings.ToLower(strings.TrimSpace(source)) + "|" + strings.ToLower(normalizePlannerQuery(query))
}

func plannerStorageKey(item directionAgendaCandidate) string {
	return strings.Join([]string{
		strings.TrimSpace(item.CandidateOrigin),
		strings.ToLower(strings.TrimSpace(item.Source)),
		strings.ToLower(normalizePlannerQuery(item.Query)),
	}, "|")
}

func plannedAgendaTaskByKey(tasks []discoverysources.DiscoveryTask, source string, query string) (discoverysources.DiscoveryTask, bool) {
	key := plannerCandidateKey(source, query)
	for _, task := range tasks {
		if plannerCandidateKey(task.Source, task.Query) == key {
			return task, true
		}
	}
	return discoverysources.DiscoveryTask{}, false
}

func plannerRecentExactQueryKeys(tasks []research.DiscoveryTask) map[string]struct{} {
	cutoff := time.Now().UTC().Add(-discoveryAgendaRecentWindow)
	out := make(map[string]struct{})
	for _, task := range tasks {
		if strings.TrimSpace(task.TaskKind) != "source_scan" {
			continue
		}
		if plannerTaskReferenceTime(task).Before(cutoff) {
			continue
		}
		switch strings.TrimSpace(task.Status) {
		case "queued", "succeeded":
			out[plannerCandidateKey(task.Source, task.Query)] = struct{}{}
		}
	}
	return out
}

func plannerRecentQueriesBySource(tasks []research.DiscoveryTask) map[string][]string {
	cutoff := time.Now().UTC().Add(-discoveryAgendaRecentWindow)
	out := make(map[string][]string)
	for _, task := range tasks {
		if strings.TrimSpace(task.TaskKind) != "source_scan" {
			continue
		}
		if plannerTaskReferenceTime(task).Before(cutoff) {
			continue
		}
		source := strings.ToLower(strings.TrimSpace(task.Source))
		if source == "" {
			continue
		}
		out[source] = append(out[source], task.Query)
	}
	return out
}

func plannerHasNearDuplicateQuery(source string, query string, recentQueries []string) bool {
	for _, recent := range recentQueries {
		if nearDuplicatePlannerQuery(query, recent) {
			return true
		}
	}
	return false
}

func nearDuplicatePlannerQuery(left string, right string) bool {
	leftNorm := strings.ToLower(normalizePlannerQuery(left))
	rightNorm := strings.ToLower(normalizePlannerQuery(right))
	if leftNorm == "" || rightNorm == "" {
		return false
	}
	if leftNorm == rightNorm || strings.Contains(leftNorm, rightNorm) || strings.Contains(rightNorm, leftNorm) {
		return true
	}

	leftTerms := discoveryAgendaTerms(leftNorm)
	rightTerms := discoveryAgendaTerms(rightNorm)
	if len(leftTerms) == 0 || len(rightTerms) == 0 {
		return false
	}
	rightSet := make(map[string]struct{}, len(rightTerms))
	for _, term := range rightTerms {
		rightSet[term] = struct{}{}
	}
	matches := 0
	for _, term := range leftTerms {
		if _, ok := rightSet[term]; ok {
			matches++
		}
	}
	minTerms := len(leftTerms)
	if len(rightTerms) < minTerms {
		minTerms = len(rightTerms)
	}
	return matches >= 2 && matches*2 >= minTerms
}

func plannerSourceFailureStreak(tasks []research.DiscoveryTask, source string) int {
	source = strings.ToLower(strings.TrimSpace(source))
	streak := 0
	for _, task := range tasks {
		if strings.TrimSpace(task.TaskKind) != "source_scan" {
			continue
		}
		if strings.ToLower(strings.TrimSpace(task.Source)) != source {
			continue
		}
		if strings.TrimSpace(task.Status) == "failed" {
			streak++
			continue
		}
		break
	}
	return streak
}

func plannerTaskReferenceTime(task research.DiscoveryTask) time.Time {
	ref := task.CreatedAt
	if task.ScheduledFor.After(ref) {
		ref = task.ScheduledFor
	}
	if task.UpdatedAt.After(ref) {
		ref = task.UpdatedAt
	}
	return ref
}

func predictedHorizonLabel(days int) string {
	if days <= 0 {
		return ""
	}
	if days == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", days)
}

func directionWatchStatusValue(watch *research.DiscoveryDirectionWatch) string {
	if watch == nil {
		return ""
	}
	return strings.TrimSpace(watch.Status)
}

func directionWatchMergedCount(watch *research.DiscoveryDirectionWatch) int {
	if watch == nil {
		return 0
	}
	return watch.MergedCount
}

func discoveryAgendaTerms(values ...string) []string {
	stopwords := map[string]struct{}{
		"with": {}, "from": {}, "that": {}, "this": {}, "into": {}, "across": {}, "about": {}, "their": {},
		"agents": {}, "agent": {}, "research": {}, "system": {}, "models": {}, "model": {}, "benchmark": {},
	}
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, value := range values {
		value = strings.Map(func(r rune) rune {
			switch {
			case unicode.IsLetter(r), unicode.IsNumber(r):
				return unicode.ToLower(r)
			default:
				return ' '
			}
		}, value)
		for _, token := range strings.Fields(value) {
			if len(token) < 3 {
				continue
			}
			if _, blocked := stopwords[token]; blocked {
				continue
			}
			if _, ok := seen[token]; ok {
				continue
			}
			seen[token] = struct{}{}
			out = append(out, token)
		}
	}
	return out
}

func discoveryAgendaSearchText(values ...string) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		parts = append(parts, strings.TrimSpace(value))
	}
	return strings.Join(parts, " ")
}

func matchesDiscoveryAgendaTerms(text string, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	text = strings.ToLower(text)
	for _, term := range terms {
		if strings.Contains(text, strings.ToLower(term)) {
			return true
		}
	}
	return false
}

func discoveryAgendaPublisher(source string, tags []string) string {
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		switch strings.ToLower(tag) {
		case "openai", "anthropic", "google-deepmind", "hugging-face", "pytorch", "vllm", "lm-arena":
			return tag
		}
	}
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "releasefeeds":
		return "releasefeeds"
	case "socialnews":
		return "socialnews"
	case "paperswithcode":
		return "paperswithcode"
	default:
		return strings.TrimSpace(source)
	}
}

func containsTrimmedString(values []string, target string) bool {
	target = strings.TrimSpace(target)
	for _, value := range values {
		if strings.TrimSpace(value) == target {
			return true
		}
	}
	return false
}

func stringPointer(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}
