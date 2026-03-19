package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/ingest/arxiv"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type ArxivSyncer interface {
	SyncArxiv(context.Context, SyncRequest) (SyncResult, error)
}

type SyncRequest struct {
	Categories []string
	MaxResults int
}

type SyncResult struct {
	Source          string   `json:"source"`
	Categories      []string `json:"categories"`
	Fetched         int      `json:"fetched"`
	Persisted       int      `json:"persisted"`
	Failed          int      `json:"failed"`
	ResearchItemIDs []string `json:"research_item_ids"`
	Errors          []string `json:"errors,omitempty"`
}

type Service struct {
	logger            *slog.Logger
	arxivClient       *arxiv.Client
	researchStore     *research.Store
	defaultCategories []string
	defaultMaxResults int
}

func NewService(
	logger *slog.Logger,
	arxivClient *arxiv.Client,
	researchStore *research.Store,
	defaultCategories []string,
	defaultMaxResults int,
) *Service {
	return &Service{
		logger:            logger,
		arxivClient:       arxivClient,
		researchStore:     researchStore,
		defaultCategories: defaultCategories,
		defaultMaxResults: defaultMaxResults,
	}
}

func (s *Service) SyncArxiv(ctx context.Context, req SyncRequest) (SyncResult, error) {
	if s.arxivClient == nil || s.researchStore == nil {
		return SyncResult{}, fmt.Errorf("ingest service not configured")
	}

	categories := req.Categories
	if len(categories) == 0 {
		categories = s.defaultCategories
	}

	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = s.defaultMaxResults
	}

	entries, err := s.arxivClient.FetchRecent(ctx, categories, maxResults)
	if err != nil {
		return SyncResult{}, err
	}

	result := SyncResult{
		Source:          "arxiv",
		Categories:      categories,
		Fetched:         len(entries),
		ResearchItemIDs: make([]string, 0, len(entries)),
	}

	for _, entry := range entries {
		params, document, err := normalizeArxivEntry(entry)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, err.Error())
			continue
		}

		researchItemID, err := s.researchStore.UpsertResearchItemWithDocument(ctx, params, document)
		if err != nil {
			s.logger.Error("failed to persist arxiv entry", "external_id", entry.EntryID, "error", err)
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", entry.EntryID, err))
			continue
		}

		result.Persisted++
		result.ResearchItemIDs = append(result.ResearchItemIDs, researchItemID)
	}

	return result, nil
}

func normalizeArxivEntry(entry arxiv.Entry) (research.UpsertResearchItemParams, research.UpsertSourceDocumentParams, error) {
	publishedAt, err := time.Parse(time.RFC3339, entry.Published)
	if err != nil {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("parse published date for %s: %w", entry.EntryID, err)
	}

	authorsJSON, err := json.Marshal(entry.Authors)
	if err != nil {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("marshal authors for %s: %w", entry.EntryID, err)
	}

	tagsJSON, err := json.Marshal(entry.Categories)
	if err != nil {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("marshal tags for %s: %w", entry.EntryID, err)
	}

	metadataJSON, err := json.Marshal(map[string]any{
		"entry_id":   entry.EntryID,
		"arxiv_id":   entry.EntryID,
		"updated_at": entry.Updated,
		"pdf_url":    entry.PDFURL,
		"abs_url":    entry.AbsURL,
		"categories": entry.Categories,
	})
	if err != nil {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("marshal metadata for %s: %w", entry.EntryID, err)
	}

	summary := strings.TrimSpace(entry.Summary)
	checksum := sha256.Sum256([]byte(summary))
	checksumHex := hex.EncodeToString(checksum[:])

	itemParams := research.UpsertResearchItemParams{
		Kind:         "paper",
		Source:       "arxiv",
		ExternalID:   entry.EntryID,
		CanonicalKey: discoverysources.CanonicalKeyForPaper("", entry.EntryID, entry.AbsURL, "arxiv", entry.EntryID),
		Title:        strings.TrimSpace(entry.Title),
		Summary:      summary,
		CanonicalURL: entry.AbsURL,
		PublishedAt:  &publishedAt,
		Status:       "ingested",
		Domain:       "ai_ml",
		Subdomain:    firstOrEmpty(entry.Categories),
		AuthorsJSON:  authorsJSON,
		TagsJSON:     tagsJSON,
		MetadataJSON: metadataJSON,
	}

	documentParams := research.UpsertSourceDocumentParams{
		ContentType:   "abstract",
		StorageURI:    fmt.Sprintf("inline://arxiv/%s/abstract/%s", entry.EntryID, checksumHex),
		Checksum:      checksumHex,
		TokenCount:    estimateTokenCount(summary),
		ExtractedText: summary,
		MetadataJSON:  metadataJSON,
	}

	return itemParams, documentParams, nil
}

func firstOrEmpty(values []string) string {
	if len(values) == 0 {
		return ""
	}

	return values[0]
}

func estimateTokenCount(text string) int {
	if strings.TrimSpace(text) == "" {
		return 0
	}

	return len(strings.Fields(text))
}
