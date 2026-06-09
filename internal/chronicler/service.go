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
	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type Publisher interface {
	PublishReport(context.Context, string) (research.Report, error)
}

type RunRequest struct {
	Limit int `json:"limit"`
}

type RunResult struct {
	Processed       int      `json:"processed"`
	Drafted         int      `json:"drafted"`
	Published       int      `json:"published"`
	ExistingReports int      `json:"existing_reports"`
	ReportIDs       []string `json:"report_ids"`
	Failed          int      `json:"failed,omitempty"`
	Errors          []string `json:"errors,omitempty"`
}

type Service struct {
	logger         *slog.Logger
	research       *research.Store
	storage        *storage.LocalStore
	refresher      manifests.RefreshScheduler
	tasteScheduler taste.Scheduler
	strategic      strategic.Scheduler
	scheduler      architect.Scheduler
	composer       providers.ReportComposer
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

func (s *Service) WithReportComposer(composer providers.ReportComposer) *Service {
	s.composer = composer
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

	// One bad candidate (synthesis, artifact save, persistence) is recorded and
	// skipped instead of discarding the whole batch's progress.
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := s.draftCandidateReport(ctx, candidate, &result); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("experiment %s: %v", candidate.ExperimentID, err))
			if s.logger != nil {
				s.logger.Error("chronicler candidate failed", "experiment_id", candidate.ExperimentID, "error", err)
			}
		}
	}

	return result, nil
}

func (s *Service) draftCandidateReport(ctx context.Context, candidate research.ChroniclerCandidate, result *RunResult) error {
	reportJSON, markdown, summary, conclusionsJSON, openQuestionsJSON, recommendedNextStepsJSON, err := s.buildReportArtifacts(ctx, candidate)
	if err != nil {
		return err
	}

	markdownURI, mdChecksum, mdSize, err := s.saveArtifact(ctx, fmt.Sprintf("reports/%s/report.md", candidate.ExperimentID), []byte(markdown))
	if err != nil {
		return err
	}
	reportJSONURI, jsonChecksum, jsonSize, err := s.saveArtifact(ctx, fmt.Sprintf("reports/%s/report.json", candidate.ExperimentID), reportJSON)
	if err != nil {
		return err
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
		Status:                   "draft",
	})
	if err != nil {
		return err
	}
	if !created {
		result.ExistingReports++
		return nil
	}

	if err := s.attachReportArtifacts(ctx, report.ID, candidate, markdownURI, mdChecksum, mdSize, reportJSONURI, jsonChecksum, jsonSize); err != nil {
		return err
	}

	result.Drafted++
	result.ReportIDs = append(result.ReportIDs, report.ID)
	return nil
}

func (s *Service) PublishReport(ctx context.Context, reportID string) (research.Report, error) {
	if s.research == nil {
		return research.Report{}, fmt.Errorf("chronicler service not configured")
	}
	report, err := s.research.PublishReport(ctx, reportID)
	if err != nil {
		return research.Report{}, err
	}
	if err := s.insertPublishedReportDiscoveryEntry(ctx, report); err != nil {
		return research.Report{}, err
	}
	if err := s.schedulePublishedReportFollowups(ctx, report); err != nil {
		return research.Report{}, err
	}
	return report, nil
}

func (s *Service) schedulePublishedReportFollowups(ctx context.Context, report research.Report) error {
	if s.refresher != nil {
		if report.ProposalID != nil && strings.TrimSpace(*report.ProposalID) != "" {
			if err := s.refresher.ScheduleProposalAndThread(ctx, strings.TrimSpace(*report.ProposalID), report.ThreadID, "chronicler_published_report"); err != nil {
				return fmt.Errorf("schedule scoped manifest refresh from chronicler: %w", err)
			}
		}
		if err := s.refresher.ScheduleGlobal(ctx, "chronicler_published_report"); err != nil {
			return fmt.Errorf("schedule global manifest refresh from chronicler: %w", err)
		}
	}
	if s.tasteScheduler != nil {
		if err := s.tasteScheduler.ScheduleInternalConsistency(ctx, taste.InternalConsistencyRequest{SinceDays: 1}); err != nil {
			return fmt.Errorf("schedule taste internal consistency from chronicler: %w", err)
		}
		if err := s.tasteScheduler.ScheduleRollupRefresh(ctx, taste.RollupRefreshRequest{
			ThreadID: report.ThreadID,
			Reason:   "report_published",
		}); err != nil {
			return fmt.Errorf("schedule taste rollup refresh from chronicler: %w", err)
		}
	}
	if s.strategic != nil {
		if err := s.strategic.ScheduleThreadReview(ctx, report.ThreadID, "report_published"); err != nil {
			return fmt.Errorf("schedule strategic thread review from chronicler: %w", err)
		}
	}
	if s.scheduler != nil {
		if err := s.scheduler.ScheduleThreadPlan(ctx, report.ThreadID, "report_published"); err != nil {
			return fmt.Errorf("schedule architect thread plan from chronicler: %w", err)
		}
	}
	return nil
}

