package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"
)

type ArtifactReader interface {
	ReadURI(ctx context.Context, storageURI string) ([]byte, string, error)
}

type RepoCloner interface {
	Clone(ctx context.Context, repoURL, targetDir string) error
}

type GitRepoCloner struct {
	GitBinary string
}

type SeedContext struct {
	ProposalID           string
	ThreadID             string
	ExperimentID         string
	ProposalTitle        string
	ProposalSummary      string
	Hypothesis           string
	SourceResearchItemID string
	SourceTitle          string
	CanonicalURL         string
	SuccessCriteriaJSON  json.RawMessage
	SourceMetadataJSON   json.RawMessage
	ObservationMetadata  []json.RawMessage
	SourcePDFStorageURI  string
	FullText             string
}

type ContextHydrationRequest struct {
	SeedContext    SeedContext
	ArtifactReader ArtifactReader
	RepoCloner     RepoCloner
}

type ContextManifest struct {
	GeneratedAt   time.Time            `json:"generated_at"`
	ProposalID    string               `json:"proposal_id"`
	ThreadID      string               `json:"thread_id"`
	ExperimentID  string               `json:"experiment_id"`
	Files         []string             `json:"files"`
	ReferenceRepo ContextReferenceRepo `json:"reference_repo"`
}

type ContextReferenceRepo struct {
	URL    string `json:"url,omitempty"`
	Path   string `json:"path,omitempty"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type sourceFilePayload struct {
	ProposalID           string            `json:"proposal_id"`
	ThreadID             string            `json:"thread_id"`
	ExperimentID         string            `json:"experiment_id"`
	ProposalTitle        string            `json:"proposal_title"`
	ProposalSummary      string            `json:"proposal_summary"`
	Hypothesis           string            `json:"hypothesis"`
	SourceResearchItemID string            `json:"source_research_item_id,omitempty"`
	SourceTitle          string            `json:"source_title,omitempty"`
	CanonicalURL         string            `json:"canonical_url,omitempty"`
	SuccessCriteriaJSON  json.RawMessage   `json:"success_criteria_json,omitempty"`
	SourceMetadataJSON   json.RawMessage   `json:"source_metadata,omitempty"`
	ObservationMetadata  []json.RawMessage `json:"observation_metadata,omitempty"`
}

func (c GitRepoCloner) Clone(ctx context.Context, repoURL, targetDir string) error {
	gitBinary := strings.TrimSpace(c.GitBinary)
	if gitBinary == "" {
		gitBinary = "git"
	}
	cmd := exec.CommandContext(ctx, gitBinary, "clone", "--depth=1", repoURL, targetDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git clone: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func ResolveReferenceRepoURL(seed SeedContext) (string, bool) {
	candidates := make([]string, 0, 5)
	if value := metadataString(seed.SourceMetadataJSON, "github_repo"); value != "" {
		candidates = append(candidates, value)
	}
	candidates = append(candidates, metadataStringSlice(seed.SourceMetadataJSON, "repo_links")...)
	for _, raw := range seed.ObservationMetadata {
		if value := metadataString(raw, "github_repo"); value != "" {
			candidates = append(candidates, value)
		}
		candidates = append(candidates, metadataStringSlice(raw, "repo_links")...)
	}
	if strings.TrimSpace(seed.CanonicalURL) != "" {
		candidates = append(candidates, strings.TrimSpace(seed.CanonicalURL))
	}
	for _, candidate := range candidates {
		if normalized, ok := normalizeGitHubRepoURL(candidate); ok {
			return normalized, true
		}
	}
	return "", false
}

func HydrateContext(ctx context.Context, layout Layout, req ContextHydrationRequest) (ContextManifest, error) {
	if err := os.MkdirAll(layout.Context, 0o755); err != nil {
		return ContextManifest{}, fmt.Errorf("create context directory: %w", err)
	}

	manifest := ContextManifest{
		GeneratedAt:  time.Now().UTC(),
		ProposalID:   strings.TrimSpace(req.SeedContext.ProposalID),
		ThreadID:     strings.TrimSpace(req.SeedContext.ThreadID),
		ExperimentID: strings.TrimSpace(req.SeedContext.ExperimentID),
		Files:        make([]string, 0, 4),
		ReferenceRepo: ContextReferenceRepo{
			Status: "not_requested",
		},
	}

	if storageURI := strings.TrimSpace(req.SeedContext.SourcePDFStorageURI); storageURI != "" {
		if req.ArtifactReader == nil {
			return ContextManifest{}, fmt.Errorf("artifact reader is required to hydrate source pdf")
		}
		body, _, err := req.ArtifactReader.ReadURI(ctx, storageURI)
		if err != nil {
			return ContextManifest{}, fmt.Errorf("read source pdf artifact: %w", err)
		}
		if err := os.WriteFile(layout.PaperFile, body, 0o644); err != nil {
			return ContextManifest{}, fmt.Errorf("write paper.pdf: %w", err)
		}
		manifest.Files = append(manifest.Files, "paper.pdf")
	}

	if text := strings.TrimSpace(req.SeedContext.FullText); text != "" {
		if err := os.WriteFile(layout.FullTextFile, []byte(text+"\n"), 0o644); err != nil {
			return ContextManifest{}, fmt.Errorf("write full_text.txt: %w", err)
		}
		manifest.Files = append(manifest.Files, "full_text.txt")
	}

	sourcePayload := sourceFilePayload{
		ProposalID:           req.SeedContext.ProposalID,
		ThreadID:             req.SeedContext.ThreadID,
		ExperimentID:         req.SeedContext.ExperimentID,
		ProposalTitle:        req.SeedContext.ProposalTitle,
		ProposalSummary:      req.SeedContext.ProposalSummary,
		Hypothesis:           req.SeedContext.Hypothesis,
		SourceResearchItemID: req.SeedContext.SourceResearchItemID,
		SourceTitle:          req.SeedContext.SourceTitle,
		CanonicalURL:         req.SeedContext.CanonicalURL,
		SuccessCriteriaJSON:  req.SeedContext.SuccessCriteriaJSON,
		SourceMetadataJSON:   req.SeedContext.SourceMetadataJSON,
		ObservationMetadata:  req.SeedContext.ObservationMetadata,
	}
	sourceBody, err := json.Marshal(sourcePayload)
	if err != nil {
		return ContextManifest{}, fmt.Errorf("marshal source payload: %w", err)
	}
	if err := os.WriteFile(layout.SourceFile, sourceBody, 0o644); err != nil {
		return ContextManifest{}, fmt.Errorf("write source.json: %w", err)
	}
	manifest.Files = append(manifest.Files, "source.json")

	if repoURL, ok := ResolveReferenceRepoURL(req.SeedContext); ok {
		manifest.ReferenceRepo.URL = repoURL
		repoCloner := req.RepoCloner
		if repoCloner == nil {
			repoCloner = GitRepoCloner{GitBinary: "git"}
		}
		if err := repoCloner.Clone(ctx, repoURL, layout.ReferenceRepoDir); err != nil {
			manifest.ReferenceRepo.Status = "failed"
			manifest.ReferenceRepo.Error = err.Error()
		} else {
			manifest.ReferenceRepo.Status = "cloned"
			manifest.ReferenceRepo.Path = layout.ReferenceRepoDir
			manifest.Files = append(manifest.Files, "reference_repo/")
		}
	}

	manifestBody, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return ContextManifest{}, fmt.Errorf("marshal context manifest: %w", err)
	}
	if err := os.WriteFile(layout.ContextManifestFile, manifestBody, 0o644); err != nil {
		return ContextManifest{}, fmt.Errorf("write context manifest: %w", err)
	}

	return manifest, nil
}

func metadataString(raw json.RawMessage, key string) string {
	if len(raw) == 0 {
		return ""
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ""
	}
	value, ok := parsed[key]
	if !ok {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func metadataStringSlice(raw json.RawMessage, key string) []string {
	if len(raw) == 0 {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	value, ok := parsed[key]
	if !ok {
		return nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		out = append(out, text)
	}
	return out
}

func normalizeGitHubRepoURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, "github.com") {
		return "", false
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return "", false
	}
	segments := strings.Split(strings.Trim(path.Clean(parsed.Path), "/"), "/")
	if len(segments) != 2 {
		return "", false
	}
	owner := strings.TrimSpace(segments[0])
	repo := strings.TrimSuffix(strings.TrimSpace(segments[1]), ".git")
	if owner == "" || repo == "" {
		return "", false
	}
	return "https://github.com/" + owner + "/" + repo, true
}
