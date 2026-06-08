package engineer2

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

func (s *Supervisor) handlePostRun(ctx context.Context, session *Session, input PostRunInput) (bool, error) {
	if session.IsClosed() {
		return true, nil
	}
	session.setAwaitingFullRun(false)

	iteration, err := postRunIteration(ctx, session, input.IterationNumber)
	if err != nil {
		return false, err
	}
	reviewedSHA := strings.TrimSpace(input.GitSHA)
	if reviewedSHA == "" && iteration.ReadyGitSHA != nil {
		reviewedSHA = strings.TrimSpace(*iteration.ReadyGitSHA)
	}
	if reviewedSHA == "" {
		return false, fmt.Errorf("post-run critic requires reviewed git sha")
	}

	reviewRun, err := session.store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind: "critic_review",
		TargetKind:   "experiment_run",
		TargetID:     stringPtr(input.RunID),
		InputPayloadJSON: mustJSON(map[string]any{
			"review_stage":        "post_run",
			"experiment_id":       session.ExperimentID,
			"experiment_run_id":   input.RunID,
			"engineer_session_id": session.ID,
			"iteration_id":        iteration.ID,
			"iteration_number":    iteration.IterationNumber,
			"provider":            input.ProviderName,
			"provider_run_id":     input.ProviderRunID,
			"status":              input.Status,
		}),
	})
	if err != nil {
		return false, fmt.Errorf("create post-run critic workflow run: %w", err)
	}
	if err := session.store.StartWorkflowRun(ctx, reviewRun.ID); err != nil {
		return false, fmt.Errorf("start post-run critic workflow run: %w", err)
	}

	reviewReq, err := s.buildPostRunCriticReviewRequest(ctx, session, iteration, input, reviewedSHA, reviewRun.ID)
	if err != nil {
		_ = session.store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
			ID:           reviewRun.ID,
			Status:       "failed",
			Error:        err.Error(),
			FailureStage: "post_run_critic_request_build",
		})
		return false, fmt.Errorf("build post-run critic review request: %w", err)
	}

	session.recordAudit(ctx, "critic_post_run_started", map[string]any{
		"engineer_session_id": session.ID,
		"iteration_id":        iteration.ID,
		"experiment_run_id":   input.RunID,
		"workflow_run_id":     reviewRun.ID,
	})

	review, err := s.deps.Critic.ReviewIteration(ctx, reviewReq)
	if err != nil {
		_ = session.store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
			ID:           reviewRun.ID,
			Status:       "failed",
			Error:        err.Error(),
			FailureStage: "post_run_critic_review",
		})
		return false, fmt.Errorf("run post-run critic review: %w", err)
	}

	if err := session.store.CompleteWorkflowRun(ctx, research.CompleteWorkflowRunParams{
		ID:                reviewRun.ID,
		Status:            "succeeded",
		OutputPayloadJSON: mustJSON(map[string]any{"review_id": review.ReviewID, "verdict": review.Verdict, "confidence": review.Confidence}),
	}); err != nil {
		return false, fmt.Errorf("complete post-run critic workflow run: %w", err)
	}

	session.recordAudit(ctx, "critic_post_run_verdict_recorded", map[string]any{
		"engineer_session_id": session.ID,
		"iteration_id":        iteration.ID,
		"experiment_run_id":   input.RunID,
		"review_id":           review.ReviewID,
		"reviewed_git_sha":    reviewedSHA,
		"verdict":             review.Verdict,
		"confidence":          review.Confidence,
	})

	return s.routePostRunCriticVerdict(ctx, session, input, iteration, review)
}