func (s *Service) buildReportArtifacts(ctx context.Context, candidate research.ChroniclerCandidate) ([]byte, string, string, json.RawMessage, json.RawMessage, json.RawMessage, error) {
	metrics := parseObject(candidate.MetricsJSON)
	metricKeys := make([]string, 0, len(metrics))
	for key := range metrics {
		metricKeys = append(metricKeys, key)
	}
	sort.Strings(metricKeys)

	synthesis, err := s.synthesizeReport(ctx, candidate, metrics)
	if err != nil {
		return nil, "", "", nil, nil, nil, err
	}
	summary := firstNonEmptyString(synthesis.Summary, fallbackReportSummary(candidate, metrics))
	openQuestions := nonEmptyStrings(synthesis.OpenQuestions, fallbackOpenQuestions(candidate))
	recommendedNextSteps := nonEmptyStrings(synthesis.RecommendedNextSteps, fallbackRecommendedNextSteps(candidate))
	conclusions := normalizeConclusions(synthesis.Conclusions, candidate)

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
		"cost_source":             candidate.CostSource,
		"metrics":                 metrics,
		"status":                  candidate.RunStatus,
		"experiment_status":       candidate.ExperimentStatus,
		"failure_summary":         candidate.FailureSummary,
		"failure_class":           candidate.FailureClass,
		"failure_stage":           candidate.FailureStage,
		"retryable":               candidate.Retryable,
		"recommended_action":      candidate.RecommendedAction,
		"synthesis":               conclusions,
	})
	if err != nil {
		return nil, "", "", nil, nil, nil, fmt.Errorf("marshal report conclusions: %w", err)
	}

	openQuestionsJSON, err := json.Marshal(openQuestions)
	if err != nil {
		return nil, "", "", nil, nil, nil, fmt.Errorf("marshal report open questions: %w", err)
	}

	recommendedNextStepsJSON, err := json.Marshal(recommendedNextSteps)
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
		"cost_source":             candidate.CostSource,
		"provider_name":           candidate.ProviderName,
		"provider_run_id":         candidate.ProviderRunID,
		"source_run_id":           candidate.RunID,
		"source_run_kind":         sourceRunKind(candidate),
		"run_status":              candidate.RunStatus,
		"experiment_status":       candidate.ExperimentStatus,
		"failure_summary":         candidate.FailureSummary,
		"failure_class":           candidate.FailureClass,
		"failure_stage":           candidate.FailureStage,
		"retryable":               candidate.Retryable,
		"recommended_action":      candidate.RecommendedAction,
		"parent_authoring_run_id": candidate.ParentRunID,
		"reviewed_git_sha":        reviewedGitSHA(candidate),
		"iteration":               candidate.Iteration,
		"workspace_uri":           strings.TrimSpace(candidate.WorkspaceURI),
		"conclusions":             conclusions,
		"open_questions":          openQuestions,
		"recommended_next_steps":  recommendedNextSteps,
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

## Outcome

- Run Status: %s
- Experiment Status: %s
- Outcome: %s
- Interpretation: %s
- Evidence: %s
- Limitations: %s

## Experiment

- Experiment ID: %s
- Proposal ID: %s
- Thread ID: %s
- Provider: %s
- Provider Run ID: %s
- Cost (cents): %d
- Cost Source: %s

## Metrics

%s

## Hypothesis

%s

%s

## Open Questions

- %s

## Recommended Next Steps

