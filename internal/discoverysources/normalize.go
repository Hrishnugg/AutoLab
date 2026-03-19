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
		CanonicalKey: canonicalKeyForItem(item, defaultKind),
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

func BuildObservationParams(item Item, request DiscoverRequest) (research.UpsertResearchObservationParams, error) {
	kind := normalizedResearchKind(strings.TrimSpace(item.Kind), metadataString(item.Metadata, "kind"), "paper")
	authorsJSON, err := json.Marshal(item.Authors)
	if err != nil {
		return research.UpsertResearchObservationParams{}, fmt.Errorf("marshal observation authors: %w", err)
	}
	tagsJSON, err := json.Marshal(item.Tags)
	if err != nil {
		return research.UpsertResearchObservationParams{}, fmt.Errorf("marshal observation tags: %w", err)
	}
	metadata := item.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return research.UpsertResearchObservationParams{}, fmt.Errorf("marshal observation metadata: %w", err)
	}

	return research.UpsertResearchObservationParams{
		Source:           strings.TrimSpace(item.Source),
		ExternalID:       strings.TrimSpace(item.ExternalID),
		Kind:             kind,
		CanonicalKey:     canonicalKeyForItem(item, kind),
		Query:            strings.TrimSpace(request.Query),
		TopicShard:       strings.TrimSpace(request.TopicShard),
		RunMode:          defaultDiscoverRunMode(request.RunMode),
		AuthProfile:      strings.TrimSpace(request.AuthProfile),
		AllowlistProfile: strings.TrimSpace(request.AllowlistProfile),
		RankWithinSource: rankWithinSource(item),
		Title:            strings.TrimSpace(item.Title),
		Summary:          strings.TrimSpace(item.Summary),
		CanonicalURL:     strings.TrimSpace(item.CanonicalURL),
		PublishedAt:      item.PublishedAt,
		AuthorsJSON:      authorsJSON,
		TagsJSON:         tagsJSON,
		MetadataJSON:     metadataJSON,
	}, nil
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

func CanonicalKeyForPaper(doi string, arxivID string, canonicalURL string, fallbackSource string, fallbackExternalID string) string {
	if value := normalizeDOI(doi); value != "" {
		return "doi:" + value
	}
	if value := normalizeArxivID(arxivID); value != "" {
		return "arxiv:" + value
	}
	if value := normalizedCanonicalURL(canonicalURL); value != "" {
		return "url:" + value
	}
	return fallbackCanonicalKey(fallbackSource, fallbackExternalID)
}

func canonicalKeyForItem(item Item, kind string) string {
	metadata := item.Metadata
	switch kind {
	case "paper":
		return CanonicalKeyForPaper(
			metadataString(metadata, "doi"),
			firstNonEmpty(
				metadataString(metadata, "arxiv_id"),
				metadataString(metadata, "entry_id"),
				extractArxivID(strings.TrimSpace(item.CanonicalURL)),
				extractArxivID(strings.TrimSpace(item.PDFURL)),
			),
			item.CanonicalURL,
			item.Source,
			item.ExternalID,
		)
	case "repo":
		if value := normalizedMetadataValue(metadataString(metadata, "full_name"), strings.TrimSpace(item.Title), ""); value != "" {
			return "repo:" + strings.ToLower(strings.TrimSpace(value))
		}
		if value := normalizedCanonicalURL(item.CanonicalURL); value != "" {
			return "url:" + value
		}
	case "model":
		if value := firstNonEmpty(metadataString(metadata, "model_id"), strings.TrimSpace(item.ExternalID), strings.TrimSpace(item.Title)); value != "" {
			return "model:" + strings.ToLower(strings.TrimSpace(value))
		}
		if value := normalizedCanonicalURL(item.CanonicalURL); value != "" {
			return "url:" + value
		}
	default:
		if value := normalizedCanonicalURL(item.CanonicalURL); value != "" {
			return "url:" + value
		}
	}
	return fallbackCanonicalKey(item.Source, item.ExternalID)
}

func fallbackCanonicalKey(source string, externalID string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	externalID = strings.TrimSpace(externalID)
	if source == "" && externalID == "" {
		return ""
	}
	return "source:" + source + ":" + externalID
}

func normalizeDOI(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimPrefix(value, "https://doi.org/")
	value = strings.TrimPrefix(value, "http://doi.org/")
	value = strings.TrimPrefix(value, "doi:")
	return value
}

func normalizeArxivID(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimPrefix(value, "arxiv:")
	value = strings.TrimPrefix(value, "abs/")
	value = strings.TrimPrefix(value, "pdf/")
	value = strings.TrimSuffix(value, ".pdf")
	return value
}

func extractArxivID(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if !strings.Contains(value, "arxiv.org/") {
		return ""
	}
	if idx := strings.Index(value, "/abs/"); idx >= 0 {
		return normalizeArxivID(value[idx+5:])
	}
	if idx := strings.Index(value, "/pdf/"); idx >= 0 {
		return normalizeArxivID(value[idx+5:])
	}
	return ""
}

func normalizedCanonicalURL(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimPrefix(value, "https://")
	value = strings.TrimPrefix(value, "http://")
	value = strings.TrimSuffix(value, "/")
	return value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func defaultDiscoverRunMode(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "interactive_web") {
		return "interactive_web"
	}
	return "api"
}

func rankWithinSource(item Item) int {
	if item.Metadata == nil {
		return 0
	}
	raw, ok := item.Metadata["rank_within_source"]
	if !ok {
		return 0
	}
	switch typed := raw.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	default:
		return 0
	}
}
