package council

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestMergeCouncilRetryEvidencePreservesExistingContext(t *testing.T) {
	existing := json.RawMessage(`{
		"escalation_summary": "Original escalation summary",
		"recommendation_counts": {"revise": 3},
		"retry_count": 1
	}`)

	mergedRaw, err := mergeCouncilRetryEvidence(existing, errors.New("provider timeout"))
	if err != nil {
		t.Fatalf("mergeCouncilRetryEvidence returned error: %v", err)
	}

	var merged map[string]any
	if err := json.Unmarshal(mergedRaw, &merged); err != nil {
		t.Fatalf("decode merged evidence: %v", err)
	}

	if merged["escalation_summary"] != "Original escalation summary" {
		t.Fatalf("expected original escalation summary to be preserved, got %#v", merged["escalation_summary"])
	}
	if merged["last_retry_error"] != "provider timeout" {
		t.Fatalf("expected retry error to be recorded, got %#v", merged["last_retry_error"])
	}
	if merged["retry_count"] != float64(2) {
		t.Fatalf("expected retry_count 2, got %#v", merged["retry_count"])
	}
}