- %s
`,
		reportTitle(candidate),
		summary,
		firstNonEmptyString(candidate.RunStatus, "unknown"),
		firstNonEmptyString(candidate.ExperimentStatus, "unknown"),
		conclusions.Outcome,
		conclusions.Interpretation,
		conclusions.Evidence,
		conclusions.Limitations,
		candidate.ExperimentID,
		candidate.ProposalID,
		candidate.ThreadID,
		candidate.ProviderName,
		candidate.ProviderRunID,
		candidate.CostCents,
		firstNonEmptyString(candidate.CostSource, "recorded"),
		renderMetricBullets(metricKeys, metrics),
		candidate.Hypothesis,
		failureMarkdown(candidate),
		strings.Join(openQuestions, "\n- "),
		strings.Join(recommendedNextSteps, "\n- "),
	))
	markdown.WriteString(reviewedWorkspaceMarkdown(candidate))

	return reportPayload, markdown.String(), summary, conclusionsJSON, openQuestionsJSON, recommendedNextStepsJSON, nil
}

func (s *Service) synthesizeReport(ctx context.Context, candidate research.ChroniclerCandidate, metrics map[string]any) (providers.ReportSynthesis, error) {
	request := providers.ReportSynthesisRequest{
		ExperimentID:              candidate.ExperimentID,
		ExperimentName:            candidate.ExperimentName,
		ExperimentStatus:          candidate.ExperimentStatus,
		ProposalID:                candidate.ProposalID,
		ProposalTitle:             candidate.ProposalTitle,
		ProposalSummary:           candidate.ProposalSummary,
		Hypothesis:                candidate.Hypothesis,
		ThreadID:                  candidate.ThreadID,
		RunID:                     candidate.RunID,
		ParentRunID:               candidate.ParentRunID,
		SourceRunKind:             sourceRunKind(candidate),
		RunStatus:                 candidate.RunStatus,
		FailureSummary:            candidate.FailureSummary,
		FailureClass:              candidate.FailureClass,
		FailureStage:              candidate.FailureStage,
		Retryable:                 candidate.Retryable,
		RecommendedOperatorAction: candidate.RecommendedAction,
		ProviderName:              candidate.ProviderName,
		ProviderRunID:             candidate.ProviderRunID,
		Metrics:                   metrics,
		CostCents:                 candidate.CostCents,
		CostSource:                candidate.CostSource,
		WorkspaceURI:              strings.TrimSpace(candidate.WorkspaceURI),
		ReviewedGitSHA:            reviewedGitSHA(candidate),
		Iteration:                 candidate.Iteration,
		ProviderMetadata:          parseObject(candidate.ProviderMetadataJSON),
		RunConfig:                 parseObject(candidate.RunConfigJSON),
		CriticReview:              criticReviewPayload(candidate),
	}

	if s.composer == nil {
		return fallbackReportSynthesis(candidate, metrics, "deterministic_fallback"), nil
	}

	synthesis, err := s.composer.ComposeReport(ctx, request)
	if err != nil {
		if call := providers.AnalysisCallFromError(err); call != nil {
			if _, traceErr := llmtrace.Persist(ctx, s.research, chroniclerPromptVersionParams(), call); traceErr != nil && s.logger != nil {
				s.logger.Warn("persist failed chronicler synthesis trace", "experiment_id", candidate.ExperimentID, "error", traceErr)
			}
		}
		if s.logger != nil {
			s.logger.Warn("chronicler synthesis failed; using deterministic fallback", "experiment_id", candidate.ExperimentID, "error", err)
		}
		fallback := fallbackReportSynthesis(candidate, metrics, "deterministic_fallback_after_provider_error")
		fallback.Conclusions.Limitations = firstNonEmptyString(fallback.Conclusions.Limitations, "Provider synthesis failed; deterministic fallback used.")
		return fallback, nil
	}
	if _, err := llmtrace.Persist(ctx, s.research, chroniclerPromptVersionParams(), synthesis.Call); err != nil {
		return providers.ReportSynthesis{}, fmt.Errorf("persist chronicler llm trace: %w", err)
	}
	return synthesis, nil
}

func fallbackReportSynthesis(candidate research.ChroniclerCandidate, metrics map[string]any, source string) providers.ReportSynthesis {
	status := strings.ToLower(strings.TrimSpace(firstNonEmptyString(candidate.RunStatus, candidate.ExperimentStatus, "unknown")))
	metricText := primaryMetricText(metrics)
	costSource := firstNonEmptyString(candidate.CostSource, "recorded")

	switch status {
	case "succeeded":
		return providers.ReportSynthesis{
			Summary: fmt.Sprintf("%s completed successfully on provider %s. The run cost %d cents (%s) and produced metrics: %s.", candidate.ExperimentName, candidate.ProviderName, candidate.CostCents, costSource, metricText),
			Conclusions: providers.ReportConclusions{
				Outcome:        "succeeded",
				Evidence:       metricText,
				Limitations:    "Deterministic synthesis used recorded run metadata only; operator review is still required before publication.",
				Interpretation: fmt.Sprintf("Generated by %s from a terminal successful run.", source),
				CostProvenance: costSource,
			},
			OpenQuestions:        fallbackOpenQuestions(candidate),
			RecommendedNextSteps: fallbackRecommendedNextSteps(candidate),
		}
	case "failed", "timed_out", "cancelled":
		failure := firstNonEmptyString(candidate.FailureSummary, candidate.FailureClass, "no failure summary recorded")
		return providers.ReportSynthesis{
			Summary: fmt.Sprintf("%s ended as %s on provider %s. Failure signal: %s", candidate.ExperimentName, status, candidate.ProviderName, failure),
			Conclusions: providers.ReportConclusions{
				Outcome:        status,
				Evidence:       failure,
				Limitations:    "Failure reports preserve negative evidence but require operator review before conclusions are promoted.",
				Interpretation: fmt.Sprintf("Generated by %s from a terminal non-success run.", source),
				CostProvenance: costSource,
			},
			OpenQuestions:        fallbackOpenQuestions(candidate),
			RecommendedNextSteps: fallbackRecommendedNextSteps(candidate),
		}
	default:
		return providers.ReportSynthesis{
			Summary: fmt.Sprintf("%s produced an inconclusive report from status %s with metrics: %s.", candidate.ExperimentName, status, metricText),
			Conclusions: providers.ReportConclusions{
				Outcome:        "inconclusive",
				Evidence:       metricText,
				Limitations:    "The terminal state does not provide enough evidence for a stronger classification.",
				Interpretation: fmt.Sprintf("Generated by %s from recorded run metadata.", source),
				CostProvenance: costSource,
			},
			OpenQuestions:        fallbackOpenQuestions(candidate),
			RecommendedNextSteps: fallbackRecommendedNextSteps(candidate),
		}
	}
}

func normalizeConclusions(input providers.ReportConclusions, candidate research.ChroniclerCandidate) providers.ReportConclusions {
	return providers.ReportConclusions{
		Outcome:        firstNonEmptyString(input.Outcome, candidate.RunStatus, "unknown"),
		Evidence:       firstNonEmptyString(input.Evidence, primaryMetricText(parseObject(candidate.MetricsJSON))),
		Limitations:    firstNonEmptyString(input.Limitations, "Operator review is required before publication."),
		Interpretation: firstNonEmptyString(input.Interpretation, "Recorded terminal run evidence summarized for review."),
		CostProvenance: firstNonEmptyString(input.CostProvenance, candidate.CostSource, "recorded"),
	}
}

func fallbackReportSummary(candidate research.ChroniclerCandidate, metrics map[string]any) string {
	status := firstNonEmptyString(candidate.RunStatus, candidate.ExperimentStatus, "unknown")
	if strings.EqualFold(status, "succeeded") {
		return fmt.Sprintf("%s completed successfully on provider %s. The run cost %d cents and produced metrics: %s.", candidate.ExperimentName, candidate.ProviderName, candidate.CostCents, primaryMetricText(metrics))
	}
	return fmt.Sprintf("%s ended with status %s on provider %s. Failure signal: %s", candidate.ExperimentName, status, candidate.ProviderName, firstNonEmptyString(candidate.FailureSummary, "no failure summary recorded"))
}

func fallbackOpenQuestions(candidate research.ChroniclerCandidate) []string {
	status := strings.ToLower(strings.TrimSpace(firstNonEmptyString(candidate.RunStatus, candidate.ExperimentStatus, "unknown")))
	switch status {
	case "succeeded":
		return []string{
			"Which metric movement is strong enough to isolate in the next ablation?",
			"Does this result satisfy the proposal success criteria or need a higher-confidence rerun?",
		}
	case "failed", "timed_out", "cancelled":
		return []string{
			"Is this failure methodological, environmental, provider-related, or an expected negative result?",
			"What minimum rerun or code review is needed before this thread can trust the signal?",
		}
	default:
		return []string{
			"What evidence is missing before this run can be classified?",
			"Should the thread pause, rerun, or branch into a narrower diagnostic?",
		}
	}
}

func fallbackRecommendedNextSteps(candidate research.ChroniclerCandidate) []string {
	status := strings.ToLower(strings.TrimSpace(firstNonEmptyString(candidate.RunStatus, candidate.ExperimentStatus, "unknown")))
	switch status {
	case "succeeded":
		return []string{
			"Compare the captured metrics against the proposal success criteria.",
			"Schedule a targeted ablation or higher-confidence rerun if the signal is promising.",
		}
	case "failed", "timed_out", "cancelled":
		return []string{
			"Classify the failure reason before spending more compute.",
			"Rerun only after reviewing the failure summary, logs, retryability, and recommended operator action.",
		}
	default:
		return []string{
			"Review the run artifacts and decide whether the result is actionable.",
			"Schedule a narrower diagnostic if the existing evidence is incomplete.",
		}
	}
}

func primaryMetricText(metrics map[string]any) string {
	if len(metrics) == 0 {
		return "No metrics were captured."
	}
	keys := make([]string, 0, len(metrics))
	for key := range metrics {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, fmt.Sprintf("%s=%v", key, metrics[key]))
	}
	return strings.Join(pairs, ", ")
}

func nonEmptyStrings(values, fallback []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func failureMarkdown(candidate research.ChroniclerCandidate) string {
	if strings.TrimSpace(candidate.FailureSummary) == "" &&
		strings.TrimSpace(candidate.FailureClass) == "" &&
		strings.TrimSpace(candidate.FailureStage) == "" &&
		strings.TrimSpace(candidate.RecommendedAction) == "" {
		return ""
	}
	return fmt.Sprintf(`## Failure Signal

