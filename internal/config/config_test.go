package config

import (
	"strings"
	"testing"
)

func TestLoadOpenAIRolePolicyDefaults(t *testing.T) {
	t.Setenv("OPENAI_ANALYSIS_REASONING_EFFORT", "")
	t.Setenv("OPENAI_SCOUT_REASONING_EFFORT", "")
	t.Setenv("OPENAI_ARCHITECT_REASONING_EFFORT", "")
	t.Setenv("OPENAI_REVIEWER_REASONING_EFFORT", "")
	t.Setenv("OPENAI_SCOUT_MAX_OUTPUT_TOKENS", "")
	t.Setenv("OPENAI_ARCHITECT_MAX_OUTPUT_TOKENS", "")
	t.Setenv("OPENAI_REVIEWER_MAX_OUTPUT_TOKENS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.OpenAIScoutReasoningEffort != "medium" {
		t.Fatalf("expected scout reasoning medium, got %q", cfg.OpenAIScoutReasoningEffort)
	}
	if cfg.OpenAIArchitectReasoningEffort != "xhigh" {
		t.Fatalf("expected architect reasoning xhigh, got %q", cfg.OpenAIArchitectReasoningEffort)
	}
	if cfg.OpenAIReviewerReasoningEffort != "xhigh" {
		t.Fatalf("expected reviewer reasoning xhigh, got %q", cfg.OpenAIReviewerReasoningEffort)
	}
	if cfg.OpenAIScoutMaxOutputTokens != 1500 {
		t.Fatalf("expected scout max tokens 1500, got %d", cfg.OpenAIScoutMaxOutputTokens)
	}
	if cfg.OpenAIArchitectMaxOutputTokens != 8000 {
		t.Fatalf("expected architect max tokens 8000, got %d", cfg.OpenAIArchitectMaxOutputTokens)
	}
	if cfg.OpenAIReviewerMaxOutputTokens != 3000 {
		t.Fatalf("expected reviewer max tokens 3000, got %d", cfg.OpenAIReviewerMaxOutputTokens)
	}
}

func TestLoadOpenAIRolePolicyOverrides(t *testing.T) {
	t.Setenv("OPENAI_ANALYSIS_REASONING_EFFORT", "high")
	t.Setenv("OPENAI_SCOUT_REASONING_EFFORT", "low")
	t.Setenv("OPENAI_ARCHITECT_REASONING_EFFORT", "medium")
	t.Setenv("OPENAI_REVIEWER_REASONING_EFFORT", "xhigh")
	t.Setenv("OPENAI_SCOUT_MAX_OUTPUT_TOKENS", "700")
	t.Setenv("OPENAI_ARCHITECT_MAX_OUTPUT_TOKENS", "4500")
	t.Setenv("OPENAI_REVIEWER_MAX_OUTPUT_TOKENS", "2200")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.OpenAIScoutReasoningEffort != "low" {
		t.Fatalf("expected scout reasoning low, got %q", cfg.OpenAIScoutReasoningEffort)
	}
	if cfg.OpenAIArchitectReasoningEffort != "medium" {
		t.Fatalf("expected architect reasoning medium, got %q", cfg.OpenAIArchitectReasoningEffort)
	}
	if cfg.OpenAIReviewerReasoningEffort != "xhigh" {
		t.Fatalf("expected reviewer reasoning xhigh, got %q", cfg.OpenAIReviewerReasoningEffort)
	}
	if cfg.OpenAIScoutMaxOutputTokens != 700 {
		t.Fatalf("expected scout max tokens 700, got %d", cfg.OpenAIScoutMaxOutputTokens)
	}
	if cfg.OpenAIArchitectMaxOutputTokens != 4500 {
		t.Fatalf("expected architect max tokens 4500, got %d", cfg.OpenAIArchitectMaxOutputTokens)
	}
	if cfg.OpenAIReviewerMaxOutputTokens != 2200 {
		t.Fatalf("expected reviewer max tokens 2200, got %d", cfg.OpenAIReviewerMaxOutputTokens)
	}
}

func TestLoadOpenAIRolePolicyRejectsInvalidReasoningEffort(t *testing.T) {
	t.Setenv("OPENAI_REVIEWER_REASONING_EFFORT", "turbo")

	_, err := Load()
	if err == nil {
		t.Fatal("expected Load error")
	}
	if !strings.Contains(err.Error(), "OPENAI_REVIEWER_REASONING_EFFORT") {
		t.Fatalf("expected error to reference OPENAI_REVIEWER_REASONING_EFFORT, got %v", err)
	}
}
