package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type WorkspaceRuntime interface {
	ExportSnapshot(ctx context.Context, researchRoot, workspacePath string, opts workspace.SnapshotOptions) (workspace.Snapshot, error)
	ComputeDiskUsage(ctx context.Context, root string) (workspace.DiskUsage, error)
}

type GitDiffBuilder interface {
	BuildReviewDiff(ctx context.Context, dir string, iterationNumber int, readySHA string) (string, error)
}

type defaultWorkspaceRuntime struct{}

func (defaultWorkspaceRuntime) ExportSnapshot(ctx context.Context, researchRoot, workspacePath string, opts workspace.SnapshotOptions) (workspace.Snapshot, error) {
	return workspace.ExportSnapshot(ctx, researchRoot, workspacePath, opts)
}

func (defaultWorkspaceRuntime) ComputeDiskUsage(ctx context.Context, root string) (workspace.DiskUsage, error) {
	return workspace.ComputeDiskUsage(ctx, root)
}

type localGitDiffBuilder struct {
	binary string
}

func newLocalGitDiffBuilder(binary string) GitDiffBuilder {
	binary = strings.TrimSpace(binary)
	if binary == "" {
		binary = "git"
	}
	return localGitDiffBuilder{binary: binary}
}

func (g localGitDiffBuilder) BuildReviewDiff(ctx context.Context, dir string, iterationNumber int, readySHA string) (string, error) {
	dir = strings.TrimSpace(dir)
	readySHA = strings.TrimSpace(readySHA)
	if dir == "" {
		return "", fmt.Errorf("git review diff requires a workspace directory")
	}
	if readySHA == "" {
		return "", fmt.Errorf("git review diff requires a ready git sha")
	}

	if iterationNumber > 1 {
		prevTag := fmt.Sprintf("iter-%d-ready", iterationNumber-1)
		if _, err := g.gitOutput(ctx, dir, "rev-parse", "--verify", prevTag); err == nil {
			return g.gitOutput(ctx, dir, "diff", "--find-renames", "--stat", "--patch", prevTag, readySHA)
		}
	}

	return g.gitOutput(ctx, dir, "show", "--find-renames", "--stat", "--patch", "--format=medium", readySHA)
}

func (g localGitDiffBuilder) gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, g.binary, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

type openCodeStreamingClient interface {
	Subscribe(ctx context.Context, directory string) (*opencode.EventStream, error)
}

type sdkEventSubscriber struct {
	client openCodeStreamingClient
}

func NewEventSubscriber(client openCodeStreamingClient) EventSubscriber {
	if client == nil {
		return nil
	}
	return sdkEventSubscriber{client: client}
}

func (s sdkEventSubscriber) Subscribe(ctx context.Context, directory string) (EventStream, error) {
	return s.client.Subscribe(ctx, directory)
}

func (s *Supervisor) buildCriticReviewRequest(ctx context.Context, session *Session, snapshot ReadySnapshot, workflowRunID string) (critic.ReviewRequest, error) {
	if s == nil || session == nil {
		return critic.ReviewRequest{}, fmt.Errorf("critic review request requires a supervisor and session")
	}

	sessionCtx, ok, err := session.store.GetEngineerSessionContext(ctx, session.ID)
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("get engineer session context: %w", err)
	}
	if !ok {
		return critic.ReviewRequest{}, fmt.Errorf("engineer session context not found for %s", session.ID)
	}

	agentsBody, err := os.ReadFile(session.Workspace.Layout.AgentsFile)
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("read AGENTS.md: %w", err)
	}

	researchRoot := strings.TrimSpace(s.deps.ResearchRoot)
	workspaceRoot := session.Workspace.Layout.Root
	if sessionCtx.WorkspacePath != nil && strings.TrimSpace(*sessionCtx.WorkspacePath) != "" {
		workspaceRoot = strings.TrimSpace(*sessionCtx.WorkspacePath)
	}
	gitRoot := session.Workspace.GitRoot
	if sessionCtx.WorkspaceGitRoot != nil && strings.TrimSpace(*sessionCtx.WorkspaceGitRoot) != "" {
		gitRoot = strings.TrimSpace(*sessionCtx.WorkspaceGitRoot)
	}

	snapshotView, err := s.deps.Workspace.ExportSnapshot(ctx, researchRoot, workspaceRoot, workspace.SnapshotOptions{})
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("export workspace snapshot: %w", err)
	}

	diff, err := s.deps.Git.BuildReviewDiff(ctx, gitRoot, snapshot.IterationNumber, snapshot.GitSHA)
	if err != nil {
		return critic.ReviewRequest{}, fmt.Errorf("build git diff: %w", err)
	}

	priorVerdictJSON, err := buildPriorVerdictJSON(ctx, session.store, session.ID)
	if err != nil {
		return critic.ReviewRequest{}, err
	}

	return critic.ReviewRequest{
		IterationID:      snapshot.IterationID,
		ExperimentID:     session.ExperimentID,
		ProposalID:       session.ProposalID,
		ThreadID:         session.ThreadID,
		WorkflowRunID:    stringPtr(workflowRunID),
		ReviewedGitSHA:   snapshot.GitSHA,
		ReviewStage:      "pre_launch",
		ProposalTitle:    strings.TrimSpace(sessionCtx.ProposalTitle),
		Hypothesis:       strings.TrimSpace(sessionCtx.Hypothesis),
		SuccessCriteria:  sessionCtx.SuccessCriteriaJSON,
		AGENTSMDBody:     string(agentsBody),
		GitDiff:          strings.TrimSpace(diff),
		CurrentFileTree:  formatSnapshotTree(snapshotView),
		KeyFiles:         snapshotFilesMap(snapshotView),
		OutputsSummary:   buildOutputsSummary(snapshot, snapshotView),
		PriorVerdictJSON: priorVerdictJSON,
		WorkingContext:   buildWorkingContext(sessionCtx, session, snapshot, workspaceRoot, gitRoot),
	}, nil
}

