package taste

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

type Backtester interface {
	RunBacktest(context.Context, BacktestRequest) (BacktestResult, error)
}

type ConvergenceRunner interface {
	RunConvergence(context.Context, ConvergenceRequest) (ConvergenceResult, error)
}

type InternalConsistencyRunner interface {
	RunInternalConsistency(context.Context, InternalConsistencyRequest) (InternalConsistencyResult, error)
}

type Service struct {
	logger                 *slog.Logger
	research               *research.Store
	storage                *storage.LocalStore
	analysisRegistry       *providers.AnalysisRegistry
	defaultAnalysisProvider string
	openalex               discoverysources.Source
	cfg                    Config
}

type Config struct {
	DefaultTopicShards                []string
	BacktestSampleLimit               int
	HighScoreThreshold                float64
	HighConfidenceThreshold           float64
	HighOutcomeThreshold              float64
	ConvergenceWindowDays             int
	ConvergenceMinMatches             int
	InternalConsistencyWindowDays     int
}

type BacktestRequest struct {
	VersionID   string     `json:"version_id,omitempty"`
	VersionName string     `json:"version_name,omitempty"`
	Source      string     `json:"source,omitempty"`
	TopicShards []string   `json:"topic_shards,omitempty"`
	FromDate    *time.Time `json:"from_date,omitempty"`
	ToDate      *time.Time `json:"to_date,omitempty"`
	SampleLimit int        `json:"sample_limit,omitempty"`
	Async       *bool      `json:"async,omitempty"`
}

type BacktestResult struct {
	BacktestRunID    string `json:"backtest_run_id"`
	VersionID        string `json:"version_id"`
	VersionName      string `json:"version_name"`
	Source           string `json:"source"`
	Sampled          int    `json:"sampled"`
	StoredExamples   int    `json:"stored_examples"`
	SnapshotID       string `json:"snapshot_id,omitempty"`
	RollupSnapshotID string `json:"rollup_snapshot_id,omitempty"`
	Status           string `json:"status"`
}

type ConvergenceRequest struct {
	VersionID     string   `json:"version_id,omitempty"`
	VersionName   string   `json:"version_name,omitempty"`
	SinceDays     int      `json:"since_days,omitempty"`
	TopicShards   []string `json:"topic_shards,omitempty"`
	MinScore      float64  `json:"min_score,omitempty"`
	MinConfidence float64  `json:"min_confidence,omitempty"`
	Async         *bool    `json:"async,omitempty"`
}

type ConvergenceResult struct {
	VersionID         string `json:"version_id"`
	VersionName       string `json:"version_name"`
	Scanned           int    `json:"scanned"`
	Converged         int    `json:"converged"`
	SnapshotID        string `json:"snapshot_id,omitempty"`
	RollupSnapshotID  string `json:"rollup_snapshot_id,omitempty"`
}

type InternalConsistencyRequest struct {
	VersionID   string `json:"version_id,omitempty"`
	VersionName string `json:"version_name,omitempty"`
	SinceDays   int    `json:"since_days,omitempty"`
	Async       *bool  `json:"async,omitempty"`
}

type InternalConsistencyResult struct {
	VersionID         string `json:"version_id"`
	VersionName       string `json:"version_name"`
	Scanned           int    `json:"scanned"`
	Persisted         int    `json:"persisted"`
	Hits              int    `json:"hits"`
	Misses            int    `json:"misses"`
	SnapshotID        string `json:"snapshot_id,omitempty"`
	RollupSnapshotID  string `json:"rollup_snapshot_id,omitempty"`
}

type historicalPaper struct {
	Source       string
	ExternalID   string
	CanonicalKey string
	CanonicalURL string
	Title        string
	Summary      string
	TopicShard   string
	PublishedAt  *time.Time
	Tags         []string
	Metadata     map[string]any
}

type backtestExampleResult struct {
	paper                 historicalPaper
	assessment            providers.ScoutAssessment
	predictedScoresJSON   json.RawMessage
	predictedDirectionJSON json.RawMessage
	outcomeSnapshotJSON   json.RawMessage
	outcomeScore          float64
	label                 string
	predictedTopDecile    bool
	actualTopDecile       bool
}

func NewService(
	logger *slog.Logger,
	researchStore *research.Store,
	artifactStore *storage.LocalStore,
	analysisRegistry *providers.AnalysisRegistry,
	defaultAnalysisProvider string,
	openalexSource discoverysources.Source,
	cfg Config,
) *Service {
	return &Service{
		logger:                  logger,
		research:                researchStore,
		storage:                 artifactStore,
		analysisRegistry:        analysisRegistry,
		defaultAnalysisProvider: strings.TrimSpace(defaultAnalysisProvider),
		openalex:                openalexSource,
		cfg:                     normalizeConfig(cfg),
	}
}

