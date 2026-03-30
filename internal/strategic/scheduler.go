package strategic

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type PersistedScheduler struct {
	research *research.Store
}

func NewPersistedScheduler(researchStore *research.Store) *PersistedScheduler {
	return &PersistedScheduler{research: researchStore}
}

func (s *PersistedScheduler) Schedule(ctx context.Context, req RunRequest) error {
	if s == nil || s.research == nil {
		return nil
	}
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal strategic council request: %w", err)
	}
	targetKind := "system"
	var targetID *string
	if threadID := strings.TrimSpace(req.ThreadID); threadID != "" {
		targetKind = "thread"
		targetID = &threadID
	}
	_, err = s.research.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind:     "strategic_council",
		TargetKind:       targetKind,
		TargetID:         targetID,
		InputPayloadJSON: data,
	})
	return err
}

func (s *PersistedScheduler) ScheduleThreadReview(ctx context.Context, threadID, triggerKind string) error {
	return s.Schedule(ctx, RunRequest{
		SessionKind: "thread_review",
		ThreadID:    strings.TrimSpace(threadID),
		TriggerKind: strings.TrimSpace(triggerKind),
		Limit:       1,
	})
}

func (s *PersistedScheduler) SchedulePortfolioReview(ctx context.Context, triggerKind string) error {
	return s.Schedule(ctx, RunRequest{
		SessionKind: "portfolio_review",
		TriggerKind: strings.TrimSpace(triggerKind),
		Limit:       25,
	})
}
