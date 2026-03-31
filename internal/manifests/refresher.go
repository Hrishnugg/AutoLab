package manifests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type RefreshScheduler interface {
	Schedule(context.Context, RebuildRequest) error
	ScheduleProposalAndThread(context.Context, string, string, string) error
	ScheduleThread(context.Context, string, string) error
	ScheduleProposal(context.Context, string, string) error
	ScheduleGlobal(context.Context, string) error
	ScheduleForResearchItem(context.Context, string, string) error
}

type PersistedRefresher struct {
	research *research.Store
}

func NewPersistedRefresher(researchStore *research.Store) *PersistedRefresher {
	return &PersistedRefresher{research: researchStore}
}

func (r *PersistedRefresher) Schedule(ctx context.Context, req RebuildRequest) error {
	if r == nil || r.research == nil {
		return nil
	}
	scope, threadID, proposalID, err := normalizeManifestScope(req.Scope, req.ThreadID, req.ProposalID)
	if err != nil {
		return err
	}
	payload := RebuildRequest{
		Scope:      scope,
		ThreadID:   threadID,
		ProposalID: proposalID,
		Reason:     strings.TrimSpace(req.Reason),
		Force:      req.Force,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal manifest refresh request: %w", err)
	}

	targetKind := "system"
	var targetID *string
	switch scope {
	case "thread":
		targetKind = "thread"
		targetID = threadID
	case "proposal":
		targetKind = "proposal"
		targetID = proposalID
	default:
		targetKind = "manifest"
	}

	_, _, err = r.research.CreateUniqueWorkflowRun(ctx, research.CreateUniqueWorkflowRunParams{
		WorkflowKind:     "manifest_refresh",
		TargetKind:       targetKind,
		TargetID:         targetID,
		InputPayloadJSON: data,
	})
	return err
}

func (r *PersistedRefresher) ScheduleProposalAndThread(ctx context.Context, proposalID, threadID, reason string) error {
	if proposalID != "" {
		if err := r.ScheduleProposal(ctx, proposalID, reason); err != nil {
			return err
		}
	}
	if threadID != "" {
		if err := r.ScheduleThread(ctx, threadID, reason); err != nil {
			return err
		}
	}
	return nil
}

func (r *PersistedRefresher) ScheduleThread(ctx context.Context, threadID, reason string) error {
	if threadID == "" {
		return nil
	}
	return r.Schedule(ctx, RebuildRequest{
		Scope:    "thread",
		ThreadID: &threadID,
		Reason:   reason,
	})
}

func (r *PersistedRefresher) ScheduleProposal(ctx context.Context, proposalID, reason string) error {
	if proposalID == "" {
		return nil
	}
	return r.Schedule(ctx, RebuildRequest{
		Scope:      "proposal",
		ProposalID: &proposalID,
		Reason:     reason,
	})
}

func (r *PersistedRefresher) ScheduleGlobal(ctx context.Context, reason string) error {
	return r.Schedule(ctx, RebuildRequest{
		Scope:  "global",
		Reason: reason,
	})
}

func (r *PersistedRefresher) ScheduleForResearchItem(ctx context.Context, researchItemID, reason string) error {
	if r == nil || r.research == nil || strings.TrimSpace(researchItemID) == "" {
		return nil
	}
	targets, err := r.research.ListManifestTargetsForResearchItem(ctx, researchItemID)
	if err != nil {
		return err
	}
	for _, proposalID := range targets.ProposalIDs {
		if err := r.ScheduleProposal(ctx, proposalID, reason); err != nil {
			return err
		}
	}
	for _, threadID := range targets.ThreadIDs {
		if err := r.ScheduleThread(ctx, threadID, reason); err != nil {
			return err
		}
	}
	return nil
}