func (s *Service) RunBacktest(ctx context.Context, req BacktestRequest) (BacktestResult, error) {
	if s.research == nil {
		return BacktestResult{}, fmt.Errorf("taste service not configured")
	}
	version, err := s.resolveVersion(ctx, req.VersionID, req.VersionName)
	if err != nil {
		return BacktestResult{}, err
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "openalex"
	}
	if source != "openalex" {
		return BacktestResult{}, fmt.Errorf("unsupported backtest source %q", source)
	}

	fromDate, toDate := defaultBacktestWindow(req.FromDate, req.ToDate)
	sampleLimit := req.SampleLimit
	if sampleLimit <= 0 {
		sampleLimit = s.cfg.BacktestSampleLimit
	}
	topicShards := coalesceTopicShards(req.TopicShards, s.cfg.DefaultTopicShards)
	workflowRunID := jobs.WorkflowRunID(ctx)
	var workflowRunPtr *string
	if workflowRunID != "" {
		workflowRunPtr = &workflowRunID
	}

	topicJSON, _ := json.Marshal(topicShards)
	run, err := s.research.CreateTasteBacktestRun(ctx, research.CreateTasteBacktestRunParams{
		WorkflowRunID:   workflowRunPtr,
		VersionID:       version.ID,
		Source:          source,
		TopicShardsJSON: topicJSON,
		FromDate:        fromDate,
		ToDate:          toDate,
		SampleLimit:     sampleLimit,
		Status:          "running",
	})
	if err != nil {
		return BacktestResult{}, err
	}

	result := BacktestResult{
		BacktestRunID: run.ID,
		VersionID:     version.ID,
		VersionName:   version.Name,
		Source:        source,
		Status:        "succeeded",
	}

	papers, err := s.buildHistoricalDataset(ctx, source, topicShards, *fromDate, *toDate, sampleLimit)
	if err != nil {
		_ = s.research.CompleteTasteBacktestRun(ctx, research.CompleteTasteBacktestRunParams{
			ID:     run.ID,
			Status: "failed",
			Error:  err.Error(),
		})
		return BacktestResult{}, err
	}
	result.Sampled = len(papers)

	examples, metrics, err := s.scoreHistoricalDataset(ctx, version, papers)
	if err != nil {
		_ = s.research.CompleteTasteBacktestRun(ctx, research.CompleteTasteBacktestRunParams{
			ID:     run.ID,
			Status: "failed",
			Error:  err.Error(),
		})
		return BacktestResult{}, err
	}

	for _, example := range examples {
		if err := s.research.CreateTasteBacktestExample(ctx, research.CreateTasteBacktestExampleParams{
			BacktestRunID:          run.ID,
			Source:                 example.paper.Source,
			ExternalID:             example.paper.ExternalID,
			CanonicalKey:           example.paper.CanonicalKey,
			CanonicalURL:           example.paper.CanonicalURL,
			Title:                  example.paper.Title,
			TopicShard:             example.paper.TopicShard,
			PublishedAt:            example.paper.PublishedAt,
			InputSnapshotJSON:      mustMarshal(map[string]any{"title": example.paper.Title, "summary": example.paper.Summary, "tags": example.paper.Tags, "metadata": example.paper.Metadata}),
			PredictedScoresJSON:    example.predictedScoresJSON,
			PredictedDirectionJSON: example.predictedDirectionJSON,
			OutcomeSnapshotJSON:    example.outcomeSnapshotJSON,
			OutcomeScore:           example.outcomeScore,
			Label:                  example.label,
		}); err != nil {
			return BacktestResult{}, err
		}
	}
	result.StoredExamples = len(examples)

	reportMarkdown, reportJSON, summaryMetricsJSON := s.buildBacktestReport(version, run, examples, metrics)
	reportMarkdownURI, reportJSONURI, saveErr := s.saveBacktestArtifacts(ctx, run.ID, reportMarkdown, reportJSON)
	if saveErr != nil {
		return BacktestResult{}, saveErr
	}

	if err := s.research.CompleteTasteBacktestRun(ctx, research.CompleteTasteBacktestRunParams{
		ID:                 run.ID,
		Status:             "succeeded",
		SummaryMetricsJSON: summaryMetricsJSON,
		ReportMarkdownURI:  reportMarkdownURI,
		ReportJSONURI:      reportJSONURI,
	}); err != nil {
		return BacktestResult{}, err
	}

	snapshot, err := s.research.CreateTasteMetricSnapshot(ctx, research.CreateTasteMetricSnapshotParams{
		WorkflowRunID: workflowRunPtr,
		VersionID:     version.ID,
		MetricKind:    "backtest",
		WindowLabel:   fmt.Sprintf("%s_to_%s", fromDate.Format("2006-01-02"), toDate.Format("2006-01-02")),
		PayloadJSON:   summaryMetricsJSON,
	})
	if err != nil {
		return BacktestResult{}, err
	}
	result.SnapshotID = snapshot.ID
	rollupID, err := s.writeRollupSnapshot(ctx, workflowRunPtr, version.ID, version.Name)
	if err != nil {
		return BacktestResult{}, err
	}
	result.RollupSnapshotID = rollupID

	return result, nil
}

