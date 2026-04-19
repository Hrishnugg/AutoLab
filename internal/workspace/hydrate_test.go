package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveReferenceRepoURLPrecedence(t *testing.T) {
	seed := SeedContext{
		CanonicalURL:        "https://github.com/example/from-canonical",
		SourceMetadataJSON:  json.RawMessage(`{"github_repo":"https://github.com/example/from-item.git","repo_links":["https://github.com/example/from-item-links"]}`),
		ObservationMetadata: []json.RawMessage{json.RawMessage(`{"github_repo":"https://github.com/example/from-observation"}`)},
	}

	got, ok := ResolveReferenceRepoURL(seed)
	if !ok {
		t.Fatal("expected repo url to resolve")
	}
	if got != "https://github.com/example/from-item" {
		t.Fatalf("unexpected repo url %q", got)
	}
}

func TestHydrateContextWritesSourceFilesAndManifest(t *testing.T) {
	layout, err := LayoutForExperiment(t.TempDir(), "thread-1", "exp-1")
	if err != nil {
		t.Fatalf("LayoutForExperiment returned error: %v", err)
	}

	pdfBytes := []byte("%PDF-1.4 fake")
	reader := fakeArtifactReader{
		data: map[string][]byte{
			"file:///tmp/paper.pdf": pdfBytes,
		},
	}
	cloner := fakeRepoCloner{
		expectedURL: "https://github.com/example/reference-repo",
	}

	manifest, err := HydrateContext(context.Background(), layout, ContextHydrationRequest{
		SeedContext: SeedContext{
			ProposalID:          "proposal-1",
			ThreadID:            "thread-1",
			ExperimentID:        "exp-1",
			ProposalTitle:       "Hydration proposal",
			Hypothesis:          "Hydration should materialize persisted context.",
			SourceTitle:         "Seed paper",
			CanonicalURL:        "https://example.com/paper",
			SuccessCriteriaJSON: json.RawMessage(`{"human_readable":["beat baseline"],"criteria":[]}`),
			SourcePDFStorageURI: "file:///tmp/paper.pdf",
			FullText:            "Full text body for the seed paper.",
			SourceMetadataJSON:  json.RawMessage(`{"github_repo":"https://github.com/example/reference-repo"}`),
			ObservationMetadata: []json.RawMessage{json.RawMessage(`{"repo_links":["https://github.com/example/fallback"]}`)},
		},
		ArtifactReader: reader,
		RepoCloner:     &cloner,
	})
	if err != nil {
		t.Fatalf("HydrateContext returned error: %v", err)
	}

	gotPaper, err := os.ReadFile(layout.PaperFile)
	if err != nil {
		t.Fatalf("read paper.pdf: %v", err)
	}
	if !bytes.Equal(gotPaper, pdfBytes) {
		t.Fatalf("paper.pdf mismatch")
	}

	gotFullText, err := os.ReadFile(layout.FullTextFile)
	if err != nil {
		t.Fatalf("read full_text.txt: %v", err)
	}
	if string(gotFullText) != "Full text body for the seed paper.\n" {
		t.Fatalf("unexpected full_text.txt: %q", string(gotFullText))
	}

	sourceBody, err := os.ReadFile(layout.SourceFile)
	if err != nil {
		t.Fatalf("read source.json: %v", err)
	}
	if !bytes.Contains(sourceBody, []byte(`"canonical_url":"https://example.com/paper"`)) {
		t.Fatalf("expected canonical URL in source.json, got %s", string(sourceBody))
	}

	if manifest.ReferenceRepo.Status != "cloned" {
		t.Fatalf("expected cloned repo status, got %+v", manifest.ReferenceRepo)
	}
	if manifest.ReferenceRepo.URL != "https://github.com/example/reference-repo" {
		t.Fatalf("unexpected cloned repo url: %+v", manifest.ReferenceRepo)
	}
	if _, err := os.Stat(filepath.Join(layout.ReferenceRepoDir, "README.md")); err != nil {
		t.Fatalf("expected fake cloned README.md: %v", err)
	}
	if len(manifest.Files) < 3 {
		t.Fatalf("expected context files to be recorded, got %+v", manifest.Files)
	}
}

func TestHydrateContextFailsWhenArtifactURICannotBeRead(t *testing.T) {
	layout, err := LayoutForExperiment(t.TempDir(), "thread-2", "exp-2")
	if err != nil {
		t.Fatalf("LayoutForExperiment returned error: %v", err)
	}

	_, err = HydrateContext(context.Background(), layout, ContextHydrationRequest{
		SeedContext: SeedContext{
			ProposalID:          "proposal-2",
			ThreadID:            "thread-2",
			ExperimentID:        "exp-2",
			ProposalTitle:       "Hydration proposal",
			SourcePDFStorageURI: "file:///tmp/missing.pdf",
		},
		ArtifactReader: fakeArtifactReader{err: errors.New("read failed")},
	})
	if err == nil {
		t.Fatal("expected hydration error")
	}
}

func TestHydrateContextCloneFailureIsRecorded(t *testing.T) {
	layout, err := LayoutForExperiment(t.TempDir(), "thread-3", "exp-3")
	if err != nil {
		t.Fatalf("LayoutForExperiment returned error: %v", err)
	}

	manifest, err := HydrateContext(context.Background(), layout, ContextHydrationRequest{
		SeedContext: SeedContext{
			ProposalID:         "proposal-3",
			ThreadID:           "thread-3",
			ExperimentID:       "exp-3",
			ProposalTitle:      "Hydration proposal",
			SourceMetadataJSON: json.RawMessage(`{"github_repo":"https://github.com/example/will-fail"}`),
		},
		RepoCloner: errRepoCloner{err: errors.New("clone failed")},
	})
	if err != nil {
		t.Fatalf("expected non-fatal clone failure, got error: %v", err)
	}
	if manifest.ReferenceRepo.Status != "failed" {
		t.Fatalf("expected failed repo status, got %+v", manifest.ReferenceRepo)
	}
	if manifest.ReferenceRepo.Error == "" {
		t.Fatalf("expected repo error message, got %+v", manifest.ReferenceRepo)
	}
}

type fakeArtifactReader struct {
	data map[string][]byte
	err  error
}

func (f fakeArtifactReader) ReadURI(_ context.Context, storageURI string) ([]byte, string, error) {
	if f.err != nil {
		return nil, "", f.err
	}
	body, ok := f.data[storageURI]
	if !ok {
		return nil, "", errors.New("not found")
	}
	return append([]byte(nil), body...), storageURI, nil
}

type fakeRepoCloner struct {
	expectedURL string
}

func (f *fakeRepoCloner) Clone(_ context.Context, repoURL, targetDir string) error {
	if f.expectedURL != "" && repoURL != f.expectedURL {
		return errors.New("unexpected repo url")
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(targetDir, "README.md"), []byte("# fake repo\n"), 0o644)
}

type errRepoCloner struct {
	err error
}

func (e errRepoCloner) Clone(_ context.Context, _ string, _ string) error {
	return e.err
}
