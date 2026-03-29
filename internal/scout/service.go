package scout

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type RunRequest struct {
	Limit      int    `json:"limit"`
	Source     string `json:"source,omitempty"`
	TopicShard string `json:"topic_shard,omitempty"`
}

type RunResult struct {
	Processed       int      `json:"processed"`
	Triaged         int      `json:"triaged"`
	HydrateCount    int      `json:"hydrate_count"`
	ProposeCount    int      `json:"propose_count"`
	WatchCount      int      `json:"watch_count"`
	ArchiveCount    int      `json:"archive_count"`
	ScoutKeys       []string `json:"scout_keys"`
	ResearchItemIDs []string `json:"research_item_ids"`
	Scored          int      `json:"scored"`
}

type ObservationEvidence struct {
	ResearchItemID    string
	ObservationID     *string
	Source            string
	TopicShard        string
	Query             string
	RankWithinSource  int
	ScoutKey          string
	ScoutLabel        string
	Recommendation    string
	RelevanceScore    float64
	NoveltyScore      float64
	UrgencyScore      float64
	BridgingScore     float64
	TractabilityScore float64
	ImpactScore       float64
	CommunityScore    float64
	StrategicFitScore float64
	FinalScore        float64
	Confidence        float64
	Rationale         string
	SignalsJSON       json.RawMessage
	ExplanationJSON   json.RawMessage
	ModelProvider     string
	ModelName         string
}

type MergeOutput struct {
	Finding              research.UpsertScoutFindingParams
	Score                research.UpsertTasteScoreParams
	Recommendation       string
	DirectionKey         string
	DirectionSummary     string
	PredictedHorizonDays int
}

type Service struct {
	logger           *slog.Logger
	research         *research.Store
	analyzer         providers.AnalysisProvider
	profiles         map[string]profile
	tasteVersionName string
	tasteVersionDesc string
	refresher        manifests.RefreshScheduler
}

type profile struct {
	Key      string
	Label    string
	Keywords []string
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) EnsureTasteVersion(ctx context.Context) (research.TasteScoreVersion, error) {
	return s.ensureTasteVersion(ctx)
}

type scoutSignal struct {
	Source           string   `json:"source"`
	TopicShard       string   `json:"topic_shard"`
	Query            string   `json:"query,omitempty"`
	WhyFound         string   `json:"why_found"`
	WhyNow           string   `json:"why_now"`
	RankWithinSource int      `json:"rank_within_source"`
	SupportSources   []string `json:"support_sources,omitempty"`
}

type evaluatedFinding struct {
	Finding research.UpsertScoutFindingParams
	Signal  scoutSignal
	Score   providers.ScoutAssessment
}

