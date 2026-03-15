package engineer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

type Dispatcher interface {
	Dispatch(context.Context, DispatchRequest) (DispatchResult, error)
}

type Syncer interface {
	Sync(context.Context, SyncRequest) (SyncResult, error)
}

type DispatchRequest struct {
	Limit int `json:"limit"`
}

type DispatchResult struct {
	Processed           int      `json:"processed"`
	Dispatched          int      `json:"dispatched"`
	ExistingExperiments int      `json:"existing_experiments"`
	ExperimentIDs       []string `json:"experiment_ids"`
	RunIDs              []string `json:"run_ids"`
}

type SyncRequest struct {
	Limit int `json:"limit"`
}

type SyncResult struct {
	Processed     int      `json:"processed"`
	Succeeded     int      `json:"succeeded"`
	Failed        int      `json:"failed"`
	Running       int      `json:"running"`
	Cancelled     int      `json:"cancelled"`
	ExperimentIDs []string `json:"experiment_ids"`
	RunIDs        []string `json:"run_ids"`
}

type Service struct {
	logger          *slog.Logger
	research        *research.Store
	providers       *providers.Registry
	storage         *storage.LocalStore
	defaultProvider string
}

func NewService(logger *slog.Logger, researchStore *research.Store, providerRegistry *providers.Registry, artifactStore *storage.LocalStore, defaultProvider string) *Service {
	return &Service{
		logger:          logger,
		research:        researchStore,
		providers:       providerRegistry,
		storage:         artifactStore,
		defaultProvider: defaultProvider,
	}
}