func (s *Service) RunConvergence(ctx context.Context, req ConvergenceRequest) (ConvergenceResult, error) {
	if s.research == nil {
		return ConvergenceResult{}, fmt.Errorf("taste service not configured")
	}
	version, err := s.resolveVersion(ctx, req.VersionID, req.VersionName)
	if err != nil {
		return ConvergenceResult{}, err
	}
	sinceDays := req.SinceDays
	if sinceDays <= 0 {
		sinceDays = s.cfg.ConvergenceWindowDays
	}
	minScore := req.MinScore
	if minScore <= 0 {
		minScore = s.cfg.HighScoreThreshold
	}
	minConfidence := req.MinConfidence
	if minConfidence <= 0 {
		minConfidence = s.cfg.HighConfidenceThreshold
	}
	candidates, err := s.research.ListTasteConvergenceCandidates(ctx, research.ListTasteConvergenceCandidatesParams{
		VersionID:     version.ID,
		Since:         time.Now().UTC().AddDate(0, 0, -sinceDays),
		TopicShards:   req.TopicShards,
		MinScore:      minScore,
		MinConfidence: minConfidence,
	})
	if err != nil {
		return ConvergenceResult{}, err
	}

	result := ConvergenceResult{
		VersionID:   version.ID,
		VersionName: version.Name,
		Scanned:     len(candidates),
	}

	type topicStat struct {
		Scanned    int `json:"scanned"`
		Converged  int `json:"converged"`
	}
	byTopic := make(map[string]*topicStat)
	lagDays := make([]int, 0)

	for _, candidate := range candidates {
		shard := strings.TrimSpace(candidate.TopicShard)
		if shard == "" {
			shard = "general_ml"
		}
		if byTopic[shard] == nil {
			byTopic[shard] = &topicStat{}
		}
		byTopic[shard].Scanned++

		if strings.TrimSpace(candidate.DirectionKey) == "" {
			continue
		}

		matches, err := s.research.ListTasteConvergenceMatches(ctx, research.ListTasteConvergenceMatchesParams{
			ResearchItemID: candidate.ResearchItemID,
			Domain:         candidate.Domain,
			Since:          candidate.ScoredAt,
			Until:          time.Now().UTC(),
		})
		if err != nil {
			return ConvergenceResult{}, err
		}

		accepted, signalStrength := filterConvergenceMatches(candidate, matches, s.cfg.ConvergenceMinMatches)
		if len(accepted) < s.cfg.ConvergenceMinMatches {
			continue
		}
		matchedIDs := make([]string, 0, len(accepted))
		for _, match := range accepted {
			matchedIDs = append(matchedIDs, match.ResearchItemID)
		}
		sort.Strings(matchedIDs)
		lag := computeLagDays(candidate, accepted)
		lagDays = append(lagDays, lag)

		evidenceJSON := mustMarshal(map[string]any{
			"topic_shard":        shard,
			"direction_key":      candidate.DirectionKey,
			"direction_summary":  candidate.DirectionSummary,
			"matched_research_item_ids": matchedIDs,
			"signal_strength":    signalStrength,
			"match_count":        len(accepted),
		})
		if _, err := s.research.UpsertTasteConvergenceEvent(ctx, research.UpsertTasteConvergenceEventParams{
			ResearchItemID:             candidate.ResearchItemID,
			VersionID:                  version.ID,
			DirectionKey:               candidate.DirectionKey,
			LagDays:                    lag,
			SignalStrength:             signalStrength,
			MatchedResearchItemIDsJSON: mustMarshal(matchedIDs),
			EvidenceJSON:               evidenceJSON,
		}); err != nil {
			return ConvergenceResult{}, err
		}
		byTopic[shard].Converged++
		result.Converged++
	}

	payloadJSON := mustMarshal(map[string]any{
		"candidate_count":    result.Scanned,
		"convergence_count":  result.Converged,
		"convergence_rate":   ratio(result.Converged, result.Scanned),
		"median_lag_days":    medianInt(lagDays),
		"by_topic_shard":     byTopic,
		"min_score":          minScore,
		"min_confidence":     minConfidence,
		"minimum_matches":    s.cfg.ConvergenceMinMatches,
		"window_days":        sinceDays,
	})

	workflowRunID := jobs.WorkflowRunID(ctx)
	var workflowRunPtr *string
	if workflowRunID != "" {
		workflowRunPtr = &workflowRunID
	}
	snapshot, err := s.research.CreateTasteMetricSnapshot(ctx, research.CreateTasteMetricSnapshotParams{
		WorkflowRunID: workflowRunPtr,
		VersionID:     version.ID,
		MetricKind:    "convergence",
		WindowLabel:   fmt.Sprintf("last_%d_days", sinceDays),
		PayloadJSON:   payloadJSON,
	})
	if err != nil {
		return ConvergenceResult{}, err
	}
	result.SnapshotID = snapshot.ID
	rollupID, err := s.writeRollupSnapshot(ctx, workflowRunPtr, version.ID, version.Name)
	if err != nil {
		return ConvergenceResult{}, err
	}
	result.RollupSnapshotID = rollupID
	return result, nil
}

func (s *Service) RunInternalConsistency(ctx context.Context, req InternalConsistencyRequest) (InternalConsistencyResult, error) {
	if s.research == nil {
		return InternalConsistencyResult{}, fmt.Errorf("taste service not configured")
	}
	version, err := s.resolveVersion(ctx, req.VersionID, req.VersionName)
	if err != nil {
		return InternalConsistencyResult{}, err
	}
	sinceDays := req.SinceDays
	if sinceDays <= 0 {
		sinceDays = s.cfg.InternalConsistencyWindowDays
	}

	candidates, err := s.research.ListInternalConsistencyCandidates(ctx, version.ID, time.Now().UTC().AddDate(0, 0, -sinceDays))
	if err != nil {
		return InternalConsistencyResult{}, err
	}

	result := InternalConsistencyResult{
		VersionID:   version.ID,
		VersionName: version.Name,
		Scanned:     len(candidates),
	}

	insufficient := 0
	for _, candidate := range candidates {
		outcomeScore, evidence, label := scoreInternalConsistencyCandidate(candidate, s.cfg.HighScoreThreshold, s.cfg.HighOutcomeThreshold)
		if label == "insufficient_outcome_data" {
			insufficient++
			continue
		}
		if label == "hit" {
			result.Hits++
		} else {
			result.Misses++
		}
		if _, err := s.research.CreateTasteInternalConsistencyEvent(ctx, research.CreateTasteInternalConsistencyEventParams{
			ResearchItemID: candidate.ResearchItemID,
			ProposalID:     candidate.ProposalID,
			ExperimentID:   candidate.ExperimentID,
			ReportID:       candidate.ReportID,
			VersionID:      version.ID,
			OutcomeScore:   outcomeScore,
			Label:          label,
			EvidenceJSON:   mustMarshal(evidence),
		}); err != nil {
			return InternalConsistencyResult{}, err
		}
		result.Persisted++
	}

	payloadJSON := mustMarshal(map[string]any{
		"candidate_count":             result.Scanned,
		"persisted_count":             result.Persisted,
		"hit_count":                   result.Hits,
		"miss_count":                  result.Misses,
		"insufficient_outcome_count":  insufficient,
		"hit_rate":                    ratio(result.Hits, result.Persisted),
		"high_taste_threshold":        s.cfg.HighScoreThreshold,
		"high_outcome_threshold":      s.cfg.HighOutcomeThreshold,
		"window_days":                 sinceDays,
	})

	workflowRunID := jobs.WorkflowRunID(ctx)
	var workflowRunPtr *string
	if workflowRunID != "" {
		workflowRunPtr = &workflowRunID
	}
	snapshot, err := s.research.CreateTasteMetricSnapshot(ctx, research.CreateTasteMetricSnapshotParams{
		WorkflowRunID: workflowRunPtr,
		VersionID:     version.ID,
		MetricKind:    "internal_consistency",
		WindowLabel:   fmt.Sprintf("last_%d_days", sinceDays),
		PayloadJSON:   payloadJSON,
	})
	if err != nil {
		return InternalConsistencyResult{}, err
	}
	result.SnapshotID = snapshot.ID
	rollupID, err := s.writeRollupSnapshot(ctx, workflowRunPtr, version.ID, version.Name)
	if err != nil {
		return InternalConsistencyResult{}, err
	}
	result.RollupSnapshotID = rollupID
	return result, nil
}