func NewService(logger *slog.Logger, researchStore *research.Store, analyzers ...providers.AnalysisProvider) *Service {
	var analyzer providers.AnalysisProvider
	if len(analyzers) > 0 {
		analyzer = analyzers[0]
	}

	return &Service{
		logger:           logger,
		research:         researchStore,
		analyzer:         analyzer,
		tasteVersionName: "scout-v2",
		tasteVersionDesc: "Source-specialized Scout swarm scoring with canonical observations and merged discovery evidence.",
		profiles: map[string]profile{
			"agents":            {Key: "agents", Label: "Agents", Keywords: []string{"agent", "agents", "autonomous", "reasoning", "tool use", "workflow"}},
			"foundation_models": {Key: "foundation_models", Label: "Foundation Models", Keywords: []string{"language model", "llm", "transformer", "alignment", "pretraining", "sft"}},
			"multimodal":        {Key: "multimodal", Label: "Multimodal", Keywords: []string{"vision", "video", "audio", "multimodal", "image", "speech"}},
			"ml_systems":        {Key: "ml_systems", Label: "ML Systems", Keywords: []string{"inference", "latency", "throughput", "optimization", "serving", "memory"}},
			"open_source_repos": {Key: "open_source_repos", Label: "Open Source Repos", Keywords: []string{"github", "repository", "framework", "sdk", "open source", "tooling"}},
			"model_releases":    {Key: "model_releases", Label: "Model Releases", Keywords: []string{"checkpoint", "release", "weights", "model card", "benchmark", "hf"}},
			"general_ml":        {Key: "general_ml", Label: "General ML", Keywords: nil},
		},
	}
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("scout service not configured")
	}

	candidates, err := s.research.ListScoutCandidates(ctx, research.ListScoutCandidatesParams{
		Limit:      req.Limit,
		Source:     strings.TrimSpace(req.Source),
		TopicShard: strings.TrimSpace(req.TopicShard),
	})
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:       len(candidates),
		ScoutKeys:       make([]string, 0, len(candidates)*2),
		ResearchItemIDs: make([]string, 0, len(candidates)),
	}

	version, err := s.ensureTasteVersion(ctx)
	if err != nil {
		return RunResult{}, err
	}

	type output struct {
		candidate research.ScoutCandidate
		findings  []research.UpsertScoutFindingParams
		score     research.UpsertTasteScoreParams
		mergedKey string
		mergedRec string
		err       error
	}

	outCh := make(chan output, len(candidates))
	var wg sync.WaitGroup

	for _, candidate := range candidates {
		candidate := candidate
		wg.Add(1)
		go func() {
			defer wg.Done()

			findings, score, err := s.evaluateCandidate(ctx, candidate, version.ID)
			mergedKey := ""
			mergedRec := ""
			if len(findings) > 0 {
				mergedKey = findings[len(findings)-1].ScoutKey
				mergedRec = findings[len(findings)-1].Recommendation
			}
			outCh <- output{
				candidate: candidate,
				findings:  findings,
				score:     score,
				mergedKey: mergedKey,
				mergedRec: mergedRec,
				err:       err,
			}
		}()
	}

	wg.Wait()
	close(outCh)

	for out := range outCh {
		if out.err != nil {
			if s.logger != nil {
				s.logger.Error("scout evaluation failed", "research_item_id", out.candidate.ID, "error", out.err)
			}
			continue
		}

		for _, finding := range out.findings {
			if err := s.research.UpsertScoutFinding(ctx, finding); err != nil {
				return RunResult{}, err
			}
			result.ScoutKeys = append(result.ScoutKeys, finding.ScoutKey)
		}
		if err := s.research.UpsertTasteScore(ctx, out.score); err != nil {
			return RunResult{}, err
		}

		result.Triaged++
		result.Scored++
		result.ResearchItemIDs = append(result.ResearchItemIDs, out.candidate.ID)

		switch out.mergedRec {
		case "hydrate":
			result.HydrateCount++
		case "propose":
			result.ProposeCount++
		case "watch":
			result.WatchCount++
		case "archive":
			result.ArchiveCount++
		}

		if s.refresher != nil {
			if err := s.refresher.ScheduleForResearchItem(ctx, out.candidate.ID, "scout_updated_linked_source_item"); err != nil {
				return RunResult{}, fmt.Errorf("schedule manifest refresh from scout: %w", err)
			}
		}
	}

	return result, nil
}

func (s *Service) EvaluateCandidateEvidence(ctx context.Context, candidate research.ScoutCandidate) ([]ObservationEvidence, research.TasteScoreVersion, error) {
	version, err := s.ensureTasteVersion(ctx)
	if err != nil {
		return nil, research.TasteScoreVersion{}, err
	}

	observations := candidate.Observations
	if len(observations) == 0 {
		observations = []research.ResearchItemObservation{{
			ResearchItemID: candidate.ID,
			Source:         candidate.Source,
			ExternalID:     candidate.ID,
			Kind:           candidate.Kind,
			Title:          candidate.Title,
			Summary:        candidate.Summary,
			CanonicalURL:   candidate.CanonicalURL,
		}}
	}

	evidence := make([]ObservationEvidence, 0, len(observations))
	for _, observation := range observations {
		profile := s.profileForObservation(candidate, observation)
		evaluatedFinding, err := s.evaluateObservation(ctx, candidate, observation, profile)
		if err != nil {
			return nil, research.TasteScoreVersion{}, err
		}
		evidence = append(evidence, toObservationEvidence(candidate.ID, observation.ID, evaluatedFinding))
	}

	return evidence, version, nil
}

