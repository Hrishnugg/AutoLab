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

func TestLoadMemoryEmbeddingDefaults(t *testing.T) {
	t.Setenv("MEMORY_EMBEDDING_PROVIDER", "")
	t.Setenv("MEMORY_EMBEDDING_MODEL", "")
	t.Setenv("MEMORY_EMBEDDING_DIMENSIONS", "")
	t.Setenv("MEMORY_EMBEDDING_VERSION", "")
	t.Setenv("MEMORY_EMBEDDING_TIMEOUT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.MemoryEmbeddingProvider != "gemini" {
		t.Fatalf("expected gemini embedding provider, got %q", cfg.MemoryEmbeddingProvider)
	}
	if cfg.MemoryEmbeddingModel != "gemini-embeddings-2" {
		t.Fatalf("expected gemini-embeddings-2 model, got %q", cfg.MemoryEmbeddingModel)
	}
	if cfg.MemoryEmbeddingDimensions != 1536 {
		t.Fatalf("expected 1536 dimensions, got %d", cfg.MemoryEmbeddingDimensions)
	}
	if cfg.MemoryEmbeddingVersion != "text-chunk-v1" {
		t.Fatalf("expected text-chunk-v1 version, got %q", cfg.MemoryEmbeddingVersion)
	}
	if cfg.MemoryEmbeddingTimeout != 2*time.Minute {
		t.Fatalf("expected 2m timeout, got %v", cfg.MemoryEmbeddingTimeout)
	}
}

func TestLoadMemoryEmbeddingOverrides(t *testing.T) {
	t.Setenv("MEMORY_EMBEDDING_PROVIDER", "mock")
	t.Setenv("MEMORY_EMBEDDING_MODEL", "local-test")
	t.Setenv("MEMORY_EMBEDDING_DIMENSIONS", "8")
	t.Setenv("MEMORY_EMBEDDING_VERSION", "test-v2")
	t.Setenv("MEMORY_EMBEDDING_TIMEOUT", "45s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.MemoryEmbeddingProvider != "mock" || cfg.MemoryEmbeddingModel != "local-test" {
		t.Fatalf("unexpected memory embedding provider/model: %q %q", cfg.MemoryEmbeddingProvider, cfg.MemoryEmbeddingModel)
	}
	if cfg.MemoryEmbeddingDimensions != 8 || cfg.MemoryEmbeddingVersion != "test-v2" || cfg.MemoryEmbeddingTimeout != 45*time.Second {
		t.Fatalf("unexpected memory embedding overrides: %+v", cfg)
	}
}

