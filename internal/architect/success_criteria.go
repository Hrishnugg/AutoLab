package architect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type persistedSuccessCriteria struct {
	HumanReadable []string                  `json:"human_readable"`
	Criteria      []providers.CriterionSpec `json:"criteria"`
}

func normalizeSuccessCriteria(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func normalizeCriterionSpecs(specs []providers.CriterionSpec) []providers.CriterionSpec {
	out := make([]providers.CriterionSpec, 0, len(specs))
	for _, spec := range specs {
		spec.Name = strings.TrimSpace(spec.Name)
		spec.Direction = strings.TrimSpace(spec.Direction)
		spec.Unit = strings.TrimSpace(spec.Unit)
		spec.Baseline = strings.TrimSpace(spec.Baseline)
		spec.Notes = strings.TrimSpace(spec.Notes)
		if spec.Name == "" {
			continue
		}
		out = append(out, spec)
	}
	return out
}

func buildSuccessCriteriaPayload(human []string, specs []providers.CriterionSpec) (json.RawMessage, error) {
	payload := persistedSuccessCriteria{
		HumanReadable: normalizeSuccessCriteria(human),
		Criteria:      normalizeCriterionSpecs(specs),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal success criteria payload: %w", err)
	}
	return body, nil
}

func extractHumanSuccessCriteria(evaluationPlanJSON json.RawMessage) []string {
	if len(bytes.TrimSpace(evaluationPlanJSON)) == 0 {
		return nil
	}

	var payload struct {
		SuccessCriteria []string `json:"success_criteria"`
	}
	if err := json.Unmarshal(evaluationPlanJSON, &payload); err != nil {
		return nil
	}

	return normalizeSuccessCriteria(payload.SuccessCriteria)
}

func hasPersistedSuccessCriteria(payload json.RawMessage) bool {
	if len(bytes.TrimSpace(payload)) == 0 {
		return false
	}

	var parsed persistedSuccessCriteria
	if err := json.Unmarshal(payload, &parsed); err != nil {
		trimmed := strings.TrimSpace(string(payload))
		return trimmed != "" && trimmed != "{}"
	}

	return len(normalizeSuccessCriteria(parsed.HumanReadable)) > 0 || len(normalizeCriterionSpecs(parsed.Criteria)) > 0
}

func (s *Service) persistProposalSuccessCriteria(
	ctx context.Context,
	proposalID string,
	human []string,
	specs []providers.CriterionSpec,
	evaluationPlanJSON json.RawMessage,
) error {
	if s.research == nil {
		return fmt.Errorf("research store not configured")
	}

	human = normalizeSuccessCriteria(human)
	if len(human) == 0 {
		human = extractHumanSuccessCriteria(evaluationPlanJSON)
	}

	body, err := buildSuccessCriteriaPayload(human, specs)
	if err != nil {
		return err
	}

	if err := s.research.SetProposalSuccessCriteria(ctx, proposalID, body); err != nil {
		return fmt.Errorf("persist proposal success criteria: %w", err)
	}

	return nil
}

func (s *Service) persistRevisionProposalSuccessCriteria(
	ctx context.Context,
	proposalID string,
	source research.ThreadPlanningProposal,
	revision providers.ThreadProgramProposalRevision,
) error {
	if len(normalizeSuccessCriteria(revision.SuccessCriteria)) > 0 {
		return s.persistProposalSuccessCriteria(ctx, proposalID, revision.SuccessCriteria, nil, source.EvaluationPlanJSON)
	}
	if hasPersistedSuccessCriteria(source.SuccessCriteriaJSON) {
		if err := s.research.SetProposalSuccessCriteria(ctx, proposalID, source.SuccessCriteriaJSON); err != nil {
			return fmt.Errorf("copy source success criteria: %w", err)
		}
		return nil
	}
	return s.persistProposalSuccessCriteria(ctx, proposalID, nil, nil, source.EvaluationPlanJSON)
}
