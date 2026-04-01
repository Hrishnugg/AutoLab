package taste

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Comparator interface {
	RunComparison(context.Context, ComparisonRequest) (ComparisonResult, error)
}

type OutcomeBackfiller interface {
	RunOutcomeBackfill(context.Context, OutcomeBackfillRequest) (OutcomeBackfillResult, error)
}

type RollupRefresher interface {
	RefreshRollups(context.Context, RollupRefreshRequest) (RollupRefreshResult, error)
}

type ComparisonRequest struct {
	BaselineVersionID    string     `json:"baseline_version_id,omitempty"`
	BaselineVersionName  string     `json:"baseline_version_name,omitempty"`
	CandidateVersionID   string     `json:"candidate_version_id,omitempty"`
	CandidateVersionName string     `json:"candidate_version_name,omitempty"`
	Source               string     `json:"source,omitempty"`
	TopicShards          []string   `json:"topic_shards,omitempty"`
	FromDate             *time.Time `json:"from_date,omitempty"`
	ToDate               *time.Time `json:"to_date,omitempty"`
	SampleLimit          int        `json:"sample_limit,omitempty"`
	Async                *bool      `json:"async,omitempty"`
}

type ComparisonResult struct {
	ComparisonRunID      string  `json:"comparison_run_id"`
	BaselineVersionID    string  `json:"baseline_version_id"`
	BaselineVersionName  string  `json:"baseline_version_name"`
	CandidateVersionID   string  `json:"candidate_version_id"`
	CandidateVersionName string  `json:"candidate_version_name"`
	Sampled              int     `json:"sampled"`
	StoredExamples       int     `json:"stored_examples"`
	WinnerVersionID      string  `json:"winner_version_id,omitempty"`
	WinnerVersionName    string  `json:"winner_version_name,omitempty"`
	CompositeDelta       float64 `json:"composite_delta"`
	Status               string  `json:"status"`
}

type OutcomeBackfillRequest struct {
	Limit int   `json:"limit,omitempty"`
	Async *bool `json:"async,omitempty"`
}

type OutcomeBackfillResult struct {
	Processed        int `json:"processed"`
	Updated          int `json:"updated"`
	ThreadRollupJobs int `json:"thread_rollup_jobs"`
}