func normalizeConfig(cfg Config) Config {
	if len(cfg.DefaultTopicShards) == 0 {
		cfg.DefaultTopicShards = []string{"agents", "foundation_models", "multimodal", "ml_systems", "open_source_repos", "model_releases"}
	}
	if cfg.BacktestSampleLimit <= 0 {
		cfg.BacktestSampleLimit = 200
	}
	if cfg.HighScoreThreshold <= 0 {
		cfg.HighScoreThreshold = 70
	}
	if cfg.HighConfidenceThreshold <= 0 {
		cfg.HighConfidenceThreshold = 60
	}
	if cfg.HighOutcomeThreshold <= 0 {
		cfg.HighOutcomeThreshold = 0.65
	}
	if cfg.ConvergenceWindowDays <= 0 {
		cfg.ConvergenceWindowDays = 56
	}
	if cfg.ConvergenceMinMatches <= 0 {
		cfg.ConvergenceMinMatches = 2
	}
	if cfg.InternalConsistencyWindowDays <= 0 {
		cfg.InternalConsistencyWindowDays = 180
	}
	return cfg
}

func (s *Service) resolveVersion(ctx context.Context, versionID, versionName string) (research.TasteScoreVersion, error) {
	ref := strings.TrimSpace(versionID)
	if ref == "" {
		ref = strings.TrimSpace(versionName)
	}
	if ref != "" {
		version, ok, err := s.research.GetTasteScoreVersion(ctx, ref)
		if err != nil {
			return research.TasteScoreVersion{}, err
		}
		if !ok {
			return research.TasteScoreVersion{}, fmt.Errorf("taste score version %q not found", ref)
		}
		return version, nil
	}
	version, ok, err := s.research.GetActiveTasteScoreVersion(ctx)
	if err != nil {
		return research.TasteScoreVersion{}, err
	}
	if !ok {
		return research.TasteScoreVersion{}, fmt.Errorf("no active taste score version configured")
	}
	return version, nil
}

func (s *Service) resolveBacktestProvider(version research.TasteScoreVersion) (providers.AnalysisProvider, map[string]any, error) {
	if s.analysisRegistry == nil {
		return nil, nil, fmt.Errorf("analysis registry not configured")
	}
	var scoringConfig map[string]any
	if len(version.ScoringConfigJSON) > 0 {
		_ = json.Unmarshal(version.ScoringConfigJSON, &scoringConfig)
	}
	providerName := strings.TrimSpace(stringValue(scoringConfig["analysis_provider"]))
	if providerName == "" {
		providerName = s.defaultAnalysisProvider
	}
	if providerName == "" {
		return nil, scoringConfig, fmt.Errorf("no analysis provider configured for taste version %s", version.Name)
	}
	provider, err := s.analysisRegistry.Get(providerName)
	if err != nil {
		return nil, scoringConfig, err
	}
	return provider, scoringConfig, nil
}

func (s *Service) buildHistoricalDataset(ctx context.Context, source string, topicShards []string, fromDate, toDate time.Time, sampleLimit int) ([]historicalPaper, error) {
	if s.openalex == nil {
		return nil, fmt.Errorf("openalex source not configured")
	}
	perShardLimit := maxInt(1, int(math.Ceil(float64(sampleLimit)/float64(maxInt(len(topicShards), 1)))))
	seen := make(map[string]historicalPaper, sampleLimit)

	for _, shard := range topicShards {
		result, err := s.openalex.Discover(ctx, discoverysources.DiscoverRequest{
			Query:               topicQuery(shard),
			Source:              source,
			TopicShard:          shard,
			MaxResults:          perShardLimit,
			Since:               &fromDate,
			Until:               &toDate,
			DisableDefaultSince: true,
		})
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			if item.PublishedAt != nil {
				published := item.PublishedAt.UTC()
				if published.Before(fromDate.UTC()) || published.After(toDate.UTC()) {
					continue
				}
			}
			key := canonicalBacktestKey(item)
			if key == "" {
				key = item.Source + "::" + strings.TrimSpace(item.ExternalID)
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = historicalPaper{
				Source:       source,
				ExternalID:   strings.TrimSpace(item.ExternalID),
				CanonicalKey: key,
				CanonicalURL: strings.TrimSpace(item.CanonicalURL),
				Title:        strings.TrimSpace(item.Title),
				Summary:      strings.TrimSpace(item.Summary),
				TopicShard:   strings.TrimSpace(shard),
				PublishedAt:  item.PublishedAt,
				Tags:         append([]string(nil), item.Tags...),
				Metadata:     cloneMetadata(item.Metadata),
			}
			if len(seen) >= sampleLimit {
				break
			}
		}
		if len(seen) >= sampleLimit {
			break
		}
	}

	papers := make([]historicalPaper, 0, len(seen))
	for _, paper := range seen {
		papers = append(papers, paper)
	}
	sort.Slice(papers, func(i, j int) bool {
		left := coalesceTime(papers[i].PublishedAt)
		right := coalesceTime(papers[j].PublishedAt)
		if left.Equal(right) {
			return papers[i].Title < papers[j].Title
		}
		return left.Before(right)
	})
	if len(papers) > sampleLimit {
		papers = papers[:sampleLimit]
	}
	return papers, nil
}

