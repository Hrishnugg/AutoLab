package chronicler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type RunRequest struct {
	Limit int `json:"limit"`
}

type RunResult struct {
	Processed       int      `json:"processed"`
	Published       int      `json:"published"`
	ExistingReports int      `json:"existing_reports"`
	ReportIDs       []string `json:"report_ids"`
}

type Service struct {
	logger         *slog.Logger
	research       *research.Store
	storage        *storage.LocalStore
	refresher      manifests.RefreshScheduler
	tasteScheduler taste.Scheduler
	strategic      strategic.Scheduler
	scheduler      architect.Scheduler
}

func NewService(logger *slog.Logger, researchStore *research.Store, artifactStore *storage.LocalStore) *Service {
	return &Service{
		logger:   logger,
		research: researchStore,
		storage:  artifactStore,
	}
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) WithTasteScheduler(scheduler taste.Scheduler) *Service {
	s.tasteScheduler = scheduler
	return s
}

func (s *Service) WithStrategicScheduler(scheduler strategic.Scheduler) *Service {
	s.strategic = scheduler
	return s
}

func (s *Service) WithArchitectScheduler(scheduler architect.Scheduler) *Service {
	s.scheduler = scheduler
	return s
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("chronicler service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	candidates, err := s.research.ListChroniclerCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed: len(candidates),
		ReportIDs: make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		reportJSON, markdown, summary, conclusionsJSON, openQuestionsJSON, recommendedNextStepsJSON, err := s.buildReportArtifacts(candidate)
		if err != nil {
			return RunResult{}, err
		}

		markdownURI, mdChecksum, mdSize, err := s.saveArtifact(ctx, fmt.Sprintf("reports/%s/report.md", candidate.ExperimentID), []byte(markdown))
		if err != nil {
			return RunResult{}, err
		}
		reportJSONURI, jsonChecksum, jsonSize, err := s.saveArtifact(ctx, fmt.Sprintf("reports/%s/report.json", candidate.ExperimentID), reportJSON)
		if err != nil {
			return RunResult{}, err
		}

		proposalID := candidate.ProposalID
		experimentID := candidate.ExperimentID
		report, created, err := s.research.CreateReport(ctx, research.CreateReportParams{
			ThreadID:                 candidate.ThreadID,
			ProposalID:               &proposalID,
			ExperimentID:             &experimentID,
			Title:                    reportTitle(candidate),
			Summary:                  summary,
			ConclusionsJSON:          conclusionsJSON,
			OpenQuestionsJSON:        openQuestionsJSON,
			RecommendedNextStepsJSON: recommendedNextStepsJSON,
			StorageURI:               markdownURI,
			Status:                   "published",
		})
		if err != nil {
			return RunResult{}, err
		}
		if !created {
			result.ExistingReports++
			continue
		}

		if err := s.attachReportArtifacts(ctx, report.ID, candidate, markdownURI, mdChecksum, mdSize, reportJSONURI, jsonChecksum, jsonSize); err != nil {
			return RunResult{}, err
		}

		if err := s.insertDiscoveryEntry(ctx, report.ID, candidate, summary); err != nil {
			return RunResult{}, err
		}

		result.Published++
		result.ReportIDs = append(result.ReportIDs, report.ID)

		if s.refresher != nil {
			if err := s.refresher.ScheduleProposalAndThread(ctx, candidate.ProposalID, candidate.ThreadID, "chronicler_published_report"); err != nil {
				return RunResult{}, fmt.Errorf("schedule scoped manifest refresh from chronicler: %w", err)
			}
			if err := s.refresher.ScheduleGlobal(ctx, "chronicler_published_report"); err != nil {
				return RunResult{}, fmt.Errorf("schedule global manifest refresh from chronicler: %w", err)
			}
		}
		if s.tasteScheduler != nil {
			if err := s.tasteScheduler.ScheduleInternalConsistency(ctx, taste.InternalConsistencyRequest{SinceDays: 1}); err != nil {
				return RunResult{}, fmt.Errorf("schedule taste internal consistency from chronicler: %w", err)
			}
			if err := s.tasteScheduler.ScheduleRollupRefresh(ctx, taste.RollupRefreshRequest{
				ThreadID: candidate.ThreadID,
				Reason:   "report_published",
			}); err != nil {
				return RunResult{}, fmt.Errorf("schedule taste rollup refresh from chronicler: %w", err)
			}
		}
		if s.strategic != nil {
			if err := s.strategic.ScheduleThreadReview(ctx, candidate.ThreadID, "report_published"); err != nil {
				return RunResult{}, fmt.Errorf("schedule strategic thread review from chronicler: %w", err)
			}
		}
		if s.scheduler != nil {
			if err := s.scheduler.ScheduleThreadPlan(ctx, candidate.ThreadID, "report_published"); err != nil {
				return RunResult{}, fmt.Errorf("schedule architect thread plan from chronicler: %w", err)
			}
		}
	}

	return result, nil
}

