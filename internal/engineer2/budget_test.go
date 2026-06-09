package engineer2

import (
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestCurrentIterationUsagePicksHighestIteration(t *testing.T) {
	iterations := []research.EngineerIteration{
		{IterationNumber: 1, TurnCount: 12, TokensIn: 5_000, TokensOut: 2_000},
		{IterationNumber: 3, TurnCount: 4, TokensIn: 1_000, TokensOut: 500},
		{IterationNumber: 2, TurnCount: 30, TokensIn: 90_000, TokensOut: 40_000},
	}

	turns, tokens := currentIterationUsage(iterations)
	if turns != 4 || tokens != 1_500 {
		t.Fatalf("expected current iteration (number 3) usage 4 turns / 1500 tokens, got %d / %d", turns, tokens)
	}
}

func TestCurrentIterationUsageEmpty(t *testing.T) {
	turns, tokens := currentIterationUsage(nil)
	if turns != 0 || tokens != 0 {
		t.Fatalf("expected zero usage for no iterations, got %d / %d", turns, tokens)
	}
}
