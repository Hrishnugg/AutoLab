package providers

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const DiscoveryAgendaPlannerPromptName = "discovery-agenda-planner"

const (
	discoveryAgendaPromptSourcesLimit       = 12
	discoveryAgendaPromptRecentTasksLimit   = 6
	discoveryAgendaPromptFeedHitsLimit      = 4
	discoveryAgendaPromptBaselineLimit      = 6
	discoveryAgendaPromptSummaryMaxLen      = 320
	discoveryAgendaPromptTitleMaxLen        = 160
	discoveryAgendaPromptQueryMaxLen        = 160
	discoveryAgendaPromptRationaleMaxLen    = 200
	discoveryAgendaPromptURLMaxLen          = 200
	discoveryAgendaPromptFailureMaxLen      = 120
	discoveryAgendaPromptDirectionKeyMaxLen = 120
)

type DiscoveryAgendaRequest struct {
	DirectionKey         string                     `json:"direction_key"`
	Summary              string                     `json:"summary"`
	TopicShard           string                     `json:"topic_shard"`
	CandidateKind        string                     `json:"candidate_kind"`
	CandidateSource      string                     `json:"candidate_source"`
	CandidateTitle       string                     `json:"candidate_title"`
	CandidateSummary     string                     `json:"candidate_summary"`
	MergedRecommendation string                     `json:"merged_recommendation"`
	PredictedHorizon     string                     `json:"predicted_horizon"`
	StrongestScore       float64                    `json:"strongest_score"`
	StrongestConfidence  float64                    `json:"strongest_confidence"`
	WatchStatus          string                     `json:"watch_status"`
	MergedCount          int                        `json:"merged_count"`
	SupportSources       []string                   `json:"support_sources"`
	PriorAgendaSources   []string                   `json:"prior_agenda_sources"`
	RecentTaskSummary    DiscoveryAgendaTaskSummary `json:"recent_task_summary"`
	RecentTasks          []DiscoveryAgendaTask      `json:"recent_tasks"`
	EnabledSources       []string                   `json:"enabled_sources"`
	LatestFeedHits       []DiscoveryAgendaFeedHit   `json:"latest_feed_hits"`
	BaselineCandidates   []DiscoveryAgendaCandidate `json:"baseline_candidates"`
}

type DiscoveryAgendaTaskSummary struct {
	TotalCount         int `json:"total_count,omitempty"`
	QueuedCount        int `json:"queued_count,omitempty"`
	RunningCount       int `json:"running_count,omitempty"`
	SucceededCount     int `json:"succeeded_count,omitempty"`
	FailedCount        int `json:"failed_count,omitempty"`
	AutoCount          int `json:"auto_count,omitempty"`
	ShadowCount        int `json:"shadow_count,omitempty"`
	RecentFailureCount int `json:"recent_failure_count,omitempty"`
}