func (s *Service) buildReportArtifacts(candidate research.ChroniclerCandidate) ([]byte, string, string, json.RawMessage, json.RawMessage, json.RawMessage, error) {
	metrics := parseObject(candidate.MetricsJSON)
	metricKeys := make([]string, 0, len(metrics))
	for key := range metrics {
		metricKeys = append(metricKeys, key)
	}
	sort.Strings(metricKeys)

	primaryMetricText := "No metrics were captured."
	if len(metricKeys) > 0 {
		pairs := make([]string, 0, len(metricKeys))
		for _, key := range metricKeys {
			pairs = append(pairs, fmt.Sprintf("%s=%v", key, metrics[key]))
		}
		primaryMetricText = strings.Join(pairs, ", ")
	}

	summary := fmt.Sprintf(
		"%s completed successfully on provider %s. The run cost %d cents and produced metrics: %s.",
		candidate.ExperimentName,
		candidate.ProviderName,
		candidate.CostCents,
		primaryMetricText,
	)

	conclusionsJSON, err := json.Marshal(map[string]any{
		"provider":                candidate.ProviderName,
		"provider_run_id":         candidate.ProviderRunID,
		"run_id":                  candidate.RunID,
		"source_run_id":           candidate.RunID,
		"source_run_kind":         sourceRunKind(candidate),
		"parent_authoring_run_id": candidate.ParentRunID,
		"reviewed_git_sha":        reviewedGitSHA(candidate),
		"iteration":               candidate.Iteration,
		"workspace_uri":           strings.TrimSpace(candidate.WorkspaceURI),
		"critic_review":           criticReviewPayload(candidate),
		"cost_cents":              candidate.CostCents,
		"metrics":                 metrics,
		"status":                  "succeeded",
	})
	if err != nil {
		return nil, "", "", nil, nil, nil, fmt.Errorf("marshal report conclusions: %w", err)
	}

	openQuestions := []string{
		"How closely do these results match the original paper's reported setup?",
		"Which ablation or extension should be scheduled next for this thread?",
	}
	openQuestionsJSON, err := json.Marshal(openQuestions)
	if err != nil {
		return nil, "", "", nil, nil, nil, fmt.Errorf("marshal report open questions: %w", err)
	}

	recommendedNextStepsJSON, err := json.Marshal([]string{
		"Plan one follow-up experiment that isolates the strongest metric movement from this run.",
		"Review whether the current proposal should branch into an ablation, rerun, or higher-confidence extension.",
	})
	if err != nil {
		return nil, "", "", nil, nil, nil, fmt.Errorf("marshal report recommended next steps: %w", err)
	}

	reportPayload, err := json.MarshalIndent(map[string]any{
		"experiment_id":           candidate.ExperimentID,
		"proposal_id":             candidate.ProposalID,
		"thread_id":               candidate.ThreadID,
		"title":                   reportTitle(candidate),
		"summary":                 summary,
		"proposal_title":          candidate.ProposalTitle,
		"proposal_summary":        candidate.ProposalSummary,
		"hypothesis":              candidate.Hypothesis,
		"metrics":                 metrics,
		"cost_cents":              candidate.CostCents,
		"provider_name":           candidate.ProviderName,
		"provider_run_id":         candidate.ProviderRunID,
		"source_run_id":           candidate.RunID,
		"source_run_kind":         sourceRunKind(candidate),
		"parent_authoring_run_id": candidate.ParentRunID,
		"reviewed_git_sha":        reviewedGitSHA(candidate),
		"iteration":               candidate.Iteration,
		"workspace_uri":           strings.TrimSpace(candidate.WorkspaceURI),
		"provider_metadata":       parseJSONAny(candidate.ProviderMetadataJSON, map[string]any{}),
		"run_config":              parseJSONAny(candidate.RunConfigJSON, map[string]any{}),
		"critic_review":           criticReviewPayload(candidate),
		"generated_at":            time.Now().UTC().Format(time.RFC3339),
	}, "", "  ")
	if err != nil {
		return nil, "", "", nil, nil, nil, fmt.Errorf("marshal report payload: %w", err)
	}

	var markdown strings.Builder
	markdown.WriteString(fmt.Sprintf(`# %s

## Summary

%s

## Experiment

- Experiment ID: %s
- Proposal ID: %s
- Thread ID: %s
- Provider: %s
- Provider Run ID: %s
- Cost (cents): %d

## Metrics

%s

## Hypothesis

%s

## Open Questions

- %s
- %s
`,
		reportTitle(candidate),
		summary,
		candidate.ExperimentID,
		candidate.ProposalID,
		candidate.ThreadID,
		candidate.ProviderName,
		candidate.ProviderRunID,
		candidate.CostCents,
		renderMetricBullets(metricKeys, metrics),
		candidate.Hypothesis,
		openQuestions[0],
		openQuestions[1],
	))
	markdown.WriteString(reviewedWorkspaceMarkdown(candidate))

	return reportPayload, markdown.String(), summary, conclusionsJSON, openQuestionsJSON, recommendedNextStepsJSON, nil
}

