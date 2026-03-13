package scout

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"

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
}

type Service struct {
	logger   *slog.Logger
	research *research.Store
	scouts   []profile
}

type profile struct {
	Key      string
	Label    string
	Keywords []string
}

func NewService(logger *slog.Logger, researchStore *research.Store) *Service {
	return &Service{
		logger:   logger,
		research: researchStore,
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

	type output struct {
		candidate research.ScoutCandidate
		finding   research.UpsertScoutFindingParams
		err       error
	}

	outCh := make(chan output, len(candidates))
	var wg sync.WaitGroup

	for _, candidate := range candidates {
		candidate := candidate
		wg.Add(1)
		go func() {
			defer wg.Done()

			finding, err := s.evaluateCandidate(candidate)
			outCh <- output{
				candidate: candidate,
				finding:   finding,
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

		result.Triaged++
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

func (s *Service) evaluateCandidate(candidate research.ScoutCandidate) (research.UpsertScoutFindingParams, error) {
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
	})
	if err != nil {
		return research.UpsertScoutFindingParams{}, fmt.Errorf("marshal scout signals: %w", err)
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

	return research.UpsertScoutFindingParams{
		ResearchItemID: candidate.ID,
		ScoutKey:       profile.Key,
		ScoutLabel:     profile.Label,
		Recommendation: recommendation,
		RelevanceScore: relevance,
		NoveltyScore:   novelty,
		UrgencyScore:   urgency,
		Confidence:     65 + float64(matches*5),
		Rationale:      rationale,
		SignalsJSON:    signalsJSON,
	}, nil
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
