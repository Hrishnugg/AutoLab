package scout

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"

	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type RunRequest struct {
	Limit int `json:"limit"`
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

type Service struct {
	logger           *slog.Logger
	research         *research.Store
	analyzer         providers.AnalysisProvider
	scouts           []profile
	tasteVersionName string
	tasteVersionDesc string
}

type profile struct {
	Key      string
	Label    string
	Keywords []string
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
		tasteVersionName: "scout-v1",
		tasteVersionDesc: "Initial Scout provider-backed taste scoring for research item triage.",
		scouts: []profile{
			{Key: "agents", Label: "Agents Scout", Keywords: []string{"agent", "agents", "autonomous", "reasoning", "tool use", "workflow"}},
			{Key: "foundation_models", Label: "Foundation Models Scout", Keywords: []string{"language model", "llm", "transformer", "superposition", "alignment", "lora"}},
			{Key: "multimodal_accessibility", Label: "Multimodal Scout", Keywords: []string{"vision", "video", "audio", "multimodal", "virtual reality", "accessibility", "blind", "low vision"}},
			{Key: "ml_systems", Label: "ML Systems Scout", Keywords: []string{"inference", "latency", "throughput", "system", "optimization", "serving", "memory"}},
			{Key: "general_ml", Label: "General ML Scout", Keywords: nil},
		},
	}
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("scout service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 25
	}

	candidates, err := s.research.ListScoutCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:       len(candidates),
		ScoutKeys:       make([]string, 0, len(candidates)),
		ResearchItemIDs: make([]string, 0, len(candidates)),
	}

	version, err := s.ensureTasteVersion(ctx)
	if err != nil {
		return RunResult{}, err
	}

	type output struct {
		candidate research.ScoutCandidate
		finding   research.UpsertScoutFindingParams
		score     research.UpsertTasteScoreParams
		err       error
	}

	outCh := make(chan output, len(candidates))
	var wg sync.WaitGroup

	for _, candidate := range candidates {
		candidate := candidate
		wg.Add(1)
		go func() {
			defer wg.Done()

			finding, score, err := s.evaluateCandidate(ctx, candidate, version.ID)
			outCh <- output{
				candidate: candidate,
				finding:   finding,
				score:     score,
				err:       err,
			}
		}()
	}

	wg.Wait()
	close(outCh)

	for out := range outCh {
		if out.err != nil {
			s.logger.Error("scout evaluation failed", "research_item_id", out.candidate.ID, "error", out.err)
			continue
		}

		if err := s.research.UpsertScoutFinding(ctx, out.finding); err != nil {
			return RunResult{}, err
		}
		if err := s.research.UpsertTasteScore(ctx, out.score); err != nil {
			return RunResult{}, err
		}

		result.Triaged++
		result.Scored++
		result.ScoutKeys = append(result.ScoutKeys, out.finding.ScoutKey)
		result.ResearchItemIDs = append(result.ResearchItemIDs, out.candidate.ID)

		switch out.finding.Recommendation {
		case "hydrate":
			result.HydrateCount++
		case "propose":
			result.ProposeCount++
		case "watch":
			result.WatchCount++
		case "archive":
			result.ArchiveCount++
		}
	}

	return result, nil
}

func (s *Service) evaluateCandidate(ctx context.Context, candidate research.ScoutCandidate, versionID string) (research.UpsertScoutFindingParams, research.UpsertTasteScoreParams, error) {
	if s.analyzer != nil {
		return s.evaluateCandidateWithProvider(ctx, candidate, versionID)
	}

	return s.evaluateCandidateHeuristic(candidate, versionID)
}

