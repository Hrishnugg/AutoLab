package taste

import (
	"context"
	"encoding/json"

	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func (s *Service) persistHistoricalAssessmentTrace(ctx context.Context, call *providers.AnalysisCall) (*string, error) {
	return llmtrace.Persist(ctx, s.research, tasteHistoricalPromptVersionParams(), call)
}

func historicalPredictedScoresJSON(assessment providers.ScoutAssessment, version research.TasteScoreVersion, providerName string, scoringConfig map[string]any, llmRunID *string) json.RawMessage {
	payload := map[string]any{
		"final_score":         assessment.FinalScore,
		"confidence":          assessment.Confidence,
		"novelty_score":       assessment.NoveltyScore,
		"bridging_score":      assessment.BridgingScore,
		"tractability_score":  assessment.TractabilityScore,
		"impact_score":        assessment.ImpactScore,
		"community_score":     assessment.CommunityScore,
		"strategic_fit_score": assessment.StrategicFitScore,
		"recommendation":      assessment.Recommendation,
		"analysis_provider":   providerName,
		"scoring_config":      scoringConfig,
		"version_name":        version.Name,
	}
	if llmRunID != nil && *llmRunID != "" {
		payload["llm_run_id"] = *llmRunID
	}
	return mustMarshal(payload)
}

func tasteHistoricalPromptVersionParams() research.EnsurePromptVersionParams {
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
		Name:             "taste-historical-analysis",
		Role:             "scout",
		Version:          "v1",
		Template:         "Score a historical research item for taste backtests and version comparisons. Return structured scout assessment JSON.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}