func (s *Supervisor) buildPostRunCriticReviewRequest(ctx context.Context, session *Session, iteration research.EngineerIteration, input PostRunInput, reviewedSHA, workflowRunID string) (critic.ReviewRequest, error) {
	sessionCtx, ok, err := session.store.GetEngineerSessionContext(ctx, session.ID)
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("get engineer session context: %w", err)
	}
	if !ok {
		return critic.ReviewRequest{}, fmt.Errorf("engineer session context not found for %s", session.ID)
	}

	workspaceRoot := session.Workspace.Layout.Root
	if sessionCtx.WorkspacePath != nil && strings.TrimSpace(*sessionCtx.WorkspacePath) != "" {
		workspaceRoot = strings.TrimSpace(*sessionCtx.WorkspacePath)
	}
	gitRoot := session.Workspace.GitRoot
	if sessionCtx.WorkspaceGitRoot != nil && strings.TrimSpace(*sessionCtx.WorkspaceGitRoot) != "" {
		gitRoot = strings.TrimSpace(*sessionCtx.WorkspaceGitRoot)
	}

	agentsBody, err := os.ReadFile(session.Workspace.Layout.AgentsFile)
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("read AGENTS.md: %w", err)
	}
	snapshotView, err := s.deps.Workspace.ExportSnapshot(ctx, strings.TrimSpace(s.deps.ResearchRoot), workspaceRoot, workspace.SnapshotOptions{})
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("export workspace snapshot: %w", err)
	}
	diff, err := s.deps.Git.BuildReviewDiff(ctx, gitRoot, iteration.IterationNumber, reviewedSHA)
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("build git diff: %w", err)
	}
	priorVerdictJSON, err := buildPriorVerdictJSON(ctx, session.store, session.ID)
	if err != nil {
		return critic.ReviewRequest{}, err
	}

	snapshot := ReadySnapshot{
		SessionID:       session.ID,
		IterationID:     iteration.ID,
		IterationNumber: iteration.IterationNumber,
		GitSHA:          reviewedSHA,
		Summary:         input.Summary,
	}
	return critic.ReviewRequest{
		IterationID:      iteration.ID,
		ExperimentID:     session.ExperimentID,
		ProposalID:       session.ProposalID,
		ThreadID:         session.ThreadID,
		WorkflowRunID:    stringPtr(workflowRunID),
		ReviewedGitSHA:   reviewedSHA,
		ReviewStage:      "post_run",
		ProposalTitle:    strings.TrimSpace(sessionCtx.ProposalTitle),
		Hypothesis:       strings.TrimSpace(sessionCtx.Hypothesis),
		SuccessCriteria:  sessionCtx.SuccessCriteriaJSON,
		AGENTSMDBody:     string(agentsBody),
		GitDiff:          strings.TrimSpace(diff),
		CurrentFileTree:  formatSnapshotTree(snapshotView),
		KeyFiles:         snapshotFilesMap(snapshotView),
		OutputsSummary:   buildPostRunOutputsSummary(input, snapshotView),
		PriorVerdictJSON: priorVerdictJSON,
		WorkingContext:   buildPostRunWorkingContext(sessionCtx, session, snapshot, input, workspaceRoot, gitRoot),
	}, nil
}

func (s *Supervisor) routePostRunCriticVerdict(ctx context.Context, session *Session, input PostRunInput, iteration research.EngineerIteration, review critic.ReviewResult) (bool, error) {
	switch review.Verdict {
	case "revise":
		feedback := buildPostRunResumeFeedback(input, review)
		next, err := session.Resume(ctx, ResumeInput{
			Feedback: feedback,
			Mode:     "build",
		})
		if err != nil {
			return false, fmt.Errorf("resume engineer iteration after post-run critique: %w", err)
		}
		session.recordAudit(ctx, "engineer_iteration_resumed_post_run", map[string]any{
			"engineer_session_id": session.ID,
			"from_iteration_id":   iteration.ID,
			"to_iteration_id":     next.ID,
			"review_id":           review.ReviewID,
			"experiment_run_id":   input.RunID,
			"verdict":             review.Verdict,
		})
		return s.checkBudget(ctx, session)
	case "block":
		return true, s.killSession(session, "blocked:critic_block")
	case "escalate_to_architect":
		return true, s.killSession(session, "architect_revision:critic_escalated")
	case "conclusive":
		return true, s.killSession(session, "completed:conclusive")
	case "launch_full":
		session.recordAudit(ctx, "critic_post_run_launch_full_normalized", map[string]any{
			"engineer_session_id": session.ID,
			"iteration_id":        iteration.ID,
			"review_id":           review.ReviewID,
			"experiment_run_id":   input.RunID,
		})
		return true, s.killSession(session, "completed:conclusive_post_run_launch_full")
	default:
		return false, fmt.Errorf("unsupported post-run critic verdict %q", review.Verdict)
	}
}