func (s *Service) MergeObservationEvidence(candidate research.ScoutCandidate, versionID string, evidence []ObservationEvidence) (MergeOutput, error) {
	evaluated := make([]evaluatedFinding, 0, len(evidence))
	for _, item := range evidence {
		evaluated = append(evaluated, evaluatedFinding{
			Finding: research.UpsertScoutFindingParams{
				ResearchItemID: candidate.ID,
				ScoutKey:       item.ScoutKey,
				ScoutLabel:     item.ScoutLabel,
				Recommendation: item.Recommendation,
				RelevanceScore: item.RelevanceScore,
				NoveltyScore:   item.NoveltyScore,
				UrgencyScore:   item.UrgencyScore,
				Confidence:     item.Confidence,
				Rationale:      item.Rationale,
				SignalsJSON:    item.SignalsJSON,
			},
			Signal: scoutSignal{
				Source:           item.Source,
				TopicShard:       item.TopicShard,
				Query:            item.Query,
				RankWithinSource: item.RankWithinSource,
			},
			Score: providers.ScoutAssessment{
				ScoutKey:          item.ScoutKey,
				ScoutLabel:        item.ScoutLabel,
				Recommendation:    item.Recommendation,
				Rationale:         item.Rationale,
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
				Explanation:       decodeJSONMap(item.ExplanationJSON),
			},
		})
	}

	finding, score, err := s.mergeFindings(candidate, versionID, evaluated)
	if err != nil {
		return MergeOutput{}, err
	}

	signals := decodeJSONMap(score.SignalsJSON)
	directionKey, _ := signals["direction_key"].(string)
	directionSummary, _ := signals["direction_summary"].(string)
	predictedHorizonDays, _ := signals["predicted_horizon_days"].(float64)

	return MergeOutput{
		Finding:              finding,
		Score:                score,
		Recommendation:       finding.Recommendation,
		DirectionKey:         strings.TrimSpace(directionKey),
		DirectionSummary:     strings.TrimSpace(directionSummary),
		PredictedHorizonDays: int(predictedHorizonDays),
	}, nil
}

func (s *Service) evaluateCandidate(ctx context.Context, candidate research.ScoutCandidate, versionID string) ([]research.UpsertScoutFindingParams, research.UpsertTasteScoreParams, error) {
	observations := candidate.Observations
	if len(observations) == 0 {
		observations = []research.ResearchItemObservation{{
			ResearchItemID: candidate.ID,
			Source:         candidate.Source,
			ExternalID:     candidate.ID,
			Kind:           candidate.Kind,
			Title:          candidate.Title,
			Summary:        candidate.Summary,
			CanonicalURL:   candidate.CanonicalURL,
		}}
	}

	evaluated := make([]evaluatedFinding, 0, len(observations))
	for _, observation := range observations {
		profile := s.profileForObservation(candidate, observation)
		evaluatedFinding, err := s.evaluateObservation(ctx, candidate, observation, profile)
		if err != nil {
			return nil, research.UpsertTasteScoreParams{}, err
		}
		evaluated = append(evaluated, evaluatedFinding)
	}

	mergedFinding, mergedScore, err := s.mergeFindings(candidate, versionID, evaluated)
	if err != nil {
		return nil, research.UpsertTasteScoreParams{}, err
	}

	findings := make([]research.UpsertScoutFindingParams, 0, len(evaluated)+1)
	for _, finding := range evaluated {
		findings = append(findings, finding.Finding)
	}
	findings = append(findings, mergedFinding)
	return findings, mergedScore, nil
}

func (s *Service) evaluateObservation(ctx context.Context, candidate research.ScoutCandidate, observation research.ResearchItemObservation, profile profile) (evaluatedFinding, error) {
	if s.analyzer != nil {
		return s.evaluateObservationWithProvider(ctx, candidate, observation, profile)
	}
	return s.evaluateObservationHeuristic(candidate, observation, profile)
}

