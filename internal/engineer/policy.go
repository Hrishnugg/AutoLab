package engineer

import (
	"fmt"
	"strings"
	"time"
)

type RunPolicy struct {
	AllowedBaseImages    []string
	MaxCPU               float64
	MaxMemoryMiB         int
	MaxTimeout           time.Duration
	MaxBudgetCents       int64
	AllowedGPUClasses    []string
	AllowedSecretPrefix  []string
	DefaultNetworkPolicy string
}

func defaultRunPolicy(config ServiceConfig) RunPolicy {
	allowedImages := []string{
		"python:3.11-slim",
		"python:3.12-slim",
		"python:3.13-slim",
	}
	if image := strings.TrimSpace(config.DefaultModalBaseImage); image != "" {
		allowedImages = append([]string{image}, allowedImages...)
	}

	return RunPolicy{
		AllowedBaseImages:    uniqueStrings(allowedImages),
		MaxCPU:               8,
		MaxMemoryMiB:         32768,
		MaxTimeout:           12 * time.Hour,
		MaxBudgetCents:       20000,
		AllowedGPUClasses:    []string{"", "cpu", "T4", "T4_or_equivalent", "L4", "L40S_or_equivalent", "A10G", "A100", "A100_or_equivalent"},
		AllowedSecretPrefix:  []string{"autolab_", "openai_", "hf_", "modal_"},
		DefaultNetworkPolicy: defaultString(config.DefaultNetworkPolicy, NetworkPolicyRestricted),
	}
}

func validateRunSpec(candidateSpec RunSpec, manifest TemplateManifest, config ServiceConfig, localCapability LocalCapabilityProfile) (RunSpecValidationResult, error) {
	policy := defaultRunPolicy(config)
	resolved := candidateSpec
	warnings := make([]string, 0)

	if strings.TrimSpace(resolved.TemplateName) == "" {
		resolved.TemplateName = manifest.Name
	}
	if len(resolved.Command) == 0 {
		resolved.Command = []string{"python", "template/main.py"}
	}
	if resolved.EntrypointEnv == nil {
		resolved.EntrypointEnv = map[string]string{}
	}
	if strings.TrimSpace(resolved.NetworkPolicy) == "" {
		resolved.NetworkPolicy = policy.DefaultNetworkPolicy
	}
	if strings.TrimSpace(resolved.BaseImage) == "" {
		resolved.BaseImage = defaultString(config.DefaultModalBaseImage, "python:3.11-slim")
	}
	if strings.TrimSpace(resolved.Timeout) == "" {
		resolved.Timeout = manifest.timeout().String()
	}
	resolved.GPU = normalizeGPUClass(resolved.GPU)

	executionMode, err := resolveExecutionMode(resolved, manifest, config, localCapability)
	if err != nil {
		return RunSpecValidationResult{}, err
	}
	resolved.ExecutionMode = executionMode

	if resolved.CPU <= 0 {
		return RunSpecValidationResult{}, fmt.Errorf("run spec cpu must be positive")
	}
	if resolved.CPU > policy.MaxCPU {
		return RunSpecValidationResult{}, fmt.Errorf("run spec cpu %.2f exceeds max %.2f", resolved.CPU, policy.MaxCPU)
	}
	if resolved.MemoryMiB <= 0 {
		return RunSpecValidationResult{}, fmt.Errorf("run spec memory_mib must be positive")
	}
	if resolved.MemoryMiB > policy.MaxMemoryMiB {
		return RunSpecValidationResult{}, fmt.Errorf("run spec memory_mib %d exceeds max %d", resolved.MemoryMiB, policy.MaxMemoryMiB)
	}
	if resolved.BudgetCents <= 0 {
		return RunSpecValidationResult{}, fmt.Errorf("run spec budget_cents must be positive")
	}
	if resolved.BudgetCents > policy.MaxBudgetCents {
		return RunSpecValidationResult{}, fmt.Errorf("run spec budget_cents %d exceeds max %d", resolved.BudgetCents, policy.MaxBudgetCents)
	}
	if resolved.timeoutDuration() > policy.MaxTimeout {
		return RunSpecValidationResult{}, fmt.Errorf("run spec timeout %s exceeds max %s", resolved.Timeout, policy.MaxTimeout)
	}
	if !containsString(policy.AllowedBaseImages, resolved.BaseImage) {
		return RunSpecValidationResult{}, fmt.Errorf("run spec base_image %q is not allowed", resolved.BaseImage)
	}
	if !containsString(policy.AllowedGPUClasses, resolved.GPU) {
		return RunSpecValidationResult{}, fmt.Errorf("run spec gpu %q is not allowed", resolved.GPU)
	}

	resolved.NetworkPolicy = strings.ToLower(strings.TrimSpace(resolved.NetworkPolicy))
	switch resolved.NetworkPolicy {
	case NetworkPolicyRestricted, NetworkPolicyStandard:
	default:
		return RunSpecValidationResult{}, fmt.Errorf("run spec network_policy %q is not allowed", resolved.NetworkPolicy)
	}

	for _, secretRef := range resolved.SecretRefs {
		if !hasAllowedPrefix(secretRef, policy.AllowedSecretPrefix) {
			return RunSpecValidationResult{}, fmt.Errorf("run spec secret_ref %q is not allowed", secretRef)
		}
	}

	if resolved.ExecutionMode == ExecutionModeLocalPython && resolved.NetworkPolicy == NetworkPolicyRestricted {
		warnings = append(warnings, "local_python does not enforce restricted network policy")
	}
	if resolved.ExecutionMode == ExecutionModeLocalPython {
		if ok, reason := effectiveLocalCapability(config, localCapability).SupportsRunSpec(resolved); !ok {
			return RunSpecValidationResult{}, fmt.Errorf("run spec is not supported by local capability: %s", reason)
		}
	}

	return RunSpecValidationResult{
		Original: candidateSpec,
		Resolved: resolved,
		Warnings: warnings,
	}, nil
}

