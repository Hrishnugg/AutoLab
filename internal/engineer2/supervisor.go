package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type EventStream interface {
	Next() bool
	Current() opencode.Event
	Err() error
	Close() error
}

type EventSubscriber interface {
	Subscribe(ctx context.Context, directory string) (EventStream, error)
}

type EventIngestor interface {
	Handle(ctx context.Context, event opencode.Event, ref opencode.IterationRef) error
}

type CriticReviewer interface {
	ReviewIteration(ctx context.Context, req critic.ReviewRequest) (critic.ReviewResult, error)
}

type LaunchFullRequest struct {
	SessionID        string                 `json:"session_id"`
	ExperimentID     string                 `json:"experiment_id"`
	ProposalID       string                 `json:"proposal_id"`
	ThreadID         string                 `json:"thread_id"`
	AuthoringRunID   string                 `json:"authoring_run_id"`
	WorkspaceRoot    string                 `json:"workspace_root"`
	IterationID      string                 `json:"iteration_id"`
	IterationNumber  int                    `json:"iteration_number"`
	ReviewedGitSHA   string                 `json:"reviewed_git_sha"`
	ReviewID         string                 `json:"review_id"`
	Verdict          string                 `json:"verdict"`
	Summary          string                 `json:"summary"`
	Confidence       float64                `json:"confidence"`
	NextSteps        []string               `json:"next_steps"`
	FlaggedIssues    []map[string]any       `json:"flagged_issues"`
	ReadySummary     string                 `json:"ready_summary"`
	WorkflowRunID    string                 `json:"workflow_run_id"`
	AdditionalFields map[string]interface{} `json:"additional_fields,omitempty"`
}

type LaunchFullHandler interface {
	HandleLaunchFull(ctx context.Context, req LaunchFullRequest) error
}

type SupervisorDependencies struct {
	Logger             *slog.Logger
	Subscriber         EventSubscriber
	Ingest             EventIngestor
	Critic             CriticReviewer
	Workspace          WorkspaceRuntime
	Git                GitDiffBuilder
	LaunchFull         LaunchFullHandler
	ResearchRoot       string
	DiskSampleInterval time.Duration
}

type Supervisor struct {
	logger *slog.Logger
	deps   SupervisorDependencies
}

func NewSupervisor(logger *slog.Logger, deps SupervisorDependencies) *Supervisor {
	if logger == nil {
		logger = slog.Default()
	}
	if deps.Logger == nil {
		deps.Logger = logger
	}
	if deps.Workspace == nil {
		deps.Workspace = defaultWorkspaceRuntime{}
	}
	if deps.Git == nil {
		deps.Git = newLocalGitDiffBuilder("git")
	}
	if deps.DiskSampleInterval <= 0 {
		deps.DiskSampleInterval = 15 * time.Second
	}
	return &Supervisor{
		logger: logger,
		deps:   deps,
	}
}

func (s *Supervisor) Run(ctx context.Context, session *Session) error {
	if s == nil {
		return fmt.Errorf("engineer2 supervisor is nil")
	}
	if session == nil {
		return fmt.Errorf("engineer2 supervisor requires a session")
	}
	if err := s.validateDependencies(); err != nil {
		return err
	}
	session.attachPostRunChannel(4)

	stream, err := s.deps.Subscriber.Subscribe(ctx, session.Workspace.Layout.Root)
	if err != nil {
		return fmt.Errorf("subscribe opencode events: %w", err)
	}
	defer stream.Close()

	if err := session.RefreshUsageState(ctx); err != nil {
		return s.failSession(err, session)
	}
	if terminal, err := s.sampleDiskAndCheckBudget(ctx, session); err != nil {
		return s.failSession(err, session)
	} else if terminal {
		return nil
	}

	eventCh := make(chan opencode.Event, 256)
	streamErrCh := make(chan error, 1)
	go func() {
		defer close(eventCh)
		for stream.Next() {
			event := stream.Current()
			select {
			case eventCh <- event:
			case <-ctx.Done():
				streamErrCh <- ctx.Err()
				return
			}
		}
		streamErrCh <- stream.Err()
	}()

	promptErrCh := make(chan error, 1)
	go func() {
		promptErrCh <- session.DispatchPendingPrompt(ctx)
	}()

	diskTicker := time.NewTicker(s.deps.DiskSampleInterval)
	defer diskTicker.Stop()

	signalCh := session.Signals()
	postRunCh := session.postRuns()
	for {
		select {
		case <-ctx.Done():
			if session.IsClosed() {
				return nil
			}
			return s.killSession(session, "killed:context_cancelled")
		case promptErr := <-promptErrCh:
			promptErrCh = nil
			if promptErr != nil {
				return s.failSession(promptErr, session)
			}
		case streamErr := <-streamErrCh:
			if ctx.Err() != nil || session.IsClosed() {
				return nil
			}
			if streamErr != nil {
				return s.failSession(fmt.Errorf("opencode stream error: %w", streamErr), session)
			}
			return s.failSession(fmt.Errorf("opencode stream ended unexpectedly"), session)
		case event, ok := <-eventCh:
			if !ok {
				eventCh = nil
				continue
			}
			terminal, err := s.handleEvent(ctx, session, event)
			if err != nil {
				return s.failSession(err, session)
			}
			if terminal {
				return nil
			}
		case sig, ok := <-signalCh:
			if !ok {
				if session.IsClosed() {
					return nil
				}
				return s.failSession(fmt.Errorf("engineer signal channel closed unexpectedly"), session)
			}
			terminal, err := s.handleSignal(ctx, session, sig)
			if err != nil {
				return s.failSession(err, session)
			}
			if terminal {
				return nil
			}
		case postRun, ok := <-postRunCh:
			if !ok {
				postRunCh = nil
				continue
			}
			terminal, err := s.handlePostRun(ctx, session, postRun)
			if err != nil {
				return s.failSession(err, session)
			}
			if terminal {
				return nil
			}
		case <-diskTicker.C:
			terminal, err := s.sampleDiskAndCheckBudget(ctx, session)
			if err != nil {
				return s.failSession(err, session)
			}
			if terminal {
				return nil
			}
		}
	}
}

