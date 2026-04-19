package architect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type threadPlanOutcome struct {
	PlanID         string
	BacklogItemIDs []string
	ProposalIDs    []string
	Skipped        bool
}

type comparableThreadProgramState struct {
	Summary          string                                `json:"summary"`
	Objectives       []providers.ThreadProgramObjective    `json:"objectives"`
	Milestones       []providers.ThreadProgramMilestone    `json:"milestones"`
	ContinueCriteria []string                              `json:"continue_criteria"`
	StopCriteria     []string                              `json:"stop_criteria"`
	BacklogItems     []providers.ThreadProgramBacklogDraft `json:"backlog_items"`
}

func normalizeRunMode(value string) string {
	switch strings.TrimSpace(value) {
	case RunModeThreadPlan:
		return RunModeThreadPlan
	default:
		return RunModeSeed
	}
}

func normalizeTriggerKind(value string) string {
	switch strings.TrimSpace(value) {
	case "background", "thread_created", "revision_requested", "experiment_transition", "report_published", "human_override":
		return strings.TrimSpace(value)
	default:
		return "manual"
	}
}

func (s *Service) runThreadPlanMode(ctx context.Context, req RunRequest) (RunResult, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	threadIDs := make([]string, 0, limit)
	if strings.TrimSpace(req.ThreadID) != "" {
		threadIDs = append(threadIDs, strings.TrimSpace(req.ThreadID))
	} else {
		candidates, err := s.research.ListStrategicThreadCandidates(ctx, research.ListStrategicThreadCandidatesParams{
			Limit: limit,
		})
		if err != nil {
			return RunResult{}, err
		}
		for _, candidate := range candidates {
			threadIDs = append(threadIDs, candidate.ThreadID)
		}
	}

	result := RunResult{
		Processed:      len(threadIDs),
		ThreadIDs:      make([]string, 0, len(threadIDs)),
		ProposalIDs:    make([]string, 0),
		ProgramPlanIDs: make([]string, 0),
		BacklogItemIDs: make([]string, 0),
	}
	triggerKind := normalizeTriggerKind(req.TriggerKind)
	for _, threadID := range threadIDs {
		outcome, err := s.planThread(ctx, threadID, triggerKind)
		if err != nil {
			return RunResult{}, fmt.Errorf("plan thread %s: %w", threadID, err)
		}
		result.ThreadIDs = append(result.ThreadIDs, threadID)
		if outcome.PlanID != "" {
			result.PlannedThreads++
			result.ProgramPlanIDs = append(result.ProgramPlanIDs, outcome.PlanID)
		}
		result.BacklogItemIDs = append(result.BacklogItemIDs, outcome.BacklogItemIDs...)
		result.ProposalIDs = append(result.ProposalIDs, outcome.ProposalIDs...)
		result.Proposed += len(outcome.ProposalIDs)
		if outcome.Skipped {
			result.SkippedUnchanged++
		}
	}

	return result, nil
}

