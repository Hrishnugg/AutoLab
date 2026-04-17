package engineer

import (
	"encoding/json"
	"time"
)

type ServiceConfig struct {
	WorkspacesDir                string
	DefaultProvider              string
	DefaultModalBaseImage        string
	DefaultNetworkPolicy         string
	LocalExecTimeout             time.Duration
	LocalPromotionMaxRuntime     time.Duration
	LocalPromotionMaxBudgetCents int64
	LocalCapabilityOverride      LocalCapabilityOverride
}

type computeEstimate struct {
	Tier                   string            `json:"tier"`
	ExpectedRuntimeMinutes int               `json:"expected_runtime_minutes"`
	RuntimeMinutes         int               `json:"runtime_minutes"`
	GPUClass               string            `json:"gpu_class"`
	ProviderHint           string            `json:"provider_hint"`
	ExecutionMode          string            `json:"execution_mode"`
	RequiresRemote         bool              `json:"requires_remote"`
	BaseImage              string            `json:"base_image"`
	CPU                    float64           `json:"cpu"`
	MemoryMiB              int               `json:"memory_mib"`
	NetworkPolicy          string            `json:"network_policy"`
	SecretRefs             []string          `json:"secret_refs"`
	VolumeMounts           []VolumeMount     `json:"volume_mounts"`
	EntrypointEnv          map[string]string `json:"entrypoint_env"`
	Command                []string          `json:"command"`
}

func parseComputeEstimate(payload json.RawMessage) computeEstimate {
	var estimate computeEstimate
	_ = json.Unmarshal(payload, &estimate)
	return estimate
}
