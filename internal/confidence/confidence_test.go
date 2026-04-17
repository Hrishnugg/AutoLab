package confidence

import (
	"math"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   float64
		want float64
	}{
		{"fraction stays", 0.86, 0.86},
		{"zero stays zero", 0, 0},
		{"one stays one", 1, 1},
		{"percent becomes fraction", 85, 0.85},
		{"fifty becomes half", 50, 0.5},
		{"clamps over-range", 120, 1},
		{"negative collapses", -0.3, 0},
		{"nan collapses", math.NaN(), 0},
		{"inf collapses", math.Inf(1), 0},
	}
	for _, tc := range cases {
		if got := Normalize(tc.in); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: Normalize(%v)=%v, want %v", tc.name, tc.in, got, tc.want)
		}
	}
}