func (s *Supervisor) validateDependencies() error {
	switch {
	case s.deps.Subscriber == nil:
		return fmt.Errorf("engineer2 supervisor requires an event subscriber")
	case s.deps.Ingest == nil:
		return fmt.Errorf("engineer2 supervisor requires an ingest dependency")
	case s.deps.Critic == nil:
		return fmt.Errorf("engineer2 supervisor requires a critic dependency")
	case strings.TrimSpace(s.deps.ResearchRoot) == "":
		return fmt.Errorf("engineer2 supervisor requires a research root")
	default:
		return nil
	}
}

func (s *Supervisor) handleEvent(ctx context.Context, session *Session, event opencode.Event) (bool, error) {
	if session.IsClosed() {
		return true, nil
	}

	ref, err := session.IterationRef(ctx)
	if err != nil {
		return false, fmt.Errorf("resolve iteration ref: %w", err)
	}
	if err := s.deps.Ingest.Handle(ctx, event, ref); err != nil {
		return false, fmt.Errorf("ingest opencode event %s: %w", strings.TrimSpace(event.Type), err)
	}
	if messageErr := assistantMessageError(event, ref.OpencodeSessionID); messageErr != "" {
		return false, fmt.Errorf("opencode assistant error: %s", messageErr)
	}

	if event.Type == "session.idle" {
		if err := session.RefreshUsageState(ctx); err != nil {
			return false, err
		}
		return s.checkBudget(ctx, session)
	}
	return false, nil
}

func (s *Supervisor) handleSignal(ctx context.Context, session *Session, sig mcpserver.Signal) (bool, error) {
	switch sig.Type {
	case mcpserver.SignalReadyForReview:
		return s.handleReadyForReview(ctx, session, sig)
	case mcpserver.SignalBlocked:
		session.recordAudit(ctx, "engineer_signal_blocked", map[string]any{
			"engineer_session_id": session.ID,
			"reason":              strings.TrimSpace(sig.Reason),
		})
		return true, s.killSession(session, "blocked:"+strings.TrimSpace(sig.Reason))
	case mcpserver.SignalRequestArchitectReview:
		session.recordAudit(ctx, "engineer_signal_architect_revision", map[string]any{
			"engineer_session_id": session.ID,
			"reason":              strings.TrimSpace(sig.Reason),
		})
		return true, s.killSession(session, "architect_revision:"+strings.TrimSpace(sig.Reason))
	default:
		return false, nil
	}
}