func resolveExecutionMode(spec RunSpec, manifest TemplateManifest, config ServiceConfig, localCapability LocalCapabilityProfile) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(spec.ExecutionMode))
	switch mode {
	case "", ExecutionModeAuto:
		if shouldUseLocal(spec, manifest, config, localCapability) {
			return ExecutionModeLocalPython, nil
		}
		return ExecutionModeModal, nil
	case ExecutionModeLocalPython:
		if !manifest.SupportsLocal {
			return "", fmt.Errorf("template %q does not support local execution", manifest.Name)
		}
		return ExecutionModeLocalPython, nil
	case ExecutionModeModal:
		if !manifest.SupportsModal {
			return "", fmt.Errorf("template %q does not support modal execution", manifest.Name)
		}
		return ExecutionModeModal, nil
	default:
		return "", fmt.Errorf("run spec execution_mode %q is not allowed", spec.ExecutionMode)
	}
}

func shouldUseLocal(spec RunSpec, manifest TemplateManifest, config ServiceConfig, localCapability LocalCapabilityProfile) bool {
	localCapability = effectiveLocalCapability(config, localCapability)
	if !manifest.SupportsLocal {
		return false
	}
	if spec.timeoutDuration() > config.LocalPromotionMaxRuntime {
		return false
	}
	if spec.BudgetCents > config.LocalPromotionMaxBudgetCents {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(spec.GPU)) {
	case "", "cpu", "t4", "t4_or_equivalent":
		ok, _ := localCapability.SupportsRunSpec(spec)
		return ok
	default:
		return false
	}
}

func effectiveLocalCapability(config ServiceConfig, localCapability LocalCapabilityProfile) LocalCapabilityProfile {
	if localCapability.MaxCPU > 0 && localCapability.MaxMemoryMiB > 0 && len(localCapability.GPUClasses) > 0 && localCapability.MaxRuntime > 0 && localCapability.MaxBudgetCents > 0 {
		return localCapability
	}
	return buildLocalCapabilityProfile(config)
}

func hasAllowedPrefix(value string, prefixes []string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return true
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(trimmed, strings.ToLower(prefix)) {
			return true
		}
	}
	return false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		key := strings.ToLower(strings.TrimSpace(value))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, strings.TrimSpace(value))
	}
	return out
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func normalizeGPUClass(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}

	normalized := strings.ToLower(trimmed)
	switch {
	case normalized == "cpu" || normalized == "cpu-only" || normalized == "cpu_only" || normalized == "cpu only" || normalized == "cpu_or_equivalent" || normalized == "cpu-equivalent":
		return "cpu"
	case strings.Contains(normalized, "t4"):
		return "T4_or_equivalent"
	case strings.Contains(normalized, "l40"):
		return "L40S_or_equivalent"
	case strings.Contains(normalized, "a10g"):
		return "A10G"
	case strings.Contains(normalized, "a100"):
		return "A100_or_equivalent"
	case strings.Contains(normalized, "l4"):
		return "L4"
	default:
		return trimmed
	}
}