func (s *Service) Dispatch(ctx context.Context, req DispatchRequest) (DispatchResult, error) {
	if s.research == nil {
		return DispatchResult{}, fmt.Errorf("engineer service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	provider, err := s.providers.Get(s.defaultProvider)
	if err != nil {
		return DispatchResult{}, err
	}

	candidates, err := s.research.ListEngineerDispatchCandidates(ctx, limit)
	if err != nil {
		return DispatchResult{}, err
	}

	result := DispatchResult{
		Processed:     len(candidates),
		ExperimentIDs: make([]string, 0, len(candidates)),
		RunIDs:        make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		runSpec, experimentSpec, runConfigJSON, datasetRefsJSON, budgetCents, err := s.buildRunArtifacts(candidate)
		if err != nil {
			return DispatchResult{}, err
		}

		providerRun, err := provider.LaunchRun(ctx, runSpec)
		if err != nil {
			return DispatchResult{}, fmt.Errorf("launch provider run for proposal %s: %w", candidate.ProposalID, err)
		}

		experiment, run, created, err := s.research.CreateExperimentWithRun(ctx, research.CreateExperimentWithRunParams{
			ProposalID:       candidate.ProposalID,
			ThreadID:         candidate.ThreadID,
			Name:             experimentName(candidate.ProposalTitle),
			Objective:        candidate.Hypothesis,
			TemplateName:     runSpec.TemplateName,
			SpecJSON:         experimentSpec,
			ExperimentStatus: translateRunStatus(providerRun.Status),
			BudgetCents:      budgetCents,
			ProviderName:     provider.Name(),
			ProviderRunID:    providerRun.ProviderRunID,
			RunStatus:        providerRun.Status,
			CodeRef:          "experiments/templates/paper_reproduction_v1",
			DatasetRefsJSON:  datasetRefsJSON,
			EnvironmentRef:   "python:3.11",
			Seed:             42,
			RunConfigJSON:    runConfigJSON,
		})
		if err != nil {
			return DispatchResult{}, err
		}

		if created {
			result.Dispatched++
			result.ExperimentIDs = append(result.ExperimentIDs, experiment.ID)
			result.RunIDs = append(result.RunIDs, run.ID)
		} else {
			result.ExistingExperiments++
		}
	}

	return result, nil
}

func (s *Service) Sync(ctx context.Context, req SyncRequest) (SyncResult, error) {
	if s.research == nil {
		return SyncResult{}, fmt.Errorf("engineer service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 25
	}

	candidates, err := s.research.ListEngineerSyncCandidates(ctx, limit)
	if err != nil {
		return SyncResult{}, err
	}

	result := SyncResult{
		Processed:     len(candidates),
		ExperimentIDs: make([]string, 0, len(candidates)),
		RunIDs:        make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		provider, err := s.providers.Get(candidate.ProviderName)
		if err != nil {
			return SyncResult{}, err
		}

		status, err := provider.GetRun(ctx, candidate.ProviderRunID)
		if err != nil {
			return SyncResult{}, fmt.Errorf("get provider run status for %s: %w", candidate.RunID, err)
		}

		metricsJSON, err := json.Marshal(status.Metrics)
		if err != nil {
			return SyncResult{}, fmt.Errorf("marshal metrics: %w", err)
		}

		if err := s.research.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
			ExperimentID: candidate.ExperimentID,
			RunID:        candidate.RunID,
			Status:       status.Status,
			MetricsJSON:  metricsJSON,
			CostCents:    status.CostCents,
			StartedAt:    status.StartedAt,
			FinishedAt:   status.FinishedAt,
		}); err != nil {
			return SyncResult{}, err
		}

		if isTerminalRunStatus(status.Status) {
			if err := s.persistRunOutputs(ctx, candidate, status, metricsJSON); err != nil {
				return SyncResult{}, err
			}
		}

		result.ExperimentIDs = append(result.ExperimentIDs, candidate.ExperimentID)
		result.RunIDs = append(result.RunIDs, candidate.RunID)

		switch status.Status {
		case "succeeded":
			result.Succeeded++
		case "failed", "timed_out":
			result.Failed++
		case "cancelled":
			result.Cancelled++
		default:
			result.Running++
		}
	}

	return result, nil
}

func (s *Service) buildRunArtifacts(candidate research.EngineerDispatchCandidate) (providers.RunSpec, json.RawMessage, json.RawMessage, json.RawMessage, int64, error) {
	budgetCents := estimateBudgetCents(candidate.ComputeEstimateJSON)
	templateName := "paper_reproduction_v1"

	specMap := map[string]any{
		"proposal_id":      candidate.ProposalID,
		"thread_id":        candidate.ThreadID,
		"title":            candidate.ProposalTitle,
		"summary":          candidate.ProposalSummary,
		"hypothesis":       candidate.Hypothesis,
		"execution_plan":   rawJSONToAny(candidate.ExecutionPlanJSON),
		"evaluation_plan":  rawJSONToAny(candidate.EvaluationPlanJSON),
		"compute_estimate": rawJSONToAny(candidate.ComputeEstimateJSON),
		"risk_assessment":  rawJSONToAny(candidate.RiskAssessmentJSON),
		"approved_by":      candidate.ApprovedBy,
	}
	specJSON, err := json.Marshal(specMap)
	if err != nil {
		return providers.RunSpec{}, nil, nil, nil, 0, fmt.Errorf("marshal experiment spec: %w", err)
	}

	runConfigJSON, err := json.Marshal(map[string]any{
		"provider":      s.defaultProvider,
		"template_name": templateName,
		"command":       []string{"python", "-m", "autolab.templates.paper_reproduction"},
		"timeout":       "12h",
		"budget_cents":  budgetCents,
	})
	if err != nil {
		return providers.RunSpec{}, nil, nil, nil, 0, fmt.Errorf("marshal run config: %w", err)
	}

	datasetRefsJSON, err := json.Marshal([]string{"seed-paper-datasets"})
	if err != nil {
		return providers.RunSpec{}, nil, nil, nil, 0, fmt.Errorf("marshal dataset refs: %w", err)
	}

	return providers.RunSpec{
		ProposalID:   candidate.ProposalID,
		ThreadID:     candidate.ThreadID,
		TemplateName: templateName,
		BudgetCents:  budgetCents,
		Spec:         specMap,
	}, specJSON, runConfigJSON, datasetRefsJSON, budgetCents, nil
}

func (s *Service) persistRunOutputs(ctx context.Context, candidate research.EngineerSyncCandidate, status providers.ProviderRunStatus, metricsJSON []byte) error {
	logJSON, err := json.Marshal(map[string]any{
		"summary":     status.Summary,
		"metrics":     status.Metrics,
		"log_payload": status.LogPayload,
		"synced_at":   time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("marshal run log: %w", err)
	}

	if s.storage != nil {
		storageURI, checksum, sizeBytes, err := s.saveEvalLog(ctx, candidate.RunID, logJSON)
		if err != nil {
			return err
		}

		metadataJSON, err := json.Marshal(map[string]any{
			"provider_name":   candidate.ProviderName,
			"provider_run_id": candidate.ProviderRunID,
			"status":          status.Status,
		})
		if err != nil {
			return fmt.Errorf("marshal eval log metadata: %w", err)
		}

		if err := s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
			OwnerKind:    "experiment_run",
			OwnerID:      candidate.RunID,
			ArtifactKind: "eval_log",
			StorageURI:   storageURI,
			ContentType:  "application/json",
			Checksum:     checksum,
			SizeBytes:    sizeBytes,
			MetadataJSON: metadataJSON,
		}); err != nil {
			return err
		}
	}

	discoveryPayloadJSON, err := json.Marshal(map[string]any{
		"metrics":       rawJSONToAny(metricsJSON),
		"provider_name": candidate.ProviderName,
		"status":        status.Status,
		"cost_cents":    status.CostCents,
	})
	if err != nil {
		return fmt.Errorf("marshal discovery payload: %w", err)
	}

	threadID := candidate.ThreadID
	proposalID := candidate.ProposalID
	runID := candidate.RunID
	if err := s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:        &threadID,
		ProposalID:      &proposalID,
		ExperimentRunID: &runID,
		SourceWorkflow:  "engineer",
		EntryType:       discoveryEntryType(status.Status),
		Title:           fmt.Sprintf("Experiment %s %s", candidate.ExperimentName, status.Status),
		Body:            status.Summary,
		PayloadJSON:     discoveryPayloadJSON,
	}); err != nil {
		return err
	}

	return nil
}

