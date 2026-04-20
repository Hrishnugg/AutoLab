package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type ReadOnlyHandlers struct {
	logger        *slog.Logger
	research      *research.Store
	memorySearch  memory.Searcher
	artifactStore workspace.ArtifactReader
	researchRoot  string
}

func NewReadOnlyHandlers(
	logger *slog.Logger,
	store *research.Store,
	searcher memory.Searcher,
	artifactStore workspace.ArtifactReader,
	researchRoot string,
) *ReadOnlyHandlers {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReadOnlyHandlers{
		logger:        logger,
		research:      store,
		memorySearch:  searcher,
		artifactStore: artifactStore,
		researchRoot:  strings.TrimSpace(researchRoot),
	}
}

func (h *ReadOnlyHandlers) RegisterOn(s *Server) {
	if h == nil || s == nil {
		return
	}

	s.AddTool("autolab_search_memory", "Query AutoLab deep memory and report search.", map[string]any{
		"type":     "object",
		"required": []string{"query"},
		"properties": map[string]any{
			"query": map[string]any{"type": "string"},
			"k": map[string]any{
				"type":    "integer",
				"minimum": 1,
				"maximum": 20,
			},
		},
	}, h.SearchMemory)

	s.AddTool("autolab_fetch_proposal_context", "Return the current proposal, success criteria, and source context.", map[string]any{
		"type":       "object",
		"properties": map[string]any{},
	}, h.FetchProposalContext)

	s.AddTool("autolab_get_prior_experiments", "List prior experiments in the current thread.", map[string]any{
		"type": "object",
		"properties": map[string]any{
			"limit": map[string]any{
				"type":    "integer",
				"minimum": 1,
				"maximum": 50,
			},
		},
	}, h.GetPriorExperiments)

	s.AddTool("autolab_fetch_prior_experiment", "Fetch bounded context from a prior experiment in the current thread.", map[string]any{
		"type":     "object",
		"required": []string{"experiment_id"},
		"properties": map[string]any{
			"experiment_id": map[string]any{"type": "string"},
		},
	}, h.FetchPriorExperiment)

	s.AddTool("autolab_get_critic_feedback", "Return the latest persisted Critic feedback for this session.", map[string]any{
		"type":       "object",
		"properties": map[string]any{},
	}, h.GetCriticFeedback)
}

func (h *ReadOnlyHandlers) SearchMemory(ctx context.Context, args map[string]any) (map[string]any, error) {
	if h == nil || h.memorySearch == nil {
		return nil, toolError("memory_search_unavailable", "memory search is not configured")
	}

	query := strings.TrimSpace(stringArg(args, "query"))
	if query == "" {
		return nil, toolError("query_required", "query is required")
	}
	limit := boundedIntArg(args, "k", 5, 1, 20)

	result, err := h.memorySearch.Search(ctx, memory.SearchRequest{
		Query: query,
		Limit: limit,
	})
	if err != nil {
		return nil, toolError("memory_search_failed", err.Error())
	}

	return map[string]any{
		"query":   result.Query,
		"chunks":  result.Chunks,
		"reports": result.Reports,
	}, nil
}

func (h *ReadOnlyHandlers) FetchProposalContext(ctx context.Context, _ map[string]any) (map[string]any, error) {
	current, err := h.currentSessionContext(ctx)
	if err != nil {
		return nil, err
	}

	referenceRepoURL, _ := workspace.ResolveReferenceRepoURL(workspace.SeedContext{
		ProposalID:           current.ProposalID,
		ThreadID:             current.ThreadID,
		ExperimentID:         current.ExperimentID,
		ProposalTitle:        current.ProposalTitle,
		ProposalSummary:      current.ProposalSummary,
		Hypothesis:           current.Hypothesis,
		SourceResearchItemID: current.SourceResearchItemID,
		SourceTitle:          current.SourceTitle,
		CanonicalURL:         current.CanonicalURL,
		SuccessCriteriaJSON:  current.SuccessCriteriaJSON,
		SourceMetadataJSON:   current.SourceMetadataJSON,
		ObservationMetadata:  current.ObservationMetadata,
	})

	return map[string]any{
		"session_id":              current.SessionID,
		"experiment_id":           current.ExperimentID,
		"proposal_id":             current.ProposalID,
		"thread_id":               current.ThreadID,
		"source_research_item_id": current.SourceResearchItemID,
		"title":                   current.ProposalTitle,
		"summary":                 current.ProposalSummary,
		"hypothesis":              current.Hypothesis,
		"execution_plan":          current.ExecutionPlanJSON,
		"evaluation_plan":         current.EvaluationPlanJSON,
		"risk_assessment":         current.RiskAssessmentJSON,
		"success_criteria":        current.SuccessCriteriaJSON,
		"source_title":            current.SourceTitle,
		"canonical_url":           current.CanonicalURL,
		"reference_repo_url":      referenceRepoURL,
	}, nil
}