func (s *Service) planThread(ctx context.Context, threadID, triggerKind string) (threadPlanOutcome, error) {
	detail, err := s.research.GetThreadDetail(ctx, threadID)
	if err != nil {
		return threadPlanOutcome{}, err
	}

	proposalsForThread, err := s.research.ListThreadPlanningProposals(ctx, threadID, 100)
	if err != nil {
		return threadPlanOutcome{}, err
	}

	discoveries, err := s.research.ListThreadDiscoveryEntries(ctx, threadID, 25)
	if err != nil {
		return threadPlanOutcome{}, err
	}

	if shouldSkipThreadPlanBeforeProvider(detail, proposalsForThread, discoveries) {
		return threadPlanOutcome{Skipped: true}, nil
	}

	workingContext := ""
	if s.contexts != nil {
		if contextResult, err := s.contexts.AssembleContext(ctx, manifests.ContextRequest{
			Scope:    "thread",
			ThreadID: &threadID,
			Query:    strings.TrimSpace(detail.Thread.Title + " " + detail.Thread.Goal),
		}); err == nil {
			workingContext = contextResult.AssembledText
		}
	}

	planner := s.analyzer
	if planner == nil {
		planner = providers.NewNamedMockAnalysisProvider("architect-heuristic")
	}

	planned, err := planner.PlanThreadProgram(ctx, providers.ThreadProgramRequest{
		Thread:         detail,
		TriggerKind:    triggerKind,
		Proposals:      proposalsForThread,
		Discoveries:    discoveries,
		WorkingContext: workingContext,
	})
	if err != nil {
		return threadPlanOutcome{}, fmt.Errorf("plan thread program: %w", err)
	}

	llmRunID, err := llmtrace.Persist(ctx, s.research, architectThreadProgramPromptVersionParams(), planned.Call)
	if err != nil {
		return threadPlanOutcome{}, fmt.Errorf("persist architect thread-plan llm trace: %w", err)
	}

	outcome := threadPlanOutcome{
		BacklogItemIDs: make([]string, 0),
		ProposalIDs:    make([]string, 0),
	}

	if detail.ActiveProgram != nil {
		same, err := sameThreadProgramState(*detail.ActiveProgram, planned)
		if err != nil {
			return threadPlanOutcome{}, err
		}
		if same {
			proposalIDs, err := s.applyThreadProgramProposalRevisions(ctx, detail, proposalsForThread, detail.ActiveProgram.Items, planned.ProposalRevisions)
			if err != nil {
				return threadPlanOutcome{}, err
			}
			outcome.ProposalIDs = append(outcome.ProposalIDs, proposalIDs...)
			outcome.Skipped = len(proposalIDs) == 0
			if outcome.Skipped {
				return outcome, nil
			}
			if s.refresher != nil {
				if err := s.refresher.ScheduleThread(ctx, threadID, "architect_thread_plan_reused"); err != nil {
					return threadPlanOutcome{}, fmt.Errorf("schedule thread manifest refresh after unchanged plan actions: %w", err)
				}
			}
			return outcome, nil
		}
	}

	planParams, err := s.buildThreadProgramParams(threadID, triggerKind, llmRunID, planned)
	if err != nil {
		return threadPlanOutcome{}, err
	}
	createdPlan, backlogItems, err := s.research.CreateThreadProgramPlan(ctx, planParams)
	if err != nil {
		return threadPlanOutcome{}, err
	}
	outcome.PlanID = createdPlan.ID
	for _, item := range backlogItems {
		outcome.BacklogItemIDs = append(outcome.BacklogItemIDs, item.ID)
	}

	proposalIDs, err := s.applyThreadProgramProposalRevisions(ctx, detail, proposalsForThread, backlogItems, planned.ProposalRevisions)
	if err != nil {
		return threadPlanOutcome{}, err
	}
	outcome.ProposalIDs = append(outcome.ProposalIDs, proposalIDs...)

	if err := s.insertThreadProgramDiscoveryEntry(ctx, detail, createdPlan, backlogItems, proposalIDs); err != nil && s.logger != nil {
		s.logger.Warn("insert architect thread-program discovery entry failed", "thread_id", threadID, "error", err)
	}

	if s.refresher != nil {
		if err := s.refresher.ScheduleThread(ctx, threadID, "architect_thread_program_updated"); err != nil {
			return threadPlanOutcome{}, fmt.Errorf("schedule thread manifest refresh from architect thread plan: %w", err)
		}
	}

	return outcome, nil
}