func (s *Service) saveEvalLog(ctx context.Context, runID string, data []byte) (string, string, int64, error) {
	storageURI, err := s.storage.Save(ctx, fmt.Sprintf("experiment_runs/%s/eval_log.json", runID), data)
	if err != nil {
		return "", "", 0, fmt.Errorf("persist eval log artifact: %w", err)
	}

	checksum := sha256.Sum256(data)
	return storageURI, hex.EncodeToString(checksum[:]), int64(len(data)), nil
}

func experimentName(proposalTitle string) string {
	return fmt.Sprintf("Experiment: %s", strings.TrimSpace(proposalTitle))
}

func estimateBudgetCents(computeEstimateJSON json.RawMessage) int64 {
	var payload struct {
		Tier string `json:"tier"`
	}
	_ = json.Unmarshal(computeEstimateJSON, &payload)

	switch strings.ToLower(strings.TrimSpace(payload.Tier)) {
	case "small":
		return 1500
	case "large":
		return 10000
	default:
		return 4000
	}
}

func rawJSONToAny(data json.RawMessage) any {
	if len(data) == 0 {
		return map[string]any{}
	}

	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return string(data)
	}
	return value
}

func translateRunStatus(status string) string {
	switch status {
	case "starting", "running":
		return "running"
	case "queued":
		return "queued"
	case "succeeded":
		return "succeeded"
	case "failed", "timed_out":
		return "failed"
	case "cancelled":
		return "cancelled"
	default:
		return "queued"
	}
}

func isTerminalRunStatus(status string) bool {
	switch status {
	case "succeeded", "failed", "cancelled", "timed_out":
		return true
	default:
		return false
	}
}

func discoveryEntryType(status string) string {
	if status == "succeeded" {
		return "result"
	}
	return "warning"
}