func (s *Service) evaluateCandidateWithProvider(ctx context.Context, candidate research.ScoutCandidate, versionID string) (research.UpsertScoutFindingParams, research.UpsertTasteScoreParams, error) {
	assessment, err := s.analyzer.AnalyzeResearchItem(ctx, providers.ScoutAnalysisRequest{
		ResearchItemID:  candidate.ID,
		Source:          candidate.Source,
		Title:           candidate.Title,
		Summary:         candidate.Summary,
		Domain:          candidate.Domain,
		CanonicalURL:    candidate.CanonicalURL,
		Tags:            candidate.Tags,
		HasPDFArtifact:  candidate.HasPDFArtifact,
		HasFullText:     candidate.HasFullText,
		FullTextSnippet: candidate.FullTextSnippet,
		PDF:             providerDocument(candidate.PDFStorageURI, "source_pdf", "application/pdf", "Seed paper PDF"),
	})
	if err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("analyze research item: %w", err)
	}

	if _, err := llmtrace.Persist(ctx, s.research, scoutPromptVersionParams(), assessment.Call); err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("persist scout llm trace: %w", err)
	}

	signalsJSON, err := json.Marshal(assessment.Signals)
	if err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("marshal scout signals: %w", err)
	}

	explanationJSON, err := json.Marshal(assessment.Explanation)
	if err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("marshal taste explanation: %w", err)
	}

	finding := research.UpsertScoutFindingParams{
		ResearchItemID: candidate.ID,
		ScoutKey:       assessment.ScoutKey,
		ScoutLabel:     assessment.ScoutLabel,
		Recommendation: assessment.Recommendation,
		RelevanceScore: assessment.RelevanceScore,
		NoveltyScore:   assessment.NoveltyScore,
		UrgencyScore:   assessment.UrgencyScore,
		Confidence:     assessment.Confidence,
		Rationale:      assessment.Rationale,
		SignalsJSON:    signalsJSON,
	}

	score := research.UpsertTasteScoreParams{
		TargetKind:        "research_item",
		TargetID:          candidate.ID,
		VersionID:         versionID,
		NoveltyScore:      assessment.NoveltyScore,
		BridgingScore:     assessment.BridgingScore,
		TractabilityScore: assessment.TractabilityScore,
		ImpactScore:       assessment.ImpactScore,
		CommunityScore:    assessment.CommunityScore,
		StrategicFitScore: assessment.StrategicFitScore,
		FinalScore:        assessment.FinalScore,
		Confidence:        assessment.Confidence,
		ExplanationJSON:   explanationJSON,
		SignalsJSON:       signalsJSON,
	}

	return finding, score, nil
}

