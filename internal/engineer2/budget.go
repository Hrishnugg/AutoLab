package engineer2

import (
	"fmt"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Budget struct {
	IterationCap       int
	TotalTurnsCap      int
	TurnsPerIteration  int
	TokensPerIteration int64
	TotalCostCents     int64
	WallClock          time.Duration
	DiskHardBytes      int64
}

type BudgetState struct {
	IterationCount  int
	TotalTurns      int
	IterationTurns  int
	IterationTokens int64
	TotalCostCents  int64
	StartedAt       time.Time
	Elapsed         time.Duration
	DiskBytes       int64
}

type BudgetBreach struct {
	Reason         string
	TerminalStatus string
}

func (b *BudgetBreach) Error() string {
	if b == nil {
		return ""
	}
	return fmt.Sprintf("budget breach: %s (%s)", b.Reason, b.TerminalStatus)
}

func Check(budget Budget, state BudgetState) *BudgetBreach {
	switch {
	case budget.IterationCap > 0 && state.IterationCount > budget.IterationCap:
		return &BudgetBreach{Reason: "iteration_cap", TerminalStatus: "budget_exceeded"}
	case budget.TotalTurnsCap > 0 && state.TotalTurns > budget.TotalTurnsCap:
		return &BudgetBreach{Reason: "total_turns", TerminalStatus: "budget_exceeded"}
	case budget.TurnsPerIteration > 0 && state.IterationTurns > budget.TurnsPerIteration:
		return &BudgetBreach{Reason: "iteration_turns", TerminalStatus: "budget_exceeded"}
	case budget.TokensPerIteration > 0 && state.IterationTokens > budget.TokensPerIteration:
		return &BudgetBreach{Reason: "iteration_tokens", TerminalStatus: "budget_exceeded"}
	case budget.TotalCostCents > 0 && state.TotalCostCents > budget.TotalCostCents:
		return &BudgetBreach{Reason: "total_cost_cents", TerminalStatus: "budget_exceeded"}
	case budget.WallClock > 0 && state.Elapsed > budget.WallClock:
		return &BudgetBreach{Reason: "wall_clock", TerminalStatus: "timeout"}
	case budget.DiskHardBytes > 0 && state.DiskBytes > budget.DiskHardBytes:
		return &BudgetBreach{Reason: "disk_hard_quota", TerminalStatus: "budget_exceeded"}
	default:
		return nil
	}
}

// currentIterationUsage returns the turn count and token total (in+out) of the
// highest-numbered iteration, which is the one currently authoring.
func currentIterationUsage(iterations []research.EngineerIteration) (turns int, tokens int64) {
	maxNumber := -1
	for _, it := range iterations {
		if it.IterationNumber > maxNumber {
			maxNumber = it.IterationNumber
			turns = it.TurnCount
			tokens = it.TokensIn + it.TokensOut
		}
	}
	return turns, tokens
}
