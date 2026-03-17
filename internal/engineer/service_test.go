package engineer

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEstimateBudgetCents(t *testing.T) {
	smallJSON, _ := json.Marshal(map[string]any{"tier": "small"})
	mediumJSON, _ := json.Marshal(map[string]any{"tier": "medium"})
	largeJSON, _ := json.Marshal(map[string]any{"tier": "large"})
	explicitJSON, _ := json.Marshal(map[string]any{"budget_cents": 9876})

	if got := estimateBudgetCents(smallJSON); got != 1500 {
		t.Fatalf("expected 1500, got %d", got)
	}
	if got := estimateBudgetCents(mediumJSON); got != 4000 {
		t.Fatalf("expected 4000, got %d", got)
	}
	if got := estimateBudgetCents(largeJSON); got != 10000 {
		t.Fatalf("expected 10000, got %d", got)
	}
	if got := estimateBudgetCents(explicitJSON); got != 9876 {
		t.Fatalf("expected explicit budget, got %d", got)
	}
}

func TestValidateRunSpecChoosesLocalForSmallRun(t *testing.T) {
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeAuto,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           2,
		MemoryMiB:     4096,
		GPU:           "cpu",
		Timeout:       "20m",
		BudgetCents:   1500,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, ServiceConfig{
		DefaultModalBaseImage:        "python:3.11-slim",
		DefaultNetworkPolicy:         NetworkPolicyRestricted,
		LocalPromotionMaxRuntime:     30 * time.Minute,
		LocalPromotionMaxBudgetCents: 2500,
	})
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.ExecutionMode != ExecutionModeLocalPython {
		t.Fatalf("expected local_python, got %s", result.Resolved.ExecutionMode)
	}
}

func TestValidateRunSpecChoosesModalForLargeRun(t *testing.T) {
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeAuto,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           8,
		MemoryMiB:     16384,
		GPU:           "A100",
		Timeout:       "2h",
		BudgetCents:   10000,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, ServiceConfig{
		DefaultModalBaseImage:        "python:3.11-slim",
		DefaultNetworkPolicy:         NetworkPolicyRestricted,
		LocalPromotionMaxRuntime:     30 * time.Minute,
		LocalPromotionMaxBudgetCents: 2500,
	})
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.ExecutionMode != ExecutionModeModal {
		t.Fatalf("expected modal, got %s", result.Resolved.ExecutionMode)
	}
}

func TestValidateRunSpecRejectsDisallowedBaseImage(t *testing.T) {
	_, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeModal,
		BaseImage:     "ubuntu:latest",
		Command:       []string{"python", "template/main.py"},
		CPU:           2,
		MemoryMiB:     4096,
		Timeout:       "20m",
		BudgetCents:   1500,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, ServiceConfig{
		DefaultModalBaseImage: "python:3.11-slim",
		DefaultNetworkPolicy:  NetworkPolicyRestricted,
	})
	if err == nil {
		t.Fatal("expected validation error for disallowed base image")
	}
}

func TestValidateRunSpecNormalizesFreeformGPUDescriptions(t *testing.T) {
	result, err := validateRunSpec(RunSpec{
		TemplateName:  "paper_reproduction_v1",
		ExecutionMode: ExecutionModeAuto,
		BaseImage:     "python:3.11-slim",
		Command:       []string{"python", "template/main.py"},
		CPU:           8,
		MemoryMiB:     16384,
		GPU:           "4-8x A100 80GB class GPUs plus CPU simulator workers",
		Timeout:       "2h",
		BudgetCents:   10000,
		NetworkPolicy: NetworkPolicyRestricted,
	}, TemplateManifest{
		Name:          "paper_reproduction_v1",
		SupportsLocal: true,
		SupportsModal: true,
	}, ServiceConfig{
		DefaultModalBaseImage:        "python:3.11-slim",
		DefaultNetworkPolicy:         NetworkPolicyRestricted,
		LocalPromotionMaxRuntime:     30 * time.Minute,
		LocalPromotionMaxBudgetCents: 2500,
	})
	if err != nil {
		t.Fatalf("validateRunSpec returned error: %v", err)
	}
	if result.Resolved.GPU != "A100_or_equivalent" {
		t.Fatalf("expected normalized gpu class, got %q", result.Resolved.GPU)
	}
	if result.Resolved.ExecutionMode != ExecutionModeModal {
		t.Fatalf("expected modal execution for normalized gpu, got %q", result.Resolved.ExecutionMode)
	}
}