func (s *Service) evaluateCandidateHeuristic(candidate research.ScoutCandidate, versionID string) (research.UpsertScoutFindingParams, research.UpsertTasteScoreParams, error) {
	profile := matchProfile(candidate, s.scouts)
	text := strings.ToLower(candidate.Title + "\n" + candidate.Summary + "\n" + strings.Join(candidate.Tags, " "))

	matches := 0
	for _, keyword := range profile.Keywords {
		if strings.Contains(text, strings.ToLower(keyword)) {
			matches++
		}
	}

	relevance := 55.0 + float64(matches*12)
	if candidate.Domain == "ai_ml" {
		relevance += 10
	}
	if candidate.Source == "arxiv" {
		relevance += 5
	}
	if relevance > 98 {
		relevance = 98
	}
	relevance = round2(relevance)

	novelty := 60.0
	if strings.Contains(text, "first") || strings.Contains(text, "novel") || strings.Contains(text, "new") {
		novelty += 10
	}
	if strings.Contains(text, "code") || strings.Contains(text, "github") {
		novelty += 5
	}
	if novelty > 95 {
		novelty = 95
	}
	novelty = round2(novelty)

	urgency := 60.0
	if !candidate.HasPDFArtifact {
		urgency += 10
	}
	if strings.Contains(text, "benchmark") || strings.Contains(text, "evaluation") {
		urgency += 5
	}
	if urgency > 95 {
		urgency = 95
	}
	urgency = round2(urgency)

	bridging := 55.0
	if strings.Contains(text, "cross-domain") || strings.Contains(text, "interdisciplinary") || strings.Contains(text, "multimodal") {
		bridging += 18
	}
	if profile.Key == "multimodal_accessibility" {
		bridging += 10
	}
	if bridging > 95 {
		bridging = 95
	}
	bridging = round2(bridging)

	tractability := 58.0
	if candidate.HasPDFArtifact || candidate.HasFullText {
		tractability += 12
	}
	if strings.Contains(text, "code") || strings.Contains(text, "benchmark") {
		tractability += 10
	}
	if tractability > 95 {
		tractability = 95
	}
	tractability = round2(tractability)

	impact := 62.0
	if strings.Contains(text, "foundation") || strings.Contains(text, "language model") || strings.Contains(text, "agent") {
		impact += 12
	}
	if strings.Contains(text, "accessibility") || strings.Contains(text, "real-world") {
		impact += 8
	}
	if impact > 96 {
		impact = 96
	}
	impact = round2(impact)

	community := 57.0
	if candidate.Source == "arxiv" {
		community += 8
	}
	if strings.Contains(text, "code") || strings.Contains(text, "github") {
		community += 8
	}
	community = round2(math.Min(93, community))

	strategicFit := round2(relevance)
	confidence := round2(math.Min(95, 65+float64(matches*5)))
	finalScore := round2((novelty*0.22 + bridging*0.12 + tractability*0.16 + impact*0.22 + community*0.10 + strategicFit*0.18))

	recommendation := "watch"
	switch {
	case relevance >= 88 && candidate.HasPDFArtifact:
		recommendation = "propose"
	case relevance >= 80 && !candidate.HasPDFArtifact:
		recommendation = "hydrate"
	case relevance < 65:
		recommendation = "archive"
	}

	signalsJSON, err := json.Marshal(map[string]any{
		"keyword_matches": matches,
		"matched_profile": profile.Key,
		"tags":            candidate.Tags,
		"scout_relevance": relevance,
		"scout_urgency":   urgency,
	})
	if err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("marshal scout signals: %w", err)
	}

	rationale := fmt.Sprintf(
		"%s matched this paper with %d keyword hits. Relevance %.0f, novelty %.0f, urgency %.0f. Recommendation: %s.",
		profile.Label,
		matches,
		relevance,
		novelty,
		urgency,
		recommendation,
	)

	explanationJSON, err := json.Marshal(map[string]any{
		"source":         "scout",
		"scout_key":      profile.Key,
		"recommendation": recommendation,
		"rationale":      rationale,
	})
	if err != nil {
		return research.UpsertScoutFindingParams{}, research.UpsertTasteScoreParams{}, fmt.Errorf("marshal taste explanation: %w", err)
	}

	finding := research.UpsertScoutFindingParams{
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
	}

	score := research.UpsertTasteScoreParams{
		TargetKind:        "research_item",
		TargetID:          candidate.ID,
		VersionID:         versionID,
		NoveltyScore:      novelty,
		BridgingScore:     bridging,
		TractabilityScore: tractability,
		ImpactScore:       impact,
		CommunityScore:    community,
		StrategicFitScore: strategicFit,
		FinalScore:        finalScore,
		Confidence:        confidence,
		ExplanationJSON:   explanationJSON,
		SignalsJSON:       signalsJSON,
	}

	return finding, score, nil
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
		Version:          "v1",
		Template:         "Score a research item for novelty, tractability, impact, and strategic fit. Return structured scout assessment JSON.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func matchProfile(candidate research.ScoutCandidate, profiles []profile) profile {
	text := strings.ToLower(candidate.Title + "\n" + candidate.Summary + "\n" + strings.Join(candidate.Tags, " "))

	best := profiles[len(profiles)-1]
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

func (s *Service) ensureTasteVersion(ctx context.Context) (research.TasteScoreVersion, error) {
	weightsJSON, err := json.Marshal(map[string]float64{
		"novelty":       0.22,
		"bridging":      0.12,
		"tractability":  0.16,
		"impact":        0.22,
		"community":     0.10,
		"strategic_fit": 0.18,
	})
	if err != nil {
		return research.TasteScoreVersion{}, fmt.Errorf("marshal taste weights: %w", err)
	}

	normalizationJSON, err := json.Marshal(map[string]string{
		"scale": "0-100",
		"type":  "heuristic",
	})
	if err != nil {
		return research.TasteScoreVersion{}, fmt.Errorf("marshal taste normalization: %w", err)
	}

	return s.research.EnsureTasteScoreVersion(ctx, s.tasteVersionName, s.tasteVersionDesc, weightsJSON, normalizationJSON)
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}