func buildPriorVerdictJSON(ctx context.Context, store Store, sessionID string) (json.RawMessage, error) {
	latest, ok, err := store.GetLatestCriticReviewForSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("get prior critic review: %w", err)
	}
	if !ok {
		return nil, nil
	}

	body, err := json.Marshal(map[string]any{
		"iteration_number": latest.IterationNumber,
		"reviewed_git_sha": latest.Review.ReviewedGitSHA,
		"verdict":          latest.Review.Verdict,
		"confidence":       latest.Review.Confidence,
		"feedback":         latest.Review.FeedbackJSON,
		"flagged_issues":   latest.Review.FlaggedIssuesJSON,
		"created_at":       latest.Review.CreatedAt.UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("marshal prior critic review: %w", err)
	}
	return body, nil
}

func formatSnapshotTree(snapshot workspace.Snapshot) string {
	lines := append([]string(nil), snapshot.Tree...)
	if snapshot.TreeTruncated {
		lines = append(lines, "... (tree truncated)")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func snapshotFilesMap(snapshot workspace.Snapshot) map[string]string {
	if len(snapshot.Files) == 0 {
		return map[string]string{}
	}
	files := make(map[string]string, len(snapshot.Files))
	for _, file := range snapshot.Files {
		files[file.Path] = file.Excerpt
	}
	return files
}

func buildOutputsSummary(snapshot ReadySnapshot, ws workspace.Snapshot) string {
	var builder strings.Builder

	if strings.TrimSpace(snapshot.Summary) != "" {
		builder.WriteString("Engineer ready summary:\n")
		builder.WriteString(strings.TrimSpace(snapshot.Summary))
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

func buildWorkingContext(sessionCtx research.EngineerSessionContext, session *Session, snapshot ReadySnapshot, workspaceRoot, gitRoot string) string {
	lines := make([]string, 0, 10)
	if summary := strings.TrimSpace(sessionCtx.ProposalSummary); summary != "" {
		lines = append(lines, "Proposal summary: "+summary)
	}
	if title := strings.TrimSpace(sessionCtx.SourceTitle); title != "" {
		lines = append(lines, "Source title: "+title)
	}
	if canonicalURL := strings.TrimSpace(sessionCtx.CanonicalURL); canonicalURL != "" {
		lines = append(lines, "Canonical URL: "+canonicalURL)
	}
	if workspaceRoot != "" {
		lines = append(lines, "Workspace root: "+workspaceRoot)
	}
	if gitRoot != "" {
		lines = append(lines, "Workspace git root: "+gitRoot)
	}
	lines = append(lines,
		fmt.Sprintf("Engineer session id: %s", session.ID),
		fmt.Sprintf("Current iteration: %d", snapshot.IterationNumber),
		fmt.Sprintf("Reviewed git sha: %s", snapshot.GitSHA),
	)
	return strings.Join(lines, "\n")
}
