package engineer

import (
	"testing"
	"time"
)

func TestBuildLocalCapabilityProfileUsesDetectAndOverridePrecedence(t *testing.T) {
	origCPU := detectLocalCPUCount
	origMemory := detectLocalMemoryLimitMiB
	origGPU := detectLocalGPUClasses
	t.Cleanup(func() {
		detectLocalCPUCount = origCPU
		detectLocalMemoryLimitMiB = origMemory
		detectLocalGPUClasses = origGPU
	})

	detectLocalCPUCount = func() float64 { return 12 }
	detectLocalMemoryLimitMiB = func() int { return 49152 }
	detectLocalGPUClasses = func() []string { return []string{"L4"} }

	maxCPU := 24.0
	maxRuntime := 2 * time.Hour
	config := ServiceConfig{
		LocalExecTimeout:             45 * time.Minute,
		LocalPromotionMaxBudgetCents: 2500,
		LocalCapabilityOverride: LocalCapabilityOverride{
			AutoDetect:    true,
			AutoDetectSet: true,
			MaxCPU:        &maxCPU,
			GPUClasses:    []string{"A100"},
			GPUClassesSet: true,
			MaxRuntime:    &maxRuntime,
		},
	}

	profile := buildLocalCapabilityProfile(config)
	if profile.MaxCPU != 24 {
		t.Fatalf("expected override cpu, got %.2f", profile.MaxCPU)
	}
	if profile.MaxMemoryMiB != 49152 {
		t.Fatalf("expected detected memory, got %d", profile.MaxMemoryMiB)
	}
	if len(profile.GPUClasses) != 2 || profile.GPUClasses[1] != "A100_or_equivalent" {
		t.Fatalf("expected override gpu classes, got %#v", profile.GPUClasses)
	}
	if profile.MaxRuntime != 2*time.Hour {
		t.Fatalf("expected override runtime, got %s", profile.MaxRuntime)
	}
	if profile.MaxBudgetCents != 2500 {
		t.Fatalf("expected default budget, got %d", profile.MaxBudgetCents)
	}
	if profile.Sources.MaxCPU != localCapabilitySourceOverride {
		t.Fatalf("expected cpu source override, got %q", profile.Sources.MaxCPU)
	}
	if profile.Sources.MaxMemoryMiB != localCapabilitySourceDetected {
		t.Fatalf("expected memory source detected, got %q", profile.Sources.MaxMemoryMiB)
	}
	if profile.Sources.GPUClasses != localCapabilitySourceOverride {
		t.Fatalf("expected gpu source override, got %q", profile.Sources.GPUClasses)
	}
}

func TestLocalCapabilitySupportsFallbackRejectsRestrictedNetworkAndSecrets(t *testing.T) {
	profile := LocalCapabilityProfile{
		MaxCPU:         8,
		MaxMemoryMiB:   32768,
		GPUClasses:     []string{"cpu", "L4"},
		MaxRuntime:     2 * time.Hour,
		MaxBudgetCents: 10000,
	}

	if ok, reason := profile.SupportsFallback(RunSpec{
		CPU:           4,
		MemoryMiB:     8192,
		GPU:           "L4",
		Timeout:       "30m",
		BudgetCents:   2000,
		NetworkPolicy: NetworkPolicyRestricted,
	}); ok || reason == "" {
		t.Fatalf("expected restricted network fallback rejection, got ok=%v reason=%q", ok, reason)
	}

	if ok, reason := profile.SupportsFallback(RunSpec{
		CPU:           4,
		MemoryMiB:     8192,
		GPU:           "L4",
		Timeout:       "30m",
		BudgetCents:   2000,
		NetworkPolicy: NetworkPolicyStandard,
		SecretRefs:    []string{"autolab_openai"},
	}); ok || reason == "" {
		t.Fatalf("expected secret-ref fallback rejection, got ok=%v reason=%q", ok, reason)
	}

	if ok, reason := profile.SupportsFallback(RunSpec{
		CPU:           4,
		MemoryMiB:     8192,
		GPU:           "T4_or_equivalent",
		Timeout:       "30m",
		BudgetCents:   2000,
		NetworkPolicy: NetworkPolicyStandard,
	}); !ok || reason != "" {
		t.Fatalf("expected stronger local gpu to satisfy fallback, got ok=%v reason=%q", ok, reason)
	}
}
