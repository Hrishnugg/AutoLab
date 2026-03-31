package architect

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Scheduler interface {
	ScheduleThreadPlan(context.Context, string, string) error
}

type PersistedScheduler struct {
	research *research.Store
}

func NewPersistedScheduler(researchStore *research.Store) *PersistedScheduler {
	return &PersistedScheduler{research: researchStore}
}

func (s *PersistedScheduler) ScheduleThreadPlan(ctx context.Context, threadID, triggerKind string) error {
	if s == nil || s.research == nil || strings.TrimSpace(threadID) == "" {
		return nil
	}
	req := RunRequest{
		Mode:        RunModeThreadPlan,
		ThreadID:    strings.TrimSpace(threadID),
		TriggerKind: normalizeTriggerKind(triggerKind),
		Limit:       1,
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal architect thread-plan request: %w", err)
	}
	_, _, err = s.research.CreateUniqueWorkflowRun(ctx, research.CreateUniqueWorkflowRunParams{
		WorkflowKind:     workflowKindThreadPlan,
		TargetKind:       "thread",
		TargetID:         &req.ThreadID,
		InputPayloadJSON: payload,
	})
	return err
}