func (s *Service) buildThreadProgramParams(threadID, triggerKind string, llmRunID *string, plan providers.ThreadProgramPlan) (research.CreateThreadProgramPlanParams, error) {
	objectivesJSON, err := json.Marshal(plan.Objectives)
	if err != nil {
		return research.CreateThreadProgramPlanParams{}, fmt.Errorf("marshal plan objectives: %w", err)
	}
	milestonesJSON, err := json.Marshal(plan.Milestones)
	if err != nil {
		return research.CreateThreadProgramPlanParams{}, fmt.Errorf("marshal plan milestones: %w", err)
	}
	continueJSON, err := json.Marshal(plan.ContinueCriteria)
	if err != nil {
		return research.CreateThreadProgramPlanParams{}, fmt.Errorf("marshal continue criteria: %w", err)
	}
	stopJSON, err := json.Marshal(plan.StopCriteria)
	if err != nil {
		return research.CreateThreadProgramPlanParams{}, fmt.Errorf("marshal stop criteria: %w", err)
	}

	items := make([]research.CreateThreadBacklogItemParams, 0, len(plan.BacklogItems))
	for _, item := range plan.BacklogItems {
		dependsOnJSON, err := json.Marshal(item.DependsOn)
		if err != nil {
			return research.CreateThreadProgramPlanParams{}, fmt.Errorf("marshal backlog dependencies: %w", err)
		}
		var sourceProposalID *string
		if strings.TrimSpace(item.SourceProposalID) != "" {
			value := strings.TrimSpace(item.SourceProposalID)
			sourceProposalID = &value
		}
		var sourceExperimentID *string
		if strings.TrimSpace(item.SourceExperimentID) != "" {
			value := strings.TrimSpace(item.SourceExperimentID)
			sourceExperimentID = &value
		}
		var sourceReportID *string
		if strings.TrimSpace(item.SourceReportID) != "" {
			value := strings.TrimSpace(item.SourceReportID)
			sourceReportID = &value
		}
		items = append(items, research.CreateThreadBacklogItemParams{
			Kind:               item.Kind,
			Title:              item.Title,
			Objective:          item.Objective,
			Rationale:          item.Rationale,
			Priority:           item.Priority,
			Status:             item.Status,
			DependsOnJSON:      dependsOnJSON,
			SourceProposalID:   sourceProposalID,
			SourceExperimentID: sourceExperimentID,
			SourceReportID:     sourceReportID,
		})
	}

	metadataJSON, err := json.Marshal(map[string]any{
		"source_workflow":         "architect",
		"mode":                    RunModeThreadPlan,
		"trigger_kind":            triggerKind,
		"backlog_item_count":      len(plan.BacklogItems),
		"proposal_revision_count": len(plan.ProposalRevisions),
	})
	if err != nil {
		return research.CreateThreadProgramPlanParams{}, fmt.Errorf("marshal thread plan metadata: %w", err)
	}

	return research.CreateThreadProgramPlanParams{
		ThreadID:             threadID,
		Summary:              plan.Summary,
		ObjectivesJSON:       objectivesJSON,
		MilestonesJSON:       milestonesJSON,
		ContinueCriteriaJSON: continueJSON,
		StopCriteriaJSON:     stopJSON,
		TriggerKind:          triggerKind,
		LLMRunID:             llmRunID,
		MetadataJSON:         metadataJSON,
		BacklogItems:         items,
	}, nil
}

