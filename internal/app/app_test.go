package app

import (
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/config"
	"github.com/Hrishnugg/AutoLab/internal/providers"
)

func TestBuildCouncilMembersRequiresAllThreeProviders(t *testing.T) {
	members, message := buildCouncilMembers(config.Config{
		OpenAIAPIKey: "openai-key",
	})

	if len(members) != 1 {
		t.Fatalf("expected 1 configured member, got %d", len(members))
	}
	if message == "" {
		t.Fatal("expected configuration error")
	}
}

func TestBuildCouncilMembersUsesThreeDistinctProviders(t *testing.T) {
	members, message := buildCouncilMembers(config.Config{
		OpenAIAPIKey:              "openai-key",
		OpenAIAPIBaseURL:          "https://api.openai.com/v1",
		OpenAICouncilPrimaryModel: "gpt-5.4",
		AnthropicAPIKey:           "anthropic-key",
		AnthropicAPIBaseURL:       "https://api.anthropic.com/v1",
		AnthropicCouncilModel:     "claude-sonnet-4-5",
		GeminiAPIKey:              "gemini-key",
		GeminiAPIBaseURL:          "https://generativelanguage.googleapis.com/v1beta",
		GeminiCouncilModel:        "gemini-2.5-pro",
	})

	if message != "" {
		t.Fatalf("unexpected configuration error: %s", message)
	}
	if len(members) != 3 {
		t.Fatalf("expected 3 configured members, got %d", len(members))
	}

	gotProviders := []string{
		members[0].Analyzer.Name(),
		members[1].Analyzer.Name(),
		members[2].Analyzer.Name(),
	}
	wantProviders := []string{
		"openai-council-chair",
		"anthropic-council-contrarian",
		"gemini-council-resource",
	}
	for i := range wantProviders {
		if gotProviders[i] != wantProviders[i] {
			t.Fatalf("provider %d mismatch: got %q want %q", i, gotProviders[i], wantProviders[i])
		}
	}
}

func TestBuildCriticBootstrapUsesDedicatedConfiguredProvider(t *testing.T) {
	bootstrap := buildCriticBootstrap(config.Config{
		CriticProvider:                "openai",
		CriticModel:                   "gpt-5.4",
		OpenAIAPIKey:                  "openai-key",
		OpenAIAPIBaseURL:              "https://api.openai.com/v1",
		OpenAIAnalysisTimeout:         0,
		OpenAIReviewerReasoningEffort: "high",
	}, providers.NewMockAnalysisProvider())

	if bootstrap.Warning != "" {
		t.Fatalf("unexpected warning: %s", bootstrap.Warning)
	}
	if bootstrap.ProviderName != "openai" || bootstrap.ModelName != "gpt-5.4" {
		t.Fatalf("unexpected critic bootstrap: %+v", bootstrap)
	}
	if bootstrap.Analyzer == nil || bootstrap.Analyzer.Name() != "openai" {
		t.Fatalf("expected dedicated openai analyzer, got %+v", bootstrap.Analyzer)
	}
}

func TestBuildCriticBootstrapFallsBackWhenConfiguredProviderUnavailable(t *testing.T) {
	fallback := providers.NewNamedMockAnalysisProvider("fallback-analyzer")
	bootstrap := buildCriticBootstrap(config.Config{
		CriticProvider: "anthropic",
		CriticModel:    "claude-sonnet-4-6",
	}, fallback)

	if bootstrap.Warning == "" {
		t.Fatal("expected fallback warning")
	}
	if bootstrap.Analyzer == nil || bootstrap.Analyzer.Name() != "fallback-analyzer" {
		t.Fatalf("expected fallback analyzer, got %+v", bootstrap.Analyzer)
	}
}