- Summary: %s
- Class: %s
- Stage: %s
- Retryable: %t
- Recommended Operator Action: %s
`,
		firstNonEmptyString(candidate.FailureSummary, "not recorded"),
		firstNonEmptyString(candidate.FailureClass, "not classified"),
		firstNonEmptyString(candidate.FailureStage, "not classified"),
		candidate.Retryable,
		firstNonEmptyString(candidate.RecommendedAction, "review"),
	)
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

func (s *Service) insertPublishedReportDiscoveryEntry(ctx context.Context, report research.Report) error {
	threadID := report.ThreadID
	var proposalID *string
	if report.ProposalID != nil && strings.TrimSpace(*report.ProposalID) != "" {
		value := strings.TrimSpace(*report.ProposalID)
		proposalID = &value
	}
	payloadJSON, err := json.Marshal(map[string]any{
		"report_id":     report.ID,
		"experiment_id": report.ExperimentID,
		"storage_uri":   report.StorageURI,
		"status":        report.Status,
	})
	if err != nil {
		return fmt.Errorf("marshal chronicler discovery payload: %w", err)
	}

	return s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:       &threadID,
		ProposalID:     proposalID,
		SourceWorkflow: "chronicler",
		EntryType:      "insight",
		Title:          fmt.Sprintf("Published report: %s", report.Title),
		Body:           report.Summary,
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

func chroniclerPromptVersionParams() research.EnsurePromptVersionParams {
	schema := map[string]any{
		"type": "object",
		"required": []string{
			"summary",
			"conclusions",
			"open_questions",
			"recommended_next_steps",
		},
		"additionalProperties": false,
		"properties": map[string]any{
			"summary": map[string]any{"type": "string"},
			"conclusions": map[string]any{
				"type": "object",
				"required": []string{
					"outcome",
					"evidence",
					"limitations",
					"interpretation",
					"cost_provenance",
				},
				"additionalProperties": false,
				"properties": map[string]any{
					"outcome":         map[string]any{"type": "string"},
					"evidence":        map[string]any{"type": "string"},
					"limitations":     map[string]any{"type": "string"},
					"interpretation":  map[string]any{"type": "string"},
					"cost_provenance": map[string]any{"type": "string"},
				},
			},
			"open_questions": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"recommended_next_steps": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
	}
	schemaJSON, _ := json.Marshal(schema)
	return research.EnsurePromptVersionParams{
		Name:             "chronicler-report-synthesis",
		Role:             "chronicler",
		Version:          "v1",
		Template:         "Synthesize a terminal experiment run into a draft report for operator review.",
		OutputSchemaJSON: schemaJSON,
		Status:           "active",
	}
}
