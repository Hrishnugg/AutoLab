package engineer

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	localCapabilitySourceDefault  = "default"
	localCapabilitySourceDetected = "detected"
	localCapabilitySourceOverride = "override"
)

type LocalCapabilityOverride struct {
	AutoDetect     bool
	AutoDetectSet  bool
	MaxCPU         *float64
	MaxMemoryMiB   *int
	GPUClasses     []string
	GPUClassesSet  bool
	MaxRuntime     *time.Duration
	MaxBudgetCents *int64
}

type LocalCapabilitySources struct {
	MaxCPU         string
	MaxMemoryMiB   string
	GPUClasses     string
	MaxRuntime     string
	MaxBudgetCents string
}

type LocalCapabilityProfile struct {
	AutoDetect     bool
	MaxCPU         float64
	MaxMemoryMiB   int
	GPUClasses     []string
	MaxRuntime     time.Duration
	MaxBudgetCents int64
	Sources        LocalCapabilitySources
}

var (
	detectLocalCPUCount = func() float64 {
		return float64(runtime.NumCPU())
	}
	detectLocalMemoryLimitMiB = func() int {
		switch runtime.GOOS {
		case "linux":
			return detectLinuxMemoryMiB()
		case "darwin":
			return detectDarwinMemoryMiB()
		default:
			return 0
		}
	}
	detectLocalGPUClasses = func() []string {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=name", "--format=csv,noheader")
		output, err := cmd.Output()
		if err != nil {
			return nil
		}

		classes := make([]string, 0)
		for _, line := range strings.Split(string(output), "\n") {
			class := normalizeGPUClass(line)
			if class == "" || strings.EqualFold(class, "cpu") {
				continue
			}
			classes = append(classes, class)
		}
		return normalizeCapabilityGPUClasses(classes)
	}
)

func buildLocalCapabilityProfile(config ServiceConfig) LocalCapabilityProfile {
	override := config.LocalCapabilityOverride
	defaults := defaultLocalCapabilityProfile(config)
	autoDetect := true
	if override.AutoDetectSet {
		autoDetect = override.AutoDetect
	}

	profile := LocalCapabilityProfile{
		AutoDetect: autoDetect,
	}

	if autoDetect {
		if value := detectLocalCPUCount(); value > 0 {
			profile.MaxCPU = value
			profile.Sources.MaxCPU = localCapabilitySourceDetected
		}
		if value := detectLocalMemoryLimitMiB(); value > 0 {
			profile.MaxMemoryMiB = value
			profile.Sources.MaxMemoryMiB = localCapabilitySourceDetected
		}
		if values := detectLocalGPUClasses(); len(values) > 0 {
			profile.GPUClasses = values
			profile.Sources.GPUClasses = localCapabilitySourceDetected
		}
	}

	if profile.MaxCPU <= 0 {
		profile.MaxCPU = defaults.MaxCPU
		profile.Sources.MaxCPU = localCapabilitySourceDefault
	}
	if profile.MaxMemoryMiB <= 0 {
		profile.MaxMemoryMiB = defaults.MaxMemoryMiB
		profile.Sources.MaxMemoryMiB = localCapabilitySourceDefault
	}
	if len(profile.GPUClasses) == 0 {
		profile.GPUClasses = defaults.GPUClasses
		profile.Sources.GPUClasses = localCapabilitySourceDefault
	}

	profile.MaxRuntime = defaults.MaxRuntime
	profile.Sources.MaxRuntime = localCapabilitySourceDefault
	profile.MaxBudgetCents = defaults.MaxBudgetCents
	profile.Sources.MaxBudgetCents = localCapabilitySourceDefault

	if override.MaxCPU != nil && *override.MaxCPU > 0 {
		profile.MaxCPU = *override.MaxCPU
		profile.Sources.MaxCPU = localCapabilitySourceOverride
	}
	if override.MaxMemoryMiB != nil && *override.MaxMemoryMiB > 0 {
		profile.MaxMemoryMiB = *override.MaxMemoryMiB
		profile.Sources.MaxMemoryMiB = localCapabilitySourceOverride
	}
	if override.GPUClassesSet {
		profile.GPUClasses = normalizeCapabilityGPUClasses(override.GPUClasses)
		profile.Sources.GPUClasses = localCapabilitySourceOverride
	}
	if override.MaxRuntime != nil && *override.MaxRuntime > 0 {
		profile.MaxRuntime = *override.MaxRuntime
		profile.Sources.MaxRuntime = localCapabilitySourceOverride
	}
	if override.MaxBudgetCents != nil && *override.MaxBudgetCents > 0 {
		profile.MaxBudgetCents = *override.MaxBudgetCents
		profile.Sources.MaxBudgetCents = localCapabilitySourceOverride
	}

	profile.GPUClasses = normalizeCapabilityGPUClasses(profile.GPUClasses)
	return profile
}

func defaultLocalCapabilityProfile(config ServiceConfig) LocalCapabilityProfile {
	maxRuntime := config.LocalExecTimeout
	if maxRuntime <= 0 {
		maxRuntime = 45 * time.Minute
	}
	maxBudget := config.LocalPromotionMaxBudgetCents
	if maxBudget <= 0 {
		maxBudget = 2500
	}
	return LocalCapabilityProfile{
		MaxCPU:         2,
		MaxMemoryMiB:   4096,
		GPUClasses:     []string{"cpu"},
		MaxRuntime:     maxRuntime,
		MaxBudgetCents: maxBudget,
	}
}