func (s *Service) scoreHistoricalDataset(ctx context.Context, version research.TasteScoreVersion, papers []historicalPaper) ([]backtestExampleResult, map[string]any, error) {
	provider, scoringConfig, err := s.resolveBacktestProvider(version)
	if err != nil {
		return nil, nil, err
	}

	outcomes := computeHistoricalOutcomeScores(papers)
	examples := make([]backtestExampleResult, 0, len(papers))
	for _, paper := range papers {
		profileKey := "openalex__" + normalizeShard(paper.TopicShard)
		assessment, err := provider.AnalyzeResearchItem(ctx, providers.ScoutAnalysisRequest{
			ResearchItemID:  "historical::" + paper.ExternalID,
			Source:          "openalex",
			ScoutKey:        profileKey,
			ScoutLabel:      "Historical " + strings.ReplaceAll(paper.TopicShard, "_", " "),
			EvaluationMode:  "backtest",
			HistoricalCutoff: paper.PublishedAt,
			TopicShard:      paper.TopicShard,
			DiscoveryQuery:  topicQuery(paper.TopicShard),
			Title:           paper.Title,
			Summary:         paper.Summary,
			Domain:          "ai_ml",
			CanonicalURL:    paper.CanonicalURL,
			Tags:            paper.Tags,
			HasPDFArtifact:  false,
			HasFullText:     false,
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
			return nil, nil, fmt.Errorf("score historical paper %s: %w", paper.ExternalID, err)
		}
		directionKey, directionSummary := DeriveDirection(paper.TopicShard, paper.Title, paper.Summary, paper.Tags)
		predictedScoresJSON := mustMarshal(map[string]any{
			"final_score":          assessment.FinalScore,
			"confidence":           assessment.Confidence,
			"novelty_score":        assessment.NoveltyScore,
			"bridging_score":       assessment.BridgingScore,
			"tractability_score":   assessment.TractabilityScore,
			"impact_score":         assessment.ImpactScore,
			"community_score":      assessment.CommunityScore,
			"strategic_fit_score":  assessment.StrategicFitScore,
			"recommendation":       assessment.Recommendation,
			"analysis_provider":    provider.Name(),
			"scoring_config":       scoringConfig,
		})
		predictedDirectionJSON := mustMarshal(map[string]any{
			"direction_key":          directionKey,
			"direction_summary":      directionSummary,
			"predicted_horizon_days": PredictedHorizonDays(assessment.FinalScore, assessment.Confidence),
		})

		outcome := outcomes[paper.CanonicalKey]
		outcomeSnapshotJSON := mustMarshal(outcome)
		examples = append(examples, backtestExampleResult{
			paper:                  paper,
			assessment:             assessment,
			predictedScoresJSON:    predictedScoresJSON,
			predictedDirectionJSON: predictedDirectionJSON,
			outcomeSnapshotJSON:    outcomeSnapshotJSON,
			outcomeScore:           floatValue(outcome["outcome_score"]),
		})
	}

	annotateTopDeciles(examples)
	metrics := summarizeBacktestMetrics(examples)
	return examples, metrics, nil
}

func (s *Service) buildBacktestReport(version research.TasteScoreVersion, run research.TasteBacktestRun, examples []backtestExampleResult, metrics map[string]any) (string, []byte, json.RawMessage) {
	falsePositives := make([]string, 0, 5)
	falseNegatives := make([]string, 0, 5)
	for _, example := range examples {
		switch {
		case example.predictedTopDecile && !example.actualTopDecile && len(falsePositives) < 5:
			falsePositives = append(falsePositives, example.paper.Title)
		case !example.predictedTopDecile && example.actualTopDecile && len(falseNegatives) < 5:
			falseNegatives = append(falseNegatives, example.paper.Title)
		}
	}
	reportJSON := mustMarshal(map[string]any{
		"version_id":       version.ID,
		"version_name":     version.Name,
		"backtest_run_id":  run.ID,
		"summary_metrics":  metrics,
		"false_positives":  falsePositives,
		"false_negatives":  falseNegatives,
		"suggested_changes": map[string]any{
			"weight_adjustments":               suggestWeightAdjustments(metrics),
			"threshold_changes":                suggestThresholdChanges(metrics),
			"low_signal_topic_shards":          metrics["low_signal_topic_shards"],
			"confidence_miscalibration_warning": metrics["confidence_calibration_error"],
		},
	})
	reportMarkdown := fmt.Sprintf(`# Taste Backtest: %s

## Summary

- Version: %s
- Examples: %d
- Precision@top-decile: %.3f
- Recall@top-decile: %.3f
- nDCG: %.3f
- Confidence calibration error: %.3f

## False Positives

%s

## False Negatives

%s
`,
		run.ID,
		version.Name,
		len(examples),
		floatValue(metrics["precision_at_top_decile"]),
		floatValue(metrics["recall_at_top_decile"]),
		floatValue(metrics["ndcg"]),
		floatValue(metrics["confidence_calibration_error"]),
		renderBulletList(falsePositives),
		renderBulletList(falseNegatives),
	)
	return reportMarkdown, reportJSON, mustMarshal(metrics)
}

func (s *Service) saveBacktestArtifacts(ctx context.Context, runID, markdown string, reportJSON []byte) (string, string, error) {
	if s.storage == nil {
		return "", "", nil
	}
	markdownURI, err := s.storage.Save(ctx, fmt.Sprintf("taste/backtests/%s/report.md", runID), []byte(markdown))
	if err != nil {
		return "", "", err
	}
	reportJSONURI, err := s.storage.Save(ctx, fmt.Sprintf("taste/backtests/%s/report.json", runID), reportJSON)
	if err != nil {
		return "", "", err
	}
	return markdownURI, reportJSONURI, nil
}

func (s *Service) writeRollupSnapshot(ctx context.Context, workflowRunID *string, versionID, versionName string) (string, error) {
	snapshots, err := s.research.ListTasteMetricSnapshots(ctx, research.ListTasteMetricSnapshotsParams{
		Limit:     50,
		VersionID: versionID,
	})
	if err != nil {
		return "", err
	}
	latest := make(map[string]research.TasteMetricSnapshot)
	for _, snapshot := range snapshots {
		if snapshot.MetricKind == "rollup" {
			continue
		}
		if _, ok := latest[snapshot.MetricKind]; ok {
			continue
		}
		latest[snapshot.MetricKind] = snapshot
	}
	payload := map[string]any{
		"version_id":   versionID,
		"version_name": versionName,
		"latest":       latest,
	}
	rollup, err := s.research.CreateTasteMetricSnapshot(ctx, research.CreateTasteMetricSnapshotParams{
		WorkflowRunID: workflowRunID,
		VersionID:     versionID,
		MetricKind:    "rollup",
		WindowLabel:   "latest",
		PayloadJSON:   mustMarshal(payload),
	})
	if err != nil {
		return "", err
	}
	return rollup.ID, nil
}

func defaultBacktestWindow(fromDate, toDate *time.Time) (*time.Time, *time.Time) {
	now := time.Now().UTC()
	if fromDate != nil && toDate != nil {
		return fromDate, toDate
	}
	defaultFrom := now.AddDate(-3, 0, 0)
	defaultTo := now.AddDate(-2, 0, 0)
	if fromDate == nil {
		fromDate = &defaultFrom
	}
	if toDate == nil {
		toDate = &defaultTo
	}
	return fromDate, toDate
}

func coalesceTopicShards(shards []string, defaults []string) []string {
	if len(shards) == 0 {
		shards = defaults
	}
	out := make([]string, 0, len(shards))
	seen := make(map[string]struct{}, len(shards))
	for _, shard := range shards {
		normalized := normalizeShard(shard)
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return []string{"general_ml"}
	}
	return out
}

func topicQuery(shard string) string {
	shard = normalizeShard(shard)
	switch shard {
	case "agents":
		return "artificial intelligence agents reasoning tool use autonomous systems"
	case "foundation_models":
		return "artificial intelligence foundation models language models pretraining"
	case "multimodal":
		return "artificial intelligence multimodal vision language audio video"
	case "ml_systems":
		return "artificial intelligence machine learning systems inference optimization serving"
	case "open_source_repos":
		return "artificial intelligence machine learning open source tools frameworks"
	case "model_releases":
		return "artificial intelligence model release checkpoints benchmarks"
	default:
		return "artificial intelligence machine learning " + strings.ReplaceAll(shard, "_", " ")
	}
}

func canonicalBacktestKey(item discoverysources.Item) string {
	metadata := cloneMetadata(item.Metadata)
	if doi := strings.TrimSpace(stringValue(metadata["doi"])); doi != "" {
		return "doi::" + strings.ToLower(doi)
	}
	if arxivID := strings.TrimSpace(stringValue(metadata["arxiv_id"])); arxivID != "" {
		return "arxiv::" + strings.ToLower(arxivID)
	}
	if canonicalURL := strings.TrimSpace(item.CanonicalURL); canonicalURL != "" {
		return "url::" + canonicalURL
	}
	if externalID := strings.TrimSpace(item.ExternalID); externalID != "" {
		return "external::" + externalID
	}
	return ""
}

func cloneMetadata(metadata map[string]any) map[string]any {
	if metadata == nil {
		return map[string]any{}
	}
	data, err := json.Marshal(metadata)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func computeHistoricalOutcomeScores(papers []historicalPaper) map[string]map[string]any {
	groups := make(map[string][]historicalPaper)
	for _, paper := range papers {
		groups[groupKey(paper)] = append(groups[groupKey(paper)], paper)
	}

	out := make(map[string]map[string]any, len(papers))
	for _, group := range groups {
		maxCited := 1.0
		type itemScore struct {
			key   string
			cited float64
		}
		scored := make([]itemScore, 0, len(group))
		for _, paper := range group {
			cited := floatValue(cloneMetadata(paper.Metadata)["cited_by_count"])
			if cited > maxCited {
				maxCited = cited
			}
			scored = append(scored, itemScore{key: paper.CanonicalKey, cited: cited})
		}
		sort.Slice(scored, func(i, j int) bool { return scored[i].cited > scored[j].cited })
		ranks := make(map[string]int, len(scored))
		for idx, item := range scored {
			ranks[item.key] = idx
		}
		for _, paper := range group {
			metadata := cloneMetadata(paper.Metadata)
			cited := floatValue(metadata["cited_by_count"])
			logNorm := 0.0
			if maxCited > 0 {
				logNorm = math.Log1p(cited) / math.Log1p(maxCited)
			}
			rank := ranks[paper.CanonicalKey]
			percentile := 1.0
			if len(scored) > 1 {
				percentile = 1.0 - float64(rank)/float64(len(scored)-1)
			}
			outcomeScore := round3(0.65*percentile + 0.35*logNorm)
			out[paper.CanonicalKey] = map[string]any{
				"cited_by_count":      cited,
				"citation_percentile": round3(percentile),
				"log_citation_score":  round3(logNorm),
				"derivative_signal":   0.0,
				"outcome_score":       outcomeScore,
				"publication_quarter": quarterLabel(paper.PublishedAt),
				"topic_shard":         paper.TopicShard,
			}
		}
	}
	return out
}

func annotateTopDeciles(examples []backtestExampleResult) {
	if len(examples) == 0 {
		return
	}
	predictedThreshold := topDecileThreshold(examples, func(item backtestExampleResult) float64 { return item.assessment.FinalScore })
	outcomeThreshold := topDecileThreshold(examples, func(item backtestExampleResult) float64 { return item.outcomeScore })
	for i := range examples {
		examples[i].predictedTopDecile = examples[i].assessment.FinalScore >= predictedThreshold
		examples[i].actualTopDecile = examples[i].outcomeScore >= outcomeThreshold
		if examples[i].predictedTopDecile == examples[i].actualTopDecile {
			examples[i].label = "hit"
		} else {
			examples[i].label = "miss"
		}
	}
}

func summarizeBacktestMetrics(examples []backtestExampleResult) map[string]any {
	truePositive := 0
	predictedPositive := 0
	actualPositive := 0
	relevance := make([]float64, 0, len(examples))
	confBins := map[string]map[string]float64{
		"0-25":  {"count": 0, "accuracy": 0},
		"26-50": {"count": 0, "accuracy": 0},
		"51-75": {"count": 0, "accuracy": 0},
		"76-100": {"count": 0, "accuracy": 0},
	}
	type shardStat struct {
		SampleCount int `json:"sample_count"`
		PositiveCount int `json:"positive_count"`
	}
	byShard := make(map[string]*shardStat)
	for _, example := range examples {
		if example.predictedTopDecile {
			predictedPositive++
		}
		if example.actualTopDecile {
			actualPositive++
			relevance = append(relevance, 1)
		} else {
			relevance = append(relevance, 0)
		}
		if example.predictedTopDecile && example.actualTopDecile {
			truePositive++
		}
		binKey := confidenceBin(example.assessment.Confidence)
		bin := confBins[binKey]
		bin["count"]++
		if example.actualTopDecile {
			bin["accuracy"]++
		}
		shard := example.paper.TopicShard
		if byShard[shard] == nil {
			byShard[shard] = &shardStat{}
		}
		byShard[shard].SampleCount++
		if example.actualTopDecile {
			byShard[shard].PositiveCount++
		}
	}

	confidenceCalibrationError := 0.0
	for key, bin := range confBins {
		if bin["count"] == 0 {
			continue
		}
		accuracy := bin["accuracy"] / bin["count"]
		bin["accuracy"] = round3(accuracy)
		confidenceCalibrationError += math.Abs(binMidpoint(key)-accuracy) * (bin["count"] / float64(len(examples)))
	}
	sort.Slice(examples, func(i, j int) bool { return examples[i].assessment.FinalScore > examples[j].assessment.FinalScore })
	predictedRelevance := make([]float64, 0, len(examples))
	for _, example := range examples {
		if example.actualTopDecile {
			predictedRelevance = append(predictedRelevance, 1)
		} else {
			predictedRelevance = append(predictedRelevance, 0)
		}
	}
	lowSignalShards := make([]string, 0)
	for shard, stat := range byShard {
		if stat.SampleCount < 3 {
			lowSignalShards = append(lowSignalShards, shard)
		}
	}
	sort.Strings(lowSignalShards)

	return map[string]any{
		"precision_at_top_decile":      round3(ratio(truePositive, predictedPositive)),
		"recall_at_top_decile":         round3(ratio(truePositive, actualPositive)),
		"ndcg":                         round3(ndcg(predictedRelevance)),
		"score_decile_calibration_curve": buildDecileCurve(examples),
		"confidence_calibration_error": round3(confidenceCalibrationError),
		"example_count":                len(examples),
		"low_signal_topic_shards":      lowSignalShards,
	}
}

func filterConvergenceMatches(candidate research.TasteConvergenceCandidate, matches []research.TasteConvergenceMatchCandidate, minMatches int) ([]research.TasteConvergenceMatchCandidate, float64) {
	accepted := make([]research.TasteConvergenceMatchCandidate, 0, minMatches)
	totalStrength := 0.0
	for _, match := range matches {
		if candidate.CanonicalKey != "" && candidate.CanonicalKey == match.CanonicalKey {
			continue
		}
		strength := convergenceStrength(candidate, match)
		if strength < 0.45 {
			continue
		}
		accepted = append(accepted, match)
		totalStrength += strength
	}
	if len(accepted) == 0 {
		return nil, 0
	}
	sort.Slice(accepted, func(i, j int) bool {
		return coalesceTime(accepted[i].PublishedAt).Before(coalesceTime(accepted[j].PublishedAt))
	})
	return accepted, round3(totalStrength / float64(len(accepted)))
}

func convergenceStrength(candidate research.TasteConvergenceCandidate, match research.TasteConvergenceMatchCandidate) float64 {
	directionTokens := tokenizeDirection(candidate.DirectionKey)
	textTokens := tokenizeDirection(strings.Join(append([]string{match.Title, match.Summary}, match.Tags...), " "))
	directionOverlap := overlapScore(directionTokens, textTokens)
	tagOverlap := overlapScore(candidate.Tags, match.Tags)
	return round3(0.6*directionOverlap + 0.4*tagOverlap)
}

func computeLagDays(candidate research.TasteConvergenceCandidate, matches []research.TasteConvergenceMatchCandidate) int {
	if len(matches) == 0 {
		return 0
	}
	firstTime := coalesceTime(matches[0].PublishedAt)
	return int(firstTime.Sub(candidate.ScoredAt).Hours() / 24)
}

func scoreInternalConsistencyCandidate(candidate research.InternalConsistencyCandidate, highTasteThreshold, highOutcomeThreshold float64) (float64, map[string]any, string) {
	runSuccess := 0.0
	if candidate.ExperimentStatus == "succeeded" {
		runSuccess = 1.0
	}
	reportPublished := 0.0
	if candidate.ReportPublished {
		reportPublished = 1.0
	}
	if runSuccess == 0 && reportPublished == 0 && candidate.PrimaryMetric == nil {
		return 0, map[string]any{"reason": "insufficient_outcome_data"}, "insufficient_outcome_data"
	}

	outcomeScore := 0.0
	normalizedMetric := 0.0
	if candidate.PrimaryMetric != nil {
		normalizedMetric = normalizePrimaryMetric(*candidate.PrimaryMetric)
		outcomeScore = 0.4*runSuccess + 0.2*reportPublished + 0.4*normalizedMetric
	} else {
		outcomeScore = 0.6*runSuccess + 0.4*reportPublished
	}
	outcomeScore = round3(outcomeScore)
	tasteHigh := candidate.FinalScore >= highTasteThreshold
	outcomeHigh := outcomeScore >= highOutcomeThreshold
	label := "miss"
	if tasteHigh == outcomeHigh {
		label = "hit"
	}
	return outcomeScore, map[string]any{
		"taste_score":          candidate.FinalScore,
		"taste_confidence":     candidate.Confidence,
		"taste_high":           tasteHigh,
		"outcome_high":         outcomeHigh,
		"run_success":          runSuccess,
		"report_published":     reportPublished,
		"normalized_primary_metric": normalizedMetric,
		"experiment_status":    candidate.ExperimentStatus,
	}, label
}

func renderBulletList(items []string) string {
	if len(items) == 0 {
		return "- None"
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, "- "+item)
	}
	return strings.Join(lines, "\n")
}

func suggestWeightAdjustments(metrics map[string]any) map[string]float64 {
	ndcgValue := floatValue(metrics["ndcg"])
	if ndcgValue >= 0.7 {
		return map[string]float64{"impact": 0.0, "strategic_fit": 0.0}
	}
	return map[string]float64{"impact": 0.02, "strategic_fit": 0.02, "community": -0.01}
}

func suggestThresholdChanges(metrics map[string]any) map[string]float64 {
	precisionValue := floatValue(metrics["precision_at_top_decile"])
	switch {
	case precisionValue < 0.35:
		return map[string]float64{"high_score_threshold": 74}
	case precisionValue > 0.65:
		return map[string]float64{"high_score_threshold": 68}
	default:
		return map[string]float64{"high_score_threshold": 70}
	}
}

func mustMarshal(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return data
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	default:
		return ""
	}
}

