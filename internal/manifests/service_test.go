package manifests

import (
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestBuildManifestArtifacts(t *testing.T) {
	service := NewService(nil, nil, nil)
	now := time.Now()
	reportID := "report-1"
	experimentID := "experiment-1"

	markdown, payloadJSON, sourceRefsJSON, metadataJSON, err := service.buildManifestArtifacts(
		3,
		"Manifest summary",
		[]research.Report{{
			ID:           reportID,
			ExperimentID: &experimentID,
			Title:        "Report title",
			Summary:      "Report summary",
			Status:       "published",
			CreatedAt:    now,
		}},
		[]research.DiscoveryEntry{{
			ID:             "entry-1",
			SourceWorkflow: "engineer",
			EntryType:      "result",
			Title:          "Discovery title",
			Body:           "Discovery body",
			CreatedAt:      now,
		}},
		[]research.ThreadSummary{{
			ID:    "thread-1",
			Slug:  "thread-1",
			Title: "Thread title",
		}},
	)
	if err != nil {
		t.Fatalf("buildManifestArtifacts returned error: %v", err)
	}
	if len(payloadJSON) == 0 || len(sourceRefsJSON) == 0 || len(metadataJSON) == 0 {
		t.Fatal("expected serialized manifest outputs")
	}
	if !strings.Contains(markdown, "Global Manifest v3") {
		t.Fatalf("expected versioned markdown header, got %q", markdown)
	}
}
