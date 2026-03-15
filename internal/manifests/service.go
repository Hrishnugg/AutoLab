package manifests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

type Rebuilder interface {
	Rebuild(context.Context, RebuildRequest) (RebuildResult, error)
}

type RebuildRequest struct {
	Scope string `json:"scope"`
}

type RebuildResult struct {
	Published bool               `json:"published"`
	Manifest  *research.Manifest `json:"manifest"`
}

type Service struct {
	logger   *slog.Logger
	research *research.Store
	storage  *storage.LocalStore
}

func NewService(logger *slog.Logger, researchStore *research.Store, artifactStore *storage.LocalStore) *Service {
	return &Service{
		logger:   logger,
		research: researchStore,
		storage:  artifactStore,
	}
}

func (s *Service) Rebuild(ctx context.Context, req RebuildRequest) (RebuildResult, error) {
	if s.research == nil {
		return RebuildResult{}, fmt.Errorf("manifest service not configured")
	}

	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		scope = "global"
	}
	if scope != "global" {
		return RebuildResult{}, fmt.Errorf("only global manifest rebuild is implemented in v1")
	}

	reports, err := s.research.ListPublishedReports(ctx, 10)
	if err != nil {
		return RebuildResult{}, err
	}
	discoveryEntries, err := s.research.ListDiscoveryEntries(ctx, 20)
	if err != nil {
		return RebuildResult{}, err
	}
	threads, err := s.research.ListActiveThreads(ctx, 10)
	if err != nil {
		return RebuildResult{}, err
	}

	if len(reports) == 0 && len(discoveryEntries) == 0 {
		return RebuildResult{Published: false, Manifest: nil}, nil
	}

	version, err := s.research.NextManifestVersion(ctx, scope, nil)
	if err != nil {
		return RebuildResult{}, err
	}

	summary := fmt.Sprintf(
		"Global manifest v%d summarizing %d published reports, %d discovery entries, and %d active threads.",
		version,
		len(reports),
		len(discoveryEntries),
		len(threads),
	)

	markdown, payloadJSON, sourceRefsJSON, metadataJSON, err := s.buildManifestArtifacts(version, summary, reports, discoveryEntries, threads)
	if err != nil {
		return RebuildResult{}, err
	}

	storageURI, checksum, sizeBytes, err := s.saveArtifact(ctx, fmt.Sprintf("manifests/global/v%d/manifest.md", version), []byte(markdown))
	if err != nil {
		return RebuildResult{}, err
	}

	manifest, err := s.research.CreateManifest(ctx, research.CreateManifestParams{
		Scope:          scope,
		ThreadID:       nil,
		Version:        version,
		Status:         "published",
		Summary:        summary,
		StorageURI:     storageURI,
		SourceRefsJSON: sourceRefsJSON,
		MetadataJSON:   metadataJSON,
	})
	if err != nil {
		return RebuildResult{}, err
	}

	artifactMetadataJSON, err := json.Marshal(map[string]any{
		"payload": json.RawMessage(payloadJSON),
	})
	if err != nil {
		return RebuildResult{}, fmt.Errorf("marshal manifest artifact metadata: %w", err)
	}

	if err := s.research.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "manifest",
		OwnerID:      manifest.ID,
		ArtifactKind: "manifest",
		StorageURI:   storageURI,
		ContentType:  "text/markdown",
		Checksum:     checksum,
		SizeBytes:    sizeBytes,
		MetadataJSON: artifactMetadataJSON,
	}); err != nil {
		return RebuildResult{}, err
	}

	return RebuildResult{
		Published: true,
		Manifest:  &manifest,
	}, nil
}

func (s *Service) buildManifestArtifacts(version int, summary string, reports []research.Report, discoveryEntries []research.DiscoveryEntry, threads []research.ThreadSummary) (string, []byte, json.RawMessage, json.RawMessage, error) {
	reportSummaries := make([]map[string]any, 0, len(reports))
	sourceRefs := make([]map[string]any, 0, len(reports)+len(discoveryEntries))
	for _, report := range reports {
		reportSummaries = append(reportSummaries, map[string]any{
			"id":      report.ID,
			"title":   report.Title,
			"summary": report.Summary,
		})
		sourceRefs = append(sourceRefs, map[string]any{
			"kind": "report",
			"id":   report.ID,
		})
	}

	discoverySummaries := make([]map[string]any, 0, len(discoveryEntries))
	for _, entry := range discoveryEntries {
		discoverySummaries = append(discoverySummaries, map[string]any{
			"id":    entry.ID,
			"title": entry.Title,
			"body":  entry.Body,
			"type":  entry.EntryType,
		})
		sourceRefs = append(sourceRefs, map[string]any{
			"kind": "discovery_entry",
			"id":   entry.ID,
		})
	}

	threadSummaries := make([]map[string]any, 0, len(threads))
	for _, thread := range threads {
		threadSummaries = append(threadSummaries, map[string]any{
			"id":    thread.ID,
			"slug":  thread.Slug,
			"title": thread.Title,
		})
	}

	sourceRefsJSON, err := json.Marshal(sourceRefs)
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("marshal manifest source refs: %w", err)
	}

	metadataJSON, err := json.Marshal(map[string]any{
		"report_count":    len(reports),
		"discovery_count": len(discoveryEntries),
		"thread_count":    len(threads),
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("marshal manifest metadata: %w", err)
	}

	payloadJSON, err := json.MarshalIndent(map[string]any{
		"version":           version,
		"summary":           summary,
		"active_threads":    threadSummaries,
		"priority_findings": discoverySummaries,
		"recent_reports":    reportSummaries,
	}, "", "  ")
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("marshal manifest payload: %w", err)
	}

	markdown := fmt.Sprintf(`# Global Manifest v%d

## Summary

%s

## Active Threads

%s

## Recent Reports

%s

## Recent Discoveries

%s
`,
		version,
		summary,
		renderThreads(threads),
		renderReports(reports),
		renderDiscoveries(discoveryEntries),
	)

	return markdown, payloadJSON, sourceRefsJSON, metadataJSON, nil
}

func (s *Service) saveArtifact(ctx context.Context, relativePath string, data []byte) (string, string, int64, error) {
	if s.storage == nil {
		return "", "", 0, fmt.Errorf("artifact storage not configured")
	}

	storageURI, err := s.storage.Save(ctx, relativePath, data)
	if err != nil {
		return "", "", 0, err
	}

	sum := sha256.Sum256(data)
	return storageURI, hex.EncodeToString(sum[:]), int64(len(data)), nil
}

func renderThreads(threads []research.ThreadSummary) string {
	if len(threads) == 0 {
		return "- No active threads"
	}
	lines := make([]string, 0, len(threads))
	for _, thread := range threads {
		lines = append(lines, fmt.Sprintf("- %s (%s)", thread.Title, thread.ID))
	}
	return strings.Join(lines, "\n")
}

func renderReports(reports []research.Report) string {
	if len(reports) == 0 {
		return "- No published reports"
	}
	lines := make([]string, 0, len(reports))
	for _, report := range reports {
		lines = append(lines, fmt.Sprintf("- %s: %s", report.Title, report.Summary))
	}
	return strings.Join(lines, "\n")
}

func renderDiscoveries(entries []research.DiscoveryEntry) string {
	if len(entries) == 0 {
		return "- No recent discoveries"
	}
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(lines, fmt.Sprintf("- [%s] %s", entry.EntryType, entry.Title))
	}
	return strings.Join(lines, "\n")
}