func floatValue(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case json.Number:
		out, _ := typed.Float64()
		return out
	default:
		return 0
	}
}

func ratio(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

func round3(value float64) float64 {
	return math.Round(value*1000) / 1000
}

func topDecileThreshold[T any](items []T, accessor func(T) float64) float64 {
	values := make([]float64, 0, len(items))
	for _, item := range items {
		values = append(values, accessor(item))
	}
	sort.Float64s(values)
	index := int(math.Floor(0.9 * float64(len(values)-1)))
	if index < 0 {
		index = 0
	}
	return values[index]
}

func confidenceBin(confidence float64) string {
	switch {
	case confidence <= 25:
		return "0-25"
	case confidence <= 50:
		return "26-50"
	case confidence <= 75:
		return "51-75"
	default:
		return "76-100"
	}
}

func binMidpoint(bin string) float64 {
	switch bin {
	case "0-25":
		return 0.125
	case "26-50":
		return 0.38
	case "51-75":
		return 0.63
	default:
		return 0.88
	}
}

func buildDecileCurve(examples []backtestExampleResult) []map[string]any {
	if len(examples) == 0 {
		return nil
	}
	sorted := append([]backtestExampleResult(nil), examples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].assessment.FinalScore > sorted[j].assessment.FinalScore })
	curve := make([]map[string]any, 0, 10)
	chunkSize := maxInt(1, int(math.Ceil(float64(len(sorted))/10.0)))
	for start := 0; start < len(sorted); start += chunkSize {
		end := start + chunkSize
		if end > len(sorted) {
			end = len(sorted)
		}
		chunk := sorted[start:end]
		outcomeAvg := 0.0
		scoreAvg := 0.0
		for _, example := range chunk {
			outcomeAvg += example.outcomeScore
			scoreAvg += example.assessment.FinalScore
		}
		curve = append(curve, map[string]any{
			"decile":            len(curve) + 1,
			"average_score":     round3(scoreAvg / float64(len(chunk))),
			"average_outcome":   round3(outcomeAvg / float64(len(chunk))),
			"count":             len(chunk),
		})
	}
	return curve
}

