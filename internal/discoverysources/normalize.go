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

	defaultKind = normalizedResearchKind(strings.TrimSpace(item.Kind), metadataString(item.Metadata, "kind"), defaultKind)
	defaultDomain = normalizedMetadataValue(metadataString(item.Metadata, "domain"), defaultDomain, "ai_ml")
	subdomain := normalizedMetadataValue(metadataString(item.Metadata, "subdomain"), firstOrEmpty(item.Tags), "")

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
	contentType := documentContentType(defaultKind)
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
		Subdomain:    subdomain,
		AuthorsJSON:  authorsJSON,
		TagsJSON:     tagsJSON,
		MetadataJSON: metadataJSON,
	}

	documentParams := research.UpsertSourceDocumentParams{
		ContentType:   contentType,
		StorageURI:    fmt.Sprintf("inline://%s/%s/%s/%s", item.Source, item.ExternalID, contentType, checksumHex),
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

func metadataString(metadata map[string]any, key string) string {
	if metadata == nil {
		return ""
	}
	value, ok := metadata[key]
	if !ok {
		return ""
	}
	typed, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(typed)
}

func normalizedResearchKind(values ...string) string {
	for _, candidate := range values {
		value := strings.ToLower(strings.TrimSpace(candidate))
		switch value {
		case "paper", "repo", "dataset", "model", "blog_post":
			return value
		}
	}

	return "paper"
}

func documentContentType(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "repo":
		return "readme"
	case "model":
		return "model_card"
	case "dataset":
		return "dataset_card"
	default:
		return "abstract"
	}
}

func normalizedMetadataValue(preferred string, fallback string, defaultValue string) string {
	preferred = strings.TrimSpace(preferred)
	if preferred != "" {
		return preferred
	}
	fallback = strings.TrimSpace(fallback)
	if fallback != "" {
		return fallback
	}
	return defaultValue
}