func (s *Service) applyThreadProgramProposalRevisions(
	ctx context.Context,
	detail research.ThreadDetail,
	proposalsForThread []research.ThreadPlanningProposal,
	backlogItems []research.ThreadBacklogItem,
	revisions []providers.ThreadProgramProposalRevision,
) ([]string, error) {
	if len(revisions) == 0 {
		return nil, nil
	}

	byID := make(map[string]research.ThreadPlanningProposal, len(proposalsForThread))
	for _, proposal := range proposalsForThread {
		byID[proposal.ID] = proposal
	}

	createdProposalIDs := make([]string, 0, len(revisions))
	for _, revision := range revisions {
		sourceProposalID := strings.TrimSpace(revision.SourceProposalID)
		if sourceProposalID == "" {
			continue
		}
		source, ok := byID[sourceProposalID]
		if !ok {
			var err error
			source, ok, err = s.research.GetPlanningProposal(ctx, sourceProposalID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}

		child, childExists, err := s.research.FindActiveChildProposal(ctx, sourceProposalID)
		if err != nil {
			return nil, err
		}

		backlogItem := matchBacklogItemForProposal(backlogItems, sourceProposalID)
		if childExists {
			if backlogItem != nil {
				if err := s.research.UpdateThreadBacklogItem(ctx, research.UpdateThreadBacklogItemParams{
					ID:         backlogItem.ID,
					Status:     backlogItem.Status,
					ProposalID: &child.ID,
				}); err != nil {
					return nil, err
				}
			}
			if source.Status == "revision_requested" {
				if err := s.research.UpdateProposalStatus(ctx, sourceProposalID, "superseded", nil); err != nil {
					return nil, err
				}
			}
			continue
		}

		params, err := buildRevisionProposalParams(source, revision, backlogItem)
		if err != nil {
			return nil, err
		}
		proposal, created, err := s.research.CreateProposal(ctx, params)
		if err != nil {
			return nil, err
		}
		if !created {
			continue
		}
		if err := s.persistRevisionProposalSuccessCriteria(ctx, proposal.ID, source, revision); err != nil {
			return nil, err
		}

		if err := s.research.UpdateProposalStatus(ctx, sourceProposalID, "superseded", nil); err != nil {
			return nil, err
		}
		if backlogItem != nil {
			if err := s.research.UpdateThreadBacklogItem(ctx, research.UpdateThreadBacklogItemParams{
				ID:         backlogItem.ID,
				Status:     "ready",
				ProposalID: &proposal.ID,
			}); err != nil {
				return nil, err
			}
		}
		createdProposalIDs = append(createdProposalIDs, proposal.ID)
		if s.refresher != nil {
			if err := s.refresher.ScheduleProposalAndThread(ctx, proposal.ID, detail.Thread.ID, "architect_created_revision_proposal"); err != nil {
				return nil, err
			}
		}
	}

	return createdProposalIDs, nil
}

func buildRevisionProposalParams(
	source research.ThreadPlanningProposal,
	revision providers.ThreadProgramProposalRevision,
	backlogItem *research.ThreadBacklogItem,
) (research.CreateProposalParams, error) {
	executionPlanJSON := source.ExecutionPlanJSON
	if len(revision.ExecutionPhases) > 0 || len(revision.Inputs) > 0 {
		value, err := json.Marshal(map[string]any{
			"phases": revision.ExecutionPhases,
			"inputs": revision.Inputs,
		})
		if err != nil {
			return research.CreateProposalParams{}, fmt.Errorf("marshal revised execution plan: %w", err)
		}
		executionPlanJSON = value
	}

	baselinesJSON := json.RawMessage(`[]`)
	if len(revision.Baselines) > 0 {
		value, err := json.Marshal(revision.Baselines)
		if err != nil {
			return research.CreateProposalParams{}, fmt.Errorf("marshal revised baselines: %w", err)
		}
		baselinesJSON = value
	}

	evaluationPlanJSON := source.EvaluationPlanJSON
	if len(revision.EvaluationAxes) > 0 || len(revision.Deliverables) > 0 || len(revision.SuccessCriteria) > 0 {
		value, err := json.Marshal(map[string]any{
			"primary_axes":     revision.EvaluationAxes,
			"deliverables":     revision.Deliverables,
			"success_criteria": revision.SuccessCriteria,
		})
		if err != nil {
			return research.CreateProposalParams{}, fmt.Errorf("marshal revised evaluation plan: %w", err)
		}
		evaluationPlanJSON = value
	}

	computeEstimateJSON := source.ComputeEstimateJSON
	if strings.TrimSpace(revision.ComputeTier) != "" || strings.TrimSpace(revision.ExpectedRuntime) != "" || strings.TrimSpace(revision.GPUClass) != "" {
		value, err := json.Marshal(map[string]any{
			"tier":             defaultString(revision.ComputeTier, "small"),
			"expected_runtime": strings.TrimSpace(revision.ExpectedRuntime),
			"gpu_class":        normalizePersistedGPUClass(revision.GPUClass),
			"notes":            "Revised by thread-program planning.",
		})
		if err != nil {
			return research.CreateProposalParams{}, fmt.Errorf("marshal revised compute estimate: %w", err)
		}
		computeEstimateJSON = value
	}

	riskAssessmentJSON := source.RiskAssessmentJSON
	if len(revision.Risks) > 0 {
		value, err := json.Marshal(map[string]any{
			"risks": revision.Risks,
		})
		if err != nil {
			return research.CreateProposalParams{}, fmt.Errorf("marshal revised risk assessment: %w", err)
		}
		riskAssessmentJSON = value
	}

	var backlogItemID *string
	if backlogItem != nil {
		backlogItemID = &backlogItem.ID
	}
	parentProposalID := source.ID

	return research.CreateProposalParams{
		ThreadID:             source.ThreadID,
		SourceResearchItemID: defaultSourceResearchItemID(source.SourceResearchItemID),
		ParentProposalID:     &parentProposalID,
		SupersedesProposalID: &parentProposalID,
		BacklogItemID:        backlogItemID,
		RevisionNumber:       source.RevisionNumber + 1,
		RevisionReason:       defaultString(revision.RevisionReason, "Architect requested a proposal revision."),
		SkipActiveLookup:     true,
		Title:                defaultString(revision.ProposalTitle, source.Title),
		Summary:              defaultString(revision.ProposalSummary, source.Summary),
		Hypothesis:           defaultString(revision.Hypothesis, source.Hypothesis),
		ExecutionPlanJSON:    coalesceJSONBytes(executionPlanJSON, json.RawMessage(`{}`)),
		BaselinesJSON:        coalesceJSONBytes(baselinesJSON, json.RawMessage(`[]`)),
		EvaluationPlanJSON:   coalesceJSONBytes(evaluationPlanJSON, json.RawMessage(`{}`)),
		ComputeEstimateJSON:  coalesceJSONBytes(computeEstimateJSON, json.RawMessage(`{}`)),
		RiskAssessmentJSON:   coalesceJSONBytes(riskAssessmentJSON, json.RawMessage(`{}`)),
		Status:               "draft",
		CreatedBy:            "architect",
	}, nil
}

func (s *Service) insertThreadProgramDiscoveryEntry(
	ctx context.Context,
	detail research.ThreadDetail,
	plan research.ThreadProgramPlan,
	backlogItems []research.ThreadBacklogItem,
	proposalIDs []string,
) error {
	payloadJSON, err := json.Marshal(map[string]any{
		"plan_id":          plan.ID,
		"plan_revision":    plan.Revision,
		"trigger_kind":     plan.TriggerKind,
		"backlog_item_ids": collectBacklogIDs(backlogItems),
		"proposal_ids":     proposalIDs,
		"backlog_statuses": backlogStatusCounts(backlogItems),
	})
	if err != nil {
		return fmt.Errorf("marshal architect discovery payload: %w", err)
	}

	title := fmt.Sprintf("Architect updated thread program for %s", detail.Thread.Title)
	if detail.ActiveProgram == nil {
		title = fmt.Sprintf("Architect created thread program for %s", detail.Thread.Title)
	}

	threadID := detail.Thread.ID
	return s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:       &threadID,
		SourceWorkflow: "architect",
		EntryType:      "insight",
		Title:          title,
		Body:           plan.Summary,
		PayloadJSON:    payloadJSON,
	})
}