func (s *Service) evaluateObservationWithProvider(ctx context.Context, candidate research.ScoutCandidate, observation research.ResearchItemObservation, profile profile) (evaluatedFinding, error) {
	assessment, err := s.analyzer.AnalyzeResearchItem(ctx, providers.ScoutAnalysisRequest{
		ResearchItemID:  candidate.ID,
		Source:          observation.Source,
		ScoutKey:        profile.Key,
		ScoutLabel:      profile.Label,
		TopicShard:      observation.TopicShard,
		DiscoveryQuery:  observation.Query,
		EvaluationMode:  "live",
		Title:           coalesceString(observation.Title, candidate.Title),
		Summary:         coalesceString(observation.Summary, candidate.Summary),
		Domain:          candidate.Domain,
		CanonicalURL:    coalesceString(observation.CanonicalURL, candidate.CanonicalURL),
		Tags:            mergeTags(candidate.Tags, observation.Tags),
		HasPDFArtifact:  candidate.HasPDFArtifact,
		HasFullText:     candidate.HasFullText,
		FullTextSnippet: candidate.FullTextSnippet,
		PDF:             providerDocument(candidate.PDFStorageURI, "source_pdf", "application/pdf", "Seed paper PDF"),
		SourceEvidence: []providers.SourceEvidence{
			{
				Source:           observation.Source,
				TopicShard:       observation.TopicShard,
				Query:            observation.Query,
				RankWithinSource: observation.RankWithinSource,
				Title:            observation.Title,
				Summary:          observation.Summary,
				CanonicalURL:     observation.CanonicalURL,
				Tags:             observation.Tags,
			},
		},
	})
	if err != nil {
		return evaluatedFinding{}, fmt.Errorf("analyze research item: %w", err)
	}

	if _, err := llmtrace.Persist(ctx, s.research, scoutPromptVersionParams(), assessment.Call); err != nil {
		return evaluatedFinding{}, fmt.Errorf("persist scout llm trace: %w", err)
	}

	signal := scoutSignal{
		Source:           observation.Source,
		TopicShard:       normalizeTopicShard(observation.TopicShard, topicShardFromScoutKey(profile.Key)),
		Query:            observation.Query,
		WhyFound:         fmt.Sprintf("%s surfaced rank %d for %s", observation.Source, maxInt(observation.RankWithinSource, 1), profile.Label),
		WhyNow:           whyNow(candidate, observation),
		RankWithinSource: observation.RankWithinSource,
	}

	recommendation := normalizeRecommendation(candidate.Kind, candidate.HasPDFArtifact || candidate.HasFullText, assessment.Recommendation, assessment.FinalScore, assessment.RelevanceScore)
	rationale := assessment.Rationale
	if recommendation != assessment.Recommendation {
		rationale = strings.TrimSpace(assessment.Rationale + fmt.Sprintf(" Source-aware policy normalized the final recommendation to %s for kind=%s.", recommendation, candidate.Kind))
	}
	signalsJSON, err := json.Marshal(map[string]any{
		"source":             signal.Source,
		"topic_shard":        signal.TopicShard,
		"query":              signal.Query,
		"why_found":          signal.WhyFound,
		"why_now":            signal.WhyNow,
		"rank_within_source": signal.RankWithinSource,
		"provider":           assessment.Explanation["provider"],
		"support_sources":    signal.SupportSources,
	})
	if err != nil {
		return evaluatedFinding{}, fmt.Errorf("marshal scout signals: %w", err)
	}

	return evaluatedFinding{
		Finding: research.UpsertScoutFindingParams{
			ResearchItemID: candidate.ID,
			ScoutKey:       profile.Key,
			ScoutLabel:     profile.Label,
			Recommendation: recommendation,
			RelevanceScore: assessment.RelevanceScore,
			NoveltyScore:   assessment.NoveltyScore,
			UrgencyScore:   assessment.UrgencyScore,
			Confidence:     assessment.Confidence,
			Rationale:      rationale,
			SignalsJSON:    signalsJSON,
		},
		Signal: signal,
		Score: providers.ScoutAssessment{
			ScoutKey:          profile.Key,
			ScoutLabel:        profile.Label,
			Recommendation:    recommendation,
			Rationale:         rationale,
			RelevanceScore:    assessment.RelevanceScore,
			NoveltyScore:      assessment.NoveltyScore,
			UrgencyScore:      assessment.UrgencyScore,
			BridgingScore:     assessment.BridgingScore,
			TractabilityScore: assessment.TractabilityScore,
			ImpactScore:       assessment.ImpactScore,
			CommunityScore:    assessment.CommunityScore,
			StrategicFitScore: assessment.StrategicFitScore,
			FinalScore:        assessment.FinalScore,
			Confidence:        assessment.Confidence,
			Signals:           assessment.Signals,
			Explanation:       assessment.Explanation,
			Call:              assessment.Call,
		},
	}, nil
}

