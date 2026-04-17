package config

import (
	"strings"
	"testing"
	"time"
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

func TestLoadMoonshotAliases(t *testing.T) {
	t.Setenv("MOONSHOT_API_KEY", "moonshot-key")
	t.Setenv("MOONSHOT_API_BASE_URL", "https://api.moonshot.ai/v1")
	t.Setenv("MOONSHOT_STRATEGIC_MODEL", "kimi-k2.5")
	t.Setenv("KIMI_API_KEY", "")
	t.Setenv("KIMI_API_BASE_URL", "")
	t.Setenv("KIMI_STRATEGIC_MODEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.KimiAPIKey != "moonshot-key" {
		t.Fatalf("expected moonshot alias key, got %q", cfg.KimiAPIKey)
	}
	if cfg.KimiAPIBaseURL != "https://api.moonshot.ai/v1" {
		t.Fatalf("expected moonshot alias base URL, got %q", cfg.KimiAPIBaseURL)
	}
	if cfg.KimiStrategicModel != "kimi-k2.5" {
		t.Fatalf("expected moonshot alias model, got %q", cfg.KimiStrategicModel)
	}
}

func TestLoadLocalCapabilityDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if !cfg.LocalCapabilityAutoDetect {
		t.Fatal("expected local capability auto-detect default to true")
	}
	if cfg.LocalCapabilityAutoDetectSet {
		t.Fatal("expected local capability auto-detect set flag to be false when env unset")
	}
}

func TestLoadLocalCapabilityOverrides(t *testing.T) {
	t.Setenv("LOCAL_CAPABILITY_AUTO_DETECT", "false")
	t.Setenv("LOCAL_CAPABILITY_MAX_CPU", "24")
	t.Setenv("LOCAL_CAPABILITY_MAX_MEMORY_MIB", "65536")
	t.Setenv("LOCAL_CAPABILITY_GPU_CLASSES", "L4,A100_or_equivalent")
	t.Setenv("LOCAL_CAPABILITY_MAX_RUNTIME", "3h")
	t.Setenv("LOCAL_CAPABILITY_MAX_BUDGET_CENTS", "12000")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.LocalCapabilityAutoDetect {
		t.Fatal("expected local capability auto-detect override to be false")
	}
	if !cfg.LocalCapabilityAutoDetectSet {
		t.Fatal("expected local capability auto-detect set flag")
	}
	if cfg.LocalCapabilityMaxCPU == nil || *cfg.LocalCapabilityMaxCPU != 24 {
		t.Fatalf("expected max cpu override, got %#v", cfg.LocalCapabilityMaxCPU)
	}
	if cfg.LocalCapabilityMaxMemoryMiB == nil || *cfg.LocalCapabilityMaxMemoryMiB != 65536 {
		t.Fatalf("expected max memory override, got %#v", cfg.LocalCapabilityMaxMemoryMiB)
	}
	if !cfg.LocalCapabilityGPUClassesSet || len(cfg.LocalCapabilityGPUClasses) != 2 {
		t.Fatalf("expected gpu class overrides, got %#v (set=%v)", cfg.LocalCapabilityGPUClasses, cfg.LocalCapabilityGPUClassesSet)
	}
	if cfg.LocalCapabilityMaxRuntime == nil || *cfg.LocalCapabilityMaxRuntime != 3*time.Hour {
		t.Fatalf("expected runtime override, got %#v", cfg.LocalCapabilityMaxRuntime)
	}
	if cfg.LocalCapabilityMaxBudgetCents == nil || *cfg.LocalCapabilityMaxBudgetCents != 12000 {
		t.Fatalf("expected budget override, got %#v", cfg.LocalCapabilityMaxBudgetCents)
	}
}