func (s *Service) saveArtifact(ctx context.Context, relativePath string, data []byte) (string, string, int64, error) {
	if s.storage == nil {
		return "", "", 0, fmt.Errorf("artifact storage not configured")
	}

	storageURI, err := s.storage.Save(ctx, relativePath, data)
	if err != nil {
		return "", "", 0, err
	}

	sum := sha256.Sum256(data)
	return storageURI, hex.EncodeToString(sum[:]), int64(len(data)), nil
}

func (s *Service) attachReportArtifacts(ctx context.Context, reportID string, candidate research.ChroniclerCandidate, markdownURI, mdChecksum string, mdSize int64, reportJSONURI, jsonChecksum string, jsonSize int64) error {
	metadataJSON, err := json.Marshal(map[string]any{
		"experiment_id": candidate.ExperimentID,
		"proposal_id":   candidate.ProposalID,
		"thread_id":     candidate.ThreadID,
	})
	if err != nil {
		return fmt.Errorf("marshal report artifact metadata: %w", err)
	}

	if err := s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "report",
		OwnerID:      reportID,
		ArtifactKind: "report_md",
		StorageURI:   markdownURI,
		ContentType:  "text/markdown",
		Checksum:     mdChecksum,
		SizeBytes:    mdSize,
		MetadataJSON: metadataJSON,
	}); err != nil {
		return err
	}

	if err := s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "report",
		OwnerID:      reportID,
		ArtifactKind: "report_json",
		StorageURI:   reportJSONURI,
		ContentType:  "application/json",
		Checksum:     jsonChecksum,
		SizeBytes:    jsonSize,
		MetadataJSON: metadataJSON,
	}); err != nil {
		return err
	}

	return nil
}

func (s *Service) insertDiscoveryEntry(ctx context.Context, reportID string, candidate research.ChroniclerCandidate, summary string) error {
	threadID := candidate.ThreadID
	proposalID := candidate.ProposalID
	payloadJSON, err := json.Marshal(map[string]any{
		"report_id":       reportID,
		"experiment_id":   candidate.ExperimentID,
		"provider_name":   candidate.ProviderName,
		"provider_run_id": candidate.ProviderRunID,
	})
	if err != nil {
		return fmt.Errorf("marshal chronicler discovery payload: %w", err)
	}

	return s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:       &threadID,
		ProposalID:     &proposalID,
		SourceWorkflow: "chronicler",
		EntryType:      "insight",
		Title:          fmt.Sprintf("Published report for %s", candidate.ExperimentName),
		Body:           summary,
		PayloadJSON:    payloadJSON,
	})
}

func reportTitle(candidate research.ChroniclerCandidate) string {
	return fmt.Sprintf("Report: %s", candidate.ExperimentName)
}

func renderMetricBullets(keys []string, metrics map[string]any) string {
	if len(keys) == 0 {
		return "- No metrics recorded"
	}

	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, fmt.Sprintf("- %s: %v", key, metrics[key]))
	}
	return strings.Join(lines, "\n")
}

