package discoverymesh

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

const (
	minPlannerAgendaDelay = 72 * time.Hour
	maxPlannerAgendaDelay = 21 * 24 * time.Hour
)

type directionAgendaPlan struct {
	TopicShard          string
	Query               string
	Delay               time.Duration
	Tasks               []discoverysources.DiscoveryTask
	Sources             []string
	Summary             string
	Status              string
	BaselineCandidates  []directionAgendaCandidate
	GeneratedCandidates []directionAgendaCandidate
	SelectedCandidates  []directionAgendaCandidate
	PromptVersionID     *string
	LLMRunID            *string
}

func (s *Service) buildDirectionAgendaPlan(candidate research.ScoutCandidate, merged scout.MergeOutput, evidence []scout.ObservationEvidence, watch *research.DiscoveryDirectionWatch) directionAgendaPlan {
	topicShard := primaryTopicShardFromEvidence(evidence)
	if topicShard == "" {
		topicShard = "general_ml"
	}

	query := firstNonEmpty(merged.DirectionSummary, candidate.Title)
	plan := directionAgendaPlan{
		TopicShard:          topicShard,
		Query:               query,
		Delay:               plannerAgendaDelay(s.config.RevisitDelay, candidate, merged, evidence, watch),
		Tasks:               make([]discoverysources.DiscoveryTask, 0, 4),
		Sources:             make([]string, 0, 4),
		BaselineCandidates:  make([]directionAgendaCandidate, 0, 4),
		GeneratedCandidates: make([]directionAgendaCandidate, 0, 4),
		SelectedCandidates:  make([]directionAgendaCandidate, 0, 4),
	}

	if s.sources == nil {
		return plan
	}

	seen := make(map[string]struct{}, 4)
	for _, sourceName := range plannerAgendaSources(candidate, evidence, watch) {
		request := plannerDiscoverRequest(sourceName, candidate, merged, topicShard)
		tasks, err := s.sources.PlanTasks(sourceName, request)
		if err != nil {
			continue
		}
		for _, task := range tasks {
			key := strings.Join([]string{
				strings.TrimSpace(task.Source),
				strings.TrimSpace(task.TopicShard),
				strings.TrimSpace(task.Query),
				strings.TrimSpace(task.RunMode),
			}, "|")
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			plan.Tasks = append(plan.Tasks, task)
			plan.Sources = append(plan.Sources, task.Source)
			plan.BaselineCandidates = append(plan.BaselineCandidates, baselineAgendaCandidateForTask(task, candidate.Kind))
		}
	}
	plan.Sources = orderedUniqueNonEmpty(plan.Sources)
	plan.Summary = fmt.Sprintf("Templated discovery agenda across %d source surfaces.", len(plan.Sources))
	plan.Status = "templated_only"
	return plan
}

func plannerAgendaSources(candidate research.ScoutCandidate, evidence []scout.ObservationEvidence, watch *research.DiscoveryDirectionWatch) []string {
	sources := make([]string, 0, 8)
	supportSources := orderedUniqueNonEmpty(append(
		supportSourcesFromEvidence(evidence),
		directionWatchSupportSources(watch)...,
	))
	hasBroadPaperSignal := plannerPaperSignalBreadth(supportSources) >= 2

	switch strings.TrimSpace(candidate.Kind) {
	case "repo":
		sources = append(sources, "github", "websearch", "huggingface", "openalex", "semanticscholar")
	case "model":
		sources = append(sources, "huggingface", "github", "websearch", "openalex", "semanticscholar")
	default:
		if hasBroadPaperSignal {
			sources = append(sources, "github", "websearch", "huggingface", "semanticscholar", "openalex")
		} else {
			sources = append(sources, "semanticscholar", "openalex", "github", "huggingface", "websearch")
		}
	}
	sources = append(sources, supportSources...)
	sources = append(sources, directionWatchAgendaSources(watch)...)
	sources = append(sources, candidate.Source)

	return orderedUniqueNonEmpty(sources)
}

func plannerDiscoverRequest(sourceName string, candidate research.ScoutCandidate, merged scout.MergeOutput, topicShard string) discoverysources.DiscoverRequest {
	request := discoverysources.DiscoverRequest{
		Query:      plannerQueryForSource(sourceName, candidate, merged.DirectionSummary),
		TopicShard: strings.TrimSpace(topicShard),
		MaxResults: plannerMaxResultsForSource(sourceName),
	}

	switch strings.TrimSpace(sourceName) {
	case "websearch":
		request.RunMode = "interactive_web"
		request.DisableDefaultSince = true
		request.MaxPages = 3
	case "socialnews":
		request.RunMode = "interactive_web"
		request.DisableDefaultSince = true
		request.MaxPages = 3
	case "huggingface":
		request.DisableDefaultSince = true
	}

	return request
}