func (p LocalCapabilityProfile) Snapshot() map[string]any {
	return map[string]any{
		"auto_detect":      p.AutoDetect,
		"max_cpu":          p.MaxCPU,
		"max_memory_mib":   p.MaxMemoryMiB,
		"gpu_classes":      append([]string(nil), p.GPUClasses...),
		"max_runtime":      p.MaxRuntime.String(),
		"max_budget_cents": p.MaxBudgetCents,
		"sources": map[string]string{
			"max_cpu":          p.Sources.MaxCPU,
			"max_memory_mib":   p.Sources.MaxMemoryMiB,
			"gpu_classes":      p.Sources.GPUClasses,
			"max_runtime":      p.Sources.MaxRuntime,
			"max_budget_cents": p.Sources.MaxBudgetCents,
		},
	}
}

func (p LocalCapabilityProfile) SupportsRunSpec(spec RunSpec) (bool, string) {
	if p.MaxCPU > 0 && spec.CPU > p.MaxCPU {
		return false, fmt.Sprintf("requested cpu %.2f exceeds local max %.2f", spec.CPU, p.MaxCPU)
	}
	if p.MaxMemoryMiB > 0 && spec.MemoryMiB > p.MaxMemoryMiB {
		return false, fmt.Sprintf("requested memory_mib %d exceeds local max %d", spec.MemoryMiB, p.MaxMemoryMiB)
	}
	if p.MaxRuntime > 0 && spec.timeoutDuration() > p.MaxRuntime {
		return false, fmt.Sprintf("requested timeout %s exceeds local max %s", spec.timeoutDuration(), p.MaxRuntime)
	}
	if p.MaxBudgetCents > 0 && spec.BudgetCents > p.MaxBudgetCents {
		return false, fmt.Sprintf("requested budget_cents %d exceeds local max %d", spec.BudgetCents, p.MaxBudgetCents)
	}
	if !p.supportsGPUClass(spec.GPU) {
		return false, fmt.Sprintf("requested gpu %q is not satisfied by local classes %s", normalizeGPUClass(spec.GPU), strings.Join(p.GPUClasses, ", "))
	}
	return true, ""
}

func (p LocalCapabilityProfile) SupportsFallback(spec RunSpec) (bool, string) {
	if strings.EqualFold(strings.TrimSpace(spec.NetworkPolicy), NetworkPolicyRestricted) {
		return false, "restricted network policy is not supported for local fallback"
	}
	if len(spec.SecretRefs) > 0 {
		return false, "secret refs are not supported for local fallback"
	}
	return p.SupportsRunSpec(spec)
}

func (p LocalCapabilityProfile) supportsGPUClass(request string) bool {
	normalizedRequest := normalizeGPUClass(request)
	if normalizedRequest == "" || strings.EqualFold(normalizedRequest, "cpu") {
		return true
	}

	requestRank, requestRanked := gpuCapabilityRank(normalizedRequest)
	for _, candidate := range p.GPUClasses {
		normalizedCandidate := normalizeGPUClass(candidate)
		if strings.EqualFold(normalizedCandidate, normalizedRequest) {
			return true
		}
		candidateRank, candidateRanked := gpuCapabilityRank(normalizedCandidate)
		if requestRanked && candidateRanked && candidateRank >= requestRank {
			return true
		}
	}
	return false
}

func gpuCapabilityRank(class string) (int, bool) {
	switch normalizeGPUClass(class) {
	case "cpu":
		return 0, true
	case "T4_or_equivalent":
		return 1, true
	case "L4":
		return 2, true
	case "A10G":
		return 3, true
	case "L40S_or_equivalent":
		return 4, true
	case "A100_or_equivalent":
		return 5, true
	default:
		return 0, false
	}
}

func normalizeCapabilityGPUClasses(values []string) []string {
	seen := map[string]struct{}{
		"cpu": {},
	}
	classes := []string{"cpu"}
	for _, value := range values {
		normalized := normalizeGPUClass(value)
		if normalized == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(normalized))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		classes = append(classes, normalized)
	}
	sort.Slice(classes[1:], func(i, j int) bool {
		left := classes[i+1]
		right := classes[j+1]
		leftRank, leftRanked := gpuCapabilityRank(left)
		rightRank, rightRanked := gpuCapabilityRank(right)
		switch {
		case leftRanked && rightRanked && leftRank != rightRank:
			return leftRank < rightRank
		default:
			return left < right
		}
	})
	return classes
}

func detectLinuxMemoryMiB() int {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kib, err := strconv.Atoi(fields[1])
		if err != nil || kib <= 0 {
			return 0
		}
		return kib / 1024
	}
	return 0
}

func detectDarwinMemoryMiB() int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	output, err := exec.CommandContext(ctx, "sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0
	}
	bytesValue, err := strconv.ParseInt(strings.TrimSpace(string(output)), 10, 64)
	if err != nil || bytesValue <= 0 {
		return 0
	}
	return int(bytesValue / (1024 * 1024))
}
