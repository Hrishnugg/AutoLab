package fulltext

import (
	"strings"
	"testing"

	pdf "github.com/ledongthuc/pdf"
)

func TestReconstructPageTextPreservesWordBoundaries(t *testing.T) {
	items := []pdf.Text{
		{S: "Hello", X: 10, Y: 100, W: 20, FontSize: 12},
		{S: "world", X: 40, Y: 100, W: 22, FontSize: 12},
		{S: "Next", X: 10, Y: 80, W: 16, FontSize: 12},
		{S: "line", X: 32, Y: 80, W: 14, FontSize: 12},
	}

	text := reconstructPageText(items)
	if !strings.Contains(text, "Hello world") {
		t.Fatalf("expected reconstructed text to contain word boundary, got %q", text)
	}
	if !strings.Contains(text, "Next line") {
		t.Fatalf("expected reconstructed text to contain second line, got %q", text)
	}
}