func plannerQueryForSource(sourceName string, candidate research.ScoutCandidate, directionSummary string) string {
	base := firstNonEmpty(directionSummary, candidate.Title)
	switch strings.TrimSpace(sourceName) {
	case "github":
		switch strings.TrimSpace(candidate.Kind) {
		case "model":
			return strings.TrimSpace(base + " inference repo implementation benchmark")
		default:
			return strings.TrimSpace(base + " open source repo implementation benchmark")
		}
	case "huggingface":
		return strings.TrimSpace(base + " model release checkpoint benchmark")
	case "semanticscholar":
		return strings.TrimSpace(base + " research paper benchmark citation")
	case "openalex":
		return strings.TrimSpace(base + " research paper benchmark")
	case "websearch":
		return strings.TrimSpace(base + " benchmark release implementation")
	case "releasefeeds":
		return strings.TrimSpace(base + " official release benchmark note")
	case "socialnews":
		return strings.TrimSpace(base + " benchmark release discussion")
	case "paperswithcode":
		return strings.TrimSpace(base + " benchmark leaderboard task")
	default:
		return strings.TrimSpace(base)
	}
}

func plannerMaxResultsForSource(sourceName string) int {
	switch strings.TrimSpace(sourceName) {
	case "websearch":
		return 5
	case "releasefeeds":
		return 4
	case "socialnews":
		return 4
	case "paperswithcode":
		return 5
	default:
		return 8
	}
}

func plannerAgendaDelay(base time.Duration, candidate research.ScoutCandidate, merged scout.MergeOutput, evidence []scout.ObservationEvidence, watch *research.DiscoveryDirectionWatch) time.Duration {
	if base <= 0 {
		base = 14 * 24 * time.Hour
	}

	delay := base
	switch strings.TrimSpace(candidate.Kind) {
	case "repo", "model":
		delay = minDuration(delay, 7*24*time.Hour)
	}
	if strings.TrimSpace(merged.Recommendation) == "propose" {
		delay = time.Duration(float64(delay) * 0.75)
	}

	sourceInputs := append([]string{candidate.Source}, supportSourcesFromEvidence(evidence)...)
	sourceInputs = append(sourceInputs, directionWatchSupportSources(watch)...)
	sourceCount := len(orderedUniqueNonEmpty(sourceInputs))
	switch {
	case sourceCount >= 4:
		delay = time.Duration(float64(delay) * 0.70)
	case sourceCount >= 3:
		delay = time.Duration(float64(delay) * 0.80)
	case sourceCount <= 1:
		delay = time.Duration(float64(delay) * 0.90)
	}

	if watch != nil {
		switch strings.ToLower(strings.TrimSpace(watch.Status)) {
		case "active":
			if watch.MergedCount >= 3 {
				delay = time.Duration(float64(delay) * 0.85)
			}
			if len(directionWatchAgendaSources(watch)) >= 3 {
				delay = time.Duration(float64(delay) * 0.90)
			}
		case "cooling_off":
			delay = time.Duration(float64(delay) * 1.25)
		}
		if !watch.LastMergedAt.IsZero() && time.Since(watch.LastMergedAt) < 72*time.Hour && watch.MergedCount > 1 {
			delay = time.Duration(float64(delay) * 1.15)
		}
	}

	if merged.PredictedHorizonDays > 0 {
		predicted := time.Duration(merged.PredictedHorizonDays) * 24 * time.Hour
		delay = minDuration(delay, predicted)
	}

	if delay < minPlannerAgendaDelay {
		delay = minPlannerAgendaDelay
	}
	if delay > maxPlannerAgendaDelay {
		delay = maxPlannerAgendaDelay
	}
	return delay
}

func plannerPaperSignalBreadth(sources []string) int {
	count := 0
	for _, source := range orderedUniqueNonEmpty(sources) {
		switch strings.TrimSpace(source) {
		case "arxiv", "openalex", "semanticscholar":
			count++
		}
	}
	return count
}

func directionWatchSupportSources(watch *research.DiscoveryDirectionWatch) []string {
	if watch == nil {
		return nil
	}
	return decodeStringJSONArray(watch.SupportSourcesJSON)
}

func directionWatchAgendaSources(watch *research.DiscoveryDirectionWatch) []string {
	if watch == nil {
		return nil
	}
	return decodeStringJSONArray(watch.AgendaSourcesJSON)
}

func decodeStringJSONArray(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil
	}
	return orderedUniqueNonEmpty(values)
}

func (s *Service) directionWatchStatus(merged scout.MergeOutput) string {
	switch strings.TrimSpace(merged.Recommendation) {
	case "", "archive":
		return "dismissed"
	case "propose", "hydrate":
		return "active"
	}
	if merged.Score.FinalScore >= s.config.RevisitScoreThreshold && merged.Score.Confidence >= s.config.RevisitConfidenceThreshold {
		return "active"
	}
	return "cooling_off"
}