func (s *Service) evaluateObservationHeuristic(candidate research.ScoutCandidate, observation research.ResearchItemObservation, profile profile) (evaluatedFinding, error) {
	text := strings.ToLower(strings.Join([]string{
		candidate.Title,
		candidate.Summary,
		strings.Join(candidate.Tags, " "),
		observation.Title,
		observation.Summary,
		strings.Join(observation.Tags, " "),
	}, "\n"))

	matches := 0
	for _, keyword := range profile.Keywords {
		if strings.Contains(text, strings.ToLower(keyword)) {
			matches++
		}
	}

	relevance := round2(math.Min(98, 52+float64(matches*11)+sourceWeight(observation.Source)*6))
	if candidate.Domain == "ai_ml" {
		relevance = round2(math.Min(98, relevance+8))
	}
	novelty := round2(math.Min(95, 58+boolScore(strings.Contains(text, "new") || strings.Contains(text, "novel"), 8)+boolScore(strings.Contains(text, "benchmark") || strings.Contains(text, "release"), 6)))
	urgency := round2(math.Min(95, 55+boolScore(!candidate.HasPDFArtifact && candidate.Kind == "paper", 16)+boolScore(strings.Contains(text, "leaderboard") || strings.Contains(text, "sota"), 8)))
	bridging := round2(math.Min(95, 54+boolScore(strings.Contains(text, "multimodal") || strings.Contains(text, "cross-domain"), 14)))
	tractability := round2(math.Min(95, 56+boolScore(candidate.HasPDFArtifact || candidate.HasFullText, 12)+boolScore(candidate.Kind == "repo" || candidate.Kind == "model", 14)))
	impact := round2(math.Min(96, 60+boolScore(matches >= 2, 10)+boolScore(strings.Contains(text, "foundation") || strings.Contains(text, "agent"), 10)))
	community := round2(math.Min(95, 56+sourceWeight(observation.Source)*8+boolScore(candidate.Kind == "repo" || candidate.Kind == "model", 8)))
	strategicFit := round2(math.Min(96, relevance))
	confidence := round2(math.Min(95, 64+float64(matches*4)+sourceWeight(observation.Source)*4))
	finalScore := round2(novelty*0.20 + bridging*0.12 + tractability*0.18 + impact*0.22 + community*0.10 + strategicFit*0.18)

	signal := scoutSignal{
		Source:           observation.Source,
		TopicShard:       normalizeTopicShard(observation.TopicShard, topicShardFromScoutKey(profile.Key)),
		Query:            observation.Query,
		WhyFound:         fmt.Sprintf("%s matched %s with %d keyword hits", observation.Source, profile.Label, matches),
		WhyNow:           whyNow(candidate, observation),
		RankWithinSource: observation.RankWithinSource,
	}
	recommendation := normalizeRecommendation(candidate.Kind, candidate.HasPDFArtifact || candidate.HasFullText, "", finalScore, relevance)
	rationale := fmt.Sprintf("%s observed %s in shard %s. Relevance %.0f, novelty %.0f, urgency %.0f, final %.0f. Recommendation: %s.", observation.Source, candidate.Title, signal.TopicShard, relevance, novelty, urgency, finalScore, recommendation)

	signalsJSON, err := json.Marshal(map[string]any{
		"source":             signal.Source,
		"topic_shard":        signal.TopicShard,
		"query":              signal.Query,
		"why_found":          signal.WhyFound,
		"why_now":            signal.WhyNow,
		"rank_within_source": signal.RankWithinSource,
		"keyword_matches":    matches,
	})
	if err != nil {
		return evaluatedFinding{}, fmt.Errorf("marshal scout signals: %w", err)
	}

	return evaluatedFinding{
		Finding: research.UpsertScoutFindingParams{
			ResearchItemID: candidate.ID,
			ScoutKey:       profile.Key,
			ScoutLabel:     profile.Label,
			Recommendation: recommendation,
			RelevanceScore: relevance,
			NoveltyScore:   novelty,
			UrgencyScore:   urgency,
			Confidence:     confidence,
			Rationale:      rationale,
			SignalsJSON:    signalsJSON,
		},
		Signal: signal,
		Score: providers.ScoutAssessment{
			ScoutKey:          profile.Key,
			ScoutLabel:        profile.Label,
			Recommendation:    recommendation,
			Rationale:         rationale,
			RelevanceScore:    relevance,
			NoveltyScore:      novelty,
			UrgencyScore:      urgency,
			BridgingScore:     bridging,
			TractabilityScore: tractability,
			ImpactScore:       impact,
			CommunityScore:    community,
			StrategicFitScore: strategicFit,
			FinalScore:        finalScore,
			Confidence:        confidence,
			Explanation: map[string]any{
				"source":         "heuristic",
				"scout_key":      profile.Key,
				"recommendation": recommendation,
			},
			Call: nil,
		},
	}, nil
}

