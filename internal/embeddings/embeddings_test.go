package embeddings

import (
	"context"
	"strings"
	"testing"
)

func TestMockProviderProducesExpectedDimensions(t *testing.T) {
	provider := NewMockProvider(4)
	result, err := provider.Embed(context.Background(), Request{
		Inputs: []Input{{Text: "agent benchmark multimodal"}},
	})
	if err != nil {
		t.Fatalf("Embed returned error: %v", err)
	}

	if err := ValidateResponse(provider.Identity(), result, 1); err != nil {
		t.Fatalf("ValidateResponse returned error: %v", err)
	}
	if len(result.Embeddings[0]) != 4 {
		t.Fatalf("expected 4 dimensions, got %d", len(result.Embeddings[0]))
	}
}

func TestValidateResponseRejectsCountAndDimensionMismatch(t *testing.T) {
	identity := Identity{
		Provider:   "gemini",
		Model:      "gemini-embeddings-2",
		Dimensions: 3,
		Version:    "test-v1",
	}

	err := ValidateResponse(identity, Response{Embeddings: [][]float32{{1, 2, 3}}}, 2)
	if err == nil || !strings.Contains(err.Error(), "response count") {
		t.Fatalf("expected count mismatch error, got %v", err)
	}

	err = ValidateResponse(identity, Response{Embeddings: [][]float32{{1, 2}}}, 1)
	if err == nil || !strings.Contains(err.Error(), "dimensions") {
		t.Fatalf("expected dimension mismatch error, got %v", err)
	}
}