type DiscoveryAgendaTask struct {
	Source        string     `json:"source"`
	Query         string     `json:"query"`
	Status        string     `json:"status"`
	ExecutionMode string     `json:"execution_mode,omitempty"`
	FailureReason string     `json:"failure_reason,omitempty"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

type DiscoveryAgendaFeedHit struct {
	Source       string     `json:"source"`
	Publisher    string     `json:"publisher,omitempty"`
	Title        string     `json:"title"`
	Summary      string     `json:"summary,omitempty"`
	CanonicalURL string     `json:"canonical_url,omitempty"`
	PublishedAt  *time.Time `json:"published_at,omitempty"`
	Tags         []string   `json:"tags,omitempty"`
}

type DiscoveryAgendaCandidate struct {
	Source        string  `json:"source"`
	Query         string  `json:"query"`
	NoveltyClass  string  `json:"novelty_class,omitempty"`
	Rationale     string  `json:"rationale"`
	Confidence    float64 `json:"confidence,omitempty"`
	SignalFamily  string  `json:"signal_family,omitempty"`
	PreferredMode string  `json:"preferred_mode,omitempty"`
	MaxResults    *int    `json:"max_results,omitempty"`
}

type DiscoveryAgendaResult struct {
	Summary    string                     `json:"summary"`
	Candidates []DiscoveryAgendaCandidate `json:"candidates"`
	Call       *AnalysisCall              `json:"call,omitempty"`
}

func discoveryAgendaPlannerInstructions() string {
	return "You are the discovery-agenda-planner for an autonomous AI/ML research lab. You will receive the merged direction state, watch status, recent discovery task history, latest feed hits, enabled discovery sources, and the deterministic baseline agenda. Generate additive follow-up discovery candidates and return JSON that exactly matches the schema. The output may contain at most 8 candidates. Each candidate must use an enabled source, keep query text concise, keep rationale brief, set novelty_class to one of coverage_gap, benchmark_check, release_monitor, implementation_followup, corroboration_followup, or community_signal, set signal_family to one of core, release_feed, or social_news, and set preferred_mode to auto or shadow only. Confidence must be a numeric 0-100 score. Always include max_results; use null when no override is needed."
}

func buildDiscoveryAgendaInput(req DiscoveryAgendaRequest) string {
	req = compactDiscoveryAgendaRequest(req)
	return fmt.Sprintf(
		"Prompt contract: %s\nDirection key: %s\nDirection summary: %s\nTopic shard: %s\nCandidate kind: %s\nCandidate source: %s\nCandidate title: %s\nCandidate summary: %s\nMerged recommendation: %s\nPredicted horizon: %s\nStrongest score: %.2f\nStrongest confidence: %.2f\nWatch status: %s\nMerged count: %d\nSupport sources: %s\nPrior agenda sources: %s\nEnabled discovery sources: %s\nRecent direction task summary:\n%s\nRecent direction tasks:\n%s\nLatest feed hits:\n%s\nCurrent templated baseline candidates:\n%s",
		DiscoveryAgendaPlannerPromptName,
		strings.TrimSpace(req.DirectionKey),
		strings.TrimSpace(req.Summary),
		strings.TrimSpace(req.TopicShard),
		strings.TrimSpace(req.CandidateKind),
		strings.TrimSpace(req.CandidateSource),
		strings.TrimSpace(req.CandidateTitle),
		strings.TrimSpace(req.CandidateSummary),
		strings.TrimSpace(req.MergedRecommendation),
		strings.TrimSpace(req.PredictedHorizon),
		req.StrongestScore,
		req.StrongestConfidence,
		strings.TrimSpace(req.WatchStatus),
		req.MergedCount,
		marshalDiscoveryAgendaPromptValue(sortedStrings(req.SupportSources)),
		marshalDiscoveryAgendaPromptValue(sortedStrings(req.PriorAgendaSources)),
		marshalDiscoveryAgendaPromptValue(sortedStrings(req.EnabledSources)),
		marshalDiscoveryAgendaPromptValue(req.RecentTaskSummary),
		marshalDiscoveryAgendaPromptValue(req.RecentTasks),
		marshalDiscoveryAgendaPromptValue(req.LatestFeedHits),
		marshalDiscoveryAgendaPromptValue(req.BaselineCandidates),
	)
}

func compactDiscoveryAgendaRequest(req DiscoveryAgendaRequest) DiscoveryAgendaRequest {
	req.DirectionKey = compactPromptText(req.DirectionKey, discoveryAgendaPromptDirectionKeyMaxLen)
	req.Summary = compactPromptText(req.Summary, discoveryAgendaPromptSummaryMaxLen)
	req.TopicShard = compactPromptText(req.TopicShard, 64)
	req.CandidateKind = compactPromptText(req.CandidateKind, 64)
	req.CandidateSource = compactPromptText(req.CandidateSource, 64)
	req.CandidateTitle = compactPromptText(req.CandidateTitle, discoveryAgendaPromptTitleMaxLen)
	req.CandidateSummary = compactPromptText(req.CandidateSummary, discoveryAgendaPromptSummaryMaxLen)
	req.MergedRecommendation = compactPromptText(req.MergedRecommendation, 32)
	req.PredictedHorizon = compactPromptText(req.PredictedHorizon, 32)
	req.WatchStatus = compactPromptText(req.WatchStatus, 32)
	req.SupportSources = limitStrings(sortedStrings(req.SupportSources), discoveryAgendaPromptSourcesLimit)
	req.PriorAgendaSources = limitStrings(sortedStrings(req.PriorAgendaSources), discoveryAgendaPromptSourcesLimit)
	req.EnabledSources = limitStrings(sortedStrings(req.EnabledSources), discoveryAgendaPromptSourcesLimit)
	req.RecentTasks = compactDiscoveryAgendaTasks(req.RecentTasks, discoveryAgendaPromptRecentTasksLimit)
	req.LatestFeedHits = compactDiscoveryAgendaFeedHits(req.LatestFeedHits, discoveryAgendaPromptFeedHitsLimit)
	req.BaselineCandidates = compactDiscoveryAgendaCandidates(req.BaselineCandidates, discoveryAgendaPromptBaselineLimit)
	return req
}

func discoveryAgendaStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary":    map[string]any{"type": "string"},
			"candidates": discoveryAgendaCandidatesSchema(),
		},
		"required":             []string{"summary", "candidates"},
		"additionalProperties": false,
	}
}

func discoveryAgendaCandidatesSchema() map[string]any {
	return map[string]any{
		"type":     "array",
		"maxItems": 8,
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source":         map[string]any{"type": "string"},
				"query":          map[string]any{"type": "string"},
				"novelty_class":  map[string]any{"type": "string", "enum": discoveryAgendaNoveltyClasses()},
				"rationale":      map[string]any{"type": "string"},
				"confidence":     scoreSchema(),
				"signal_family":  map[string]any{"type": "string", "enum": discoveryAgendaSignalFamilies()},
				"preferred_mode": map[string]any{"type": "string", "enum": []string{"auto", "shadow"}},
				"max_results":    map[string]any{"type": []string{"integer", "null"}, "minimum": 1, "maximum": 50},
			},
			"required":             []string{"source", "query", "novelty_class", "rationale", "confidence", "signal_family", "preferred_mode", "max_results"},
			"additionalProperties": false,
		},
	}
}

func discoveryAgendaNoveltyClasses() []string {
	return []string{
		"coverage_gap",
		"benchmark_check",
		"release_monitor",
		"implementation_followup",
		"corroboration_followup",
		"community_signal",
	}
}

func discoveryAgendaSignalFamilies() []string {
	return []string{"core", "release_feed", "social_news"}
}

func normalizeDiscoveryAgendaResult(result DiscoveryAgendaResult) DiscoveryAgendaResult {
	result.Summary = strings.TrimSpace(result.Summary)
	if len(result.Candidates) > 8 {
		result.Candidates = result.Candidates[:8]
	}
	for i := range result.Candidates {
		result.Candidates[i] = normalizeDiscoveryAgendaCandidate(result.Candidates[i])
	}
	return result
}

func normalizeDiscoveryAgendaCandidate(candidate DiscoveryAgendaCandidate) DiscoveryAgendaCandidate {
	candidate.Source = strings.ToLower(strings.TrimSpace(candidate.Source))
	candidate.Query = strings.TrimSpace(candidate.Query)
	candidate.NoveltyClass = strings.ToLower(strings.TrimSpace(candidate.NoveltyClass))
	candidate.Rationale = strings.TrimSpace(candidate.Rationale)
	candidate.SignalFamily = strings.ToLower(strings.TrimSpace(candidate.SignalFamily))
	candidate.PreferredMode = strings.ToLower(strings.TrimSpace(candidate.PreferredMode))
	candidate.Confidence = math.Round(math.Max(0, math.Min(100, candidate.Confidence))*100) / 100
	if candidate.MaxResults != nil {
		value := *candidate.MaxResults
		switch {
		case value <= 0:
			candidate.MaxResults = nil
		case value > 50:
			capped := 50
			candidate.MaxResults = &capped
		default:
			copied := value
			candidate.MaxResults = &copied
		}
	}
	return candidate
}

func compactDiscoveryAgendaTasks(tasks []DiscoveryAgendaTask, limit int) []DiscoveryAgendaTask {
	if len(tasks) == 0 || limit <= 0 {
		return nil
	}
	if len(tasks) > limit {
		tasks = tasks[:limit]
	}
	out := make([]DiscoveryAgendaTask, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, DiscoveryAgendaTask{
			Source:        compactPromptText(task.Source, 64),
			Query:         compactPromptText(task.Query, discoveryAgendaPromptQueryMaxLen),
			Status:        compactPromptText(task.Status, 32),
			ExecutionMode: compactPromptText(task.ExecutionMode, 32),
			FailureReason: compactPromptText(task.FailureReason, discoveryAgendaPromptFailureMaxLen),
			CreatedAt:     task.CreatedAt,
			UpdatedAt:     task.UpdatedAt,
		})
	}
	return out
}

func compactDiscoveryAgendaFeedHits(hits []DiscoveryAgendaFeedHit, limit int) []DiscoveryAgendaFeedHit {
	if len(hits) == 0 || limit <= 0 {
		return nil
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]DiscoveryAgendaFeedHit, 0, len(hits))
	for _, hit := range hits {
		out = append(out, DiscoveryAgendaFeedHit{
			Source:       compactPromptText(hit.Source, 64),
			Publisher:    compactPromptText(hit.Publisher, 80),
			Title:        compactPromptText(hit.Title, discoveryAgendaPromptTitleMaxLen),
			Summary:      compactPromptText(hit.Summary, discoveryAgendaPromptSummaryMaxLen),
			CanonicalURL: compactPromptText(hit.CanonicalURL, discoveryAgendaPromptURLMaxLen),
			PublishedAt:  hit.PublishedAt,
			Tags:         limitStrings(sortedStrings(hit.Tags), 8),
		})
	}
	return out
}

func compactDiscoveryAgendaCandidates(candidates []DiscoveryAgendaCandidate, limit int) []DiscoveryAgendaCandidate {
	if len(candidates) == 0 || limit <= 0 {
		return nil
	}
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	out := make([]DiscoveryAgendaCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, DiscoveryAgendaCandidate{
			Source:        compactPromptText(candidate.Source, 64),
			Query:         compactPromptText(candidate.Query, discoveryAgendaPromptQueryMaxLen),
			NoveltyClass:  compactPromptText(candidate.NoveltyClass, 48),
			Rationale:     compactPromptText(candidate.Rationale, discoveryAgendaPromptRationaleMaxLen),
			Confidence:    candidate.Confidence,
			SignalFamily:  compactPromptText(candidate.SignalFamily, 32),
			PreferredMode: compactPromptText(candidate.PreferredMode, 32),
			MaxResults:    candidate.MaxResults,
		})
	}
	return out
}

func marshalDiscoveryAgendaPromptValue(value any) string {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "null"
	}
	return string(data)
}

func sortedStrings(values []string) []string {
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
	sort.Strings(out)
	return out
}

func limitStrings(values []string, limit int) []string {
	if len(values) == 0 || limit <= 0 {
		return nil
	}
	if len(values) > limit {
		values = values[:limit]
	}
	return append([]string(nil), values...)
}

func compactPromptText(value string, maxLen int) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	if maxLen <= 0 || len(value) <= maxLen {
		return value
	}
	if maxLen <= 3 {
		return value[:maxLen]
	}
	return strings.TrimSpace(value[:maxLen-3]) + "..."
}