func (h *ReadOnlyHandlers) GetPriorExperiments(ctx context.Context, args map[string]any) (map[string]any, error) {
	current, err := h.currentSessionContext(ctx)
	if err != nil {
		return nil, err
	}

	limit := boundedIntArg(args, "limit", 10, 1, 50)
	items, err := h.research.ListPriorExperimentsForThread(ctx, current.ThreadID, current.ExperimentID, limit)
	if err != nil {
		return nil, toolError("prior_experiments_failed", err.Error())
	}

	return map[string]any{
		"thread_id":     current.ThreadID,
		"experiment_id": current.ExperimentID,
		"experiments":   items,
	}, nil
}

func (h *ReadOnlyHandlers) FetchPriorExperiment(ctx context.Context, args map[string]any) (map[string]any, error) {
	current, err := h.currentSessionContext(ctx)
	if err != nil {
		return nil, err
	}

	experimentID := strings.TrimSpace(stringArg(args, "experiment_id"))
	if experimentID == "" {
		return nil, toolError("experiment_id_required", "experiment_id is required")
	}
	if experimentID == current.ExperimentID {
		return nil, toolError("current_experiment_disallowed", "fetch_prior_experiment only accepts prior experiments")
	}

	detail, err := h.research.GetExperimentDetail(ctx, experimentID)
	if err != nil {
		if errors.Is(err, research.ErrExperimentNotFound) {
			return nil, toolError("experiment_not_found", "experiment not found")
		}
		return nil, toolError("experiment_lookup_failed", err.Error())
	}
	if detail.Experiment.ThreadID != current.ThreadID {
		return nil, toolError("cross_thread_access_denied", "requested experiment is not in the current thread")
	}

	prior := h.lookupPriorExperiment(ctx, current, detail)
	workspacePayload := h.workspaceSnapshotPayload(ctx, prior.WorkspacePath)
	reportPayload := h.reportExcerptPayload(ctx, prior.LatestReport)

	return map[string]any{
		"experiment":            prior,
		"workspace_snapshot":    workspacePayload,
		"latest_report_excerpt": reportPayload,
	}, nil
}

func (h *ReadOnlyHandlers) GetCriticFeedback(ctx context.Context, _ map[string]any) (map[string]any, error) {
	current, err := h.currentSessionContext(ctx)
	if err != nil {
		return nil, err
	}

	review, ok, err := h.research.GetLatestCriticReviewForSession(ctx, current.SessionID)
	if err != nil {
		return nil, toolError("critic_feedback_failed", err.Error())
	}
	if !ok {
		return map[string]any{"review": nil}, nil
	}

	return map[string]any{
		"review": map[string]any{
			"iteration_number": review.IterationNumber,
			"reviewed_git_sha": review.Review.ReviewedGitSHA,
			"verdict":          review.Review.Verdict,
			"confidence":       review.Review.Confidence,
			"review_stage":     review.Review.ReviewStage,
			"feedback":         review.Review.FeedbackJSON,
			"flagged_issues":   review.Review.FlaggedIssuesJSON,
			"created_at":       review.Review.CreatedAt,
		},
	}, nil
}

func (h *ReadOnlyHandlers) currentSessionContext(ctx context.Context) (research.EngineerSessionContext, error) {
	if h == nil || h.research == nil {
		return research.EngineerSessionContext{}, toolError("research_store_unavailable", "research store is not configured")
	}

	sc, _ := SessionFromContext(ctx)
	if strings.TrimSpace(sc.Token) == "" {
		return research.EngineerSessionContext{}, toolError("missing_session_token", "Authorization bearer token is required")
	}
	if strings.TrimSpace(sc.SessionID) == "" {
		return research.EngineerSessionContext{}, toolError("invalid_session_token", "Authorization token must be Bearer session:<engineer_session_id>:<opaque>")
	}

	item, ok, err := h.research.GetEngineerSessionContext(ctx, sc.SessionID)
	if err != nil {
		return research.EngineerSessionContext{}, toolError("session_context_lookup_failed", err.Error())
	}
	if !ok {
		return research.EngineerSessionContext{}, toolError("session_not_found", "engineer session was not found")
	}
	return item, nil
}