func (s *Service) mergeFindings(candidate research.ScoutCandidate, versionID string, findings []evaluatedFinding) (research.UpsertScoutFindingParams, research.UpsertTasteScoreParams, error) {
	if len(findings) == 0 {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("no scout findings to merge")
	}

	totalWeight := 0.0
	merged := providers.ScoutAssessment{}
	sources := make([]string, 0, len(findings))
	topicShards := make([]string, 0, len(findings))
	querySet := make([]string, 0, len(findings))
	rationales := make([]string, 0, len(findings))
	for _, finding := range findings {
		weight := sourceWeight(finding.Signal.Source)
		totalWeight += weight
		merged.RelevanceScore += finding.Score.RelevanceScore * weight
		merged.NoveltyScore += finding.Score.NoveltyScore * weight
		merged.UrgencyScore += finding.Score.UrgencyScore * weight
		merged.BridgingScore += finding.Score.BridgingScore * weight
		merged.TractabilityScore += finding.Score.TractabilityScore * weight
		merged.ImpactScore += finding.Score.ImpactScore * weight
		merged.CommunityScore += finding.Score.CommunityScore * weight
		merged.StrategicFitScore += finding.Score.StrategicFitScore * weight
		merged.FinalScore += finding.Score.FinalScore * weight
		merged.Confidence += finding.Score.Confidence * weight
		sources = append(sources, finding.Signal.Source)
		topicShards = append(topicShards, finding.Signal.TopicShard)
		if finding.Signal.Query != "" {
			querySet = append(querySet, finding.Signal.Query)
		}
		rationales = append(rationales, finding.Finding.Rationale)
	}
	if totalWeight <= 0 {
		totalWeight = 1
	}
	merged.RelevanceScore = round2(merged.RelevanceScore / totalWeight)
	merged.NoveltyScore = round2(merged.NoveltyScore / totalWeight)
	merged.UrgencyScore = round2(merged.UrgencyScore / totalWeight)
	merged.BridgingScore = round2(merged.BridgingScore / totalWeight)
	merged.TractabilityScore = round2(merged.TractabilityScore / totalWeight)
	merged.ImpactScore = round2(merged.ImpactScore / totalWeight)
	merged.CommunityScore = round2(merged.CommunityScore / totalWeight)
	merged.StrategicFitScore = round2(merged.StrategicFitScore / totalWeight)
	merged.FinalScore = round2(merged.FinalScore / totalWeight)
	merged.Confidence = round2(math.Min(98, merged.Confidence/totalWeight+float64(len(uniqueStrings(sources))-1)*4))
	merged.Recommendation = normalizeRecommendation(candidate.Kind, candidate.HasPDFArtifact || candidate.HasFullText, "", merged.FinalScore, merged.RelevanceScore)
	merged.ScoutKey = "merged__all"
	merged.ScoutLabel = "Merged Scout Decision"
	directionKey, directionSummary := taste.DeriveDirection(primaryTopicShard(topicShards), candidate.Title, candidate.Summary, candidate.Tags)
	predictedHorizonDays := taste.PredictedHorizonDays(merged.FinalScore, merged.Confidence)

	sources = uniqueStrings(sources)
	topicShards = uniqueStrings(topicShards)
	querySet = uniqueStrings(querySet)
	rationale := fmt.Sprintf("Merged %d source-specialized scout findings across %s. Final recommendation: %s.", len(findings), strings.Join(sources, ", "), merged.Recommendation)
	if len(rationales) > 0 {
		rationale += " Lead signal: " + rationales[0]
	}

	signalsJSON, err := json.Marshal(map[string]any{
		"source":                 "merged",
		"topic_shard":            "all",
		"support_sources":        sources,
		"topic_shards":           topicShards,
		"queries":                querySet,
		"finding_count":          len(findings),
		"direction_key":          directionKey,
		"direction_summary":      directionSummary,
		"predicted_horizon_days": predictedHorizonDays,
	})
	if err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("marshal merged scout signals: %w", err)
	}

	explanationJSON, err := json.Marshal(map[string]any{
		"source":                 "merged_scout",
		"recommendation":         merged.Recommendation,
		"support_sources":        sources,
		"topic_shards":           topicShards,
		"direction_key":          directionKey,
		"direction_summary":      directionSummary,
		"predicted_horizon_days": predictedHorizonDays,
	})
	if err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("marshal merged taste explanation: %w", err)
	}

	return research.UpsertScoutFindingParams{
			ResearchItemID: candidate.ID,
			ScoutKey:       merged.ScoutKey,
			ScoutLabel:     merged.ScoutLabel,
			Recommendation: merged.Recommendation,
			RelevanceScore: merged.RelevanceScore,
			NoveltyScore:   merged.NoveltyScore,
			UrgencyScore:   merged.UrgencyScore,
			Confidence:     merged.Confidence,
			Rationale:      rationale,
			SignalsJSON:    signalsJSON,
		}, research.UpsertTasteScoreParams{
			TargetKind:        "research_item",
			TargetID:          candidate.ID,
			VersionID:         versionID,
			NoveltyScore:      merged.NoveltyScore,
			BridgingScore:     merged.BridgingScore,
			TractabilityScore: merged.TractabilityScore,
			ImpactScore:       merged.ImpactScore,
			CommunityScore:    merged.CommunityScore,
			StrategicFitScore: merged.StrategicFitScore,
			FinalScore:        merged.FinalScore,
			Confidence:        merged.Confidence,
			ExplanationJSON:   explanationJSON,
			SignalsJSON:       signalsJSON,
		}, nil
}

