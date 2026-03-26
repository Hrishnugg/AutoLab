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
}

func TestLoadOpenAIRolePolicyOverrides(t *testing.T) {
	t.Setenv("OPENAI_ANALYSIS_REASONING_EFFORT", "high")
	t.Setenv("OPENAI_SCOUT_REASONING_EFFORT", "low")
	t.Setenv("OPENAI_ARCHITECT_REASONING_EFFORT", "medium")
	t.Setenv("OPENAI_REVIEWER_REASONING_EFFORT", "xhigh")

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