func sameThreadProgramState(current research.ThreadProgramState, planned providers.ThreadProgramPlan) (bool, error) {
	currentComparable, err := comparableStateFromCurrent(current)
	if err != nil {
		return false, err
	}
	plannedComparable := comparableStateFromPlanned(planned)
	currentJSON, err := json.Marshal(currentComparable)
	if err != nil {
		return false, fmt.Errorf("marshal current thread plan fingerprint: %w", err)
	}
	plannedJSON, err := json.Marshal(plannedComparable)
	if err != nil {
		return false, fmt.Errorf("marshal planned thread plan fingerprint: %w", err)
	}
	return bytes.Equal(currentJSON, plannedJSON), nil
}

func shouldSkipThreadPlanBeforeProvider(
	detail research.ThreadDetail,
	proposals []research.ThreadPlanningProposal,
	discoveries []research.DiscoveryEntry,
) bool {
	if detail.ActiveProgram == nil {
		return false
	}
	return !hasThreadPlanningEvidenceSincePlan(detail, proposals, discoveries, detail.ActiveProgram.Plan.CreatedAt)
}

func hasThreadPlanningEvidenceSincePlan(
	detail research.ThreadDetail,
	proposals []research.ThreadPlanningProposal,
	discoveries []research.DiscoveryEntry,
	since time.Time,
) bool {
	for _, proposal := range proposals {
		if strings.TrimSpace(proposal.Status) == "revision_requested" {
			return true
		}
	}

	if reportEvidenceAfter(detail.LatestReport, since) {
		return true
	}

	if experimentEvidenceAfter(detail.LatestExperiment, since) {
		return true
	}

	for _, discovery := range discoveries {
		if strings.EqualFold(strings.TrimSpace(discovery.SourceWorkflow), "architect") {
			continue
		}
		if discovery.CreatedAt.After(since) {
			return true
		}
	}

	return false
}

