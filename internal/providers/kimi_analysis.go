package providers

import (
	"context"
	"fmt"
	"time"
)

type KimiAnalysisProvider struct {
	*OpenAIAnalysisProvider
}

func NewKimiAnalysisProvider(apiKey, baseURL, model string, timeout time.Duration, policy OpenAIAnalysisPolicy) *KimiAnalysisProvider {
	if baseURL == "" {
		baseURL = "https://api.moonshot.ai/v1"
	}
	if model == "" {
		model = "kimi-k2.5"
	}
	return &KimiAnalysisProvider{
		OpenAIAnalysisProvider: NewNamedOpenAIAnalysisProvider("kimi", apiKey, baseURL, model, timeout, policy),
	}
}

func (p *KimiAnalysisProvider) ReviewStrategicCouncil(ctx context.Context, req StrategicCouncilRequest) (StrategicCouncilResult, error) {
	var output struct {
		Recommendation    string             `json:"recommendation"`
		Confidence        float64            `json:"confidence"`
		HardVeto          bool               `json:"hard_veto"`
		Summary           string             `json:"summary"`
		AxisScores        map[string]float64 `json:"axis_scores"`
		CrossAxisTensions []string           `json:"cross_axis_tensions"`
		ProposedActions   StrategicActions   `json:"proposed_actions"`
		Reasoning         any                `json:"reasoning"`
	}

	call, err := runOpenAICompatStructuredChat(ctx, p.OpenAIAnalysisProvider, strategicCouncilPromptInstructions(), buildStrategicCouncilInput(req), &output)
	if err != nil {
		return StrategicCouncilResult{}, err
	}

	return StrategicCouncilResult{
		Recommendation:    output.Recommendation,
		Confidence:        output.Confidence,
		HardVeto:          output.HardVeto,
		Summary:           output.Summary,
		AxisScores:        output.AxisScores,
		CrossAxisTensions: output.CrossAxisTensions,
		ProposedActions:   normalizeStrategicActions(output.ProposedActions),
		Reasoning:         normalizeStrategicReasoning(output.Reasoning),
		Call:              call,
	}, nil
}

func (p *KimiAnalysisProvider) ReviewCritique(context.Context, CritiqueRequest) (CritiqueResult, error) {
	return CritiqueResult{}, fmt.Errorf("%s provider: ReviewCritique not yet implemented", p.Name())
}
