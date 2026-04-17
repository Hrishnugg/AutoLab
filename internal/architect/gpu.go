package architect

import "strings"

func normalizePersistedGPUClass(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "default", "standard":
		return ""
	case "none", "cpu", "cpu_only", "cpu-only", "cpu only", "cpu_or_equivalent", "cpu-equivalent":
		return "cpu"
	case "t4":
		return "T4"
	case "t4_or_equivalent", "t4-equivalent":
		return "T4_or_equivalent"
	case "l4":
		return "L4"
	case "l40s", "l40s_or_equivalent", "l40s-equivalent":
		return "L40S_or_equivalent"
	case "a10g":
		return "A10G"
	case "a100":
		return "A100"
	case "a100_or_equivalent", "a100-equivalent":
		return "A100_or_equivalent"
	default:
		return strings.TrimSpace(value)
	}
}