func ndcg(relevance []float64) float64 {
	if len(relevance) == 0 {
		return 0
	}
	dcg := 0.0
	for idx, rel := range relevance {
		dcg += rel / math.Log2(float64(idx)+2)
	}
	ideal := append([]float64(nil), relevance...)
	sort.Slice(ideal, func(i, j int) bool { return ideal[i] > ideal[j] })
	idcg := 0.0
	for idx, rel := range ideal {
		idcg += rel / math.Log2(float64(idx)+2)
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}

func groupKey(paper historicalPaper) string {
	return paper.TopicShard + "::" + quarterLabel(paper.PublishedAt)
}

func quarterLabel(value *time.Time) string {
	ts := coalesceTime(value)
	quarter := ((int(ts.Month()) - 1) / 3) + 1
	return fmt.Sprintf("%d-Q%d", ts.Year(), quarter)
}

func coalesceTime(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.UTC()
}

func medianInt(values []int) int {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)
	return sorted[len(sorted)/2]
}

func tokenizeDirection(values ...string) []string {
	seen := make(map[string]struct{}, 8)
	out := make([]string, 0, 8)
	for _, value := range values {
		for _, token := range strings.Fields(strings.ToLower(strings.ReplaceAll(value, "_", " "))) {
			theme := canonicalTheme(token)
			if theme == "" {
				continue
			}
			if _, ok := seen[theme]; ok {
				continue
			}
			seen[theme] = struct{}{}
			out = append(out, theme)
		}
	}
	return out
}

func overlapScore(left, right []string) float64 {
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	leftSet := make(map[string]struct{}, len(left))
	for _, value := range left {
		leftSet[canonicalTheme(value)] = struct{}{}
	}
	overlap := 0
	rightSeen := make(map[string]struct{}, len(right))
	for _, value := range right {
		normalized := canonicalTheme(value)
		if normalized == "" {
			continue
		}
		if _, ok := rightSeen[normalized]; ok {
			continue
		}
		rightSeen[normalized] = struct{}{}
		if _, ok := leftSet[normalized]; ok {
			overlap++
		}
	}
	denominator := math.Max(float64(len(leftSet)), float64(len(rightSeen)))
	if denominator == 0 {
		return 0
	}
	return float64(overlap) / denominator
}

func normalizePrimaryMetric(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value <= 1 {
		return value
	}
	if value <= 100 {
		return value / 100
	}
	return math.Min(1, math.Log1p(value)/math.Log1p(1000))
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func hashText(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}
