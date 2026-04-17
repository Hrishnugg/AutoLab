// Package confidence centralizes the 0..1 fraction normalization used
// across council, strategic council, and reviewer emitters. LLMs return
// confidence values in either 0..1 or 0..100 ranges depending on model and
// prompt; we normalize at the emit boundary so every downstream consumer
// can rely on a single canonical range.
package confidence

import "math"

// Normalize maps a value in either 0..1 or 0..100 space into 0..1.
// NaN/Inf/negative inputs collapse to 0. Values already in 0..1 pass through
// unchanged; values >1 are treated as percentages and divided by 100. Any
// result is clamped to [0, 1].
func Normalize(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	if v > 1 {
		v = v / 100
	}
	if v > 1 {
		// A model that emitted something like 120: clamp rather than lose.
		return 1
	}
	return v
}