func (h *ReadOnlyHandlers) lookupPriorExperiment(ctx context.Context, current research.EngineerSessionContext, detail research.ExperimentDetail) research.PriorExperimentSummary {
	items, err := h.research.ListPriorExperimentsForThread(ctx, current.ThreadID, current.ExperimentID, 500)
	if err == nil {
		for _, item := range items {
			if item.ID == detail.Experiment.ID {
				return item
			}
		}
	}

	summary := research.PriorExperimentSummary{
		ID:                 detail.Experiment.ID,
		ProposalID:         detail.Experiment.ProposalID,
		ThreadID:           detail.Experiment.ThreadID,
		ParentExperimentID: detail.Experiment.ParentExperimentID,
		ExperimentKind:     detail.Experiment.ExperimentKind,
		Name:               detail.Experiment.Name,
		Objective:          detail.Experiment.Objective,
		Status:             detail.Experiment.Status,
		WorkspacePath:      detail.Experiment.WorkspacePath,
		WorkspaceGitRoot:   detail.Experiment.WorkspaceGitRoot,
	}
	if len(detail.Runs) > 0 {
		run := detail.Runs[0]
		summary.LatestRun = &research.PriorExperimentRunSummary{
			ID:         run.ID,
			Status:     run.Status,
			GitSHA:     run.GitSHA,
			Iteration:  run.Iteration,
			CreatedAt:  run.CreatedAt,
			UpdatedAt:  run.UpdatedAt,
			FinishedAt: run.FinishedAt,
		}
	}
	if reports, reportErr := h.research.ListReports(ctx, research.ListReportsParams{
		ExperimentID: detail.Experiment.ID,
		Limit:        1,
	}); reportErr == nil && len(reports) > 0 {
		report := reports[0]
		summary.LatestReport = &research.PriorExperimentReportSummary{
			ID:         report.ID,
			Title:      report.Title,
			Summary:    report.Summary,
			Status:     report.Status,
			StorageURI: report.StorageURI,
			CreatedAt:  report.CreatedAt,
			UpdatedAt:  report.UpdatedAt,
		}
	}
	return summary
}

func (h *ReadOnlyHandlers) workspaceSnapshotPayload(ctx context.Context, workspacePath *string) map[string]any {
	if workspacePath == nil || strings.TrimSpace(*workspacePath) == "" {
		return map[string]any{
			"status": "unavailable",
			"reason": "workspace_path_missing",
		}
	}
	snapshot, err := workspace.ExportSnapshot(ctx, h.researchRoot, strings.TrimSpace(*workspacePath), workspace.SnapshotOptions{})
	if err != nil {
		return map[string]any{
			"status": "unavailable",
			"reason": err.Error(),
		}
	}
	return map[string]any{
		"status":   "ok",
		"snapshot": snapshot,
	}
}

func (h *ReadOnlyHandlers) reportExcerptPayload(ctx context.Context, report *research.PriorExperimentReportSummary) map[string]any {
	if report == nil || strings.TrimSpace(report.StorageURI) == "" {
		return map[string]any{
			"status": "unavailable",
			"reason": "report_not_available",
		}
	}
	if h.artifactStore == nil {
		return map[string]any{
			"status": "unavailable",
			"reason": "artifact_store_unavailable",
		}
	}

	body, _, err := h.artifactStore.ReadURI(ctx, report.StorageURI)
	if err != nil {
		return map[string]any{
			"status": "unavailable",
			"reason": err.Error(),
		}
	}
	if isBinary(body) {
		return map[string]any{
			"status": "unavailable",
			"reason": "report_content_is_binary",
		}
	}

	excerpt := truncateUTF8(body, 16*1024)
	return map[string]any{
		"status":         "ok",
		"content":        string(excerpt),
		"bytes_total":    len(body),
		"bytes_included": len(excerpt),
		"truncated":      len(excerpt) < len(body),
	}
}

func toolError(code, message string) error {
	return &ToolCallError{
		Code:    strings.TrimSpace(code),
		Message: strings.TrimSpace(message),
	}
}

func stringArg(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	switch value := args[key].(type) {
	case string:
		return value
	default:
		return ""
	}
}

func boundedIntArg(args map[string]any, key string, fallback, min, max int) int {
	value := fallback
	if args != nil {
		switch raw := args[key].(type) {
		case int:
			value = raw
		case int32:
			value = int(raw)
		case int64:
			value = int(raw)
		case float64:
			value = int(raw)
		}
	}
	if value < min {
		value = min
	}
	if value > max {
		value = max
	}
	return value
}

func isBinary(body []byte) bool {
	sample := body
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	return !utf8.Valid(sample)
}

func truncateUTF8(body []byte, limit int) []byte {
	if limit <= 0 {
		return nil
	}
	if len(body) <= limit {
		return body
	}
	cut := limit
	for cut > 0 && !utf8.Valid(body[:cut]) {
		cut--
	}
	if cut <= 0 {
		return nil
	}
	return body[:cut]
}
