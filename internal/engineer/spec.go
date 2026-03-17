package engineer

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

const (
	ExecutionModeAuto        = "auto"
	ExecutionModeLocalPython = "local_python"
	ExecutionModeModal       = "modal"

	NetworkPolicyRestricted = "restricted"
	NetworkPolicyStandard   = "standard"
)

type VolumeMount struct {
	Name      string `json:"name"`
	MountPath string `json:"mount_path"`
}

type RunSpec struct {
	TemplateName    string            `json:"template_name"`
	ExecutionMode   string            `json:"execution_mode"`
	BaseImage       string            `json:"base_image"`
	Command         []string          `json:"command"`
	EntrypointEnv   map[string]string `json:"entrypoint_env"`
	CPU             float64           `json:"cpu"`
	MemoryMiB       int               `json:"memory_mib"`
	GPU             string            `json:"gpu"`
	Timeout         string            `json:"timeout"`
	BudgetCents     int64             `json:"budget_cents"`
	NetworkPolicy   string            `json:"network_policy"`
	SecretRefs      []string          `json:"secret_refs"`
	VolumeMounts    []VolumeMount     `json:"volume_mounts"`
	ExpectedOutputs []string          `json:"expected_outputs"`
}

type RunSpecValidationResult struct {
	Original RunSpec  `json:"original"`
	Resolved RunSpec  `json:"resolved"`
	Warnings []string `json:"warnings"`
}

func buildAgentRunSpec(candidate research.EngineerDispatchCandidate, manifest TemplateManifest, config ServiceConfig) RunSpec {
	estimate := parseComputeEstimate(candidate.ComputeEstimateJSON)
	defaultCPU, defaultMemory := defaultsForTier(estimate.Tier)
	timeout := timeoutFromEstimate(estimate, manifest)

	executionMode := strings.ToLower(strings.TrimSpace(estimate.ExecutionMode))
	if executionMode == "" {
		switch strings.ToLower(strings.TrimSpace(estimate.ProviderHint)) {
		case ExecutionModeLocalPython, ExecutionModeModal:
			executionMode = strings.ToLower(strings.TrimSpace(estimate.ProviderHint))
		default:
			executionMode = ExecutionModeAuto
		}
	}

	baseImage := strings.TrimSpace(estimate.BaseImage)
	if baseImage == "" {
		baseImage = strings.TrimSpace(config.DefaultModalBaseImage)
	}
	if baseImage == "" {
		baseImage = "python:3.11-slim"
	}

	cpu := estimate.CPU
	if cpu <= 0 {
		cpu = defaultCPU
	}

	memoryMiB := estimate.MemoryMiB
	if memoryMiB <= 0 {
		memoryMiB = defaultMemory
	}

	command := []string{"python", "template/main.py"}
	if len(estimate.Command) > 0 {
		command = append([]string(nil), estimate.Command...)
	}

	networkPolicy := strings.ToLower(strings.TrimSpace(estimate.NetworkPolicy))
	if networkPolicy == "" {
		networkPolicy = config.DefaultNetworkPolicy
	}
	if networkPolicy == "" {
		networkPolicy = NetworkPolicyRestricted
	}

	env := copyStringMap(estimate.EntrypointEnv)

	return RunSpec{
		TemplateName:    manifest.Name,
		ExecutionMode:   executionMode,
		BaseImage:       baseImage,
		Command:         command,
		EntrypointEnv:   env,
		CPU:             cpu,
		MemoryMiB:       memoryMiB,
		GPU:             normalizeGPUClass(estimate.GPUClass),
		Timeout:         timeout.String(),
		BudgetCents:     estimateBudgetCents(candidate.ComputeEstimateJSON),
		NetworkPolicy:   networkPolicy,
		SecretRefs:      append([]string(nil), estimate.SecretRefs...),
		VolumeMounts:    append([]VolumeMount(nil), estimate.VolumeMounts...),
		ExpectedOutputs: append([]string(nil), manifest.ExpectedArtifacts...),
	}
}

func marshalRunSpecValidation(result RunSpecValidationResult) (json.RawMessage, error) {
	payload, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("marshal run spec validation: %w", err)
	}
	return payload, nil
}

func (s RunSpec) timeoutDuration() time.Duration {
	timeout, err := time.ParseDuration(strings.TrimSpace(s.Timeout))
	if err != nil || timeout <= 0 {
		return 45 * time.Minute
	}
	return timeout
}

func timeoutFromEstimate(estimate computeEstimate, manifest TemplateManifest) time.Duration {
	switch {
	case estimate.ExpectedRuntimeMinutes > 0:
		return time.Duration(estimate.ExpectedRuntimeMinutes) * time.Minute
	case estimate.RuntimeMinutes > 0:
		return time.Duration(estimate.RuntimeMinutes) * time.Minute
	default:
		return manifest.timeout()
	}
}

func defaultsForTier(tier string) (float64, int) {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "small":
		return 2, 4096
	case "large":
		return 8, 16384
	default:
		return 4, 8192
	}
}

func copyStringMap(value map[string]string) map[string]string {
	if len(value) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(value))
	for key, item := range value {
		out[key] = item
	}
	return out
}