func reportEvidenceAfter(report *research.Report, since time.Time) bool {
	if report == nil || strings.TrimSpace(report.Status) != "published" {
		return false
	}
	return latestTime(since, report.CreatedAt, report.UpdatedAt).After(since)
}

func experimentEvidenceAfter(summary *research.ManifestExperimentSummary, since time.Time) bool {
	if summary == nil || !isTerminalExperimentStatus(summary.Experiment.Status) {
		return false
	}
	latest := time.Time{}
	for _, run := range summary.Runs {
		latest = latestTime(latest, run.CreatedAt, run.UpdatedAt, run.StartedAt, run.FinishedAt)
	}
	return latest.After(since)
}

func isTerminalExperimentStatus(status string) bool {
	switch strings.TrimSpace(status) {
	case "succeeded", "failed", "cancelled", "timed_out":
		return true
	default:
		return false
	}
}

func latestTime(current time.Time, values ...any) time.Time {
	latest := current
	for _, value := range values {
		switch typed := value.(type) {
		case time.Time:
			if typed.After(latest) {
				latest = typed
			}
		case *time.Time:
			if typed != nil && typed.After(latest) {
				latest = *typed
			}
		}
	}
	return latest
}

func comparableStateFromCurrent(current research.ThreadProgramState) (comparableThreadProgramState, error) {
	var objectives []providers.ThreadProgramObjective
	if len(current.Plan.ObjectivesJSON) > 0 {
		if err := json.Unmarshal(current.Plan.ObjectivesJSON, &objectives); err != nil {
			return comparableThreadProgramState{}, fmt.Errorf("decode current objectives: %w", err)
		}
	}
	var milestones []providers.ThreadProgramMilestone
	if len(current.Plan.MilestonesJSON) > 0 {
		if err := json.Unmarshal(current.Plan.MilestonesJSON, &milestones); err != nil {
			return comparableThreadProgramState{}, fmt.Errorf("decode current milestones: %w", err)
		}
	}
	var continueCriteria []string
	if len(current.Plan.ContinueCriteriaJSON) > 0 {
		if err := json.Unmarshal(current.Plan.ContinueCriteriaJSON, &continueCriteria); err != nil {
			return comparableThreadProgramState{}, fmt.Errorf("decode current continue criteria: %w", err)
		}
	}
	var stopCriteria []string
	if len(current.Plan.StopCriteriaJSON) > 0 {
		if err := json.Unmarshal(current.Plan.StopCriteriaJSON, &stopCriteria); err != nil {
			return comparableThreadProgramState{}, fmt.Errorf("decode current stop criteria: %w", err)
		}
	}

	backlog := make([]providers.ThreadProgramBacklogDraft, 0, len(current.Items))
	for _, item := range current.Items {
		var dependsOn []string
		if len(item.DependsOnJSON) > 0 {
			if err := json.Unmarshal(item.DependsOnJSON, &dependsOn); err != nil {
				return comparableThreadProgramState{}, fmt.Errorf("decode current backlog dependencies: %w", err)
			}
		}
		backlog = append(backlog, providers.ThreadProgramBacklogDraft{
			Kind:               item.Kind,
			Title:              item.Title,
			Objective:          item.Objective,
			Rationale:          item.Rationale,
			Priority:           item.Priority,
			Status:             item.Status,
			DependsOn:          dependsOn,
			SourceProposalID:   derefString(item.SourceProposalID),
			SourceExperimentID: derefString(item.SourceExperimentID),
			SourceReportID:     derefString(item.SourceReportID),
		})
	}

	comparable := comparableThreadProgramState{
		Summary:          strings.TrimSpace(current.Plan.Summary),
		Objectives:       objectives,
		Milestones:       milestones,
		ContinueCriteria: continueCriteria,
		StopCriteria:     stopCriteria,
		BacklogItems:     backlog,
	}
	sortComparableThreadProgramState(&comparable)
	return comparable, nil
}

