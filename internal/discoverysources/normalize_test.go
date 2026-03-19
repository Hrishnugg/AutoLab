package discoverysources

import "testing"

func TestBuildResearchParams(t *testing.T) {
	item := Item{
		Kind:         "paper",
		Source:       "openalex",
		ExternalID:   "W123",
		Title:        "Test Paper",
		Summary:      "A concise abstract for testing.",
		CanonicalURL: "https://openalex.org/W123",
		Authors:      []string{"Alice", "Bob"},
		Tags:         []string{"machine-learning", "agents"},
		Metadata: map[string]any{
			"foo": "bar",
		},
	}

	itemParams, docParams, err := BuildResearchParams(item, "paper", "ai_ml")
	if err != nil {
		t.Fatalf("BuildResearchParams returned error: %v", err)
	}

	if itemParams.Source != "openalex" {
		t.Fatalf("unexpected source: %q", itemParams.Source)
	}
	if itemParams.ExternalID != "W123" {
		t.Fatalf("unexpected external id: %q", itemParams.ExternalID)
	}
	if itemParams.Status != "ingested" {
		t.Fatalf("unexpected status: %q", itemParams.Status)
	}
	if itemParams.Subdomain != "machine-learning" {
		t.Fatalf("unexpected subdomain: %q", itemParams.Subdomain)
	}
	if docParams.ContentType != "abstract" {
		t.Fatalf("unexpected content type: %q", docParams.ContentType)
	}
	if docParams.TokenCount == 0 {
		t.Fatalf("expected token count > 0")
	}
}

func TestBuildResearchParamsUsesItemKindForDocumentContentType(t *testing.T) {
	item := Item{
		Kind:         "repo",
		Source:       "github",
		ExternalID:   "123",
		Title:        "Test Repo",
		Summary:      "Repository summary.",
		CanonicalURL: "https://github.com/example/repo",
	}

	itemParams, docParams, err := BuildResearchParams(item, "paper", "ai_ml")
	if err != nil {
		t.Fatalf("BuildResearchParams returned error: %v", err)
	}

	if itemParams.Kind != "repo" {
		t.Fatalf("unexpected kind: %q", itemParams.Kind)
	}
	if docParams.ContentType != "readme" {
		t.Fatalf("unexpected content type: %q", docParams.ContentType)
	}
	if docParams.StorageURI == "" || docParams.StorageURI == "inline://github/123/abstract/" {
		t.Fatalf("expected readme storage uri, got %q", docParams.StorageURI)
	}
}

func TestBuildResearchParamsDerivesCanonicalKeyForPapers(t *testing.T) {
	item := Item{
		Kind:         "paper",
		Source:       "openalex",
		ExternalID:   "W123",
		Title:        "Merged Paper",
		Summary:      "Summary",
		CanonicalURL: "https://arxiv.org/abs/2501.12345",
		Metadata: map[string]any{
			"doi": "",
		},
	}

	itemParams, _, err := BuildResearchParams(item, "paper", "ai_ml")
	if err != nil {
		t.Fatalf("BuildResearchParams returned error: %v", err)
	}
	if itemParams.CanonicalKey != "arxiv:2501.12345" {
		t.Fatalf("unexpected canonical key: %q", itemParams.CanonicalKey)
	}
}

func TestBuildResearchParamsValidatesRequiredFields(t *testing.T) {
	_, _, err := BuildResearchParams(Item{ExternalID: "id-only"}, "paper", "ai_ml")
	if err == nil {
		t.Fatalf("expected source validation error")
	}

	_, _, err = BuildResearchParams(Item{Source: "openalex"}, "paper", "ai_ml")
	if err == nil {
		t.Fatalf("expected external id validation error")
	}
}
