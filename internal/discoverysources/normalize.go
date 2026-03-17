package discoverysources

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func BuildResearchParams(item Item, defaultKind string, defaultDomain string) (research.UpsertResearchItemParams, research.UpsertSourceDocumentParams, error) {
	if strings.TrimSpace(item.Source) == "" {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("item source is required")
	}
	if strings.TrimSpace(item.ExternalID) == "" {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("item external_id is required")
	}

	if strings.TrimSpace(defaultKind) == "" {
		defaultKind = "paper"
	}
	if strings.TrimSpace(defaultDomain) == "" {
		defaultDomain = "ai_ml"
	}

	authorsJSON, err := json.Marshal(item.Authors)
	if err != nil {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("marshal authors: %w", err)
	}

	tagsJSON, err := json.Marshal(item.Tags)
	if err != nil {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("marshal tags: %w", err)
	}

	metadata := item.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return research.UpsertResearchItemParams{}, research.UpsertSourceDocumentParams{}, fmt.Errorf("marshal metadata: %w", err)
	}

	summary := strings.TrimSpace(item.Summary)
	checksum := sha256.Sum256([]byte(summary))
	checksumHex := hex.EncodeToString(checksum[:])

	itemParams := research.UpsertResearchItemParams{
		Kind:         defaultKind,
		Source:       strings.TrimSpace(item.Source),
		ExternalID:   strings.TrimSpace(item.ExternalID),
		Title:        strings.TrimSpace(item.Title),
		Summary:      summary,
		CanonicalURL: strings.TrimSpace(item.CanonicalURL),
		PublishedAt:  item.PublishedAt,
		Status:       "ingested",
		Domain:       defaultDomain,
		Subdomain:    firstOrEmpty(item.Tags),
		AuthorsJSON:  authorsJSON,
		TagsJSON:     tagsJSON,
		MetadataJSON: metadataJSON,
	}

	documentParams := research.UpsertSourceDocumentParams{
		ContentType:   "abstract",
		StorageURI:    fmt.Sprintf("inline://%s/%s/abstract/%s", item.Source, item.ExternalID, checksumHex),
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
