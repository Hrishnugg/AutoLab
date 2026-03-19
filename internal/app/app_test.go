package app

import (
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/config"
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