type RollupRefreshRequest struct {
	ThreadID  string `json:"thread_id,omitempty"`
	VersionID string `json:"version_id,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type RollupRefreshResult struct {
	Processed           int      `json:"processed"`
	Updated             int      `json:"updated"`
	ThreadIDs           []string `json:"thread_ids"`
	PortfolioSnapshotID string   `json:"portfolio_snapshot_id,omitempty"`
}

type historicalAssessment struct {
	paper                  historicalPaper
	assessment             providers.ScoutAssessment
	predictedScoresJSON    json.RawMessage
	predictedDirectionJSON json.RawMessage
	outcomeSnapshotJSON    json.RawMessage
	outcomeScore           float64
}

type comparisonExample struct {
	baseline        historicalAssessment
	candidate       historicalAssessment
	baselineTop     bool
	candidateTop    bool
	actualTop       bool
	winnerVersionID *string
	scoreDelta      float64
	confidenceDelta float64
}

func (s *Service) WithScheduler(scheduler Scheduler) *Service {
	s.scheduler = scheduler
	return s
}

func (s *Service) RunComparison(ctx context.Context, req ComparisonRequest) (ComparisonResult, error) {
	if s.research == nil {
		return ComparisonResult{}, fmt.Errorf("taste service not configured")
	}
	baselineVersion, err := s.resolveComparisonVersion(ctx, req.BaselineVersionID, req.BaselineVersionName)
	if err != nil {
		return ComparisonResult{}, err
	}
	candidateVersion, err := s.resolveComparisonVersion(ctx, req.CandidateVersionID, req.CandidateVersionName)
	if err != nil {
		return ComparisonResult{}, err
	}
	if baselineVersion.ID == candidateVersion.ID {
		return ComparisonResult{}, fmt.Errorf("taste comparison requires two distinct versions")
	}

	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "openalex"
	}
	if source != "openalex" {
		return ComparisonResult{}, fmt.Errorf("unsupported comparison source %q", source)
	}

	fromDate, toDate := defaultBacktestWindow(req.FromDate, req.ToDate)
	sampleLimit := req.SampleLimit
	if sampleLimit <= 0 {
		sampleLimit = s.cfg.BacktestSampleLimit
	}
	topicShards := coalesceTopicShards(req.TopicShards, s.cfg.DefaultTopicShards)

	papers, err := s.buildHistoricalDataset(ctx, source, topicShards, *fromDate, *toDate, sampleLimit)
	if err != nil {
		return ComparisonResult{}, err
	}
	candidateOutcomes := computeHistoricalOutcomeScores(papers)
	cohortHash := hashHistoricalCohort(papers)

	workflowRunID := jobs.WorkflowRunID(ctx)
	var workflowRunPtr *string
	if workflowRunID != "" {
		workflowRunPtr = &workflowRunID
	}
	topicJSON := mustMarshal(topicShards)
	run, err := s.research.CreateTasteComparisonRun(ctx, research.CreateTasteComparisonRunParams{
		WorkflowRunID:      workflowRunPtr,
		BaselineVersionID:  baselineVersion.ID,
		CandidateVersionID: candidateVersion.ID,
		Source:             source,
		TopicShardsJSON:    topicJSON,
		FromDate:           fromDate,
		ToDate:             toDate,
		SampleLimit:        sampleLimit,
		CohortHash:         cohortHash,
		Status:             "running",
	})
	if err != nil {
		return ComparisonResult{}, err
	}

	result := ComparisonResult{
		ComparisonRunID:      run.ID,
		BaselineVersionID:    baselineVersion.ID,
		BaselineVersionName:  baselineVersion.Name,
		CandidateVersionID:   candidateVersion.ID,
		CandidateVersionName: candidateVersion.Name,
		Sampled:              len(papers),
		Status:               "succeeded",
	}

	baselineAssessments, baselineMetrics, err := s.scoreHistoricalDatasetDetailed(ctx, baselineVersion, papers, candidateOutcomes)
	if err != nil {
		_ = s.research.CompleteTasteComparisonRun(ctx, research.CompleteTasteComparisonRunParams{
			ID:     run.ID,
			Status: "failed",
			Error:  err.Error(),
		})
		return ComparisonResult{}, err
	}
	candidateAssessments, candidateMetrics, err := s.scoreHistoricalDatasetDetailed(ctx, candidateVersion, papers, candidateOutcomes)
	if err != nil {
		_ = s.research.CompleteTasteComparisonRun(ctx, research.CompleteTasteComparisonRunParams{
			ID:     run.ID,
			Status: "failed",
			Error:  err.Error(),
		})
		return ComparisonResult{}, err
	}

	examples, summaryMetrics, winnerVersionID, compositeDelta := s.buildComparisonExamplesAndSummary(ctx, baselineVersion, candidateVersion, baselineAssessments, baselineMetrics, candidateAssessments, candidateMetrics)
	for _, example := range examples {
		winner := example.winnerVersionID
		if err := s.research.CreateTasteComparisonExample(ctx, research.CreateTasteComparisonExampleParams{
			ComparisonRunID:                 run.ID,
			Source:                          example.baseline.paper.Source,
			ExternalID:                      example.baseline.paper.ExternalID,
			CanonicalKey:                    example.baseline.paper.CanonicalKey,
			CanonicalURL:                    example.baseline.paper.CanonicalURL,
			Title:                           example.baseline.paper.Title,
			TopicShard:                      example.baseline.paper.TopicShard,
			PublishedAt:                     example.baseline.paper.PublishedAt,
			InputSnapshotJSON:               mustMarshal(map[string]any{"title": example.baseline.paper.Title, "summary": example.baseline.paper.Summary, "tags": example.baseline.paper.Tags, "metadata": example.baseline.paper.Metadata}),
			OutcomeSnapshotJSON:             example.baseline.outcomeSnapshotJSON,
			BaselinePredictedScoresJSON:     example.baseline.predictedScoresJSON,
			BaselinePredictedDirectionJSON:  example.baseline.predictedDirectionJSON,
			CandidatePredictedScoresJSON:    example.candidate.predictedScoresJSON,
			CandidatePredictedDirectionJSON: example.candidate.predictedDirectionJSON,
			ScoreDelta:                      example.scoreDelta,
			ConfidenceDelta:                 example.confidenceDelta,
			BaselineTopDecile:               example.baselineTop,
			CandidateTopDecile:              example.candidateTop,
			ActualTopDecile:                 example.actualTop,
			WinnerVersionID:                 winner,
		}); err != nil {
			return ComparisonResult{}, err
		}
	}
	result.StoredExamples = len(examples)

	reportMarkdown, reportJSON := buildComparisonReport(run, baselineVersion, candidateVersion, summaryMetrics)
	reportMarkdownURI, reportJSONURI, saveErr := s.saveComparisonArtifacts(ctx, run.ID, reportMarkdown, reportJSON)
	if saveErr != nil {
		return ComparisonResult{}, saveErr
	}
	if err := s.research.CompleteTasteComparisonRun(ctx, research.CompleteTasteComparisonRunParams{
		ID:                 run.ID,
		Status:             "succeeded",
		SummaryMetricsJSON: mustMarshal(summaryMetrics),
		ReportMarkdownURI:  reportMarkdownURI,
		ReportJSONURI:      reportJSONURI,
		WinnerVersionID:    winnerVersionID,
	}); err != nil {
		return ComparisonResult{}, err
	}

	result.CompositeDelta = compositeDelta
	if winnerVersionID != nil {
		result.WinnerVersionID = *winnerVersionID
		switch *winnerVersionID {
		case baselineVersion.ID:
			result.WinnerVersionName = baselineVersion.Name
		case candidateVersion.ID:
			result.WinnerVersionName = candidateVersion.Name
		}
	}

	if s.scheduler != nil {
		_ = s.scheduler.ScheduleRollupRefresh(ctx, RollupRefreshRequest{VersionID: baselineVersion.ID, Reason: "taste_compare"})
		_ = s.scheduler.ScheduleRollupRefresh(ctx, RollupRefreshRequest{VersionID: candidateVersion.ID, Reason: "taste_compare"})
	}

	return result, nil
}

func (s *Service) RunOutcomeBackfill(ctx context.Context, req OutcomeBackfillRequest) (OutcomeBackfillResult, error) {
	if s.research == nil {
		return OutcomeBackfillResult{}, fmt.Errorf("taste service not configured")
	}
	limit := req.Limit
	candidates, err := s.research.ListOutcomeSignalCandidates(ctx, limit)
	if err != nil {
		return OutcomeBackfillResult{}, err
	}
	result := OutcomeBackfillResult{Processed: len(candidates)}
	threadIDs := map[string]struct{}{}
	for _, candidate := range candidates {
		metadata := decodeObject(candidate.MetadataJSON)
		components := normalizeOutcomeComponents(candidate.CitationCount, candidate.OwnAdoptionCount+candidate.RelatedAdoptionCount, candidate.DerivativeRepoCount, candidate.DerivativeModelCount)
		evidence := map[string]any{
			"title":                  candidate.Title,
			"kind":                   candidate.Kind,
			"source":                 candidate.Source,
			"canonical_url":          candidate.CanonicalURL,
			"citation_count":         candidate.CitationCount,
			"own_adoption_count":     candidate.OwnAdoptionCount,
			"related_adoption_count": candidate.RelatedAdoptionCount,
			"derivative_repo_count":  candidate.DerivativeRepoCount,
			"derivative_model_count": candidate.DerivativeModelCount,
			"thread_ids":             candidate.ThreadIDs,
			"openalex_id":            metadata["openalex_id"],
			"model_id":               metadata["model_id"],
			"full_name":              metadata["full_name"],
			"component_breakdown": map[string]any{
				"influence_score":         components.InfluenceScore,
				"adoption_score":          components.AdoptionScore,
				"derivative_signal_score": components.DerivativeSignal,
			},
		}
		if _, err := s.research.UpsertTasteOutcomeSignal(ctx, research.UpsertTasteOutcomeSignalParams{
			ResearchItemID:          candidate.ResearchItemID,
			CitationCount:           candidate.CitationCount,
			InfluenceScore:          components.InfluenceScore,
			DerivativeRepoCount:     candidate.DerivativeRepoCount,
			DerivativeModelCount:    candidate.DerivativeModelCount,
			DownstreamAdoptionCount: candidate.OwnAdoptionCount + candidate.RelatedAdoptionCount,
			AdoptionScore:           components.AdoptionScore,
			OverallOutcomeScore:     components.OverallScore,
			EvidenceJSON:            mustMarshal(evidence),
		}); err != nil {
			return OutcomeBackfillResult{}, err
		}
		result.Updated++
		for _, threadID := range candidate.ThreadIDs {
			threadIDs[threadID] = struct{}{}
		}
	}

	if len(threadIDs) > 0 {
		if s.scheduler != nil {
			for threadID := range threadIDs {
				if err := s.scheduler.ScheduleRollupRefresh(ctx, RollupRefreshRequest{
					ThreadID: threadID,
					Reason:   "taste_outcome_backfill",
				}); err == nil {
					result.ThreadRollupJobs++
				}
			}
		} else {
			refresh, err := s.RefreshRollups(ctx, RollupRefreshRequest{
				Reason: "taste_outcome_backfill",
				Limit:  len(threadIDs),
			})
			if err != nil {
				return OutcomeBackfillResult{}, err
			}
			result.ThreadRollupJobs = refresh.Updated
		}
	}

	return result, nil
}

func (s *Service) RefreshRollups(ctx context.Context, req RollupRefreshRequest) (RollupRefreshResult, error) {
	if s.research == nil {
		return RollupRefreshResult{}, fmt.Errorf("taste service not configured")
	}
	version, err := s.resolveComparisonVersion(ctx, req.VersionID, "")
	if err != nil {
		return RollupRefreshResult{}, err
	}
	candidates, err := s.research.ListTasteRollupCandidates(ctx, research.ListTasteRollupCandidatesParams{
		ThreadID:  strings.TrimSpace(req.ThreadID),
		VersionID: version.ID,
		Limit:     req.Limit,
	})
	if err != nil {
		return RollupRefreshResult{}, err
	}

	comparisonRun, hasComparison, err := s.research.GetLatestTasteComparisonRunForVersion(ctx, version.ID)
	if err != nil {
		return RollupRefreshResult{}, err
	}
	comparisonSummary := map[string]any{}
	if hasComparison {
		comparisonSummary = decodeObject(comparisonRun.SummaryMetricsJSON)
	}
	backtestSnapshot, _ := s.mustLatestSnapshot(ctx, version.ID, "backtest")
	convergenceSnapshot, _ := s.mustLatestSnapshot(ctx, version.ID, "convergence")
	internalSnapshot, _ := s.mustLatestSnapshot(ctx, version.ID, "internal_consistency")

	result := RollupRefreshResult{
		Processed: len(candidates),
		ThreadIDs: make([]string, 0, len(candidates)),
	}
	for _, candidate := range candidates {
		rollup := buildThreadRollup(version, candidate, comparisonSummary, backtestSnapshot, convergenceSnapshot, internalSnapshot)
		if hasComparison {
			rollup.ComparisonRunID = &comparisonRun.ID
		}
		if _, err := s.research.UpsertThreadTasteRollup(ctx, research.UpsertThreadTasteRollupParams{
			ThreadID:              candidate.ThreadID,
			VersionID:             version.ID,
			ComparisonRunID:       rollup.ComparisonRunID,
			QualityScore:          rollup.QualityScore,
			CalibrationConfidence: rollup.CalibrationConfidence,
			OutcomeMomentum:       rollup.OutcomeMomentum,
			EvidenceBreadth:       rollup.EvidenceBreadth,
			AllocationHintJSON:    rollup.AllocationHintJSON,
			PayloadJSON:           rollup.PayloadJSON,
		}); err != nil {
			return RollupRefreshResult{}, err
		}
		result.Updated++
		result.ThreadIDs = append(result.ThreadIDs, candidate.ThreadID)
	}

	snapshotID, err := s.writePortfolioSnapshot(ctx, version.ID, version.Name)
	if err != nil {
		return RollupRefreshResult{}, err
	}
	result.PortfolioSnapshotID = snapshotID
	return result, nil
}

func (s *Service) resolveComparisonVersion(ctx context.Context, versionID, versionName string) (research.TasteScoreVersion, error) {
	ref := strings.TrimSpace(versionID)
	if ref == "" {
		ref = strings.TrimSpace(versionName)
	}
	if ref != "" {
		return s.resolveVersion(ctx, versionID, versionName)
	}
	return s.resolveVersion(ctx, "", "")
}

func (s *Service) scoreHistoricalDatasetDetailed(ctx context.Context, version research.TasteScoreVersion, papers []historicalPaper, outcomes map[string]map[string]any) ([]historicalAssessment, map[string]any, error) {
	provider, scoringConfig, err := s.resolveBacktestProvider(version)
	if err != nil {
		return nil, nil, err
	}
	items := make([]historicalAssessment, 0, len(papers))
	for _, paper := range papers {
		profileKey := "openalex__" + normalizeShard(paper.TopicShard)
		assessment, err := provider.AnalyzeResearchItem(ctx, providers.ScoutAnalysisRequest{
			ResearchItemID:   "historical::" + paper.ExternalID,
			Source:           "openalex",
			ScoutKey:         profileKey,
			ScoutLabel:       "Historical " + strings.ReplaceAll(paper.TopicShard, "_", " "),
			EvaluationMode:   "backtest",
			HistoricalCutoff: paper.PublishedAt,
			TopicShard:       paper.TopicShard,
			DiscoveryQuery:   topicQuery(paper.TopicShard),
			Title:            paper.Title,
			Summary:          paper.Summary,
			Domain:           "ai_ml",
			CanonicalURL:     paper.CanonicalURL,
			Tags:             paper.Tags,
			HasPDFArtifact:   false,
			HasFullText:      false,
			SourceEvidence: []providers.SourceEvidence{{
				Source:           "openalex",
				TopicShard:       paper.TopicShard,
				Query:            topicQuery(paper.TopicShard),
				RankWithinSource: 1,
				Title:            paper.Title,
				Summary:          paper.Summary,
				CanonicalURL:     paper.CanonicalURL,
				Tags:             paper.Tags,
			}},
		})
		if err != nil {
			if failedCall := providers.AnalysisCallFromError(err); failedCall != nil {
				if _, traceErr := s.persistHistoricalAssessmentTrace(ctx, failedCall); traceErr != nil {
					return nil, nil, fmt.Errorf("score historical paper %s: %w (additionally failed to persist llm trace: %v)", paper.ExternalID, err, traceErr)
				}
			}
			return nil, nil, fmt.Errorf("score historical paper %s: %w", paper.ExternalID, err)
		}
		llmRunID, err := s.persistHistoricalAssessmentTrace(ctx, assessment.Call)
		if err != nil {
			return nil, nil, fmt.Errorf("persist historical taste llm trace for %s: %w", paper.ExternalID, err)
		}
		assessment = applyVersionScoring(assessment, version)
		directionKey, directionSummary := DeriveDirection(paper.TopicShard, paper.Title, paper.Summary, paper.Tags)
		predictedScoresJSON := historicalPredictedScoresJSON(assessment, version, provider.Name(), scoringConfig, llmRunID)
		predictedDirectionJSON := mustMarshal(map[string]any{
			"direction_key":          directionKey,
			"direction_summary":      directionSummary,
			"predicted_horizon_days": PredictedHorizonDays(assessment.FinalScore, assessment.Confidence),
		})
		outcome := outcomes[paper.CanonicalKey]
		items = append(items, historicalAssessment{
			paper:                  paper,
			assessment:             assessment,
			predictedScoresJSON:    predictedScoresJSON,
			predictedDirectionJSON: predictedDirectionJSON,
			outcomeSnapshotJSON:    mustMarshal(outcome),
			outcomeScore:           floatValue(outcome["outcome_score"]),
		})
	}
	metrics := summarizeAssessmentMetrics(items)
	return items, metrics, nil
}

func (s *Service) buildComparisonExamplesAndSummary(ctx context.Context, baselineVersion, candidateVersion research.TasteScoreVersion, baselineAssessments []historicalAssessment, baselineMetrics map[string]any, candidateAssessments []historicalAssessment, candidateMetrics map[string]any) ([]comparisonExample, map[string]any, *string, float64) {
	outcomeThreshold := assessmentOutcomeThreshold(baselineAssessments)
	baselineThreshold := assessmentScoreThreshold(baselineAssessments)
	candidateThreshold := assessmentScoreThreshold(candidateAssessments)

	byKey := make(map[string]historicalAssessment, len(candidateAssessments))
	for _, item := range candidateAssessments {
		byKey[item.paper.CanonicalKey] = item
	}

	scoreDeltas := make([]float64, 0, len(baselineAssessments))
	confidenceDeltas := make([]float64, 0, len(baselineAssessments))
	candidateWins := 0
	baselineWins := 0
	examples := make([]comparisonExample, 0, len(baselineAssessments))
	for _, baseline := range baselineAssessments {
		candidate, ok := byKey[baseline.paper.CanonicalKey]
		if !ok {
			continue
		}
		actualTop := baseline.outcomeScore >= outcomeThreshold
		baselineTop := baseline.assessment.FinalScore >= baselineThreshold
		candidateTop := candidate.assessment.FinalScore >= candidateThreshold
		scoreDelta := round3(candidate.assessment.FinalScore - baseline.assessment.FinalScore)
		confidenceDelta := round3(candidate.assessment.Confidence - baseline.assessment.Confidence)
		scoreDeltas = append(scoreDeltas, scoreDelta)
		confidenceDeltas = append(confidenceDeltas, confidenceDelta)
		winnerVersionID := winnerForExample(baselineVersion.ID, candidateVersion.ID, baseline.assessment.FinalScore/100.0, candidate.assessment.FinalScore/100.0, baseline.outcomeScore)
		switch {
		case winnerVersionID != nil && *winnerVersionID == candidateVersion.ID:
			candidateWins++
		case winnerVersionID != nil && *winnerVersionID == baselineVersion.ID:
			baselineWins++
		}
		examples = append(examples, comparisonExample{
			baseline:        baseline,
			candidate:       candidate,
			baselineTop:     baselineTop,
			candidateTop:    candidateTop,
			actualTop:       actualTop,
			winnerVersionID: winnerVersionID,
			scoreDelta:      scoreDelta,
			confidenceDelta: confidenceDelta,
		})
	}

	convergenceDelta := s.metricDelta(ctx, baselineVersion.ID, candidateVersion.ID, "convergence", "convergence_rate", false)
	internalDelta := s.metricDelta(ctx, baselineVersion.ID, candidateVersion.ID, "internal_consistency", "hit_rate", false)
	precisionDelta := round3(floatValue(candidateMetrics["precision_at_top_decile"]) - floatValue(baselineMetrics["precision_at_top_decile"]))
	calibrationDelta := round3(floatValue(baselineMetrics["confidence_calibration_error"]) - floatValue(candidateMetrics["confidence_calibration_error"]))
	ndcgDelta := round3(floatValue(candidateMetrics["ndcg"]) - floatValue(baselineMetrics["ndcg"]))

	compositeDelta := round3(0.35*precisionDelta + 0.25*ndcgDelta + 0.20*calibrationDelta + 0.10*convergenceDelta + 0.10*internalDelta)
	var winnerVersionID *string
	switch {
	case compositeDelta > 0.01:
		value := candidateVersion.ID
		winnerVersionID = &value
	case compositeDelta < -0.01:
		value := baselineVersion.ID
		winnerVersionID = &value
	}

	summary := map[string]any{
		"baseline": map[string]any{
			"version_id":   baselineVersion.ID,
			"version_name": baselineVersion.Name,
			"metrics":      baselineMetrics,
		},
		"candidate": map[string]any{
			"version_id":   candidateVersion.ID,
			"version_name": candidateVersion.Name,
			"metrics":      candidateMetrics,
		},
		"delta": map[string]any{
			"score_delta":                round3(averageFloat(scoreDeltas)),
			"top_decile_precision_delta": precisionDelta,
			"calibration_delta":          calibrationDelta,
			"convergence_delta":          convergenceDelta,
			"internal_consistency_delta": internalDelta,
			"confidence_delta":           round3(averageFloat(confidenceDeltas)),
			"ndcg_delta":                 ndcgDelta,
			"candidate_example_win_rate": round3(ratio(candidateWins, maxInt(len(examples), 1))),
			"baseline_example_win_rate":  round3(ratio(baselineWins, maxInt(len(examples), 1))),
			"composite_delta":            compositeDelta,
		},
		"confidence_bands": map[string]any{
			"score_delta":      bandSummary(scoreDeltas),
			"confidence_delta": bandSummary(confidenceDeltas),
		},
		"winner_version_id": winnerVersionIDValue(winnerVersionID),
		"winner_counts": map[string]int{
			baselineVersion.ID:  baselineWins,
			candidateVersion.ID: candidateWins,
		},
	}
	return examples, summary, winnerVersionID, compositeDelta
}

func (s *Service) metricDelta(ctx context.Context, baselineVersionID, candidateVersionID, metricKind, payloadKey string, lowerIsBetter bool) float64 {
	baselineSnapshot, _ := s.mustLatestSnapshot(ctx, baselineVersionID, metricKind)
	candidateSnapshot, _ := s.mustLatestSnapshot(ctx, candidateVersionID, metricKind)
	baseline := floatValue(baselineSnapshot[payloadKey])
	candidate := floatValue(candidateSnapshot[payloadKey])
	if lowerIsBetter {
		return round3(baseline - candidate)
	}
	return round3(candidate - baseline)
}

func (s *Service) mustLatestSnapshot(ctx context.Context, versionID, metricKind string) (map[string]any, error) {
	snapshot, ok, err := s.research.GetLatestTasteMetricSnapshot(ctx, versionID, metricKind)
	if err != nil {
		return map[string]any{}, err
	}
	if !ok {
		return map[string]any{}, nil
	}
	return decodeObject(snapshot.PayloadJSON), nil
}

func buildThreadRollup(version research.TasteScoreVersion, candidate research.ThreadTasteRollupCandidate, comparisonSummary, backtestSnapshot, convergenceSnapshot, internalSnapshot map[string]any) research.ThreadTasteRollup {
	normalizedTaste := clamp01(candidate.AverageTasteScore / 100.0)
	normalizedConfidence := clamp01(candidate.AverageTasteConfidence / 100.0)
	quality := round3(0.55*normalizedTaste + 0.20*normalizedConfidence + 0.25*clamp01(candidate.PaperOutcomeAverage))

	successRate := 0.5
	totalExperiments := candidate.SucceededExperimentCount + candidate.FailedExperimentCount
	if totalExperiments > 0 {
		successRate = float64(candidate.SucceededExperimentCount) / float64(totalExperiments)
	}
	recentReportBoost := 0.0
	if candidate.LatestReportCreatedAt != nil && candidate.LatestReportCreatedAt.After(time.Now().UTC().AddDate(0, 0, -14)) {
		recentReportBoost = 1
	}
	outcomeMomentum := round3(clamp01(0.55*clamp01(candidate.OverallOutcomeAverage) + 0.20*successRate + 0.15*recentReportBoost + 0.10*clamp01(float64(candidate.DerivativeEvidenceCount)/8.0)))

	evidenceBreadth := round3(clamp01(
		0.35*normalizeCount(candidate.ResearchItemCount, 8) +
			0.20*normalizeCount(candidate.ReportCount, 4) +
			0.20*normalizeCount(candidate.ProgramRevisionCount, 4) +
			0.15*normalizeCount(candidate.ActiveBacklogCount, 6) +
			0.10*normalizeCount(candidate.DerivativeEvidenceCount, 8),
	))

	calibration := round3(clamp01(
		0.35*floatValue(backtestSnapshot["precision_at_top_decile"]) +
			0.20*(1-clamp01(floatValue(backtestSnapshot["confidence_calibration_error"]))) +
			0.25*floatValue(internalSnapshot["hit_rate"]) +
			0.20*floatValue(convergenceSnapshot["convergence_rate"]),
	))

	hint := buildAllocationHint(candidate, quality, calibration, outcomeMomentum)
	payload := mustMarshal(map[string]any{
		"version_id":                    version.ID,
		"version_name":                  version.Name,
		"thread_slug":                   candidate.ThreadSlug,
		"thread_title":                  candidate.ThreadTitle,
		"thread_status":                 candidate.ThreadStatus,
		"current_allocation":            candidate.Allocation,
		"quality_score":                 quality,
		"calibration_confidence":        calibration,
		"outcome_momentum":              outcomeMomentum,
		"evidence_breadth":              evidenceBreadth,
		"comparison_summary":            comparisonSummary,
		"backtest_snapshot":             backtestSnapshot,
		"convergence_snapshot":          convergenceSnapshot,
		"internal_consistency_snapshot": internalSnapshot,
		"source_inputs": map[string]any{
			"research_item_count":        candidate.ResearchItemCount,
			"average_taste_score":        candidate.AverageTasteScore,
			"average_taste_confidence":   candidate.AverageTasteConfidence,
			"paper_outcome_average":      candidate.PaperOutcomeAverage,
			"overall_outcome_average":    candidate.OverallOutcomeAverage,
			"derivative_evidence_count":  candidate.DerivativeEvidenceCount,
			"report_count":               candidate.ReportCount,
			"succeeded_experiment_count": candidate.SucceededExperimentCount,
			"failed_experiment_count":    candidate.FailedExperimentCount,
			"program_revision_count":     candidate.ProgramRevisionCount,
			"active_backlog_count":       candidate.ActiveBacklogCount,
		},
	})
	return research.ThreadTasteRollup{
		ThreadID:              candidate.ThreadID,
		ThreadSlug:            candidate.ThreadSlug,
		ThreadTitle:           candidate.ThreadTitle,
		ThreadStatus:          candidate.ThreadStatus,
		VersionID:             version.ID,
		VersionName:           version.Name,
		QualityScore:          quality,
		CalibrationConfidence: calibration,
		OutcomeMomentum:       outcomeMomentum,
		EvidenceBreadth:       evidenceBreadth,
		AllocationHintJSON:    mustMarshal(hint),
		PayloadJSON:           payload,
	}
}

func buildAllocationHint(candidate research.ThreadTasteRollupCandidate, quality, calibration, outcomeMomentum float64) map[string]any {
	currentPriority := candidate.Allocation.QueuePriority
	if currentPriority <= 0 {
		currentPriority = maxInt(candidate.Priority, 50)
	}
	priorityDelta := int(math.Round((quality-0.5)*24 + (outcomeMomentum-0.5)*18 + (calibration-0.5)*12))
	recommendedPriority := clampInt(currentPriority+priorityDelta, 10, 100)

	currentBudget := candidate.Allocation.TargetBudgetCents
	if currentBudget <= 0 {
		currentBudget = 500
	}
	budgetDeltaPct := int(math.Round((quality-0.5)*60 + (outcomeMomentum-0.5)*50))
	recommendedBudget := currentBudget + int64(math.Round(float64(currentBudget)*float64(budgetDeltaPct)/100.0))
	if recommendedBudget < 0 {
		recommendedBudget = 0
	}

	currentTier := strings.TrimSpace(candidate.Allocation.PortfolioTier)
	if currentTier == "" {
		currentTier = "core"
	}
	suggestedTier := currentTier
	switch {
	case quality >= 0.80 && outcomeMomentum >= 0.58 && calibration < 0.72:
		suggestedTier = "moonshot"
	case quality < 0.45 && outcomeMomentum < 0.45:
		suggestedTier = "micro"
	case quality >= 0.68 && calibration >= 0.62:
		suggestedTier = "core"
	}
	humanGateRequired := suggestedTier != currentTier
	summary := fmt.Sprintf("Taste rollup recommends queue priority %d and budget %d cents for %s.", recommendedPriority, recommendedBudget, candidate.ThreadTitle)
	if humanGateRequired {
		summary += fmt.Sprintf(" Portfolio tier change from %s to %s should be human-gated.", currentTier, suggestedTier)
	}
	return map[string]any{
		"recommended_queue_priority":      recommendedPriority,
		"queue_priority_delta":            priorityDelta,
		"recommended_target_budget_cents": recommendedBudget,
		"budget_delta_pct":                budgetDeltaPct,
		"suggested_portfolio_tier":        suggestedTier,
		"human_gate_required":             humanGateRequired,
		"summary":                         summary,
	}
}

func (s *Service) writePortfolioSnapshot(ctx context.Context, versionID, versionName string) (string, error) {
	rollups, err := s.research.ListThreadTasteRollups(ctx, research.ListThreadTasteRollupsParams{
		VersionID: versionID,
		Limit:     200,
	})
	if err != nil {
		return "", err
	}
	tierCounts := map[string]int{}
	qualityTotal := 0.0
	calibrationTotal := 0.0
	outcomeTotal := 0.0
	evidenceTotal := 0.0
	humanGateCount := 0
	topThreads := make([]map[string]any, 0, minInt(len(rollups), 10))
	for idx, rollup := range rollups {
		qualityTotal += rollup.QualityScore
		calibrationTotal += rollup.CalibrationConfidence
		outcomeTotal += rollup.OutcomeMomentum
		evidenceTotal += rollup.EvidenceBreadth
		hint := decodeObject(rollup.AllocationHintJSON)
		tier := strings.TrimSpace(stringValue(hint["suggested_portfolio_tier"]))
		if tier == "" {
			tier = "core"
		}
		tierCounts[tier]++
		if hint["human_gate_required"] == true {
			humanGateCount++
		}
		if idx < 10 {
			topThreads = append(topThreads, map[string]any{
				"thread_id":              rollup.ThreadID,
				"thread_slug":            rollup.ThreadSlug,
				"thread_title":           rollup.ThreadTitle,
				"quality_score":          rollup.QualityScore,
				"calibration_confidence": rollup.CalibrationConfidence,
				"outcome_momentum":       rollup.OutcomeMomentum,
				"evidence_breadth":       rollup.EvidenceBreadth,
				"allocation_hint":        decodeObject(rollup.AllocationHintJSON),
			})
		}
	}
	count := maxInt(len(rollups), 1)
	payload := mustMarshal(map[string]any{
		"version_id":                      versionID,
		"version_name":                    versionName,
		"thread_count":                    len(rollups),
		"average_quality_score":           round3(qualityTotal / float64(count)),
		"average_calibration_confidence":  round3(calibrationTotal / float64(count)),
		"average_outcome_momentum":        round3(outcomeTotal / float64(count)),
		"average_evidence_breadth":        round3(evidenceTotal / float64(count)),
		"suggested_portfolio_tier_counts": tierCounts,
		"human_gate_thread_count":         humanGateCount,
		"top_threads":                     topThreads,
	})
	workflowRunID := jobs.WorkflowRunID(ctx)
	var workflowRunPtr *string
	if workflowRunID != "" {
		workflowRunPtr = &workflowRunID
	}
	snapshot, err := s.research.CreateTasteMetricSnapshot(ctx, research.CreateTasteMetricSnapshotParams{
		WorkflowRunID: workflowRunPtr,
		VersionID:     versionID,
		MetricKind:    "portfolio",
		WindowLabel:   "latest",
		PayloadJSON:   payload,
	})
	if err != nil {
		return "", err
	}
	return snapshot.ID, nil
}

func buildComparisonReport(run research.TasteComparisonRun, baselineVersion, candidateVersion research.TasteScoreVersion, summary map[string]any) (string, []byte) {
	delta := decodeObject(mustMarshal(summary["delta"]))
	reportJSON := mustMarshal(summary)
	reportMarkdown := fmt.Sprintf(`# Taste Comparison: %s

## Summary

- Baseline: %s
- Candidate: %s
- Winner: %s
- Composite delta: %.3f
- Score delta: %.3f
- Top-decile precision delta: %.3f
- Calibration delta: %.3f
- Convergence delta: %.3f
- Internal consistency delta: %.3f
`,
		run.ID,
		baselineVersion.Name,
		candidateVersion.Name,
		firstNonEmpty(stringValue(summary["winner_version_id"]), "inconclusive"),
		floatValue(delta["composite_delta"]),
		floatValue(delta["score_delta"]),
		floatValue(delta["top_decile_precision_delta"]),
		floatValue(delta["calibration_delta"]),
		floatValue(delta["convergence_delta"]),
		floatValue(delta["internal_consistency_delta"]),
	)
	return reportMarkdown, reportJSON
}

func (s *Service) saveComparisonArtifacts(ctx context.Context, runID, markdown string, reportJSON []byte) (string, string, error) {
	if s.storage == nil {
		return "", "", nil
	}
	markdownURI, err := s.storage.Save(ctx, fmt.Sprintf("taste/comparisons/%s/report.md", runID), []byte(markdown))
	if err != nil {
		return "", "", err
	}
	reportJSONURI, err := s.storage.Save(ctx, fmt.Sprintf("taste/comparisons/%s/report.json", runID), reportJSON)
	if err != nil {
		return "", "", err
	}
	return markdownURI, reportJSONURI, nil
}

func summarizeAssessmentMetrics(items []historicalAssessment) map[string]any {
	backtestItems := make([]backtestExampleResult, 0, len(items))
	for _, item := range items {
		backtestItems = append(backtestItems, backtestExampleResult{
			paper:                  item.paper,
			assessment:             item.assessment,
			predictedScoresJSON:    item.predictedScoresJSON,
			predictedDirectionJSON: item.predictedDirectionJSON,
			outcomeSnapshotJSON:    item.outcomeSnapshotJSON,
			outcomeScore:           item.outcomeScore,
		})
	}
	annotateTopDeciles(backtestItems)
	return summarizeBacktestMetrics(backtestItems)
}

func assessmentOutcomeThreshold(items []historicalAssessment) float64 {
	values := make([]float64, 0, len(items))
	for _, item := range items {
		values = append(values, item.outcomeScore)
	}
	return topDecileThreshold(values, func(value float64) float64 { return value })
}

func assessmentScoreThreshold(items []historicalAssessment) float64 {
	values := make([]float64, 0, len(items))
	for _, item := range items {
		values = append(values, item.assessment.FinalScore)
	}
	return topDecileThreshold(values, func(value float64) float64 { return value })
}

func normalizeOutcomeComponents(citationCount, adoptionCount, derivativeRepoCount, derivativeModelCount int) outcomeComponents {
	influence := round3(clamp01(math.Log1p(float64(maxInt(citationCount, 0))) / math.Log1p(5000)))
	adoption := round3(clamp01(math.Log1p(float64(maxInt(adoptionCount, 0))) / math.Log1p(50000)))
	derivativeSignal := round3(clamp01(float64(maxInt(derivativeRepoCount+derivativeModelCount, 0)) / 8.0))
	return outcomeComponents{
		InfluenceScore:   influence,
		AdoptionScore:    adoption,
		DerivativeSignal: derivativeSignal,
		OverallScore:     round3(clamp01(0.45*influence + 0.35*adoption + 0.20*derivativeSignal)),
	}
}

type outcomeComponents struct {
	InfluenceScore   float64
	AdoptionScore    float64
	DerivativeSignal float64
	OverallScore     float64
}

func winnerForExample(baselineVersionID, candidateVersionID string, baselinePrediction, candidatePrediction, outcomeScore float64) *string {
	baselineError := math.Abs(baselinePrediction - outcomeScore)
	candidateError := math.Abs(candidatePrediction - outcomeScore)
	if math.Abs(baselineError-candidateError) < 0.01 {
		return nil
	}
	if candidateError < baselineError {
		value := candidateVersionID
		return &value
	}
	value := baselineVersionID
	return &value
}

func bandSummary(values []float64) map[string]any {
	if len(values) == 0 {
		return map[string]any{
			"count": 0,
			"mean":  0,
			"p10":   0,
			"p50":   0,
			"p90":   0,
		}
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	return map[string]any{
		"count": len(values),
		"mean":  round3(averageFloat(values)),
		"p10":   round3(percentile(sorted, 0.10)),
		"p50":   round3(percentile(sorted, 0.50)),
		"p90":   round3(percentile(sorted, 0.90)),
	}
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	index := p * float64(len(sorted)-1)
	lower := int(math.Floor(index))
	upper := int(math.Ceil(index))
	if lower == upper {
		return sorted[lower]
	}
	weight := index - float64(lower)
	return sorted[lower]*(1-weight) + sorted[upper]*weight
}

func averageFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func hashHistoricalCohort(papers []historicalPaper) string {
	keys := make([]string, 0, len(papers))
	for _, paper := range papers {
		key := strings.TrimSpace(paper.CanonicalKey)
		if key == "" {
			key = paper.Source + "::" + paper.ExternalID
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	return hex.EncodeToString(sum[:])
}

func applyVersionScoring(assessment providers.ScoutAssessment, version research.TasteScoreVersion) providers.ScoutAssessment {
	weights := map[string]float64{
		"novelty":       0.20,
		"bridging":      0.12,
		"tractability":  0.18,
		"impact":        0.22,
		"community":     0.10,
		"strategic_fit": 0.18,
	}
	if len(version.WeightsJSON) > 0 {
		_ = json.Unmarshal(version.WeightsJSON, &weights)
	}
	totalWeight := 0.0
	weighted := 0.0
	for key, value := range map[string]float64{
		"novelty":       assessment.NoveltyScore,
		"bridging":      assessment.BridgingScore,
		"tractability":  assessment.TractabilityScore,
		"impact":        assessment.ImpactScore,
		"community":     assessment.CommunityScore,
		"strategic_fit": assessment.StrategicFitScore,
	} {
		weight := weights[key]
		if weight <= 0 {
			continue
		}
		totalWeight += weight
		weighted += value * weight
	}
	if totalWeight > 0 {
		assessment.FinalScore = round3(weighted / totalWeight)
	}
	return assessment
}

func clamp01(value float64) float64 {
	switch {
	case value < 0:
		return 0
	case value > 1:
		return 1
	default:
		return value
	}
}

func normalizeCount(value, max int) float64 {
	if max <= 0 {
		return 0
	}
	return clamp01(float64(maxInt(value, 0)) / float64(max))
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func minInt(value, limit int) int {
	if value < limit {
		return value
	}
	return limit
}

func winnerVersionIDValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func decodeObject(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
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
