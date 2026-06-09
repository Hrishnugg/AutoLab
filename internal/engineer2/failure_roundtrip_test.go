package engineer2

import (
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/engineer"
)

// Guards the string contract between engineer2 termination reasons and the v1
// engineer's failure classifier: every budget/timeout reason the supervisor
// can produce must classify to a specific engineer_* class on both sides,
// never the generic "execution" default. Wording drift in either package
// fails this test instead of silently degrading operator diagnostics.
func TestBudgetTerminationReasonsClassifyStructurally(t *testing.T) {
	breaches := []BudgetBreach{
		{Reason: "iteration_cap", TerminalStatus: "budget_exceeded"},
		{Reason: "total_turns", TerminalStatus: "budget_exceeded"},
		{Reason: "iteration_turns", TerminalStatus: "budget_exceeded"},
		{Reason: "iteration_tokens", TerminalStatus: "budget_exceeded"},
		{Reason: "total_cost_cents", TerminalStatus: "budget_exceeded"},
		{Reason: "disk_hard_quota", TerminalStatus: "budget_exceeded"},
		{Reason: "wall_clock", TerminalStatus: "timeout"},
	}
	for _, breach := range breaches {
		breach := breach
		t.Run(breach.Reason, func(t *testing.T) {
			reason := budgetTerminationReason(&breach)

			status := "failed"
			if breach.TerminalStatus == "timeout" {
				status = "timed_out"
			}
			class, stage, _, action := engineer.ClassifyExperimentFailureSummary(status, reason)
			if class == "" || class == "execution" || action == "inspect_logs" {
				t.Fatalf("engineer classifier: reason %q fell through to the generic execution class (class=%q stage=%q)", reason, class, stage)
			}

			sessionClass, sessionStage, _, _ := engineerSessionFailureMetadata(reason, breach.TerminalStatus)
			if sessionClass == "" || sessionClass == "engineer_session" {
				t.Fatalf("engineer2 session metadata: reason %q fell through to the default class (class=%q stage=%q)", reason, sessionClass, sessionStage)
			}
		})
	}
}
