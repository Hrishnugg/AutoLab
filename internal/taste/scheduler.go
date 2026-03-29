package taste

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Scheduler interface {
	ScheduleBacktest(context.Context, BacktestRequest) error
	ScheduleConvergence(context.Context, ConvergenceRequest) error
	ScheduleInternalConsistency(context.Context, InternalConsistencyRequest) error
}

type PersistedScheduler struct {
	research *research.Store
}

func NewPersistedScheduler(researchStore *research.Store) *PersistedScheduler {
	return &PersistedScheduler{research: researchStore}
}

func (s *PersistedScheduler) ScheduleBacktest(ctx context.Context, req BacktestRequest) error {
	return s.schedule(ctx, "taste_backtest", req)
}

func (s *PersistedScheduler) ScheduleConvergence(ctx context.Context, req ConvergenceRequest) error {
	return s.schedule(ctx, "taste_convergence", req)
}

func (s *PersistedScheduler) ScheduleInternalConsistency(ctx context.Context, req InternalConsistencyRequest) error {
	return s.schedule(ctx, "taste_internal_consistency", req)
}

func (s *PersistedScheduler) schedule(ctx context.Context, kind string, req any) error {
	if s == nil || s.research == nil {
		return nil
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal %s request: %w", kind, err)
	}
	_, err = s.research.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind:     kind,
		TargetKind:       "taste",
		InputPayloadJSON: payload,
	})
	return err
}