func (s *Supervisor) handleReadyForReview(ctx context.Context, session *Session, sig mcpserver.Signal) (bool, error) {
	current, err := session.CurrentIteration(ctx)
	if err != nil {
		return false, err
	}
	if current.Status != "authoring" {
		if s.logger != nil {
			s.logger.Warn("ignoring ready_for_review signal for non-authoring iteration",
				"engineer_session_id", session.ID,
				"iteration_id", current.ID,
				"status", current.Status,
			)
		}
		return false, nil
	}

	snapshot, err := session.SnapshotReady(ctx, sig.Summary)
	if err != nil {
		return false, fmt.Errorf("snapshot ready iteration: %w", err)
	}

	reviewRun, err := session.store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind: "critic_review",
		TargetKind:   "experiment",
		TargetID:     stringPtr(session.ExperimentID),
		InputPayloadJSON: mustJSON(map[string]any{
			"engineer_session_id": session.ID,
			"iteration_id":        snapshot.IterationID,
			"iteration_number":    snapshot.IterationNumber,
			"reviewed_git_sha":    snapshot.GitSHA,
			"ready_summary":       snapshot.Summary,
		}),
	})
	if err != nil {
		return false, fmt.Errorf("create critic workflow run: %w", err)
	}
	if err := session.store.StartWorkflowRun(ctx, reviewRun.ID); err != nil {
		return false, fmt.Errorf("start critic workflow run: %w", err)
	}

	reviewReq, err := s.buildCriticReviewRequest(ctx, session, snapshot, reviewRun.ID)
	if err != nil {
		_ = session.store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
			ID:           reviewRun.ID,
			Status:       "failed",
			Error:        err.Error(),
			FailureStage: "critic_request_build",
		})
		return false, fmt.Errorf("build critic review request: %w", err)
	}

	review, err := s.deps.Critic.ReviewIteration(ctx, reviewReq)
	if err != nil {
		_ = session.store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
			ID:           reviewRun.ID,
			Status:       "failed",
			Error:        err.Error(),
			FailureStage: "critic_review",
		})
		return false, fmt.Errorf("run critic review: %w", err)
	}

	if err := session.store.CompleteWorkflowRun(ctx, research.CompleteWorkflowRunParams{
		ID:     reviewRun.ID,
		Status: "succeeded",
		OutputPayloadJSON: mustJSON(map[string]any{
			"review_id":         review.ReviewID,
			"verdict":           review.Verdict,
			"confidence":        review.Confidence,
			"summary":           review.Summary,
			"suggested_actions": review.NextSteps,
		}),
	}); err != nil {
		return false, fmt.Errorf("complete critic workflow run: %w", err)
	}

	session.recordAudit(ctx, "critic_verdict_recorded", map[string]any{
		"engineer_session_id": session.ID,
		"iteration_id":        snapshot.IterationID,
		"iteration_number":    snapshot.IterationNumber,
		"review_id":           review.ReviewID,
		"reviewed_git_sha":    snapshot.GitSHA,
		"verdict":             review.Verdict,
		"confidence":          review.Confidence,
	})

	return s.routeCriticVerdict(ctx, session, snapshot, reviewRun.ID, review)
}