func parseObject(data json.RawMessage) map[string]any {
	if len(data) == 0 {
		return map[string]any{}
	}

	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func parseJSONAny(data json.RawMessage, fallback any) any {
	if len(data) == 0 {
		return fallback
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return fallback
	}
	return out
}

func sourceRunKind(candidate research.ChroniclerCandidate) string {
	if strings.TrimSpace(candidate.SourceRunKind) != "" {
		return strings.TrimSpace(candidate.SourceRunKind)
	}
	if isReviewedWorkspaceCandidate(candidate) {
		return "engineer2_reviewed_full_run"
	}
	return "provider_run"
}

func isReviewedWorkspaceCandidate(candidate research.ChroniclerCandidate) bool {
	if strings.TrimSpace(candidate.SourceRunKind) == "engineer2_reviewed_full_run" {
		return true
	}
	return sourceRunKindFromMetadata(candidate) && candidate.ParentRunID != nil && candidate.Iteration != nil
}

func sourceRunKindFromMetadata(candidate research.ChroniclerCandidate) bool {
	metadata := parseObject(candidate.ProviderMetadataJSON)
	switch value := metadata["reviewed_workspace"].(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true")
	default:
		return false
	}
}

func reviewedGitSHA(candidate research.ChroniclerCandidate) string {
	if strings.TrimSpace(candidate.CriticReviewedGitSHA) != "" {
		return strings.TrimSpace(candidate.CriticReviewedGitSHA)
	}
	if candidate.GitSHA != nil {
		return strings.TrimSpace(*candidate.GitSHA)
	}
	return ""
}

func criticReviewPayload(candidate research.ChroniclerCandidate) any {
	if candidate.CriticReviewID == nil || strings.TrimSpace(*candidate.CriticReviewID) == "" {
		return nil
	}
	return map[string]any{
		"id":               strings.TrimSpace(*candidate.CriticReviewID),
		"verdict":          strings.TrimSpace(candidate.CriticVerdict),
		"confidence":       candidate.CriticConfidence,
		"reviewed_git_sha": strings.TrimSpace(candidate.CriticReviewedGitSHA),
		"feedback":         parseJSONAny(candidate.CriticFeedbackJSON, map[string]any{}),
		"flagged_issues":   parseJSONAny(candidate.CriticFlaggedIssuesJSON, []any{}),
		"engineer_session_id": func() any {
			if candidate.EngineerSessionID == nil {
				return nil
			}
			return strings.TrimSpace(*candidate.EngineerSessionID)
		}(),
	}
}

func reviewedWorkspaceMarkdown(candidate research.ChroniclerCandidate) string {
	if !isReviewedWorkspaceCandidate(candidate) {
		return ""
	}

	var builder strings.Builder
	builder.WriteString("\n## Engineer V2 Reviewed Workspace\n\n")
	builder.WriteString(fmt.Sprintf("- Source Run ID: %s\n", candidate.RunID))
	if candidate.ParentRunID != nil && strings.TrimSpace(*candidate.ParentRunID) != "" {
		builder.WriteString(fmt.Sprintf("- Parent Authoring Run ID: %s\n", strings.TrimSpace(*candidate.ParentRunID)))
	}
	if candidate.Iteration != nil {
		builder.WriteString(fmt.Sprintf("- Engineer Iteration: %d\n", *candidate.Iteration))
	}
	if sha := reviewedGitSHA(candidate); sha != "" {
		builder.WriteString(fmt.Sprintf("- Reviewed Git SHA: %s\n", sha))
	}
	if strings.TrimSpace(candidate.WorkspaceURI) != "" {
		builder.WriteString(fmt.Sprintf("- Workspace URI: %s\n", strings.TrimSpace(candidate.WorkspaceURI)))
	}
	if candidate.CriticReviewID != nil && strings.TrimSpace(*candidate.CriticReviewID) != "" {
		builder.WriteString("\n## Final Critic Verdict\n\n")
		builder.WriteString(fmt.Sprintf("- Review ID: %s\n", strings.TrimSpace(*candidate.CriticReviewID)))
		builder.WriteString(fmt.Sprintf("- Verdict: %s\n", strings.TrimSpace(candidate.CriticVerdict)))
		if candidate.CriticConfidence != nil {
			builder.WriteString(fmt.Sprintf("- Confidence: %.2f\n", *candidate.CriticConfidence))
		}
		feedback := parseObject(candidate.CriticFeedbackJSON)
		if summary, ok := feedback["summary"].(string); ok && strings.TrimSpace(summary) != "" {
			builder.WriteString(fmt.Sprintf("- Summary: %s\n", strings.TrimSpace(summary)))
		}
	}
	return builder.String()
}
