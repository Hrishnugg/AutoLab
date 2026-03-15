package memory

import (
	"testing"
)

func TestSplitIntoChunks(t *testing.T) {
	text := "Paragraph one.\n\nParagraph two.\n\nParagraph three."
	chunks := splitIntoChunks(text, 20, 5)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
}

func TestEmbedTextProducesExpectedDimensions(t *testing.T) {
	vector := embedText("agent benchmark multimodal")
	if len(vector) != embeddingDimensions {
		t.Fatalf("expected %d dimensions, got %d", embeddingDimensions, len(vector))
	}
}