func postRunIteration(ctx context.Context, session *Session, iterationNumber int) (research.EngineerIteration, error) {
	if iterationNumber <= 0 {
		return research.EngineerIteration{}, fmt.Errorf("post-run critic requires iteration number")
	}
	iterations, err := session.store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		return research.EngineerIteration{}, err
	}
	for _, iteration := range iterations {
		if iteration.IterationNumber == iterationNumber {
			return iteration, nil
		}
	}
	return research.EngineerIteration{}, fmt.Errorf("engineer iteration %d not found for session %s", iterationNumber, session.ID)
}

func buildPostRunOutputsSummary(input PostRunInput, ws workspace.Snapshot) string {
	var builder strings.Builder
	builder.WriteString("Full provider run completed.\n")
	builder.WriteString(fmt.Sprintf("Run id: %s\n", input.RunID))
	builder.WriteString(fmt.Sprintf("Provider: %s\n", input.ProviderName))
	builder.WriteString(fmt.Sprintf("Provider run id: %s\n", input.ProviderRunID))
	builder.WriteString(fmt.Sprintf("Status: %s\n", input.Status))
	builder.WriteString(fmt.Sprintf("Cost cents: %d\n", input.CostCents))
	if strings.TrimSpace(input.FailureSummary) != "" {
		builder.WriteString("Failure summary:\n")
		builder.WriteString(strings.TrimSpace(input.FailureSummary))
		builder.WriteString("\n")
	}
	if len(input.MetricsJSON) > 0 {
		builder.WriteString("Metrics JSON:\n")
		builder.WriteString(truncate(string(input.MetricsJSON), 8192))
		builder.WriteString("\n")
	}
	if len(input.LogPayloadJSON) > 0 && string(input.LogPayloadJSON) != "{}" {
		builder.WriteString("Provider log payload JSON:\n")
		builder.WriteString(truncate(string(input.LogPayloadJSON), 8192))
		builder.WriteString("\n")
	}
	for _, file := range ws.Files {
		if !strings.HasPrefix(file.Path, "outputs/") {
			continue
		}
		builder.WriteString("\nOutput excerpt: ")
		builder.WriteString(file.Path)
		if file.Truncated {
			builder.WriteString(" (truncated)")
		}
		builder.WriteString("\n")
		builder.WriteString(strings.TrimSpace(file.Excerpt))
		builder.WriteString("\n")
	}
	return strings.TrimSpace(builder.String())
}

func buildPostRunWorkingContext(sessionCtx research.EngineerSessionContext, session *Session, snapshot ReadySnapshot, input PostRunInput, workspaceRoot, gitRoot string) string {
	base := buildWorkingContext(sessionCtx, session, snapshot, workspaceRoot, gitRoot)
	lines := []string{
		base,
		fmt.Sprintf("Review stage: post_run"),
		fmt.Sprintf("Full run id: %s", input.RunID),
		fmt.Sprintf("Full run status: %s", input.Status),
		fmt.Sprintf("Full run git sha: %s", input.GitSHA),
	}
	if strings.TrimSpace(input.FailureClass) != "" {
		lines = append(lines, "Failure class: "+strings.TrimSpace(input.FailureClass))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func buildPostRunResumeFeedback(input PostRunInput, review critic.ReviewResult) string {
	var builder strings.Builder
	builder.WriteString("Post-run Critic verdict: revise\n")
	builder.WriteString(fmt.Sprintf("Full run status: %s\n", input.Status))
	builder.WriteString(fmt.Sprintf("Full run id: %s\n", input.RunID))
	builder.WriteString(fmt.Sprintf("Cost cents: %d\n", input.CostCents))
	if len(input.MetricsJSON) > 0 {
		builder.WriteString("\nMetrics JSON:\n")
		builder.WriteString(truncate(string(input.MetricsJSON), 8192))
		builder.WriteString("\n")
	}
	if strings.TrimSpace(input.FailureSummary) != "" {
		builder.WriteString("\nFailure summary:\n")
		builder.WriteString(strings.TrimSpace(input.FailureSummary))
		builder.WriteString("\n")
	}
	builder.WriteString("\n")
	builder.WriteString(buildCriticResumeFeedback(review))
	return strings.TrimSpace(builder.String())
}
