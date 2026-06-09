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

func TestEncodeVectorLiteral(t *testing.T) {
	got := encodeVectorLiteral([]float32{0.125, -0.25, 1})
	want := "[0.125000,-0.250000,1.000000]"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