func (s *Service) upsertDirectionWatch(ctx context.Context, candidate research.ScoutCandidate, merged scout.MergeOutput, evidence []scout.ObservationEvidence, agendaSources []string, nextScheduledFor *time.Time) error {
	if s.research == nil || strings.TrimSpace(merged.DirectionKey) == "" {
		return nil
	}

	topicShard := primaryTopicShardFromEvidence(evidence)
	if topicShard == "" {
		topicShard = "general_ml"
	}
	leadResearchItemID := candidate.ID
	now := time.Now().UTC()
	var lastScheduledAt *time.Time
	if nextScheduledFor != nil {
		lastScheduledAt = &now
	}

	_, err := s.research.UpsertDiscoveryDirectionWatch(ctx, research.UpsertDiscoveryDirectionWatchParams{
		DirectionKey:            merged.DirectionKey,
		TopicShard:              topicShard,
		DirectionSummary:        firstNonEmpty(merged.DirectionSummary, candidate.Title),
		Status:                  s.directionWatchStatus(merged),
		LeadResearchItemID:      &leadResearchItemID,
		LeadSource:              candidate.Source,
		StrongestRecommendation: merged.Recommendation,
		StrongestScore:          merged.Score.FinalScore,
		StrongestConfidence:     merged.Score.Confidence,
		PredictedHorizonDays:    merged.PredictedHorizonDays,
		MergedCount:             1,
		SupportSourcesJSON:      mustJSON(supportSourcesFromEvidence(evidence)),
		AgendaSourcesJSON:       mustJSON(orderedUniqueNonEmpty(agendaSources)),
		LastMergedAt:            now,
		LastScheduledAt:         lastScheduledAt,
		NextScheduledFor:        nextScheduledFor,
		MetadataJSON: mustJSON(map[string]any{
			"research_item_id":       candidate.ID,
			"title":                  candidate.Title,
			"kind":                   candidate.Kind,
			"source":                 candidate.Source,
			"recommendation":         merged.Recommendation,
			"predicted_horizon_days": merged.PredictedHorizonDays,
		}),
	})
	if err != nil {
		return fmt.Errorf("upsert direction watch: %w", err)
	}
	return nil
}

func (s *Service) shouldPublishMergedDiscoveryEntry(merged scout.MergeOutput, evidence []scout.ObservationEvidence) bool {
	if strings.TrimSpace(merged.DirectionKey) == "" {
		return false
	}
	switch strings.TrimSpace(merged.Recommendation) {
	case "", "archive":
		return false
	case "propose", "hydrate":
		return true
	}
	supportSources := orderedUniqueNonEmpty(supportSourcesFromEvidence(evidence))
	return len(supportSources) >= 2 || (merged.Score.FinalScore >= s.config.RevisitScoreThreshold && merged.Score.Confidence >= s.config.RevisitConfidenceThreshold)
}

func (s *Service) publishMergedDiscoveryEntry(ctx context.Context, candidate research.ScoutCandidate, merged scout.MergeOutput, evidence []scout.ObservationEvidence, agendaScheduled bool, agendaSources []string) error {
	if s.research == nil || !s.shouldPublishMergedDiscoveryEntry(merged, evidence) {
		return nil
	}

	supportSources := orderedUniqueNonEmpty(append([]string{candidate.Source}, supportSourcesFromEvidence(evidence)...))
	topicShard := primaryTopicShardFromEvidence(evidence)
	if topicShard == "" {
		topicShard = "general_ml"
	}

	body := fmt.Sprintf(
		"Scout merged %q into a %s direction with score %.1f and confidence %.1f across %s.",
		candidate.Title,
		merged.Recommendation,
		merged.Score.FinalScore,
		merged.Score.Confidence,
		strings.Join(supportSources, ", "),
	)
	if agendaScheduled && len(agendaSources) > 0 {
		body += fmt.Sprintf(" Planner queued follow-up discovery across %s.", strings.Join(agendaSources, ", "))
	}

	return s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		SourceWorkflow: "scout",
		EntryType:      "insight",
		Title:          fmt.Sprintf("Scout direction: %s", firstNonEmpty(merged.DirectionSummary, candidate.Title)),
		Body:           body,
		PayloadJSON: mustJSON(map[string]any{
			"research_item_id":         candidate.ID,
			"kind":                     candidate.Kind,
			"source":                   candidate.Source,
			"recommendation":           merged.Recommendation,
			"direction_key":            merged.DirectionKey,
			"direction_summary":        merged.DirectionSummary,
			"predicted_horizon_days":   merged.PredictedHorizonDays,
			"topic_shard":              topicShard,
			"support_sources":          supportSources,
			"final_score":              merged.Score.FinalScore,
			"confidence":               merged.Score.Confidence,
			"planner_agenda_scheduled": agendaScheduled,
			"planner_sources":          orderedUniqueNonEmpty(agendaSources),
		}),
	})
}

func supportSourcesFromEvidence(evidence []scout.ObservationEvidence) []string {
	sources := make([]string, 0, len(evidence))
	for _, item := range evidence {
		sources = append(sources, item.Source)
	}
	return orderedUniqueNonEmpty(sources)
}

func orderedUniqueNonEmpty(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func minDuration(a, b time.Duration) time.Duration {
	if a <= 0 {
		return b
	}
	if b <= 0 {
		return a
	}
	if a < b {
		return a
	}
	return b
}