func providerDocument(uri, kind, contentType, label string) *providers.DocumentAttachment {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return nil
	}

	return &providers.DocumentAttachment{
		Kind:        kind,
		URI:         uri,
		ContentType: contentType,
		Label:       label,
	}
}

func toObservationEvidence(researchItemID string, observationID string, finding evaluatedFinding) ObservationEvidence {
	explanationJSON, _ := json.Marshal(finding.Score.Explanation)
	modelProvider := ""
	modelName := ""
	if finding.Score.Call != nil {
		modelProvider = strings.TrimSpace(finding.Score.Call.ModelProvider)
		modelName = strings.TrimSpace(finding.Score.Call.ModelName)
	}
	return ObservationEvidence{
		ResearchItemID:    researchItemID,
		ObservationID:     nullableString(observationID),
		Source:            finding.Signal.Source,
		TopicShard:        finding.Signal.TopicShard,
		Query:             finding.Signal.Query,
		RankWithinSource:  finding.Signal.RankWithinSource,
		ScoutKey:          finding.Finding.ScoutKey,
		ScoutLabel:        finding.Finding.ScoutLabel,
		Recommendation:    finding.Finding.Recommendation,
		RelevanceScore:    finding.Score.RelevanceScore,
		NoveltyScore:      finding.Score.NoveltyScore,
		UrgencyScore:      finding.Score.UrgencyScore,
		BridgingScore:     finding.Score.BridgingScore,
		TractabilityScore: finding.Score.TractabilityScore,
		ImpactScore:       finding.Score.ImpactScore,
		CommunityScore:    finding.Score.CommunityScore,
		StrategicFitScore: finding.Score.StrategicFitScore,
		FinalScore:        finding.Score.FinalScore,
		Confidence:        finding.Score.Confidence,
		Rationale:         finding.Finding.Rationale,
		SignalsJSON:       finding.Finding.SignalsJSON,
		ExplanationJSON:   explanationJSON,
		ModelProvider:     modelProvider,
		ModelName:         modelName,
	}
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

func nullableString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func scoutPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(map[string]any{
		"type": "scout_assessment",
		"fields": []string{
			"scout_key",
			"scout_label",
			"recommendation",
			"rationale",
			"relevance_score",
			"novelty_score",
			"urgency_score",
			"bridging_score",
			"tractability_score",
			"impact_score",
			"community_score",
			"strategic_fit_score",
			"final_score",
			"confidence",
			"signals",
			"explanation",
		},
	})

	return research.EnsurePromptVersionParams{
		Name:             "scout-analysis",
		Role:             "scout",
		Version:          "v2",
		Template:         "Score a canonical research item for novelty, tractability, impact, and strategic fit using source-specific observations. Return structured scout assessment JSON.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func matchProfile(candidate research.ScoutCandidate, profiles map[string]profile) profile {
	text := strings.ToLower(candidate.Title + "\n" + candidate.Summary + "\n" + strings.Join(candidate.Tags, " "))
	best := profiles["general_ml"]
	bestMatches := -1
	for _, profile := range profiles {
		matches := 0
		for _, keyword := range profile.Keywords {
			if strings.Contains(text, strings.ToLower(keyword)) {
				matches++
			}
		}
		if matches > bestMatches {
			best = profile
			bestMatches = matches
		}
	}
	return best
}

func (s *Service) profileForObservation(candidate research.ScoutCandidate, observation research.ResearchItemObservation) profile {
	base := matchProfile(candidate, s.profiles)
	shardKey := normalizeTopicShard(observation.TopicShard, base.Key)
	shardProfile, ok := s.profiles[shardKey]
	if !ok {
		shardProfile = base
		shardKey = base.Key
	}
	sourceLabel := sourceLabel(observation.Source)
	return profile{
		Key:      observation.Source + "__" + shardKey,
		Label:    strings.TrimSpace(sourceLabel + " " + shardProfile.Label + " Scout"),
		Keywords: shardProfile.Keywords,
	}
}

func (s *Service) ensureTasteVersion(ctx context.Context) (research.TasteScoreVersion, error) {
	weightsJSON, err := json.Marshal(map[string]float64{
		"novelty":       0.20,
		"bridging":      0.12,
		"tractability":  0.18,
		"impact":        0.22,
		"community":     0.10,
		"strategic_fit": 0.18,
	})
	if err != nil {
		return research.TasteScoreVersion{}, fmt.Errorf("marshal taste weights: %w", err)
	}

	normalizationJSON, err := json.Marshal(map[string]string{
		"scale": "0-100",
		"type":  "source_specialized",
	})
	if err != nil {
		return research.TasteScoreVersion{}, fmt.Errorf("marshal taste normalization: %w", err)
	}
	scoringConfigJSON, err := json.Marshal(map[string]any{
		"analysis_provider":  providerName(s.analyzer),
		"model":              "provider_managed",
		"prompt_version_ref": "scout-analysis:v2",
		"reasoning_policy": map[string]any{
			"mode": "source_specialized_live",
		},
		"thresholds": map[string]any{
			"high_score_threshold":      70,
			"high_confidence_threshold": 60,
			"convergence_window_days":   56,
			"outcome_high_threshold":    0.65,
		},
	})
	if err != nil {
		return research.TasteScoreVersion{}, fmt.Errorf("marshal taste scoring config: %w", err)
	}

	return s.research.EnsureTasteScoreVersion(ctx, research.EnsureTasteScoreVersionParams{
		Name:              s.tasteVersionName,
		Description:       s.tasteVersionDesc,
		WeightsJSON:       weightsJSON,
		NormalizationJSON: normalizationJSON,
		ScoringConfigJSON: scoringConfigJSON,
		Status:            "active",
	})
}

func providerName(analyzer providers.AnalysisProvider) string {
	if analyzer == nil {
		return "heuristic"
	}
	name := strings.TrimSpace(analyzer.Name())
	if name == "" {
		return "unknown"
	}
	return name
}

func primaryTopicShard(topicShards []string) string {
	if len(topicShards) == 0 {
		return "general_ml"
	}
	shards := uniqueStrings(topicShards)
	if len(shards) == 0 {
		return "general_ml"
	}
	slices.Sort(shards)
	for _, shard := range shards {
		if strings.TrimSpace(shard) != "" && shard != "all" {
			return shard
		}
	}
	return "general_ml"
}

func normalizeTopicShard(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	if fallback != "" {
		return fallback
	}
	return "general_ml"
}

func topicShardFromScoutKey(value string) string {
	if idx := strings.Index(value, "__"); idx >= 0 && idx+2 < len(value) {
		return value[idx+2:]
	}
	return value
}

func sourceLabel(source string) string {
	switch strings.TrimSpace(source) {
	case "github":
		return "GitHub"
	case "huggingface":
		return "Hugging Face"
	case "openalex":
		return "OpenAlex"
	case "websearch":
		return "Web"
	default:
		return strings.Title(strings.ReplaceAll(source, "_", " "))
	}
}

func whyNow(candidate research.ScoutCandidate, observation research.ResearchItemObservation) string {
	if candidate.Kind == "paper" && !candidate.HasPDFArtifact && !candidate.HasFullText {
		return "New paper signal without hydrated full text yet."
	}
	if candidate.Kind == "repo" || candidate.Kind == "model" {
		return "Execution-ready asset surfaced as a first-class proposal seed."
	}
	if observation.Query != "" {
		return "Matched an active discovery query with fresh source evidence."
	}
	return "Fresh source evidence surfaced for triage."
}

func sourceWeight(source string) float64 {
	switch strings.TrimSpace(source) {
	case "arxiv":
		return 1.0
	case "openalex":
		return 0.95
	case "github":
		return 0.92
	case "huggingface":
		return 0.9
	case "websearch":
		return 0.78
	default:
		return 0.85
	}
}

func normalizeRecommendation(kind string, hasFullContext bool, proposed string, finalScore float64, relevance float64) string {
	recommendation := strings.TrimSpace(proposed)
	switch recommendation {
	case "propose", "hydrate", "watch", "archive":
	default:
		recommendation = ""
	}

	if kind != "paper" {
		switch {
		case finalScore >= 80 || relevance >= 86:
			return "propose"
		case finalScore < 58 && relevance < 62:
			return "archive"
		default:
			return "watch"
		}
	}

	if recommendation != "" {
		if recommendation == "hydrate" && hasFullContext {
			return "propose"
		}
		return recommendation
	}

	switch {
	case hasFullContext && (finalScore >= 78 || relevance >= 84):
		return "propose"
	case !hasFullContext && (finalScore >= 74 || relevance >= 80):
		return "hydrate"
	case finalScore < 58 && relevance < 62:
		return "archive"
	default:
		return "watch"
	}
}

func mergeTags(base []string, extra []string) []string {
	if len(extra) == 0 {
		return slices.Clone(base)
	}
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, value := range append(slices.Clone(base), extra...) {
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

func uniqueStrings(values []string) []string {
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

func boolScore(condition bool, score float64) float64 {
	if condition {
		return score
	}
	return 0
}

func coalesceString(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func maxInt(values ...int) int {
	best := 0
	for _, value := range values {
		if value > best {
			best = value
		}
	}
	return best
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}
