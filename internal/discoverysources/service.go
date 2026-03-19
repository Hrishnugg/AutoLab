package discoverysources

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type SyncResult struct {
	Source          string   `json:"source"`
	Fetched         int      `json:"fetched"`
	Persisted       int      `json:"persisted"`
	Failed          int      `json:"failed"`
	ResearchItemIDs []string `json:"research_item_ids"`
	Errors          []string `json:"errors,omitempty"`
}

type DefaultSyncer interface {
	SyncDefaults(context.Context) ([]SyncResult, error)
	SyncSource(context.Context, string, DiscoverRequest) (SyncResult, error)
}

type Service struct {
	logger          *slog.Logger
	researchStore   *research.Store
	sources         map[string]Source
	defaultRequests map[string]DiscoverRequest
	defaultKind     string
	defaultDomain   string
}

func NewService(logger *slog.Logger, researchStore *research.Store, defaultKind string, defaultDomain string, defaultRequests map[string]DiscoverRequest, sources ...Source) *Service {
	registered := make(map[string]Source, len(sources))
	for _, source := range sources {
		if source == nil {
			continue
		}
		registered[source.Name()] = source
	}

	if defaultKind == "" {
		defaultKind = "paper"
	}
	if defaultDomain == "" {
		defaultDomain = "ai_ml"
	}

	return &Service{
		logger:          logger,
		researchStore:   researchStore,
		sources:         registered,
		defaultRequests: defaultRequests,
		defaultKind:     defaultKind,
		defaultDomain:   defaultDomain,
	}
}

func (s *Service) SyncDefaults(ctx context.Context) ([]SyncResult, error) {
	if s.researchStore == nil {
		return nil, fmt.Errorf("discovery source service not configured")
	}

	sourceNames := make([]string, 0, len(s.defaultRequests))
	for sourceName := range s.defaultRequests {
		sourceNames = append(sourceNames, sourceName)
	}
	sort.Strings(sourceNames)

	results := make([]SyncResult, 0, len(sourceNames))
	for _, sourceName := range sourceNames {
		request := s.defaultRequests[sourceName]
		result, err := s.SyncSource(ctx, sourceName, request)
		if err != nil {
			results = append(results, SyncResult{
				Source: sourceName,
				Failed: 1,
				Errors: []string{err.Error()},
			})
			continue
		}
		results = append(results, result)
	}
	return results, nil
}

func (s *Service) SyncSource(ctx context.Context, sourceName string, request DiscoverRequest) (SyncResult, error) {
	if s.researchStore == nil {
		return SyncResult{}, fmt.Errorf("discovery source service not configured")
	}

	sourceName = strings.TrimSpace(sourceName)
	source, ok := s.sources[sourceName]
	if !ok {
		return SyncResult{}, fmt.Errorf("unknown discovery source %q", sourceName)
	}
	if request.Since == nil && !request.DisableDefaultSince {
		defaultSince := time.Now().Add(-14 * 24 * time.Hour).UTC()
		request.Since = &defaultSince
	}

	discovered, err := source.Discover(ctx, request)
	if err != nil {
		return SyncResult{}, fmt.Errorf("discover from %s: %w", sourceName, err)
	}

	result := SyncResult{
		Source:          source.Name(),
		Fetched:         len(discovered.Items),
		ResearchItemIDs: make([]string, 0, len(discovered.Items)),
	}
	for _, item := range discovered.Items {
		itemParams, docParams, err := BuildResearchParams(item, s.defaultKind, s.defaultDomain)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, err.Error())
			continue
		}
		researchItemID, err := s.researchStore.UpsertResearchItemWithDocument(ctx, itemParams, docParams)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, err.Error())
			if s.logger != nil {
				s.logger.Error("failed to persist discovered item", "source", source.Name(), "external_id", item.ExternalID, "error", err)
			}
			continue
		}
		result.Persisted++
		result.ResearchItemIDs = append(result.ResearchItemIDs, researchItemID)
	}

	if err := s.insertDiscoveryEntry(ctx, result, request); err != nil && s.logger != nil {
		s.logger.Error("failed to insert discovery source summary", "source", source.Name(), "error", err)
	}

	return result, nil
}

func (s *Service) insertDiscoveryEntry(ctx context.Context, result SyncResult, request DiscoverRequest) error {
	if s.researchStore == nil {
		return nil
	}

	payloadJSON, err := json.Marshal(map[string]any{
		"source":             result.Source,
		"query":              strings.TrimSpace(request.Query),
		"topics":             request.Topics,
		"fetched":            result.Fetched,
		"persisted":          result.Persisted,
		"failed":             result.Failed,
		"research_item_ids":  result.ResearchItemIDs,
		"errors":             result.Errors,
		"source_summary_uri": fmt.Sprintf("source://%s", result.Source),
	})
	if err != nil {
		return fmt.Errorf("marshal discovery source payload: %w", err)
	}

	title := fmt.Sprintf("Discovery sync: %s persisted %d of %d items", result.Source, result.Persisted, result.Fetched)
	body := fmt.Sprintf(
		"Source %s completed with query %q. Persisted %d items, %d failed.",
		result.Source,
		strings.TrimSpace(request.Query),
		result.Persisted,
		result.Failed,
	)
	if len(result.Errors) > 0 {
		body += " Errors: " + strings.Join(result.Errors, "; ")
	}

	return s.researchStore.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		SourceWorkflow: "scout",
		EntryType:      "insight",
		Title:          title,
		Body:           body,
		PayloadJSON:    payloadJSON,
	})
}