func TestLoadMemoryEmbeddingRejectsInvalidDimensions(t *testing.T) {
	t.Setenv("MEMORY_EMBEDDING_DIMENSIONS", "0")

	_, err := Load()
	if err == nil {
		t.Fatal("expected Load error")
	}
	if !strings.Contains(err.Error(), "MEMORY_EMBEDDING_DIMENSIONS") {
		t.Fatalf("expected error to reference MEMORY_EMBEDDING_DIMENSIONS, got %v", err)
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

func TestLoadEngineerHarnessDefaults(t *testing.T) {
	t.Setenv("HOME", "/tmp/autolab-home")
	t.Setenv("AUTOLAB_RESEARCH_ROOT", "")
	t.Setenv("AUTOLAB_MCP_ENABLED", "")
	t.Setenv("AUTOLAB_MCP_MOUNT_PATH", "")
	t.Setenv("OPENCODE_BINARY", "")
	t.Setenv("OPENCODE_VERSION_PIN", "")
	t.Setenv("OPENCODE_SERVER_HOST", "")
	t.Setenv("OPENCODE_SERVER_PORT", "")
	t.Setenv("OPENCODE_SERVER_USERNAME", "")
	t.Setenv("OPENCODE_SERVER_PASSWORD", "")
	t.Setenv("ENGINEER_SESSIONS_ENABLED", "")
	t.Setenv("ENGINEER_SESSION_TIMEOUT", "")
	t.Setenv("ENGINEER_ITERATION_CAP", "")
	t.Setenv("ENGINEER_TURNS_PER_ITERATION", "")
	t.Setenv("ENGINEER_TOKENS_PER_TURN", "")
	t.Setenv("ENGINEER_TOKENS_PER_ITERATION", "")
	t.Setenv("ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS", "")
	t.Setenv("ENGINEER_DISK_SOFT_QUOTA_MB", "")
	t.Setenv("ENGINEER_DISK_HARD_QUOTA_MB", "")
	t.Setenv("ENGINEER_PLAN_PROVIDER", "")
	t.Setenv("ENGINEER_PLAN_MODEL", "")
	t.Setenv("ENGINEER_BUILD_PROVIDER", "")
	t.Setenv("ENGINEER_BUILD_MODEL", "")
	t.Setenv("CRITIC_PROVIDER", "")
	t.Setenv("CRITIC_MODEL", "")
	t.Setenv("CRITIC_REVISE_RATE_ALERT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.AutoLabResearchRoot != "/tmp/autolab-home/research/autolab" {
		t.Fatalf("expected default research root, got %q", cfg.AutoLabResearchRoot)
	}
	if !cfg.AutoLabMCPEnabled {
		t.Fatal("expected AUTOLAB_MCP_ENABLED default true")
	}
	if cfg.AutoLabMCPMountPath != "/api/v1/mcp/engineer" {
		t.Fatalf("unexpected MCP mount path: %q", cfg.AutoLabMCPMountPath)
	}
	if cfg.OpencodeBinary != "opencode" || cfg.OpencodeVersionPin != "v1.4.11" {
		t.Fatalf("unexpected OpenCode defaults: %q %q", cfg.OpencodeBinary, cfg.OpencodeVersionPin)
	}
	if cfg.OpencodeServerHost != "127.0.0.1" || cfg.OpencodeServerPort != 4096 || cfg.OpencodeServerUsername != "autolab" {
		t.Fatalf("unexpected OpenCode server defaults: host=%q port=%d user=%q", cfg.OpencodeServerHost, cfg.OpencodeServerPort, cfg.OpencodeServerUsername)
	}
	if !cfg.EngineerSessionsEnabled {
		t.Fatal("expected engineer sessions enabled by default")
	}
	if cfg.EngineerSessionTimeout != 2*time.Hour {
		t.Fatalf("expected engineer session timeout 2h, got %v", cfg.EngineerSessionTimeout)
	}
	if cfg.EngineerIterationCap != 4 || cfg.EngineerTurnsPerIteration != 30 || cfg.EngineerTokensPerTurn != 20000 || cfg.EngineerTokensPerIteration != 120000 {
		t.Fatalf("unexpected engineer iteration defaults: %+v", cfg)
	}
	if cfg.EngineerDollarsPerExperimentCents != 2500 || cfg.EngineerDiskSoftQuotaMB != 10240 || cfg.EngineerDiskHardQuotaMB != 20480 {
		t.Fatalf("unexpected engineer budget defaults: dollars=%d soft=%d hard=%d", cfg.EngineerDollarsPerExperimentCents, cfg.EngineerDiskSoftQuotaMB, cfg.EngineerDiskHardQuotaMB)
	}
	if cfg.EngineerPlanProvider != "anthropic" || cfg.EngineerPlanModel != "claude-haiku-4-5-20251001" {
		t.Fatalf("unexpected engineer plan defaults: %q %q", cfg.EngineerPlanProvider, cfg.EngineerPlanModel)
	}
	if cfg.EngineerBuildProvider != "anthropic" || cfg.EngineerBuildModel != "claude-sonnet-4-6" {
		t.Fatalf("unexpected engineer build defaults: %q %q", cfg.EngineerBuildProvider, cfg.EngineerBuildModel)
	}
	if cfg.CriticProvider != "anthropic" || cfg.CriticModel != "claude-sonnet-4-6" {
		t.Fatalf("unexpected critic defaults: %q %q", cfg.CriticProvider, cfg.CriticModel)
	}
	if cfg.CriticReviseRateAlert != 0.3 {
		t.Fatalf("expected critic revise rate alert 0.3, got %v", cfg.CriticReviseRateAlert)
	}
}

func TestLoadEngineerHarnessOverrides(t *testing.T) {
	t.Setenv("AUTOLAB_RESEARCH_ROOT", "/srv/autolab")
	t.Setenv("AUTOLAB_MCP_ENABLED", "false")
	t.Setenv("AUTOLAB_MCP_MOUNT_PATH", "/custom/mcp")
	t.Setenv("OPENCODE_BINARY", "/usr/local/bin/opencode")
	t.Setenv("OPENCODE_VERSION_PIN", "v1.5.0")
	t.Setenv("OPENCODE_SERVER_HOST", "0.0.0.0")
	t.Setenv("OPENCODE_SERVER_PORT", "5050")
	t.Setenv("OPENCODE_SERVER_USERNAME", "codex")
	t.Setenv("OPENCODE_SERVER_PASSWORD", "secret")
	t.Setenv("ENGINEER_SESSIONS_ENABLED", "true")
	t.Setenv("ENGINEER_SESSION_TIMEOUT", "90m")
	t.Setenv("ENGINEER_ITERATION_CAP", "6")
	t.Setenv("ENGINEER_TURNS_PER_ITERATION", "40")
	t.Setenv("ENGINEER_TOKENS_PER_TURN", "25000")
	t.Setenv("ENGINEER_TOKENS_PER_ITERATION", "150000")
	t.Setenv("ENGINEER_DOLLARS_PER_EXPERIMENT_CENTS", "3200")
	t.Setenv("ENGINEER_DISK_SOFT_QUOTA_MB", "2048")
	t.Setenv("ENGINEER_DISK_HARD_QUOTA_MB", "4096")
	t.Setenv("ENGINEER_PLAN_PROVIDER", "openai")
	t.Setenv("ENGINEER_PLAN_MODEL", "gpt-5.4-mini")
	t.Setenv("ENGINEER_BUILD_PROVIDER", "openai")
	t.Setenv("ENGINEER_BUILD_MODEL", "gpt-5.4")
	t.Setenv("CRITIC_PROVIDER", "openai")
	t.Setenv("CRITIC_MODEL", "gpt-5.4")
	t.Setenv("CRITIC_REVISE_RATE_ALERT", "0.45")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.AutoLabResearchRoot != "/srv/autolab" || cfg.AutoLabMCPEnabled || cfg.AutoLabMCPMountPath != "/custom/mcp" {
		t.Fatalf("unexpected AutoLab MCP overrides: root=%q enabled=%v mount=%q", cfg.AutoLabResearchRoot, cfg.AutoLabMCPEnabled, cfg.AutoLabMCPMountPath)
	}
	if cfg.OpencodeBinary != "/usr/local/bin/opencode" || cfg.OpencodeVersionPin != "v1.5.0" || cfg.OpencodeServerHost != "0.0.0.0" || cfg.OpencodeServerPort != 5050 || cfg.OpencodeServerUsername != "codex" || cfg.OpencodeServerPassword != "secret" {
		t.Fatalf("unexpected OpenCode overrides: %+v", cfg)
	}
	if !cfg.EngineerSessionsEnabled || cfg.EngineerSessionTimeout != 90*time.Minute {
		t.Fatalf("unexpected engineer session overrides: enabled=%v timeout=%v", cfg.EngineerSessionsEnabled, cfg.EngineerSessionTimeout)
	}
	if cfg.EngineerIterationCap != 6 || cfg.EngineerTurnsPerIteration != 40 || cfg.EngineerTokensPerTurn != 25000 || cfg.EngineerTokensPerIteration != 150000 {
		t.Fatalf("unexpected engineer iteration overrides: %+v", cfg)
	}
	if cfg.EngineerDollarsPerExperimentCents != 3200 || cfg.EngineerDiskSoftQuotaMB != 2048 || cfg.EngineerDiskHardQuotaMB != 4096 {
		t.Fatalf("unexpected engineer budget overrides: %+v", cfg)
	}
	if cfg.EngineerPlanProvider != "openai" || cfg.EngineerPlanModel != "gpt-5.4-mini" || cfg.EngineerBuildProvider != "openai" || cfg.EngineerBuildModel != "gpt-5.4" {
		t.Fatalf("unexpected engineer provider overrides: %+v", cfg)
	}
	if cfg.CriticProvider != "openai" || cfg.CriticModel != "gpt-5.4" || cfg.CriticReviseRateAlert != 0.45 {
		t.Fatalf("unexpected critic overrides: %+v", cfg)
	}
}

func TestLoadEngineerHarnessCanDisableSessions(t *testing.T) {
	t.Setenv("ENGINEER_SESSIONS_ENABLED", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.EngineerSessionsEnabled {
		t.Fatal("expected engineer sessions disabled by explicit override")
	}
}

func TestLoadEngineerHarnessRejectsInvalidPort(t *testing.T) {
	t.Setenv("OPENCODE_SERVER_PORT", "-1")

	_, err := Load()
	if err == nil {
		t.Fatal("expected Load error")
	}
	if !strings.Contains(err.Error(), "OPENCODE_SERVER_PORT") {
		t.Fatalf("expected error to reference OPENCODE_SERVER_PORT, got %v", err)
	}
}