func (s *Supervisor) routeCriticVerdict(ctx context.Context, session *Session, snapshot ReadySnapshot, workflowRunID string, review critic.ReviewResult) (bool, error) {
	switch review.Verdict {
	case "revise":
		feedback := buildCriticResumeFeedback(review)
		iteration, err := session.Resume(ctx, ResumeInput{
			Feedback: feedback,
			Mode:     "build",
		})
		if err != nil {
			return false, fmt.Errorf("resume engineer iteration after critique: %w", err)
		}
		session.recordAudit(ctx, "engineer_iteration_resumed", map[string]any{
			"engineer_session_id": session.ID,
			"from_iteration_id":   snapshot.IterationID,
			"to_iteration_id":     iteration.ID,
			"review_id":           review.ReviewID,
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
		if s.deps.LaunchFull != nil {
			if err := s.deps.LaunchFull.HandleLaunchFull(ctx, buildLaunchFullRequest(session, snapshot, workflowRunID, review)); err != nil {
				return false, fmt.Errorf("launch_full handoff: %w", err)
			}
		}
		session.setAwaitingFullRun(true)
		session.recordAudit(ctx, "engineer_launch_full_handoff", map[string]any{
			"engineer_session_id": session.ID,
			"iteration_id":        snapshot.IterationID,
			"iteration_number":    snapshot.IterationNumber,
			"review_id":           review.ReviewID,
			"reviewed_git_sha":    snapshot.GitSHA,
		})
		return false, nil
	default:
		return false, fmt.Errorf("unsupported critic verdict %q", review.Verdict)
	}
}

func (s *Supervisor) sampleDiskAndCheckBudget(ctx context.Context, session *Session) (bool, error) {
	usage, err := s.deps.Workspace.ComputeDiskUsage(ctx, session.Workspace.Layout.Root)
	if err != nil {
		return false, fmt.Errorf("compute workspace disk usage: %w", err)
	}
	if err := session.ObserveDiskBytes(ctx, usage.TotalBytes); err != nil {
		return false, fmt.Errorf("persist workspace disk usage: %w", err)
	}
	return s.checkBudget(ctx, session)
}

func (s *Supervisor) checkBudget(ctx context.Context, session *Session) (bool, error) {
	budget := session.Budget
	if session.AwaitingFullRun() {
		budget.WallClock = 0
	}
	if breach := Check(budget, session.BudgetSnapshot()); breach != nil {
		session.recordAudit(ctx, "engineer_budget_breached", map[string]any{
			"engineer_session_id": session.ID,
			"reason":              breach.Reason,
			"terminal_status":     breach.TerminalStatus,
		})
		return true, s.killSession(session, budgetTerminationReason(breach))
	}
	return false, nil
}

func (s *Supervisor) failSession(cause error, session *Session) error {
	if session == nil || session.IsClosed() {
		return cause
	}
	if err := s.killSession(session, "killed:supervisor_error"); err != nil {
		return fmt.Errorf("%w (kill session: %v)", cause, err)
	}
	return cause
}

func (s *Supervisor) killSession(session *Session, reason string) error {
	killCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return session.Kill(killCtx, reason)
}

func budgetTerminationReason(breach *BudgetBreach) string {
	if breach == nil {
		return "killed:budget_check_failed"
	}
	if breach.TerminalStatus == "timeout" {
		return "timeout:" + strings.TrimSpace(breach.Reason)
	}
	return "budget_" + strings.TrimSpace(breach.Reason)
}

func buildCriticResumeFeedback(review critic.ReviewResult) string {
	var builder strings.Builder

	builder.WriteString("Critic verdict: revise\n")
	builder.WriteString(fmt.Sprintf("Confidence: %.2f\n\n", review.Confidence))
	builder.WriteString(strings.TrimSpace(review.Summary))

	if len(review.NextSteps) > 0 {
		builder.WriteString("\n\nNext steps:\n")
		for _, step := range review.NextSteps {
			step = strings.TrimSpace(step)
			if step == "" {
				continue
			}
			builder.WriteString("- ")
			builder.WriteString(step)
			builder.WriteByte('\n')
		}
	}

	for _, issue := range review.FlaggedIssues {
		payload := map[string]any{
			"severity": issue.Severity,
			"category": issue.Category,
			"message":  issue.Message,
		}
		if strings.TrimSpace(issue.File) != "" {
			payload["file"] = issue.File
		}
		if issue.Line > 0 {
			payload["line"] = issue.Line
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		builder.WriteString("\nIssue: ")
		builder.Write(raw)
	}

	return strings.TrimSpace(builder.String())
}

func buildLaunchFullRequest(session *Session, snapshot ReadySnapshot, workflowRunID string, review critic.ReviewResult) LaunchFullRequest {
	return LaunchFullRequest{
		SessionID:       session.ID,
		ExperimentID:    session.ExperimentID,
		ProposalID:      session.ProposalID,
		ThreadID:        session.ThreadID,
		AuthoringRunID:  session.ExperimentRunID,
		WorkspaceRoot:   session.Workspace.Layout.Root,
		IterationID:     snapshot.IterationID,
		IterationNumber: snapshot.IterationNumber,
		ReviewedGitSHA:  snapshot.GitSHA,
		ReviewID:        review.ReviewID,
		Verdict:         review.Verdict,
		Summary:         review.Summary,
		Confidence:      review.Confidence,
		NextSteps:       append([]string(nil), review.NextSteps...),
		FlaggedIssues:   critiqueIssuesToMaps(review),
		ReadySummary:    snapshot.Summary,
		WorkflowRunID:   workflowRunID,
	}
}

func critiqueIssuesToMaps(review critic.ReviewResult) []map[string]any {
	out := make([]map[string]any, 0, len(review.FlaggedIssues))
	for _, issue := range review.FlaggedIssues {
		item := map[string]any{
			"severity": issue.Severity,
			"category": issue.Category,
			"message":  issue.Message,
		}
		if strings.TrimSpace(issue.File) != "" {
			item["file"] = issue.File
		}
		if issue.Line > 0 {
			item["line"] = issue.Line
		}
		out = append(out, item)
	}
	return out
}

type assistantMessageErrorPayload struct {
	Info struct {
		Role      string `json:"role"`
		SessionID string `json:"sessionID"`
		Error     *struct {
			Name    string `json:"name"`
			Message string `json:"message"`
			Data    struct {
				Message string `json:"message"`
			} `json:"data"`
		} `json:"error"`
	} `json:"info"`
}

func assistantMessageError(event opencode.Event, sessionID string) string {
	if strings.TrimSpace(event.Type) != "message.updated" {
		return ""
	}

	var payload assistantMessageErrorPayload
	if err := json.Unmarshal(event.Properties, &payload); err != nil {
		return ""
	}
	if !strings.EqualFold(payload.Info.Role, "assistant") {
		return ""
	}
	if strings.TrimSpace(payload.Info.SessionID) != strings.TrimSpace(sessionID) {
		return ""
	}
	if payload.Info.Error == nil {
		return ""
	}
	if msg := strings.TrimSpace(payload.Info.Error.Data.Message); msg != "" {
		return msg
	}
	if msg := strings.TrimSpace(payload.Info.Error.Message); msg != "" {
		return msg
	}
	return strings.TrimSpace(payload.Info.Error.Name)
}
