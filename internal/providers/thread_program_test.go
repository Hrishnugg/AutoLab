package providers

import "testing"

func TestNormalizeProposalGPUClass(t *testing.T) {
	tests := map[string]string{
		"":                   "",
		"none":               "cpu",
		"cpu":                "cpu",
		"cpu_or_equivalent":  "cpu",
		"T4":                 "T4",
		"t4_or_equivalent":   "T4_or_equivalent",
		"l40s":               "L40S_or_equivalent",
		"a10g":               "A10G",
		"a100-equivalent":    "A100_or_equivalent",
		"unrecognized_value": "unrecognized_value",
	}

	for input, want := range tests {
		if got := normalizeProposalGPUClass(input); got != want {
			t.Fatalf("normalizeProposalGPUClass(%q) = %q, want %q", input, got, want)
		}
	}
}