func comparableStateFromPlanned(planned providers.ThreadProgramPlan) comparableThreadProgramState {
	comparable := comparableThreadProgramState{
		Summary:          planned.Summary,
		Objectives:       append([]providers.ThreadProgramObjective(nil), planned.Objectives...),
		Milestones:       append([]providers.ThreadProgramMilestone(nil), planned.Milestones...),
		ContinueCriteria: append([]string(nil), planned.ContinueCriteria...),
		StopCriteria:     append([]string(nil), planned.StopCriteria...),
		BacklogItems:     append([]providers.ThreadProgramBacklogDraft(nil), planned.BacklogItems...),
	}
	sortComparableThreadProgramState(&comparable)
	return comparable
}

func sortComparableThreadProgramState(state *comparableThreadProgramState) {
	sort.SliceStable(state.Objectives, func(i, j int) bool {
		return state.Objectives[i].Title < state.Objectives[j].Title
	})
	sort.SliceStable(state.Milestones, func(i, j int) bool {
		if state.Milestones[i].Title == state.Milestones[j].Title {
			return state.Milestones[i].Status < state.Milestones[j].Status
		}
		return state.Milestones[i].Title < state.Milestones[j].Title
	})
	sort.Strings(state.ContinueCriteria)
	sort.Strings(state.StopCriteria)
	for i := range state.BacklogItems {
		sort.Strings(state.BacklogItems[i].DependsOn)
	}
	sort.SliceStable(state.BacklogItems, func(i, j int) bool {
		if state.BacklogItems[i].Priority != state.BacklogItems[j].Priority {
			return state.BacklogItems[i].Priority > state.BacklogItems[j].Priority
		}
		if state.BacklogItems[i].Title != state.BacklogItems[j].Title {
			return state.BacklogItems[i].Title < state.BacklogItems[j].Title
		}
		if state.BacklogItems[i].Kind != state.BacklogItems[j].Kind {
			return state.BacklogItems[i].Kind < state.BacklogItems[j].Kind
		}
		if state.BacklogItems[i].SourceProposalID != state.BacklogItems[j].SourceProposalID {
			return state.BacklogItems[i].SourceProposalID < state.BacklogItems[j].SourceProposalID
		}
		if state.BacklogItems[i].SourceExperimentID != state.BacklogItems[j].SourceExperimentID {
			return state.BacklogItems[i].SourceExperimentID < state.BacklogItems[j].SourceExperimentID
		}
		return state.BacklogItems[i].SourceReportID < state.BacklogItems[j].SourceReportID
	})
}

func matchBacklogItemForProposal(items []research.ThreadBacklogItem, sourceProposalID string) *research.ThreadBacklogItem {
	for i := range items {
		if items[i].SourceProposalID != nil && *items[i].SourceProposalID == sourceProposalID {
			return &items[i]
		}
	}
	return nil
}

func collectBacklogIDs(items []research.ThreadBacklogItem) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.ID)
	}
	return out
}

func backlogStatusCounts(items []research.ThreadBacklogItem) map[string]int {
	counts := make(map[string]int, len(items))
	for _, item := range items {
		counts[item.Status]++
	}
	return counts
}

func defaultSourceResearchItemID(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func coalesceJSONBytes(value, fallback json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(value)) == 0 {
		return fallback
	}
	return value
}

func architectThreadProgramPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(architectThreadProgramOutputSchema())
	return research.EnsurePromptVersionParams{
		Name:             "architect-thread-program-plan",
		Role:             "architect",
		Version:          "v1",
		Template:         "Produce a durable thread program revision, backlog, and any required proposal revisions for an existing research thread.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func defaultString(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	return fallback
}

func architectThreadProgramOutputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary":            map[string]any{"type": "string"},
			"objectives":         map[string]any{"type": "array"},
			"milestones":         map[string]any{"type": "array"},
			"continue_criteria":  map[string]any{"type": "array"},
			"stop_criteria":      map[string]any{"type": "array"},
			"backlog_items":      map[string]any{"type": "array"},
			"proposal_revisions": map[string]any{"type": "array"},
		},
	}
}
